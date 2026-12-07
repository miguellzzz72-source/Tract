/*
Copyright 2024 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/workflow"
)

// The workflow endpoints split into two lifecycles that must not be confused:
//
//	definition: create -> (edit draft) -> publish -> archive
//	run:        start -> claim by a worker -> journal -> terminal
//
// A definition is addressed as a family (workflow_id) plus a version. Publishing
// is the only transition that makes a graph executable, and it is irreversible:
// changing a flow after it moved money means publishing the next version, never
// editing the one that ran.

// inlineWorkerID is the lease owner recorded when the API executes a run inside
// the request. It is distinct from worker IDs so the lease is visibly not a
// background worker's.
const inlineWorkerID = "api-inline"

// registerWorkflowRoutes mounts the workflow surface.
//
// It is a method rather than a block inside Router so the route table and the
// handlers it points at are tested together: a route renamed in one place and
// not the other fails the test instead of 404ing in production.
func (a Api) registerWorkflowRoutes(router *gin.Engine) {
	// Definition lifecycle
	router.POST("/workflows", a.CreateWorkflow)
	router.GET("/workflows", a.GetWorkflows)
	router.GET("/workflows/:id", a.GetWorkflow)
	router.PUT("/workflows/:id", a.UpdateWorkflow)
	router.GET("/workflows/:id/versions", a.GetWorkflowVersions)
	router.POST("/workflows/:id/versions", a.CreateWorkflowVersion)
	router.POST("/workflows/:id/publish", a.PublishWorkflow)
	router.POST("/workflows/:id/archive", a.ArchiveWorkflow)

	// Execution
	router.POST("/workflows/:id/runs", a.StartWorkflowRun)
	router.GET("/workflow-runs", a.GetWorkflowRuns)
	router.GET("/workflow-runs/:id", a.GetWorkflowRun)
	router.GET("/workflow-runs/:id/steps", a.GetWorkflowRunSteps)
	router.POST("/workflow-runs/:id/cancel", a.CancelWorkflowRun)
	router.POST("/workflow-runs/:id/resume", a.ResumeWorkflowRun)

	// Editor support: validation without persistence, and the activity catalog.
	// Both exist so the visual editor never has to reimplement a rule in
	// JavaScript — duplicated validation drifts from the server and then lies.
	router.POST("/workflows/validate", a.ValidateWorkflow)
	router.GET("/workflow-activities", a.GetWorkflowActivities)
}

// requireWorkflowStore answers 503 when the API was built without a workflow
// store, which happens only when the process could not reach the database.
func (a Api) requireWorkflowStore(c *gin.Context) bool {
	if a.workflows == nil {
		respondCode(c, apierror.ErrWflUnavailable,
			"workflow engine is not available in this deployment", nil)
		return false
	}
	return true
}

// activityNames returns the registered activity names in stable order.
func (a Api) activityNames() []string {
	names := make([]string, 0, len(a.activities))
	for name := range a.activities {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// respondWorkflowError maps store and engine errors to catalog codes.
func (a Api) respondWorkflowError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, workflow.ErrNoDefinition):
		respondCode(c, apierror.ErrWflNotFound, "workflow not found", nil)
	case errors.Is(err, workflow.ErrNoRun):
		respondCode(c, apierror.ErrWflRunNotFound, "workflow run not found", nil)
	case errors.Is(err, workflow.ErrDefinitionImmutable):
		respondCode(c, apierror.ErrWflImmutable,
			"this version is not a draft; publish a new version instead of editing it", nil)
	case errors.Is(err, workflow.ErrDefinitionConflict):
		respondCode(c, apierror.ErrWflConflict,
			"a workflow row with this identity already exists", nil)
	case errors.Is(err, workflow.ErrRunTerminal):
		respondCode(c, apierror.ErrWflRunTerminal, "workflow run is already finished", nil)
	case errors.Is(err, workflow.ErrRunCompensating):
		respondCode(c, apierror.ErrWflRunNotRunnable,
			"run is compensating; interrupting the reversal would leave money moved without a counterpart", nil)
	case errors.Is(err, workflow.ErrLeaseLost):
		respondCode(c, apierror.ErrWflRunNotRunnable,
			"workflow run is leased by another worker", nil)
	default:
		respondError(c, err)
	}
}

// validationDetails exposes the individual problems of a rejected graph so an
// editor can highlight all of them at once instead of one per save.
func validationDetails(err error) interface{} {
	var ve *workflow.ValidationError
	if errors.As(err, &ve) {
		return ve.Problems
	}
	return nil
}

// respondInvalidWorkflow writes a 400 with every problem found.
func respondInvalidWorkflow(c *gin.Context, err error) {
	respondCode(c, apierror.ErrWflInvalid, err.Error(), validationDetails(err),
		withLegacyKey("errors"))
}

// paginationParams reads limit and offset, rejecting nonsense instead of
// silently clamping it. Shared by every list endpoint so one collection cannot
// quietly accept a limit the others reject.
func paginationParams(c *gin.Context) (int, int, bool) {
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 500 {
			respondCode(c, apierror.ErrGenValidation, "limit must be between 1 and 500", nil)
			return 0, 0, false
		}
		limit = v
	}
	offset := 0
	if raw := c.Query("offset"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			respondCode(c, apierror.ErrGenValidation, "offset must be zero or greater", nil)
			return 0, 0, false
		}
		offset = v
	}
	return limit, offset, true
}

// requestedVersion reads the optional ?version= filter. Zero means "latest".
func requestedVersion(c *gin.Context) (int, bool) {
	raw := c.Query("version")
	if raw == "" {
		return 0, true
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		respondCode(c, apierror.ErrGenValidation, "version must be a positive integer", nil)
		return 0, false
	}
	return v, true
}

// --- definitions -----------------------------------------------------------

// CreateWorkflow defines a new workflow as version 1 in draft.
//
// A definition is always born a draft: publishing is a separate, auditable act,
// and a graph that has never been reviewed should not be one POST away from
// moving money.
func (a Api) CreateWorkflow(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}

	var req model2.CreateWorkflow
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}
	if err := req.Validate(); err != nil {
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil, withLegacyKey("errors"))
		return
	}

	def := &workflow.Definition{
		ID:      model.GenerateUUIDWithSuffix("wfd"),
		Name:    req.Name,
		Version: 1,
		Status:  workflow.StatusDraft,
		Nodes:   req.Nodes,
		Edges:   req.Edges,
	}
	if err := workflow.ValidateWithActivities(def, a.activityNames()); err != nil {
		respondInvalidWorkflow(c, err)
		return
	}

	if err := a.workflows.SaveDefinition(c.Request.Context(), def); err != nil {
		a.respondWorkflowError(c, err)
		return
	}

	// Read back so the response carries the server-assigned timestamp rather
	// than a zero value the client would have to ignore.
	stored, err := a.workflows.Definition(c.Request.Context(), def.ID, def.Version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewWorkflow(stored))
}

// GetWorkflows lists the latest version of every workflow.
func (a Api) GetWorkflows(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	status := c.Query("status")
	if status != "" && status != workflow.StatusDraft &&
		status != workflow.StatusActive && status != workflow.StatusArchived {
		respondCode(c, apierror.ErrGenValidation,
			"status must be draft, active or archived", nil)
		return
	}

	defs, err := a.workflows.Definitions(c.Request.Context(), status, limit, offset)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}

	out := make([]model2.Workflow, 0, len(defs))
	for _, d := range defs {
		out = append(out, model2.NewWorkflow(d))
	}
	c.JSON(http.StatusOK, out)
}

// GetWorkflow returns one version of a workflow, latest by default.
func (a Api) GetWorkflow(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	version, ok := requestedVersion(c)
	if !ok {
		return
	}

	def, err := a.workflows.Definition(c.Request.Context(), id, version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflow(def))
}

// GetWorkflowVersions returns the version history of a workflow, newest first.
func (a Api) GetWorkflowVersions(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	defs, err := a.workflows.DefinitionVersions(c.Request.Context(), id)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}

	out := make([]model2.Workflow, 0, len(defs))
	for _, d := range defs {
		out = append(out, model2.NewWorkflow(d))
	}
	c.JSON(http.StatusOK, out)
}

// UpdateWorkflow replaces the graph of the current draft version.
func (a Api) UpdateWorkflow(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.UpdateWorkflow
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}
	if err := req.Validate(); err != nil {
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil, withLegacyKey("errors"))
		return
	}

	// The version is honoured rather than assumed. Ignoring it would edit the
	// newest draft while the caller believes it is editing the one it named.
	version, ok := requestedVersion(c)
	if !ok {
		return
	}

	ctx := c.Request.Context()
	current, err := a.workflows.Definition(ctx, id, version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	if current.Status != workflow.StatusDraft {
		respondCode(c, apierror.ErrWflImmutable,
			"version "+strconv.Itoa(current.Version)+" is "+current.Status+
				"; create a new version with POST /workflows/"+id+"/versions", nil)
		return
	}

	if strings.TrimSpace(req.Name) != "" {
		current.Name = req.Name
	}
	current.Nodes = req.Nodes
	current.Edges = req.Edges
	if err := workflow.ValidateWithActivities(current, a.activityNames()); err != nil {
		respondInvalidWorkflow(c, err)
		return
	}

	if err := a.workflows.SaveDefinition(ctx, current); err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	stored, err := a.workflows.Definition(ctx, id, current.Version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflow(stored))
}

// CreateWorkflowVersion opens the next draft, copying the current graph.
//
// Copying rather than starting empty is deliberate: the common edit is "change
// one step of a flow that already works", and an empty canvas makes that the
// most laborious path instead of the easiest.
func (a Api) CreateWorkflowVersion(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	// The body is optional: without one, the new version starts as a copy.
	var req model2.UpdateWorkflow
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	ctx := c.Request.Context()
	latest, err := a.workflows.Definition(ctx, id, 0)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	if latest.Status == workflow.StatusArchived {
		respondCode(c, apierror.ErrWflImmutable,
			"workflow is archived; create a new workflow instead", nil)
		return
	}

	next := latest.Clone(latest.Version + 1)
	if strings.TrimSpace(req.Name) != "" {
		next.Name = req.Name
	}
	if len(req.Nodes) > 0 {
		next.Nodes = req.Nodes
		next.Edges = req.Edges
	}
	if err := workflow.ValidateWithActivities(next, a.activityNames()); err != nil {
		respondInvalidWorkflow(c, err)
		return
	}

	if err := a.workflows.CreateVersion(ctx, next); err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	stored, err := a.workflows.Definition(ctx, id, next.Version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewWorkflow(stored))
}

// PublishWorkflow makes a draft executable.
func (a Api) PublishWorkflow(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	version, ok := requestedVersion(c)
	if !ok {
		return
	}

	ctx := c.Request.Context()
	def, err := a.workflows.Definition(ctx, id, version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	if def.Status == workflow.StatusActive {
		respondCode(c, apierror.ErrWflImmutable,
			"version "+strconv.Itoa(def.Version)+" is already published", nil)
		return
	}
	if def.Status == workflow.StatusArchived {
		respondCode(c, apierror.ErrWflImmutable, "archived versions cannot be published", nil)
		return
	}

	// Re-validate at the moment of publication. A draft can be written by a
	// path that does not validate (a migration, a manual SQL fix), and this is
	// the last gate before the graph is allowed to move money.
	if err := workflow.ValidateWithActivities(def, a.activityNames()); err != nil {
		respondInvalidWorkflow(c, err)
		return
	}

	if err := a.workflows.SetDefinitionStatus(ctx, id, def.Version, workflow.StatusActive); err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	stored, err := a.workflows.Definition(ctx, id, def.Version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflow(stored))
}

// ArchiveWorkflow retires a version. Archived versions stay readable because
// runs still point at them.
func (a Api) ArchiveWorkflow(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	version, ok := requestedVersion(c)
	if !ok {
		return
	}

	ctx := c.Request.Context()
	def, err := a.workflows.Definition(ctx, id, version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	if err := a.workflows.SetDefinitionStatus(ctx, id, def.Version, workflow.StatusArchived); err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	stored, err := a.workflows.Definition(ctx, id, def.Version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflow(stored))
}

// --- editor support --------------------------------------------------------

// ValidateWorkflow analyses a graph without persisting it.
//
// It answers 200 with a report instead of 4xx because "is this graph valid?" is
// a question, not a failed operation. An editor can call it on every edit
// without turning a half-drawn flow into an error dialog.
func (a Api) ValidateWorkflow(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}

	var req model2.CreateWorkflow
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	name := req.Name
	if strings.TrimSpace(name) == "" {
		// Validation runs on unsaved graphs, which may not be named yet. The
		// name rule is enforced when the definition is stored.
		name = "unnamed"
	}
	def := &workflow.Definition{
		ID: "draft", Name: name, Version: 1, Status: workflow.StatusDraft,
		Nodes: req.Nodes, Edges: req.Edges,
	}

	if err := workflow.ValidateWithActivities(def, a.activityNames()); err != nil {
		var ve *workflow.ValidationError
		if errors.As(err, &ve) {
			c.JSON(http.StatusOK, gin.H{"valid": false, "problems": ve.Problems})
			return
		}
		c.JSON(http.StatusOK, gin.H{"valid": false, "problems": []string{err.Error()}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"valid": true, "problems": []string{}})
}

// GetWorkflowActivities lists the activities a definition may call.
func (a Api) GetWorkflowActivities(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"activities": a.activityNames()})
}

// --- runs ------------------------------------------------------------------

// StartWorkflowRun records a run and, optionally, executes it inline.
//
// Only a published version can run. Starting a draft would mean executing a
// graph nobody approved, which is the one mistake this whole design exists to
// prevent.
// runnableDefinition resolves which version a run should execute.
//
// An explicit version is honoured exactly, including the refusal to run a
// draft. Without one, the newest *active* version wins rather than the newest
// version: opening the editor creates a draft, and defaulting to it would mean
// that merely beginning to edit a workflow breaks every caller that omits the
// version. Drafts are not runnable, so they cannot be the default.
func (a Api) runnableDefinition(ctx context.Context, id string, version int) (*workflow.Definition, error) {
	if version > 0 {
		return a.workflows.Definition(ctx, id, version)
	}
	newest, err := a.workflows.Definition(ctx, id, 0)
	if err != nil {
		return nil, err
	}
	if newest.Status == workflow.StatusActive {
		return newest, nil
	}
	versions, err := a.workflows.DefinitionVersions(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, v := range versions {
		if v.Status == workflow.StatusActive {
			return v, nil
		}
	}
	// Nothing is published: return the newest version so the caller's error
	// names a version that actually exists.
	return newest, nil
}

// StartWorkflowRun records a run and either executes it inline or hands it to a
// worker.
func (a Api) StartWorkflowRun(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	version, ok := requestedVersion(c)
	if !ok {
		return
	}

	var req model2.StartWorkflowRun
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}
	if err := req.Validate(); err != nil {
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil, withLegacyKey("errors"))
		return
	}

	ctx := c.Request.Context()
	def, err := a.runnableDefinition(ctx, id, version)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	if def.Status != workflow.StatusActive {
		respondCode(c, apierror.ErrWflNotPublished,
			"workflow version "+strconv.Itoa(def.Version)+" is "+def.Status+
				"; publish it before starting a run", nil)
		return
	}

	run := &workflow.Run{
		ID:                model.GenerateUUIDWithSuffix("wfr"),
		DefinitionID:      def.ID,
		DefinitionVersion: def.Version,
		Status:            workflow.RunPending,
		Input:             req.Input,
		Context:           map[string]any{},
	}
	// Seed the context with the input so activities and edge conditions read it
	// without a special case.
	for k, v := range req.Input {
		run.Context[k] = v
	}
	if err := a.workflows.CreateRun(ctx, run); err != nil {
		a.respondWorkflowError(c, err)
		return
	}

	if req.Normalized() == model2.ExecuteAsync {
		// A worker claims it. The API deliberately does not wait: a workflow can
		// take minutes, and an HTTP request is the wrong place to hold that.
		c.JSON(http.StatusAccepted, model2.NewWorkflowRun(run))
		return
	}

	leased, err := a.workflows.LeaseRun(ctx, run.ID, inlineWorkerID, a.workflowLease())
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	final, err := a.workflowExecutor().Execute(ctx, leased.ID)
	if err != nil {
		// The run is journaled and resumable; report the state instead of
		// pretending the request failed outright.
		respondCode(c, apierror.ErrWflNotExecutable,
			"run started but execution did not finish: "+err.Error(), nil)
		return
	}
	c.JSON(http.StatusCreated, model2.NewWorkflowRun(final))
}

// GetWorkflowRuns lists runs, newest first.
func (a Api) GetWorkflowRuns(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	runs, err := a.workflows.Runs(c.Request.Context(),
		c.Query("workflow_id"), c.Query("status"), limit, offset)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflowRuns(runs))
}

// GetWorkflowRun returns one run.
func (a Api) GetWorkflowRun(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	run, err := a.workflows.Run(c.Request.Context(), id)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflowRun(run))
}

// GetWorkflowRunSteps returns the journal: one row per attempt, append-only.
func (a Api) GetWorkflowRunSteps(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	// Check the run exists first: an empty journal and a missing run must not
	// look the same to a client debugging a stuck flow.
	if _, err := a.workflows.Run(ctx, id); err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	steps, err := a.workflows.Steps(ctx, id)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflowSteps(steps))
}

// CancelWorkflowRun marks a run cancelled.
//
// It stops future nodes from starting. It does not undo what already happened:
// that is what compensation is for, and reversing money is never a side effect
// of an HTTP DELETE.
func (a Api) CancelWorkflowRun(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	if err := a.workflows.CancelRun(ctx, id); err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	run, err := a.workflows.Run(ctx, id)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflowRun(run))
}

// ResumeWorkflowRun drops a stale lease so a worker claims the run immediately.
//
// This is the operator action for a worker that died mid-run: without it the
// run waits for the lease to expire, which is fine for a 30s lease and painful
// when the run is stuck in compensation and someone is watching money move.
func (a Api) ResumeWorkflowRun(c *gin.Context) {
	if !a.requireWorkflowStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	run, err := a.workflows.Run(ctx, id)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	if run.Status.Terminal() {
		respondCode(c, apierror.ErrWflRunTerminal,
			"run is "+string(run.Status)+"; there is nothing to resume", nil)
		return
	}
	if err := a.workflows.ReleaseLease(ctx, id); err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	run, err = a.workflows.Run(ctx, id)
	if err != nil {
		a.respondWorkflowError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewWorkflowRun(run))
}

// workflowLease is the lease the API takes when executing inline.
func (a Api) workflowLease() time.Duration {
	return workflow.DefaultLease
}

// workflowExecutor builds an executor for inline runs.
func (a Api) workflowExecutor() *workflow.Executor {
	return &workflow.Executor{
		Store:        a.workflows,
		Activities:   a.activities,
		DefaultRetry: workflow.RetryPolicy{MaxAttempts: 3, Backoff: 200 * time.Millisecond},
		Lease:        a.workflowLease(),
	}
}
