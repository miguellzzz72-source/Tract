package workflow

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func validDefinition() *Definition {
	return &Definition{
		ID:      "wf_payment",
		Name:    "marketplace payment",
		Version: 1,
		Status:  "active",
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger, Name: "checkout"},
			{ID: "authorize", Type: NodeAction, Activity: "authorize", Compensate: "void"},
			{ID: "capture", Type: NodeAction, Activity: "capture"},
		},
		Edges: []Edge{
			{From: "start", To: "authorize"},
			{From: "authorize", To: "capture"},
		},
	}
}

func TestValidateAcceptsWellFormedGraph(t *testing.T) {
	if err := Validate(validDefinition()); err != nil {
		t.Fatalf("expected valid graph, got: %v", err)
	}
}

func TestValidateRejectsCycle(t *testing.T) {
	d := validDefinition()
	d.Edges = append(d.Edges, Edge{From: "capture", To: "authorize"})

	err := Validate(d)
	if err == nil {
		t.Fatal("expected cycle to be rejected")
	}
	if !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected cycle error, got: %v", err)
	}
}

func TestValidateRejectsUnreachableNode(t *testing.T) {
	d := validDefinition()
	d.Nodes = append(d.Nodes, Node{ID: "orphan", Type: NodeAction, Activity: "noop"})

	err := Validate(d)
	if err == nil {
		t.Fatal("expected orphan node to be rejected")
	}
	if !strings.Contains(err.Error(), "unreachable") {
		t.Fatalf("expected unreachable error, got: %v", err)
	}
}

func TestValidateRejectsIrreversibleBeforeCompensable(t *testing.T) {
	// "capture" cannot be undone, yet it leads to "notify" which claims it can.
	// Compensating notify after an irreversible capture would be fiction.
	d := &Definition{
		ID: "wf", Name: "bad ordering", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "capture", Type: NodeAction, Activity: "capture"},
			{ID: "notify", Type: NodeAction, Activity: "notify", Compensate: "unsend"},
		},
		Edges: []Edge{
			{From: "start", To: "capture"},
			{From: "capture", To: "notify"},
		},
	}

	err := Validate(d)
	if err == nil {
		t.Fatal("expected unsound compensation to be rejected")
	}
	if !strings.Contains(err.Error(), "compensable") {
		t.Fatalf("expected compensation ordering error, got: %v", err)
	}
}

func TestValidateIssuesLocatesCompensationOrderingAlongsideMetadataErrors(t *testing.T) {
	d := validDefinition()
	d.Name = ""
	d.Nodes[1].Compensate = ""
	d.Nodes[2].Compensate = "refund"

	found := map[string]string{}
	for _, issue := range ValidateIssues(d) {
		found[issue.Code] = issue.Path
	}
	if found["GRAPH_NAME_REQUIRED"] != "name" || found["GRAPH_IRREVERSIBLE_ORDER"] != "nodes[1].compensate" {
		t.Fatalf("expected name and compensation ordering locations, got %v", found)
	}
}

func TestValidateRejectsParallelAsUnimplemented(t *testing.T) {
	d := validDefinition()
	d.Nodes[1].Type = NodeParallel

	err := Validate(d)
	if err == nil || !strings.Contains(err.Error(), "not implemented") {
		t.Fatalf("expected parallel to be rejected, got: %v", err)
	}
}

func newExecutor(t *testing.T) (*Executor, *MemoryStore) {
	t.Helper()
	store := NewMemoryStore()
	ex := &Executor{Store: store, Activities: map[string]Activity{}}
	return ex, store
}

func TestExecuteHappyPath(t *testing.T) {
	ctx := context.Background()
	ex, store := newExecutor(t)

	d := validDefinition()
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}

	var order []string
	var mu sync.Mutex
	for _, name := range []string{"authorize", "capture"} {
		n := name
		ex.Activities[n] = func(_ context.Context, in ActivityInput) (map[string]any, error) {
			mu.Lock()
			order = append(order, n)
			mu.Unlock()
			return map[string]any{n + "_id": "ext_" + n}, nil
		}
	}

	run := &Run{ID: "run_1", DefinitionID: d.ID, DefinitionVersion: d.Version, Status: RunPending}
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}

	got, err := ex.Execute(ctx, "run_1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunCompleted {
		t.Fatalf("expected completed, got %s (%s)", got.Status, got.Error)
	}
	if strings.Join(order, ",") != "authorize,capture" {
		t.Fatalf("unexpected execution order: %v", order)
	}
	if got.Context["authorize_id"] != "ext_authorize" {
		t.Fatalf("context not merged: %v", got.Context)
	}
}

func TestExecuteRetriesThenSucceeds(t *testing.T) {
	ctx := context.Background()
	ex, store := newExecutor(t)
	ex.DefaultRetry = RetryPolicy{MaxAttempts: 3, Backoff: time.Millisecond}

	d := &Definition{
		ID: "wf", Name: "retry", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "flaky", Type: NodeAction, Activity: "flaky"},
		},
		Edges: []Edge{{From: "start", To: "flaky"}},
	}
	_ = store.SaveDefinition(ctx, d)

	calls := 0
	ex.Activities["flaky"] = func(context.Context, ActivityInput) (map[string]any, error) {
		calls++
		if calls < 3 {
			return nil, errors.New("temporary upstream failure")
		}
		return map[string]any{"ok": true}, nil
	}

	_ = store.CreateRun(ctx, &Run{ID: "run_2", DefinitionID: "wf", DefinitionVersion: 1, Status: RunPending})

	got, err := ex.Execute(ctx, "run_2")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunCompleted {
		t.Fatalf("expected completed, got %s (%s)", got.Status, got.Error)
	}
	if calls != 3 {
		t.Fatalf("expected 3 attempts, got %d", calls)
	}

	steps, _ := store.Steps(ctx, "run_2")
	var failed int
	for _, s := range steps {
		if s.Status == StepFailed {
			failed++
		}
	}
	if failed != 2 {
		t.Fatalf("expected 2 journaled failures, got %d", failed)
	}
}

func TestExecuteCompensatesInReverse(t *testing.T) {
	ctx := context.Background()
	ex, store := newExecutor(t)
	ex.DefaultRetry = RetryPolicy{MaxAttempts: 1, Backoff: time.Millisecond}

	d := &Definition{
		ID: "wf", Name: "saga", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "hold", Type: NodeAction, Activity: "hold", Compensate: "release"},
			{ID: "settle", Type: NodeAction, Activity: "settle", Compensate: "reverse"},
			{ID: "boom", Type: NodeAction, Activity: "boom"},
		},
		Edges: []Edge{
			{From: "start", To: "hold"},
			{From: "hold", To: "settle"},
			{From: "settle", To: "boom"},
		},
	}
	_ = store.SaveDefinition(ctx, d)

	var mu sync.Mutex
	var undone []string
	record := func(name string) Activity {
		return func(_ context.Context, in ActivityInput) (map[string]any, error) {
			mu.Lock()
			undone = append(undone, name)
			mu.Unlock()
			return map[string]any{"undone": name, "prior": in.PriorOutput}, nil
		}
	}
	ex.Activities["hold"] = record("hold")
	ex.Activities["settle"] = record("settle")
	ex.Activities["release"] = record("release")
	ex.Activities["reverse"] = record("reverse")
	ex.Activities["boom"] = func(context.Context, ActivityInput) (map[string]any, error) {
		return nil, errors.New("provider declined")
	}

	_ = store.CreateRun(ctx, &Run{ID: "run_3", DefinitionID: "wf", DefinitionVersion: 1, Status: RunPending})

	got, err := ex.Execute(ctx, "run_3")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunCompensated {
		t.Fatalf("expected compensated, got %s (%s)", got.Status, got.Error)
	}
	want := "hold,settle,reverse,release"
	if strings.Join(undone, ",") != want {
		t.Fatalf("expected reverse-order compensation %q, got %q", want, strings.Join(undone, ","))
	}

	// The undo result must be in the journal, otherwise the audit trail says
	// that something was compensated without saying what happened.
	steps, err := store.Steps(ctx, "run_3")
	if err != nil {
		t.Fatalf("load steps: %v", err)
	}
	found := false
	for _, s := range steps {
		if s.NodeID != "compensate:settle" {
			continue
		}
		found = true
		if s.Output["undone"] != "reverse" {
			t.Fatalf("compensation output not journaled: %v", s.Output)
		}
		prior, _ := s.Output["prior"].(map[string]any)
		if prior["undone"] != "settle" {
			t.Fatalf("compensation did not receive the original step output: %v", s.Output)
		}
	}
	if !found {
		t.Fatal("compensation step missing from journal")
	}
}

// TestIdempotencyKeyIsStableAcrossAttempts is the core safety property.
//
// The activity posts a side effect and then fails as if the worker had died
// right after posting. The retry must reuse the same idempotency key, so the
// activity recognises the operation and does not post again. In production that
// recognition is the ledger's unique constraint on transactions.reference.
func TestIdempotencyKeyIsStableAcrossAttempts(t *testing.T) {
	ctx := context.Background()
	ex, store := newExecutor(t)
	ex.DefaultRetry = RetryPolicy{MaxAttempts: 3, Backoff: time.Millisecond}

	d := &Definition{
		ID: "wf", Name: "posting", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "post", Type: NodeAction, Activity: "post"},
		},
		Edges: []Edge{{From: "start", To: "post"}},
	}
	_ = store.SaveDefinition(ctx, d)

	posted := map[string]int{}
	crashedOnce := false

	ex.Activities["post"] = func(_ context.Context, in ActivityInput) (map[string]any, error) {
		// The ledger would reject a duplicate reference with 409; here we model
		// that by counting how many times the side effect actually happened.
		if posted[in.IdempotencyKey] == 0 {
			posted[in.IdempotencyKey] = 1
		} else {
			posted[in.IdempotencyKey]++
		}
		if !crashedOnce {
			crashedOnce = true
			return nil, errors.New("worker died after posting")
		}
		return map[string]any{"txn": "txn_1"}, nil
	}

	_ = store.CreateRun(ctx, &Run{ID: "run_4", DefinitionID: "wf", DefinitionVersion: 1, Status: RunPending})

	got, err := ex.Execute(ctx, "run_4")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunCompleted {
		t.Fatalf("expected completed, got %s (%s)", got.Status, got.Error)
	}
	if len(posted) != 1 {
		t.Fatalf("expected exactly one idempotency key, got %d: %v", len(posted), posted)
	}
	for key, count := range posted {
		if count != 2 {
			t.Fatalf("activity should have been called twice under key %q, got %d", key, count)
		}
		if key != "run_4:post" {
			t.Fatalf("unexpected key shape: %q", key)
		}
	}
}

func TestExecuteIsNoOpOnTerminalRun(t *testing.T) {
	ctx := context.Background()
	ex, store := newExecutor(t)
	ex.Activities["authorize"] = func(context.Context, ActivityInput) (map[string]any, error) {
		t.Fatal("activity must not run again on a completed run")
		return nil, nil
	}
	ex.Activities["capture"] = ex.Activities["authorize"]

	d := validDefinition()
	_ = store.SaveDefinition(ctx, d)
	_ = store.CreateRun(ctx, &Run{
		ID: "run_5", DefinitionID: d.ID, DefinitionVersion: d.Version, Status: RunCompleted,
		Context: map[string]any{"authorize_id": "x", "capture_id": "y"},
	})

	got, err := ex.Execute(ctx, "run_5")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunCompleted {
		t.Fatalf("expected completed, got %s", got.Status)
	}
}

func TestEvalCondition(t *testing.T) {
	cases := []struct {
		expr string
		ctx  map[string]any
		want bool
	}{
		{`currency == "USD"`, map[string]any{"currency": "USD"}, true},
		{`currency == "USD"`, map[string]any{"currency": "BRL"}, false},
		{`status != failed`, map[string]any{"status": "failed"}, false},
		{`amount == 100`, map[string]any{"amount": 100}, true},
		{`amount == 100`, map[string]any{"amount": 100.0}, true},
		{`missing == x`, map[string]any{}, false},
		{`missing != x`, map[string]any{}, true},
	}
	for _, c := range cases {
		got, err := EvalCondition(c.expr, c.ctx)
		if err != nil {
			t.Fatalf("%q: %v", c.expr, err)
		}
		if got != c.want {
			t.Fatalf("%q with %v: got %v, want %v", c.expr, c.ctx, got, c.want)
		}
	}
}
