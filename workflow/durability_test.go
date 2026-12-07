package workflow

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// W-1 — a run that dies while compensating must be recoverable.
// ---------------------------------------------------------------------------

func TestClaimRunPicksUpCompensatingRun(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	d := &Definition{
		ID: "wf", Name: "saga", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "hold", Type: NodeAction, Activity: "hold", Compensate: "release"},
		},
		Edges: []Edge{{From: "start", To: "hold"}},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRun(ctx, &Run{
		ID: "run_c", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunCompensating, Error: "boom",
	}); err != nil {
		t.Fatal(err)
	}

	claimed, err := store.ClaimRun(ctx, "worker_1", time.Minute)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if claimed == nil {
		t.Fatal("a compensating run must be claimable, otherwise the reversal is stranded forever")
	}
	if claimed.ID != "run_c" {
		t.Fatalf("claimed the wrong run: %s", claimed.ID)
	}
	if claimed.WorkerID != "worker_1" {
		t.Fatalf("claim did not record the worker: %q", claimed.WorkerID)
	}
}

func TestResumeCompensationDoesNotReplayGraph(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	ex := &Executor{Store: store, Activities: map[string]Activity{}}

	d := &Definition{
		ID: "wf", Name: "saga", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "hold", Type: NodeAction, Activity: "hold", Compensate: "release"},
			{ID: "settle", Type: NodeAction, Activity: "settle", Compensate: "reverse"},
		},
		Edges: []Edge{
			{From: "start", To: "hold"},
			{From: "hold", To: "settle"},
		},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var calls []string
	record := func(name string) Activity {
		return func(_ context.Context, _ ActivityInput) (map[string]any, error) {
			mu.Lock()
			calls = append(calls, name)
			mu.Unlock()
			return map[string]any{"done": name}, nil
		}
	}
	for _, n := range []string{"hold", "settle", "release", "reverse"} {
		ex.Activities[n] = record(n)
	}

	// Journal as a crashed worker would leave it: hold done, hold already
	// undone, settle done but not yet reversed.
	journal := []Step{
		{RunID: "run_r", NodeID: "hold", Attempt: 1, Status: StepSucceeded,
			IdempotencyKey: "run_r:hold", Output: map[string]any{"done": "hold"}},
		{RunID: "run_r", NodeID: compensatePrefix + "hold", Attempt: 1, Status: StepSucceeded,
			IdempotencyKey: "run_r:compensate:hold", Output: map[string]any{"done": "release"}},
		{RunID: "run_r", NodeID: "settle", Attempt: 1, Status: StepSucceeded,
			IdempotencyKey: "run_r:settle", Output: map[string]any{"done": "settle"}},
	}
	for i := range journal {
		if err := store.AppendStep(ctx, &journal[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CreateRun(ctx, &Run{
		ID: "run_r", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunCompensating, Error: "boom", CurrentNode: "settle",
		Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	got, err := ex.Execute(ctx, "run_r")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunCompensated {
		t.Fatalf("expected compensated, got %s (%s)", got.Status, got.Error)
	}

	mu.Lock()
	defer mu.Unlock()
	if strings.Join(calls, ",") != "reverse" {
		t.Fatalf("resume must only undo what is left; got calls %v", calls)
	}
}

// ---------------------------------------------------------------------------
// W-4 — the run context must be rebuilt from the journal on resume.
// ---------------------------------------------------------------------------

func TestResumeRebuildsContextFromJournal(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	ex := &Executor{Store: store, Activities: map[string]Activity{}}

	d := &Definition{
		ID: "wf", Name: "branching", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "authorize", Type: NodeAction, Activity: "authorize"},
			{ID: "capture", Type: NodeAction, Activity: "capture"},
		},
		Edges: []Edge{
			{From: "start", To: "authorize"},
			{From: "authorize", To: "capture", Condition: "decision == approved"},
		},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}

	captured := false
	ex.Activities["capture"] = func(context.Context, ActivityInput) (map[string]any, error) {
		captured = true
		return nil, nil
	}

	// The worker died after journaling the step but before persisting the run
	// context: the value lives in the journal only.
	if err := store.AppendStep(ctx, &Step{
		RunID: "run_ctx", NodeID: "authorize", Attempt: 1, Status: StepSucceeded,
		IdempotencyKey: "run_ctx:authorize",
		Output:         map[string]any{"decision": "approved"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRun(ctx, &Run{
		ID: "run_ctx", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunRunning, CurrentNode: "authorize", Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	got, err := ex.Execute(ctx, "run_ctx")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !captured {
		t.Fatalf("condition evaluated against an empty context: the journaled output was not replayed (status %s)", got.Status)
	}
	if got.Status != RunCompleted {
		t.Fatalf("expected completed, got %s (%s)", got.Status, got.Error)
	}
}

// ---------------------------------------------------------------------------
// W-2 — lease renewal and lease loss.
// ---------------------------------------------------------------------------

type countingStore struct {
	*MemoryStore
	mu       sync.Mutex
	renewals int
}

func (s *countingStore) RenewLease(ctx context.Context, runID, workerID string, lease time.Duration) error {
	s.mu.Lock()
	s.renewals++
	s.mu.Unlock()
	return s.MemoryStore.RenewLease(ctx, runID, workerID, lease)
}

func (s *countingStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.renewals
}

func TestLeaseIsRenewedDuringLongNode(t *testing.T) {
	ctx := context.Background()
	store := &countingStore{MemoryStore: NewMemoryStore()}
	ex := &Executor{Store: store, Activities: map[string]Activity{}, Lease: 60 * time.Millisecond}

	d := &Definition{
		ID: "wf", Name: "slow", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "slow", Type: NodeAction, Activity: "slow"},
		},
		Edges: []Edge{{From: "start", To: "slow"}},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}
	ex.Activities["slow"] = func(ctx context.Context, _ ActivityInput) (map[string]any, error) {
		select {
		case <-time.After(200 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return nil, nil
	}

	if err := store.CreateRun(ctx, &Run{
		ID: "run_lease", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunRunning, WorkerID: "worker_1", Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	got, err := ex.Execute(ctx, "run_lease")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunCompleted {
		t.Fatalf("expected completed, got %s (%s)", got.Status, got.Error)
	}
	if store.count() == 0 {
		t.Fatal("a node that outlives the lease must renew it, otherwise a second worker claims the same run")
	}
}

type lostLeaseStore struct{ *MemoryStore }

func (lostLeaseStore) RenewLease(context.Context, string, string, time.Duration) error {
	return ErrLeaseLost
}

func TestLeaseLossStopsExecution(t *testing.T) {
	ctx := context.Background()
	store := lostLeaseStore{MemoryStore: NewMemoryStore()}
	ex := &Executor{Store: store, Activities: map[string]Activity{}, Lease: 30 * time.Millisecond}

	d := &Definition{
		ID: "wf", Name: "two steps", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "first", Type: NodeAction, Activity: "first"},
			{ID: "second", Type: NodeAction, Activity: "second"},
		},
		Edges: []Edge{
			{From: "start", To: "first"},
			{From: "first", To: "second"},
		},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var ran []string
	ex.Activities["first"] = func(ctx context.Context, _ ActivityInput) (map[string]any, error) {
		mu.Lock()
		ran = append(ran, "first")
		mu.Unlock()
		select {
		case <-time.After(120 * time.Millisecond):
		case <-ctx.Done():
		}
		return nil, nil
	}
	ex.Activities["second"] = func(context.Context, ActivityInput) (map[string]any, error) {
		mu.Lock()
		ran = append(ran, "second")
		mu.Unlock()
		return nil, nil
	}

	if err := store.CreateRun(ctx, &Run{
		ID: "run_lost", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunRunning, WorkerID: "worker_1", Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	_, err := ex.Execute(ctx, "run_lost")
	if err == nil {
		t.Fatal("expected execution to stop once the lease was lost")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 1 || ran[0] != "first" {
		t.Fatalf("a worker that lost its lease must not start new nodes; ran %v", ran)
	}
}

// ---------------------------------------------------------------------------
// W-3 — a run executes the version it recorded, and versions are immutable.
// ---------------------------------------------------------------------------

func TestRunExecutesPinnedDefinitionVersion(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	ex := &Executor{Store: store, Activities: map[string]Activity{}}

	v1 := &Definition{
		ID: "wf", Name: "pay", Version: 1, Status: StatusActive,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "pay", Type: NodeAction, Activity: "pay_v1"},
		},
		Edges: []Edge{{From: "start", To: "pay"}},
	}
	v2 := v1.Clone(2)
	v2.Status = StatusActive
	v2.Nodes[1].Activity = "pay_v2"

	if err := store.SaveDefinition(ctx, v1); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDefinition(ctx, v2); err != nil {
		t.Fatal(err)
	}

	var called string
	ex.Activities["pay_v1"] = func(context.Context, ActivityInput) (map[string]any, error) {
		called = "pay_v1"
		return nil, nil
	}
	ex.Activities["pay_v2"] = func(context.Context, ActivityInput) (map[string]any, error) {
		called = "pay_v2"
		return nil, nil
	}

	if err := store.CreateRun(ctx, &Run{
		ID: "run_v1", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunPending, Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := ex.Execute(ctx, "run_v1"); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if called != "pay_v1" {
		t.Fatalf("run pinned to v1 executed %q; publishing v2 must not change what an existing run does", called)
	}
}

func TestPublishedDefinitionIsImmutable(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	d := &Definition{
		ID: "wf", Name: "pay", Version: 1, Status: StatusActive,
		Nodes: []Node{{ID: "start", Type: NodeTrigger}},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}

	d.Nodes = append(d.Nodes, Node{ID: "extra", Type: NodeAction, Activity: "noop"})
	if err := store.SaveDefinition(ctx, d); !errors.Is(err, ErrDefinitionImmutable) {
		t.Fatalf("editing a published version must fail, got %v", err)
	}
}

func TestDefinitionLatestAndVersions(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	for _, v := range []int{1, 2, 3} {
		d := &Definition{ID: "wf", Name: "pay", Version: v, Status: StatusDraft}
		if err := store.SaveDefinition(ctx, d); err != nil {
			t.Fatal(err)
		}
	}

	latest, err := store.Definition(ctx, "wf", 0)
	if err != nil {
		t.Fatal(err)
	}
	if latest.Version != 3 {
		t.Fatalf("expected latest version 3, got %d", latest.Version)
	}

	exact, err := store.Definition(ctx, "wf", 2)
	if err != nil {
		t.Fatal(err)
	}
	if exact.Version != 2 {
		t.Fatalf("expected version 2, got %d", exact.Version)
	}

	versions, err := store.DefinitionVersions(ctx, "wf")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 3 || versions[0].Version != 3 {
		t.Fatalf("expected 3 versions newest first, got %+v", versions)
	}
}

// ---------------------------------------------------------------------------
// W-6 — the delay deadline survives a restart.
// ---------------------------------------------------------------------------

func TestDelayResumesFromJournaledDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	store := NewMemoryStore()
	ex := &Executor{Store: store, Activities: map[string]Activity{}}

	// Ten minutes: if the engine ignored the journal this test would hang and
	// hit the context deadline instead of passing in milliseconds.
	d := &Definition{
		ID: "wf", Name: "wait", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "wait", Type: NodeDelay, Duration: 10 * time.Minute},
		},
		Edges: []Edge{{From: "start", To: "wait"}},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(-time.Second).UTC().Format(time.RFC3339Nano)
	if err := store.AppendStep(ctx, &Step{
		RunID: "run_delay", NodeID: "wait", Attempt: 1, Status: StepRunning,
		IdempotencyKey: "run_delay:wait",
		Output:         map[string]any{"resume_at": deadline},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRun(ctx, &Run{
		ID: "run_delay", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunRunning, CurrentNode: "wait", Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	got, err := ex.Execute(ctx, "run_delay")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunCompleted {
		t.Fatalf("expected completed, got %s (%s)", got.Status, got.Error)
	}
}

// ---------------------------------------------------------------------------
// W-5 — a declared compensation nobody implements must fail loudly.
// ---------------------------------------------------------------------------

func TestMissingCompensationActivityFailsRun(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	ex := &Executor{Store: store, Activities: map[string]Activity{}}

	d := &Definition{
		ID: "wf", Name: "typo", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "pay", Type: NodeAction, Activity: "pay", Compensate: "refundd"},
			{ID: "boom", Type: NodeAction, Activity: "boom"},
		},
		Edges: []Edge{
			{From: "start", To: "pay"},
			{From: "pay", To: "boom"},
		},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}
	ex.Activities["pay"] = func(context.Context, ActivityInput) (map[string]any, error) {
		return map[string]any{"transaction_id": "txn_1"}, nil
	}
	ex.Activities["boom"] = func(context.Context, ActivityInput) (map[string]any, error) {
		return nil, errors.New("provider declined")
	}

	if err := store.CreateRun(ctx, &Run{
		ID: "run_typo", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunPending, Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	got, err := ex.Execute(ctx, "run_typo")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.Status != RunFailed {
		t.Fatalf("a run whose compensation is missing must fail, not report %s", got.Status)
	}
	if !strings.Contains(got.Error, "not registered") {
		t.Fatalf("error should name the missing activity, got: %s", got.Error)
	}
}

func TestValidateWithActivitiesRejectsUnknownNames(t *testing.T) {
	d := validDefinition()
	d.Nodes[1].Activity = "authorize"
	d.Nodes[1].Compensate = "voidd"

	err := ValidateWithActivities(d, []string{"authorize", "void", "capture"})
	if err == nil {
		t.Fatal("expected an unregistered compensation to be rejected")
	}
	if !strings.Contains(err.Error(), "voidd") {
		t.Fatalf("error should name the offending activity, got: %v", err)
	}

	if err := ValidateWithActivities(d, []string{"authorize", "capture"}); err == nil {
		t.Fatal("expected the unregistered compensation to still be rejected")
	}
}

// ---------------------------------------------------------------------------
// Cancellation.
// ---------------------------------------------------------------------------

func TestCancelRun(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	if err := store.CreateRun(ctx, &Run{
		ID: "run_cancel", DefinitionID: "wf", DefinitionVersion: 1, Status: RunRunning,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CancelRun(ctx, "run_cancel"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	run, _ := store.Run(ctx, "run_cancel")
	if run.Status != RunCancelled {
		t.Fatalf("expected cancelled, got %s", run.Status)
	}
	if err := store.CancelRun(ctx, "run_cancel"); !errors.Is(err, ErrRunTerminal) {
		t.Fatalf("cancelling twice must report a terminal run, got %v", err)
	}
}

// Cancelling must stop the next node, not merely be overwritten at the end.
// The failure this guards against is the quiet one: the operator is told the
// run is cancelled and the worker keeps moving money.
func TestCancelStopsTheRunBeforeTheNextNode(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	d := &Definition{
		ID: "wf", Name: "two steps", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "first", Type: NodeAction, Activity: "first"},
			{ID: "second", Type: NodeAction, Activity: "second"},
		},
		Edges: []Edge{{From: "start", To: "first"}, {From: "first", To: "second"}},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRun(ctx, &Run{
		ID: "run_cancel", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunPending, Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var ran []string
	ex := &Executor{Store: store, Activities: map[string]Activity{
		"first": func(context.Context, ActivityInput) (map[string]any, error) {
			// The operator hits cancel while this node is in flight.
			if err := store.CancelRun(ctx, "run_cancel"); err != nil {
				return nil, err
			}
			mu.Lock()
			ran = append(ran, "first")
			mu.Unlock()
			return nil, nil
		},
		"second": func(context.Context, ActivityInput) (map[string]any, error) {
			mu.Lock()
			ran = append(ran, "second")
			mu.Unlock()
			return nil, nil
		},
	}}

	if _, err := ex.Execute(ctx, "run_cancel"); !errors.Is(err, ErrRunTerminal) {
		t.Fatalf("expected the executor to stop on cancellation, got %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(ran) != 1 || ran[0] != "first" {
		t.Fatalf("a cancelled run must not start another node, ran: %v", ran)
	}

	run, _ := store.Run(ctx, "run_cancel")
	if run.Status != RunCancelled {
		t.Fatalf("the cancellation was overwritten with %s", run.Status)
	}
}

// Compensation outranks cancellation: it is the reversal of money that already
// moved. Blocking it would leave the ledger unbalanced with no way back.
func TestCompensationOutranksCancellation(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	d := &Definition{
		ID: "wf", Name: "saga", Version: 1,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "charge", Type: NodeAction, Activity: "charge", Compensate: "refund"},
			{ID: "boom", Type: NodeAction, Activity: "boom"},
		},
		Edges: []Edge{{From: "start", To: "charge"}, {From: "charge", To: "boom"}},
	}
	if err := store.SaveDefinition(ctx, d); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRun(ctx, &Run{
		ID: "run_saga", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunPending, Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var calls []string
	ex := &Executor{Store: store, Activities: map[string]Activity{
		"charge": func(context.Context, ActivityInput) (map[string]any, error) {
			mu.Lock()
			calls = append(calls, "charge")
			mu.Unlock()
			return nil, nil
		},
		"boom": func(context.Context, ActivityInput) (map[string]any, error) {
			// The cancellation lands after money moved but before the failure
			// is reported: exactly the window where a naive guard strands the
			// reversal.
			if err := store.CancelRun(ctx, "run_saga"); err != nil {
				return nil, err
			}
			mu.Lock()
			calls = append(calls, "boom")
			mu.Unlock()
			return nil, errors.New("declined")
		},
		"refund": func(context.Context, ActivityInput) (map[string]any, error) {
			mu.Lock()
			calls = append(calls, "refund")
			mu.Unlock()
			return nil, nil
		},
	}}

	final, err := ex.Execute(ctx, "run_saga")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if final.Status != RunCompensated {
		t.Fatalf("expected compensated, got %s (%s)", final.Status, final.Error)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 3 || calls[2] != "refund" {
		t.Fatalf("the reversal must still run, calls: %v", calls)
	}
}

// Interrupting a reversal halfway is worse than not interrupting it.
func TestCancelRefusesRunThatIsCompensating(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	if err := store.CreateRun(ctx, &Run{
		ID: "run_c", DefinitionID: "wf", DefinitionVersion: 1, Status: RunCompensating,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CancelRun(ctx, "run_c"); !errors.Is(err, ErrRunCompensating) {
		t.Fatalf("expected ErrRunCompensating, got %v", err)
	}

	run, _ := store.Run(ctx, "run_c")
	if run.Status != RunCompensating {
		t.Fatalf("the run was cancelled anyway: %s", run.Status)
	}
}

// The memory store must not hand out its own pointers: a caller that mutates a
// run it read would change stored state without an UpdateRun, and the terminal
// guard would hold against Postgres but not in tests.
func TestMemoryRunIsACopy(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	if err := store.CreateRun(ctx, &Run{
		ID: "run_x", DefinitionID: "wf", DefinitionVersion: 1,
		Status: RunCompleted, Context: map[string]any{"a": 1},
	}); err != nil {
		t.Fatal(err)
	}

	got, err := store.Run(ctx, "run_x")
	if err != nil {
		t.Fatal(err)
	}
	got.Status = RunRunning
	got.Context["a"] = 99

	stored, _ := store.Run(ctx, "run_x")
	if stored.Status != RunCompleted {
		t.Fatalf("mutating a read run changed stored status: %s", stored.Status)
	}
	if stored.Context["a"] != 1 {
		t.Fatalf("mutating a read run changed stored context: %v", stored.Context)
	}
}
