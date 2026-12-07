package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/workflow"
)

// These tests exercise the workflow surface end to end without a database: the
// engine's own durability is covered in the workflow package, and the HTTP layer
// only needs to prove that it records intent, gates publication correctly, and
// reports the right status for each state transition.

func testActivities() map[string]workflow.Activity {
	return map[string]workflow.Activity{
		"noop": func(_ context.Context, _ workflow.ActivityInput) (map[string]any, error) {
			return map[string]any{"ok": true}, nil
		},
		"fail": func(_ context.Context, _ workflow.ActivityInput) (map[string]any, error) {
			return nil, workflow.Permanent(errTestDeclined)
		},
	}
}

type testError string

func (e testError) Error() string { return string(e) }

const errTestDeclined = testError("declined")

func newWorkflowRouter(t *testing.T) (*gin.Engine, *workflow.MemoryStore) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	store := workflow.NewMemoryStore()
	a := Api{workflows: store, activities: testActivities()}
	r := gin.New()
	a.registerWorkflowRoutes(r)
	return r, store
}

func call(t *testing.T, r *gin.Engine, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()

	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}

	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	out := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec, out
}

func simpleGraph(activity string) map[string]any {
	return map[string]any{
		"name": "pay seller",
		"nodes": []map[string]any{
			{"id": "start", "type": "trigger"},
			{"id": "charge", "type": "action", "activity": activity},
		},
		"edges": []map[string]any{
			{"from": "start", "to": "charge"},
		},
	}
}

// createAndPublish is the fixture every execution test needs.
func createAndPublish(t *testing.T, r *gin.Engine) string {
	t.Helper()

	rec, body := call(t, r, http.MethodPost, "/workflows", simpleGraph("noop"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := body["workflow_id"].(string)

	rec, body = call(t, r, http.MethodPost, "/workflows/"+id+"/publish", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	return id
}

func TestWorkflowRoutesAreRegistered(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	want := []string{
		"POST /workflows",
		"GET /workflows",
		"GET /workflows/:id",
		"PUT /workflows/:id",
		"GET /workflows/:id/versions",
		"POST /workflows/:id/versions",
		"POST /workflows/:id/publish",
		"POST /workflows/:id/archive",
		"POST /workflows/:id/runs",
		"GET /workflow-runs",
		"GET /workflow-runs/:id",
		"GET /workflow-runs/:id/steps",
		"POST /workflow-runs/:id/cancel",
		"POST /workflow-runs/:id/resume",
		"POST /workflows/validate",
		"GET /workflow-activities",
	}

	have := map[string]bool{}
	for _, rt := range r.Routes() {
		have[rt.Method+" "+rt.Path] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("route %q is not registered", w)
		}
	}
	if len(r.Routes()) != len(want) {
		t.Errorf("expected %d workflow routes, got %d", len(want), len(r.Routes()))
	}
}

func TestCreateWorkflowStartsAsDraft(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	rec, body := call(t, r, http.MethodPost, "/workflows", simpleGraph("noop"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if body["status"] != workflow.StatusDraft {
		t.Fatalf("a new definition must be a draft, got %v", body["status"])
	}
	if body["version"] != float64(1) {
		t.Fatalf("expected version 1, got %v", body["version"])
	}
	id, _ := body["workflow_id"].(string)
	if !strings.HasPrefix(id, "wfd_") {
		t.Fatalf("unexpected id shape: %q", id)
	}
	if body["created_at"] == nil {
		t.Fatal("response should carry the server timestamp")
	}
}

func TestCreateWorkflowRejectsInvalidGraph(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	graph := simpleGraph("noop")
	graph["edges"] = []map[string]any{
		{"from": "start", "to": "charge"},
		{"from": "charge", "to": "start"},
	}

	rec, body := call(t, r, http.MethodPost, "/workflows", graph)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	detail, _ := body["error_detail"].(map[string]any)
	if detail["code"] != "WFL_INVALID" {
		t.Fatalf("expected WFL_INVALID, got %v", detail["code"])
	}
	if detail["details"] == nil {
		t.Fatal("a rejected graph should list every problem, not just the first")
	}
}

func TestCreateWorkflowRejectsUnknownActivity(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	rec, body := call(t, r, http.MethodPost, "/workflows", simpleGraph("charge_card"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	detail, _ := body["error_detail"].(map[string]any)
	if !strings.Contains(toJSON(detail["details"]), "charge_card") {
		t.Fatalf("the error should name the unknown activity: %v", detail)
	}
}

func TestCreateWorkflowRequiresName(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	graph := simpleGraph("noop")
	delete(graph, "name")

	rec, _ := call(t, r, http.MethodPost, "/workflows", graph)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestUpdateDraftWorkflow(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	_, created := call(t, r, http.MethodPost, "/workflows", simpleGraph("noop"))
	id, _ := created["workflow_id"].(string)

	updated := simpleGraph("fail")
	rec, body := call(t, r, http.MethodPut, "/workflows/"+id, updated)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	nodes, _ := body["nodes"].([]any)
	if len(nodes) != 2 {
		t.Fatalf("unexpected nodes: %v", body["nodes"])
	}
	second, _ := nodes[1].(map[string]any)
	if second["activity"] != "fail" {
		t.Fatalf("draft was not updated: %v", second["activity"])
	}
}

func TestUpdatePublishedWorkflowIsRejected(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	rec, body := call(t, r, http.MethodPut, "/workflows/"+id, simpleGraph("noop"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
	detail, _ := body["error_detail"].(map[string]any)
	if detail["code"] != "WFL_IMMUTABLE" {
		t.Fatalf("expected WFL_IMMUTABLE, got %v", detail["code"])
	}
	if !strings.Contains(toJSON(detail["message"]), "/versions") {
		t.Fatalf("the error should point at the way forward: %v", detail["message"])
	}
}

func TestPublishWorkflow(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	_, created := call(t, r, http.MethodPost, "/workflows", simpleGraph("noop"))
	id, _ := created["workflow_id"].(string)

	rec, body := call(t, r, http.MethodPost, "/workflows/"+id+"/publish", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if body["status"] != workflow.StatusActive {
		t.Fatalf("expected active, got %v", body["status"])
	}

	rec, _ = call(t, r, http.MethodPost, "/workflows/"+id+"/publish", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("publishing twice must conflict, got %d", rec.Code)
	}
}

func TestCreateVersionCopiesGraph(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	rec, body := call(t, r, http.MethodPost, "/workflows/"+id+"/versions", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if body["version"] != float64(2) {
		t.Fatalf("expected version 2, got %v", body["version"])
	}
	if body["status"] != workflow.StatusDraft {
		t.Fatalf("a new version starts as draft, got %v", body["status"])
	}
	nodes, _ := body["nodes"].([]any)
	if len(nodes) != 2 {
		t.Fatalf("the new version should copy the previous graph, got %v", body["nodes"])
	}

	// The published version must still be intact and still be v1.
	_, v1 := call(t, r, http.MethodGet, "/workflows/"+id+"?version=1", nil)
	if v1["status"] != workflow.StatusActive || v1["version"] != float64(1) {
		t.Fatalf("publishing a new version must not disturb the previous one: %v", v1)
	}

	// And the draft v2 is now editable.
	rec, _ = call(t, r, http.MethodPut, "/workflows/"+id, simpleGraph("fail"))
	if rec.Code != http.StatusOK {
		t.Fatalf("v2 is a draft and must be editable, got %d", rec.Code)
	}
}

func TestArchiveWorkflow(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	rec, body := call(t, r, http.MethodPost, "/workflows/"+id+"/archive", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if body["status"] != workflow.StatusArchived {
		t.Fatalf("expected archived, got %v", body["status"])
	}

	// An archived definition must not accept new runs.
	rec, _ = call(t, r, http.MethodPost, "/workflows/"+id+"/runs", map[string]any{})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for a run on an archived version, got %d", rec.Code)
	}
}

func TestStartRunRequiresPublishedVersion(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	_, created := call(t, r, http.MethodPost, "/workflows", simpleGraph("noop"))
	id, _ := created["workflow_id"].(string)

	rec, body := call(t, r, http.MethodPost, "/workflows/"+id+"/runs", map[string]any{})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
	detail, _ := body["error_detail"].(map[string]any)
	if detail["code"] != "WFL_NOT_PUBLISHED" {
		t.Fatalf("expected WFL_NOT_PUBLISHED, got %v", detail["code"])
	}
}

func TestStartRunAsyncLeavesItPending(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	rec, body := call(t, r, http.MethodPost, "/workflows/"+id+"/runs",
		map[string]any{"input": map[string]any{"amount": 100}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rec.Code, rec.Body.String())
	}
	if body["status"] != string(workflow.RunPending) {
		t.Fatalf("async run must stay pending for a worker, got %v", body["status"])
	}
	runID, _ := body["run_id"].(string)
	if !strings.HasPrefix(runID, "wfr_") {
		t.Fatalf("unexpected run id: %q", runID)
	}
	if body["version"] != float64(1) {
		t.Fatalf("the run must pin the version it started on, got %v", body["version"])
	}
	input, _ := body["input"].(map[string]any)
	if input["amount"] != float64(100) {
		t.Fatalf("input not echoed: %v", body["input"])
	}
	// The input is also seeded into the context so conditions can read it.
	runCtx, _ := body["context"].(map[string]any)
	if runCtx["amount"] != float64(100) {
		t.Fatalf("input not seeded into context: %v", body["context"])
	}
}

func TestStartRunInlineExecutes(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	rec, body := call(t, r, http.MethodPost, "/workflows/"+id+"/runs",
		map[string]any{"execute": "inline"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if body["status"] != string(workflow.RunCompleted) {
		t.Fatalf("expected completed, got %v (%v)", body["status"], body["error"])
	}
	runID, _ := body["run_id"].(string)

	rec, steps := call(t, r, http.MethodGet, "/workflow-runs/"+runID+"/steps", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	_ = steps
	var list []any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode steps: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected one journal entry, got %d", len(list))
	}
	entry, _ := list[0].(map[string]any)
	if entry["node_id"] != "charge" || entry["status"] != string(workflow.StepSucceeded) {
		t.Fatalf("unexpected journal entry: %v", entry)
	}
	if entry["idempotency_key"] != runID+":charge" {
		t.Fatalf("unexpected idempotency key: %v", entry["idempotency_key"])
	}
}

// A run without an explicit version must execute the newest *active* version.
//
// Opening the editor creates a draft. If "newest" meant "newest version", the
// act of starting to edit a workflow would take it out of service for every
// caller that omits the version — an outage caused by opening a page.
func TestStartRunDefaultsToLatestActiveVersion(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	rec, body := call(t, r, http.MethodPost, "/workflows/"+id+"/versions", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("new version: %d %s", rec.Code, rec.Body.String())
	}
	if body["version"] != float64(2) || body["status"] != "draft" {
		t.Fatalf("expected a v2 draft, got %v", body)
	}

	rec, body = call(t, r, http.MethodPost, "/workflows/"+id+"/runs",
		map[string]any{"execute": "inline"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected the run to use the live version, got %d: %s", rec.Code, rec.Body.String())
	}
	if body["version"] != float64(1) {
		t.Fatalf("expected the run to pin v1, got %v", body["version"])
	}

	// Asking for the draft explicitly is still refused: the default is a
	// convenience, not a licence to execute unpublished work.
	rec, body = call(t, r, http.MethodPost, "/workflows/"+id+"/runs?version=2",
		map[string]any{"execute": "inline"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for a draft, got %d: %s", rec.Code, rec.Body.String())
	}
	if detail, _ := body["error_detail"].(map[string]any); detail["code"] != "WFL_NOT_PUBLISHED" {
		t.Fatalf("unexpected error: %v", body)
	}
}

// The status filter picks which version represents a workflow; it must not hide
// a live version just because a newer draft exists.
func TestListWorkflowsKeepsLiveVersionWhenDraftExists(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	if rec, _ := call(t, r, http.MethodPost, "/workflows/"+id+"/versions", nil); rec.Code != http.StatusCreated {
		t.Fatalf("new version: %d %s", rec.Code, rec.Body.String())
	}

	rec, _ := call(t, r, http.MethodGet, "/workflows?status=active", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var list []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected the live workflow to be listed, got %d rows", len(list))
	}
	if list[0]["workflow_id"] != id || list[0]["version"] != float64(1) {
		t.Fatalf("expected v1 of %s, got %v", id, list[0])
	}
}

// Renaming a draft must be persisted, not silently discarded while returning 200.
func TestRenameDraftIsPersisted(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	rec, body := call(t, r, http.MethodPost, "/workflows", simpleGraph("noop"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := body["workflow_id"].(string)

	renamed := simpleGraph("noop")
	renamed["name"] = "renamed flow"
	rec, body = call(t, r, http.MethodPut, "/workflows/"+id, renamed)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	if body["name"] != "renamed flow" {
		t.Fatalf("the response still shows the old name: %v", body["name"])
	}

	rec, body = call(t, r, http.MethodGet, "/workflows/"+id, nil)
	if rec.Code != http.StatusOK || body["name"] != "renamed flow" {
		t.Fatalf("the rename did not survive a reload: %d %v", rec.Code, body["name"])
	}
}

func TestStartRunInlineCompensatesOnFailure(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	graph := map[string]any{
		"name": "failing",
		"nodes": []map[string]any{
			{"id": "start", "type": "trigger"},
			{"id": "charge", "type": "action", "activity": "noop", "compensate": "noop"},
			{"id": "boom", "type": "action", "activity": "fail"},
		},
		"edges": []map[string]any{
			{"from": "start", "to": "charge"},
			{"from": "charge", "to": "boom"},
		},
	}
	rec, created := call(t, r, http.MethodPost, "/workflows", graph)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := created["workflow_id"].(string)
	call(t, r, http.MethodPost, "/workflows/"+id+"/publish", nil)

	rec, body := call(t, r, http.MethodPost, "/workflows/"+id+"/runs",
		map[string]any{"execute": "inline"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if body["status"] != string(workflow.RunCompensated) {
		t.Fatalf("expected compensated, got %v (%v)", body["status"], body["error"])
	}

	runID, _ := body["run_id"].(string)
	rec, _ = call(t, r, http.MethodGet, "/workflow-runs/"+runID+"/steps", nil)
	var list []any
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	var sawCompensation bool
	for _, raw := range list {
		entry, _ := raw.(map[string]any)
		if strings.HasPrefix(entry["node_id"].(string), "compensate:") {
			sawCompensation = true
		}
	}
	if !sawCompensation {
		t.Fatalf("compensation must appear in the journal: %v", list)
	}
}

func TestStartRunRejectsUnknownExecuteMode(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	rec, _ := call(t, r, http.MethodPost, "/workflows/"+id+"/runs",
		map[string]any{"execute": "now"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCancelAndResumeRun(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	_, run := call(t, r, http.MethodPost, "/workflows/"+id+"/runs", map[string]any{})
	runID, _ := run["run_id"].(string)

	rec, body := call(t, r, http.MethodPost, "/workflow-runs/"+runID+"/resume", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body.String())
	}
	if body["status"] != string(workflow.RunPending) {
		t.Fatalf("resume must leave the run claimable, got %v", body["status"])
	}

	rec, body = call(t, r, http.MethodPost, "/workflow-runs/"+runID+"/cancel", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel: %d %s", rec.Code, rec.Body.String())
	}
	if body["status"] != string(workflow.RunCancelled) {
		t.Fatalf("expected cancelled, got %v", body["status"])
	}

	rec, _ = call(t, r, http.MethodPost, "/workflow-runs/"+runID+"/resume", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("resuming a cancelled run must conflict, got %d", rec.Code)
	}
}

func TestGetWorkflowRunNotFound(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	rec, body := call(t, r, http.MethodGet, "/workflow-runs/wfr_missing", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	detail, _ := body["error_detail"].(map[string]any)
	if detail["code"] != "WFL_RUN_NOT_FOUND" {
		t.Fatalf("expected WFL_RUN_NOT_FOUND, got %v", detail["code"])
	}
}

func TestGetWorkflowVersions(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)
	call(t, r, http.MethodPost, "/workflows/"+id+"/versions", nil)

	rec, _ := call(t, r, http.MethodGet, "/workflows/"+id+"/versions", nil)
	var list []any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 versions, got %d", len(list))
	}
	first, _ := list[0].(map[string]any)
	if first["version"] != float64(2) {
		t.Fatalf("versions must be newest first, got %v", first["version"])
	}
}

func TestListWorkflowsFiltersByStatus(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	call(t, r, http.MethodPost, "/workflows", simpleGraph("noop"))
	id := createAndPublish(t, r)

	rec, _ := call(t, r, http.MethodGet, "/workflows?status=active", nil)
	var list []any
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 1 {
		t.Fatalf("expected 1 active workflow, got %d", len(list))
	}
	only, _ := list[0].(map[string]any)
	if only["workflow_id"] != id {
		t.Fatalf("wrong workflow listed: %v", only["workflow_id"])
	}

	rec, _ = call(t, r, http.MethodGet, "/workflows?status=banana", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown status must be rejected, got %d", rec.Code)
	}

	rec, _ = call(t, r, http.MethodGet, "/workflows?limit=0", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("limit=0 must be rejected, got %d", rec.Code)
	}
}

func TestWorkflowRoutesUnavailableWithoutStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	a := Api{}
	r := gin.New()
	a.registerWorkflowRoutes(r)

	rec, body := call(t, r, http.MethodGet, "/workflows", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
	detail, _ := body["error_detail"].(map[string]any)
	if detail["code"] != "WFL_UNAVAILABLE" {
		t.Fatalf("expected WFL_UNAVAILABLE, got %v", detail["code"])
	}
}

func TestGetWorkflowNotFound(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	rec, body := call(t, r, http.MethodGet, "/workflows/wfd_missing", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	detail, _ := body["error_detail"].(map[string]any)
	if detail["code"] != "WFL_NOT_FOUND" {
		t.Fatalf("expected WFL_NOT_FOUND, got %v", detail["code"])
	}
}

func toJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

func TestValidateWorkflowReportsProblemsWithoutPersisting(t *testing.T) {
	r, store := newWorkflowRouter(t)

	graph := simpleGraph("nope")
	rec, body := call(t, r, http.MethodPost, "/workflows/validate", graph)
	if rec.Code != http.StatusOK {
		t.Fatalf("validation is a question, not a failure: expected 200, got %d", rec.Code)
	}
	if body["valid"] != false {
		t.Fatalf("expected the graph to be rejected, got %v", body)
	}
	problems, _ := body["problems"].([]any)
	if len(problems) == 0 {
		t.Fatal("expected at least one problem")
	}

	// Nothing may be stored by a validation call.
	defs, err := store.Definitions(t.Context(), "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 0 {
		t.Fatalf("validation must not persist anything, found %d definitions", len(defs))
	}

	rec, body = call(t, r, http.MethodPost, "/workflows/validate", simpleGraph("noop"))
	if rec.Code != http.StatusOK || body["valid"] != true {
		t.Fatalf("expected a valid graph, got %d %v", rec.Code, body)
	}
}

func TestGetWorkflowActivities(t *testing.T) {
	r, _ := newWorkflowRouter(t)

	rec, body := call(t, r, http.MethodGet, "/workflow-activities", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	acts, _ := body["activities"].([]any)
	if len(acts) != 2 {
		t.Fatalf("expected the two registered activities, got %v", body["activities"])
	}
	if acts[0] != "fail" || acts[1] != "noop" {
		t.Fatalf("activities must come back sorted, got %v", acts)
	}
}

// PUT must edit the version the caller named. Ignoring ?version= would edit the
// newest draft while the caller believes it is editing another one — the kind of
// bug that only shows up as "my changes went to the wrong place".
func TestUpdateWorkflowHonoursVersionParam(t *testing.T) {
	r, _ := newWorkflowRouter(t)
	id := createAndPublish(t, r)

	// v2 and v3, both drafts, so "newest" and "requested" are different rows.
	for i := 0; i < 2; i++ {
		if rec, _ := call(t, r, http.MethodPost, "/workflows/"+id+"/versions", nil); rec.Code != http.StatusCreated {
			t.Fatalf("new version: %d %s", rec.Code, rec.Body.String())
		}
	}

	edited := simpleGraph("noop")
	edited["name"] = "edited v2"
	rec, body := call(t, r, http.MethodPut, "/workflows/"+id+"?version=2", edited)
	if rec.Code != http.StatusOK {
		t.Fatalf("update v2: %d %s", rec.Code, rec.Body.String())
	}
	if body["version"] != float64(2) || body["name"] != "edited v2" {
		t.Fatalf("edited the wrong version: %v", body)
	}

	// v3 must be untouched.
	rec, v3 := call(t, r, http.MethodGet, "/workflows/"+id+"?version=3", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get v3: %d", rec.Code)
	}
	if v3["name"] == "edited v2" {
		t.Fatalf("the edit leaked into v3: %v", v3["name"])
	}

	// And a published version still refuses the edit, whatever the version says.
	rec, body = call(t, r, http.MethodPut, "/workflows/"+id+"?version=1", edited)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for the published v1, got %d: %s", rec.Code, rec.Body.String())
	}
}
