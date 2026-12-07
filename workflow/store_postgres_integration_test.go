package workflow

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

// These tests run against a real PostgreSQL and are skipped unless
// TRACT_TEST_POSTGRES_DSN is set:
//
//	TRACT_TEST_POSTGRES_DSN="postgres://postgres:pass@127.0.0.1:5432/tract?sslmode=disable" \
//	  go test -run TestIntegration ./workflow/
//
// They exist because the durability claim is a claim about PostgreSQL: the
// lease, the SKIP LOCKED claim, and the unique reference that makes retries
// safe are all database behaviour. A memory store cannot prove any of it.

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TRACT_TEST_POSTGRES_DSN to run the Postgres integration tests")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// cleanup removes every row a test created. Deletes cascade from runs to steps
// but not from definitions, so both are removed explicitly.
func cleanup(t *testing.T, db *sql.DB, prefix string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.ExecContext(ctx,
			`DELETE FROM tract.workflow_steps WHERE run_id LIKE $1`, prefix+"%")
		_, _ = db.ExecContext(ctx,
			`DELETE FROM tract.workflow_runs WHERE id LIKE $1`, prefix+"%")
		_, _ = db.ExecContext(ctx,
			`DELETE FROM tract.workflow_definitions WHERE id LIKE $1`, prefix+"%")
	})
}

func uniquePrefix() string {
	return fmt.Sprintf("it_%d", time.Now().UnixNano())
}

func TestIntegrationDefinitionLifecycle(t *testing.T) {
	db := integrationDB(t)
	store := NewPostgresStore(db)
	ctx := context.Background()
	prefix := uniquePrefix()
	cleanup(t, db, prefix)

	base := &Definition{
		ID: prefix, Name: "lifecycle " + prefix, Version: 1, Status: StatusDraft,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "pay", Type: NodeAction, Activity: "ledger.transfer"},
		},
		Edges: []Edge{{From: "start", To: "pay"}},
	}
	if err := store.SaveDefinition(ctx, base); err != nil {
		t.Fatalf("save v1: %v", err)
	}

	v2 := base.Clone(2)
	v2.Nodes[1].Activity = "ledger.refund"
	if err := store.SaveDefinition(ctx, v2); err != nil {
		t.Fatalf("save v2: %v", err)
	}

	versions, err := store.DefinitionVersions(ctx, prefix)
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(versions) != 2 || versions[0].Version != 2 {
		t.Fatalf("expected 2 versions newest first, got %+v", versions)
	}

	latest, err := store.Definition(ctx, prefix, 0)
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	if latest.Version != 2 {
		t.Fatalf("expected latest v2, got v%d", latest.Version)
	}

	pinned, err := store.Definition(ctx, prefix, 1)
	if err != nil {
		t.Fatalf("pinned: %v", err)
	}
	if pinned.Nodes[1].Activity != "ledger.transfer" {
		t.Fatalf("v1 changed when v2 was written: %q", pinned.Nodes[1].Activity)
	}

	// Publish v1 and prove it can no longer be edited.
	if err := store.SetDefinitionStatus(ctx, prefix, 1, StatusActive); err != nil {
		t.Fatalf("publish: %v", err)
	}
	base.Nodes[1].Activity = "ledger.refund"
	if err := store.SaveDefinition(ctx, base); !errors.Is(err, ErrDefinitionImmutable) {
		t.Fatalf("expected ErrDefinitionImmutable after publish, got %v", err)
	}

	// A run can only reference an existing (id, version) pair.
	err = store.CreateRun(ctx, &Run{
		ID: prefix + "_bad", DefinitionID: prefix, DefinitionVersion: 99,
		Status: RunPending, Context: map[string]any{},
	})
	if err == nil {
		t.Fatal("the composite foreign key should reject a run on a version that does not exist")
	}
}

func TestIntegrationLeaseHandover(t *testing.T) {
	db := integrationDB(t)
	store := NewPostgresStore(db)
	ctx := context.Background()
	prefix := uniquePrefix()
	cleanup(t, db, prefix)

	def := &Definition{
		ID: prefix, Name: "lease " + prefix, Version: 1, Status: StatusActive,
		Nodes: []Node{{ID: "start", Type: NodeTrigger}},
		Edges: []Edge{},
	}
	if err := store.SaveDefinition(ctx, def); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateRun(ctx, &Run{
		ID: prefix + "_r", DefinitionID: prefix, DefinitionVersion: 1,
		Status: RunPending, Context: map[string]any{},
	}); err != nil {
		t.Fatal(err)
	}

	claimed, err := store.ClaimRun(ctx, "worker_a", 500*time.Millisecond)
	if err != nil || claimed == nil {
		t.Fatalf("claim: %v %v", claimed, err)
	}
	if claimed.WorkerID != "worker_a" {
		t.Fatalf("lease owner not recorded: %q", claimed.WorkerID)
	}

	// A second worker must not get the same run while the lease is held.
	second, err := store.ClaimRun(ctx, "worker_b", time.Second)
	if err != nil {
		t.Fatalf("second claim: %v", err)
	}
	if second != nil {
		t.Fatalf("a leased run was handed to a second worker: %s", second.ID)
	}

	// Only the owner can renew.
	if err := store.RenewLease(ctx, prefix+"_r", "worker_b", time.Second); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("expected ErrLeaseLost for a foreign worker, got %v", err)
	}
	if err := store.RenewLease(ctx, prefix+"_r", "worker_a", time.Second); err != nil {
		t.Fatalf("owner renew: %v", err)
	}

	// Releasing the lease makes it claimable immediately.
	if err := store.ReleaseLease(ctx, prefix+"_r"); err != nil {
		t.Fatalf("release: %v", err)
	}
	third, err := store.ClaimRun(ctx, "worker_b", time.Second)
	if err != nil || third == nil {
		t.Fatalf("claim after release: %v %v", third, err)
	}
	if third.WorkerID != "worker_b" {
		t.Fatalf("expected worker_b to hold the lease, got %q", third.WorkerID)
	}
}

// TestIntegrationKillAndResume is the proof the roadmap asks for: a run
// survives the death of its worker and resumes without posting the same money
// twice.
//
// The fake ledger below enforces exactly what transactions.reference enforces in
// production: one posting per idempotency key, a duplicate attempt observes the
// original instead of creating a second one.
func TestIntegrationKillAndResume(t *testing.T) {
	db := integrationDB(t)
	store := NewPostgresStore(db)
	ctx := context.Background()
	prefix := uniquePrefix()
	cleanup(t, db, prefix)

	def := &Definition{
		ID: prefix, Name: "kill " + prefix, Version: 1, Status: StatusActive,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "post", Type: NodeAction, Activity: "fake.post"},
		},
		Edges: []Edge{{From: "start", To: "post"}},
	}
	if err := store.SaveDefinition(ctx, def); err != nil {
		t.Fatal(err)
	}

	run := &Run{
		ID: prefix + "_run", DefinitionID: prefix, DefinitionVersion: 1,
		Status: RunPending, Context: map[string]any{}, Input: map[string]any{},
	}
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}

	// The ledger: one entry per reference, exactly like the unique index.
	var (
		ledgerMu sync.Mutex
		ledger   = map[string]string{}
	)
	post := func(_ context.Context, in ActivityInput) (map[string]any, error) {
		ledgerMu.Lock()
		defer ledgerMu.Unlock()
		if existing, ok := ledger[in.IdempotencyKey]; ok {
			return map[string]any{"transaction_id": existing, "replayed": true}, nil
		}
		ledger[in.IdempotencyKey] = "txn_" + in.IdempotencyKey
		return nil, errors.New("worker died after posting")
	}

	// --- worker A: claims, posts, then dies -------------------------------
	//
	// A crash leaves exactly three facts behind: the run is leased, the step is
	// journaled as running, and the side effect already happened. Nothing else
	// is written — no compensation, no terminal status — because the process is
	// gone. That state is reproduced here directly rather than through the
	// executor, which would record a *failure* and fail the run instead.
	lease := 300 * time.Millisecond
	claimed, err := store.ClaimRun(ctx, "worker_a", lease)
	if err != nil || claimed == nil {
		t.Fatalf("claim A: %v %v", claimed, err)
	}

	key := claimed.ID + ":post"
	if err := store.AppendStep(ctx, &Step{
		RunID: claimed.ID, NodeID: "post", Attempt: 1, Status: StepRunning,
		IdempotencyKey: key, StartedAt: time.Now(),
	}); err != nil {
		t.Fatalf("journal the crashed attempt: %v", err)
	}
	ledgerMu.Lock()
	ledger[key] = "txn_" + key
	ledgerMu.Unlock()

	afterA, err := store.Run(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterA.Status.Terminal() {
		t.Fatalf("a crashed run must stay resumable, got %s", afterA.Status)
	}

	// --- worker B: claims after the lease expires and resumes -------------
	// Poll rather than sleep a fixed amount: the point is that the lease
	// expires, and asserting on that is more honest than assuming timing.
	var reclaimed *Run
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		reclaimed, err = store.ClaimRun(ctx, "worker_b", time.Second)
		if err != nil {
			t.Fatalf("claim B: %v", err)
		}
		if reclaimed != nil && reclaimed.ID == run.ID {
			break
		}
		reclaimed = nil
		time.Sleep(50 * time.Millisecond)
	}
	if reclaimed == nil {
		t.Fatal("the run was never reclaimed after the lease expired")
	}

	execB := &Executor{
		Store:        store,
		Activities:   map[string]Activity{"fake.post": post},
		DefaultRetry: RetryPolicy{MaxAttempts: 3, Backoff: time.Millisecond},
		Lease:        time.Second,
	}
	final, err := execB.Execute(ctx, reclaimed.ID)
	if err != nil {
		t.Fatalf("worker B execute: %v", err)
	}
	if final.Status != RunCompleted {
		t.Fatalf("expected completed after resume, got %s (%s)", final.Status, final.Error)
	}

	ledgerMu.Lock()
	postings := len(ledger)
	ledgerMu.Unlock()
	if postings != 1 {
		t.Fatalf("the money was posted %d times; exactly one posting is the whole guarantee", postings)
	}

	// The journal must show both attempts under the same key: that is what
	// proves the retry collided instead of creating a new operation.
	steps, err := store.Steps(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	attempts := 0
	for _, s := range steps {
		if s.NodeID != "post" {
			continue
		}
		attempts++
		keys[s.IdempotencyKey] = true
	}
	if attempts < 2 {
		t.Fatalf("expected at least two journaled attempts, got %d", attempts)
	}
	if len(keys) != 1 {
		t.Fatalf("attempts used %d different idempotency keys: %v", len(keys), keys)
	}
}

// TestIntegrationCompensatingRunIsClaimed proves the W-1 fix against the real
// query: a run stuck mid-compensation must come back to a worker.
func TestIntegrationCompensatingRunIsClaimed(t *testing.T) {
	db := integrationDB(t)
	store := NewPostgresStore(db)
	ctx := context.Background()
	prefix := uniquePrefix()
	cleanup(t, db, prefix)

	def := &Definition{
		ID: prefix, Name: "compensating " + prefix, Version: 1, Status: StatusActive,
		Nodes: []Node{
			{ID: "start", Type: NodeTrigger},
			{ID: "pay", Type: NodeAction, Activity: "fake.post", Compensate: "fake.refund"},
		},
		Edges: []Edge{{From: "start", To: "pay"}},
	}
	if err := store.SaveDefinition(ctx, def); err != nil {
		t.Fatal(err)
	}

	run := &Run{
		ID: prefix + "_run", DefinitionID: prefix, DefinitionVersion: 1,
		Status: RunCompensating, Error: "boom", Context: map[string]any{},
	}
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendStep(ctx, &Step{
		RunID: run.ID, NodeID: "pay", Attempt: 1, Status: StepSucceeded,
		IdempotencyKey: run.ID + ":pay",
		Output:         map[string]any{"transaction_id": "txn_1"},
		StartedAt:      time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	claimed, err := store.ClaimRun(ctx, "worker_c", time.Second)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if claimed == nil || claimed.ID != run.ID {
		t.Fatalf("a compensating run was not claimable: %+v", claimed)
	}

	var refunded int
	exec := &Executor{
		Store: store,
		Activities: map[string]Activity{
			"fake.refund": func(context.Context, ActivityInput) (map[string]any, error) {
				refunded++
				return map[string]any{"refunded": true}, nil
			},
		},
		Lease: time.Second,
	}
	final, err := exec.Execute(ctx, claimed.ID)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if final.Status != RunCompensated {
		t.Fatalf("expected compensated, got %s (%s)", final.Status, final.Error)
	}
	if refunded != 1 {
		t.Fatalf("expected exactly one refund, got %d", refunded)
	}
}

// The Postgres-specific half of three defects that the memory store could not
// have caught, because they live in the SQL: the upsert that only refreshed the
// graph, the status filter that ran after the version window, and the run
// update that had no guard at all.
func TestIntegrationDraftRenameAndStatusFilter(t *testing.T) {
	db := integrationDB(t)
	store := NewPostgresStore(db)
	ctx := context.Background()

	id := fmt.Sprintf("wfd_it_rename_%d", time.Now().UnixNano())
	cleanup(t, db, id)

	def := &Definition{
		ID: id, Name: "before", Version: 1, Status: StatusDraft,
		Nodes: []Node{{ID: "start", Type: NodeTrigger}},
	}
	if err := store.SaveDefinition(ctx, def); err != nil {
		t.Fatalf("save: %v", err)
	}

	def.Name = "after"
	if err := store.SaveDefinition(ctx, def); err != nil {
		t.Fatalf("resave: %v", err)
	}
	stored, err := store.Definition(ctx, id, 1)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if stored.Name != "after" {
		t.Fatalf("the rename was dropped by the upsert: %q", stored.Name)
	}

	// Publish v1, then open v2. The live version must stay visible in the
	// filtered listing instead of vanishing behind the draft.
	if err := store.SetDefinitionStatus(ctx, id, 1, StatusActive); err != nil {
		t.Fatalf("publish: %v", err)
	}
	next := stored.Clone(2)
	if err := store.CreateVersion(ctx, next); err != nil {
		t.Fatalf("create version: %v", err)
	}

	active, err := store.Definitions(ctx, StatusActive, 500, 0)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	var found *Definition
	for _, d := range active {
		if d.ID == id {
			found = d
		}
	}
	if found == nil {
		t.Fatal("the live version disappeared from the active listing when a draft was opened")
	}
	if found.Version != 1 {
		t.Fatalf("expected v1 in the active listing, got v%d", found.Version)
	}

	// Two clients opening the next version must not silently share it.
	if err := store.CreateVersion(ctx, stored.Clone(2)); !errors.Is(err, ErrDefinitionConflict) {
		t.Fatalf("expected ErrDefinitionConflict on a duplicate version, got %v", err)
	}
}

func TestIntegrationTerminalRunIsFrozen(t *testing.T) {
	db := integrationDB(t)
	store := NewPostgresStore(db)
	ctx := context.Background()

	runID := fmt.Sprintf("wfr_it_frozen_%d", time.Now().UnixNano())
	defID := fmt.Sprintf("wfd_it_frozen_%d", time.Now().UnixNano())
	cleanup(t, db, runID)
	cleanup(t, db, defID)

	// The composite foreign key (definition_id, definition_version) means a run
	// cannot point at a version that does not exist. Create it for real rather
	// than disabling the constraint.
	if err := store.SaveDefinition(ctx, &Definition{
		ID: defID, Name: "frozen", Version: 1, Status: StatusActive,
		Nodes: []Node{{ID: "start", Type: NodeTrigger}},
	}); err != nil {
		t.Fatalf("save definition: %v", err)
	}

	if err := store.CreateRun(ctx, &Run{
		ID: runID, DefinitionID: defID, DefinitionVersion: 1,
		Status: RunRunning, Context: map[string]any{},
	}); err != nil {
		t.Fatalf("create run: %v", err)
	}
	if err := store.UpdateRun(ctx, &Run{
		ID: runID, DefinitionID: defID, DefinitionVersion: 1, Status: RunCompleted,
	}); err != nil {
		t.Fatalf("complete: %v", err)
	}

	// A straggler must not resurrect it.
	err := store.UpdateRun(ctx, &Run{
		ID: runID, DefinitionID: defID, DefinitionVersion: 1, Status: RunRunning,
	})
	if !errors.Is(err, ErrRunTerminal) {
		t.Fatalf("expected ErrRunTerminal, got %v", err)
	}
	stored, err := store.Run(ctx, runID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if stored.Status != RunCompleted {
		t.Fatalf("the completed run was overwritten with %s", stored.Status)
	}

	// Compensation is the exception: it must be able to write over a terminal
	// run, because it is the reversal of money that already moved.
	if err := store.UpdateRun(ctx, &Run{
		ID: runID, DefinitionID: defID, DefinitionVersion: 1, Status: RunCompensating,
	}); err != nil {
		t.Fatalf("compensation must be writable: %v", err)
	}

	// And a reversal in progress cannot be cancelled.
	if err := store.CancelRun(ctx, runID); !errors.Is(err, ErrRunCompensating) {
		t.Fatalf("expected ErrRunCompensating, got %v", err)
	}
}
