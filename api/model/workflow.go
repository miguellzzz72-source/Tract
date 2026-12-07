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
package model

import (
	"errors"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/workflow"
)

// Execution modes for starting a run.
const (
	// ExecuteAsync leaves the run pending so a worker claims it. This is the
	// production path: the API only records intent.
	ExecuteAsync = "async"
	// ExecuteInline executes the run inside the request. It exists for
	// development and for flows short enough that a round trip is cheaper than
	// a worker poll; the lease is still taken, so a worker cannot race it.
	ExecuteInline = "inline"
)

// CreateWorkflow is the request body for POST /workflows.
type CreateWorkflow struct {
	Name  string          `json:"name"`
	Nodes []workflow.Node `json:"nodes"`
	Edges []workflow.Edge `json:"edges"`
}

// Validate checks the request before the graph is analysed. Graph rules live in
// the workflow package so the CLI and the API apply exactly the same ones.
func (c CreateWorkflow) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("name is required")
	}
	if len(c.Nodes) == 0 {
		return errors.New("nodes is required")
	}
	return nil
}

// UpdateWorkflow is the request body for PUT /workflows/:id. It replaces the
// graph of the current draft version.
type UpdateWorkflow struct {
	Name  string          `json:"name,omitempty"`
	Nodes []workflow.Node `json:"nodes"`
	Edges []workflow.Edge `json:"edges"`
}

// Validate checks the request before the graph is analysed.
func (u UpdateWorkflow) Validate() error {
	if len(u.Nodes) == 0 {
		return errors.New("nodes is required")
	}
	return nil
}

// StartWorkflowRun is the request body for POST /workflows/:id/runs.
type StartWorkflowRun struct {
	Input map[string]any `json:"input"`
	// Execute selects async (default) or inline execution.
	Execute string `json:"execute,omitempty"`
}

// Normalized returns the execution mode, defaulting to async.
func (s StartWorkflowRun) Normalized() string {
	switch strings.ToLower(strings.TrimSpace(s.Execute)) {
	case ExecuteInline:
		return ExecuteInline
	default:
		return ExecuteAsync
	}
}

// Validate rejects unknown execution modes instead of silently treating a typo
// as async — a caller who wrote "InLine" would otherwise get a run that never
// completes and no explanation.
func (s StartWorkflowRun) Validate() error {
	switch strings.ToLower(strings.TrimSpace(s.Execute)) {
	case "", ExecuteAsync, ExecuteInline:
		return nil
	default:
		return errors.New(`execute must be "async" or "inline"`)
	}
}

// Workflow is the wire form of a definition.
type Workflow struct {
	WorkflowID string          `json:"workflow_id"`
	Name       string          `json:"name"`
	Version    int             `json:"version"`
	Status     string          `json:"status"`
	Nodes      []workflow.Node `json:"nodes"`
	Edges      []workflow.Edge `json:"edges"`
	CreatedAt  time.Time       `json:"created_at"`
}

// NewWorkflow converts a definition to its wire form.
func NewWorkflow(d *workflow.Definition) Workflow {
	nodes := d.Nodes
	if nodes == nil {
		nodes = []workflow.Node{}
	}
	edges := d.Edges
	if edges == nil {
		edges = []workflow.Edge{}
	}
	return Workflow{
		WorkflowID: d.ID,
		Name:       d.Name,
		Version:    d.Version,
		Status:     d.Status,
		Nodes:      nodes,
		Edges:      edges,
		CreatedAt:  d.CreatedAt,
	}
}

// WorkflowRun is the wire form of an execution.
type WorkflowRun struct {
	RunID       string         `json:"run_id"`
	WorkflowID  string         `json:"workflow_id"`
	Version     int            `json:"version"`
	Status      string         `json:"status"`
	CurrentNode string         `json:"current_node,omitempty"`
	Error       string         `json:"error,omitempty"`
	Input       map[string]any `json:"input"`
	Context     map[string]any `json:"context"`
	CreatedAt   time.Time      `json:"created_at"`
	FinishedAt  *time.Time     `json:"finished_at,omitempty"`
}

// NewWorkflowRun converts a run to its wire form.
func NewWorkflowRun(r *workflow.Run) WorkflowRun {
	input := r.Input
	if input == nil {
		input = map[string]any{}
	}
	runCtx := r.Context
	if runCtx == nil {
		runCtx = map[string]any{}
	}
	return WorkflowRun{
		RunID:       r.ID,
		WorkflowID:  r.DefinitionID,
		Version:     r.DefinitionVersion,
		Status:      string(r.Status),
		CurrentNode: r.CurrentNode,
		Error:       r.Error,
		Input:       input,
		Context:     runCtx,
		CreatedAt:   r.CreatedAt,
		FinishedAt:  r.FinishedAt,
	}
}

// NewWorkflowRuns converts a slice of runs.
func NewWorkflowRuns(runs []*workflow.Run) []WorkflowRun {
	out := make([]WorkflowRun, 0, len(runs))
	for _, r := range runs {
		out = append(out, NewWorkflowRun(r))
	}
	return out
}

// WorkflowStep is the wire form of one journal entry.
type WorkflowStep struct {
	NodeID         string         `json:"node_id"`
	Attempt        int            `json:"attempt"`
	Status         string         `json:"status"`
	Output         map[string]any `json:"output,omitempty"`
	Error          string         `json:"error,omitempty"`
	IdempotencyKey string         `json:"idempotency_key"`
	StartedAt      time.Time      `json:"started_at"`
	FinishedAt     *time.Time     `json:"finished_at,omitempty"`
}

// NewWorkflowSteps converts journal entries to their wire form.
func NewWorkflowSteps(steps []workflow.Step) []WorkflowStep {
	out := make([]WorkflowStep, 0, len(steps))
	for _, s := range steps {
		out = append(out, WorkflowStep{
			NodeID:         s.NodeID,
			Attempt:        s.Attempt,
			Status:         string(s.Status),
			Output:         s.Output,
			Error:          s.Error,
			IdempotencyKey: s.IdempotencyKey,
			StartedAt:      s.StartedAt,
			FinishedAt:     s.FinishedAt,
		})
	}
	return out
}
