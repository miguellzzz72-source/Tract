package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// The Postgres store is the layer the durability claim actually rests on, and
// it is the one layer a memory store cannot exercise. These tests pin the SQL
// shape and the error translation — not the database's behaviour, which needs a
// live server — so a refactor cannot silently change what the queries do.

func newPGStore(t *testing.T) (*PostgresStore, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	return NewPostgresStore(db), mock, func() { _ = db.Close() }
}

func definitionRow(id string, version int, status string) *sqlmock.Rows {
	graph, _ := json.Marshal(graphDoc{
		Nodes: []Node{{ID: "start", Type: NodeTrigger}},
		Edges: []Edge{},
	})
	return sqlmock.NewRows([]string{"id", "name", "version", "status", "graph", "created_at"}).
		AddRow(id, "pay", version, status, graph, time.Now())
}

func runRow(id string, status string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "definition_id", "definition_version", "status", "input", "context",
		"current_node", "error", "locked_by", "created_at", "finished_at",
	}).AddRow(id, "wf", 1, status, []byte(`{}`), []byte(`{"a":1}`),
		"", "", "worker_1", time.Now(), nil)
}

func TestPostgresSaveDefinitionInsertsDraft(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`INSERT INTO tract.workflow_definitions`).
		WithArgs("wf", "pay", 1, StatusDraft, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	d := &Definition{ID: "wf", Name: "pay", Version: 1, Status: StatusDraft}
	if err := store.SaveDefinition(context.Background(), d); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresSaveDefinitionRejectsPublishedVersion(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	// The ON CONFLICT clause carries a WHERE that skips non-draft rows, so the
	// statement succeeds while changing nothing. Zero rows affected is the only
	// signal that the write was refused.
	mock.ExpectExec(`INSERT INTO tract.workflow_definitions`).
		WillReturnResult(sqlmock.NewResult(0, 0))

	d := &Definition{ID: "wf", Name: "pay", Version: 1, Status: StatusActive}
	if err := store.SaveDefinition(context.Background(), d); !errors.Is(err, ErrDefinitionImmutable) {
		t.Fatalf("expected ErrDefinitionImmutable, got %v", err)
	}
}

func TestPostgresDefinitionLoadsExactVersion(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`SELECT id, name, version, status, graph, created_at FROM tract.workflow_definitions WHERE id = \$1 AND version = \$2`).
		WithArgs("wf", 3).
		WillReturnRows(definitionRow("wf", 3, StatusActive))

	d, err := store.Definition(context.Background(), "wf", 3)
	if err != nil {
		t.Fatalf("definition: %v", err)
	}
	if d.Version != 3 || len(d.Nodes) != 1 {
		t.Fatalf("unexpected definition: %+v", d)
	}
}

func TestPostgresDefinitionLatestWhenVersionZero(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`ORDER BY version DESC`).
		WithArgs("wf").
		WillReturnRows(definitionRow("wf", 7, StatusActive))

	d, err := store.Definition(context.Background(), "wf", 0)
	if err != nil {
		t.Fatalf("definition: %v", err)
	}
	if d.Version != 7 {
		t.Fatalf("expected latest version 7, got %d", d.Version)
	}
}

func TestPostgresDefinitionNotFound(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`FROM tract.workflow_definitions`).
		WillReturnError(sql.ErrNoRows)

	if _, err := store.Definition(context.Background(), "nope", 1); !errors.Is(err, ErrNoDefinition) {
		t.Fatalf("expected ErrNoDefinition, got %v", err)
	}
}

func TestPostgresSetDefinitionStatus(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_definitions SET status = \$3`).
		WithArgs("wf", 1, StatusActive).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := store.SetDefinitionStatus(context.Background(), "wf", 1, StatusActive); err != nil {
		t.Fatalf("set status: %v", err)
	}
}

func TestPostgresSetDefinitionStatusMissing(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_definitions SET status = \$3`).
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := store.SetDefinitionStatus(context.Background(), "wf", 9, StatusActive); !errors.Is(err, ErrNoDefinition) {
		t.Fatalf("expected ErrNoDefinition, got %v", err)
	}
}

func TestPostgresCreateRunRequiresVersion(t *testing.T) {
	store, _, done := newPGStore(t)
	defer done()

	err := store.CreateRun(context.Background(), &Run{ID: "r", DefinitionID: "wf"})
	if err == nil {
		t.Fatal("a run without a definition version must be refused")
	}
}

func TestPostgresCreateRun(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`INSERT INTO tract.workflow_runs`).
		WithArgs("r1", "wf", 2, RunPending, sqlmock.AnyArg(), sqlmock.AnyArg(), "").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.CreateRun(context.Background(), &Run{
		ID: "r1", DefinitionID: "wf", DefinitionVersion: 2, Status: RunPending,
		Context: map[string]any{},
	})
	if err != nil {
		t.Fatalf("create run: %v", err)
	}
}

func TestPostgresRunDecodesContextAndLeaseOwner(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`SELECT id, definition_id, definition_version, status`).
		WithArgs("r1").
		WillReturnRows(runRow("r1", "running"))

	run, err := store.Run(context.Background(), "r1")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if run.WorkerID != "worker_1" {
		t.Fatalf("lease owner not decoded: %q", run.WorkerID)
	}
	if run.Context["a"] != float64(1) {
		t.Fatalf("context not decoded: %v", run.Context)
	}
}

func TestPostgresRunNotFound(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`SELECT id, definition_id`).WillReturnError(sql.ErrNoRows)

	if _, err := store.Run(context.Background(), "nope"); !errors.Is(err, ErrNoRun) {
		t.Fatalf("expected ErrNoRun, got %v", err)
	}
}

func TestPostgresClaimRunReturnsLeasedRun(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`UPDATE tract.workflow_runs r`).
		WithArgs(int64(30000), "worker_1").
		WillReturnRows(runRow("r1", "running"))

	run, err := store.ClaimRun(context.Background(), "worker_1", 30*time.Second)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if run == nil || run.ID != "r1" {
		t.Fatalf("unexpected claim result: %+v", run)
	}
}

func TestPostgresClaimRunEmptyQueue(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`UPDATE tract.workflow_runs r`).WillReturnError(sql.ErrNoRows)

	run, err := store.ClaimRun(context.Background(), "worker_1", time.Second)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if run != nil {
		t.Fatalf("an empty queue must yield nil, nil — got %+v", run)
	}
}

func TestPostgresRenewLeaseOK(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_runs SET locked_until`).
		WithArgs("r1", "worker_1", int64(30000)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := store.RenewLease(context.Background(), "r1", "worker_1", 30*time.Second); err != nil {
		t.Fatalf("renew: %v", err)
	}
}

func TestPostgresRenewLeaseLost(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_runs SET locked_until`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs("r1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	if err := store.RenewLease(context.Background(), "r1", "worker_1", time.Second); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("expected ErrLeaseLost, got %v", err)
	}
}

func TestPostgresRenewLeaseMissingRun(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_runs SET locked_until`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT EXISTS`).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	if err := store.RenewLease(context.Background(), "r1", "worker_1", time.Second); !errors.Is(err, ErrNoRun) {
		t.Fatalf("expected ErrNoRun, got %v", err)
	}
}

func TestPostgresCancelRunTerminal(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_runs SET status = 'cancelled'`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT status FROM tract.workflow_runs`).
		WithArgs("r1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow("completed"))

	if err := store.CancelRun(context.Background(), "r1"); !errors.Is(err, ErrRunTerminal) {
		t.Fatalf("expected ErrRunTerminal, got %v", err)
	}
}

func TestPostgresStepsDecodeOutput(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	rows := sqlmock.NewRows([]string{
		"run_id", "node_id", "attempt", "status", "output", "error",
		"idempotency_key", "started_at", "finished_at",
	}).AddRow("r1", "pay", 1, "succeeded", []byte(`{"transaction_id":"txn_1"}`), "",
		"r1:pay", time.Now(), time.Now())

	mock.ExpectQuery(`FROM tract.workflow_steps WHERE run_id = \$1`).
		WithArgs("r1").
		WillReturnRows(rows)

	steps, err := store.Steps(context.Background(), "r1")
	if err != nil {
		t.Fatalf("steps: %v", err)
	}
	if len(steps) != 1 || steps[0].Output["transaction_id"] != "txn_1" {
		t.Fatalf("unexpected steps: %+v", steps)
	}
}

func TestPostgresUpdateStepMissing(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_steps`).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := store.UpdateStep(context.Background(), &Step{RunID: "r1", NodeID: "pay", Attempt: 1})
	if err == nil {
		t.Fatal("updating a step that does not exist must fail")
	}
}

func TestPostgresDefinitionsListsLatestPerFamily(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	rows := definitionRow("a", 3, StatusActive)
	rows.AddRow("b", "beta", 1, StatusDraft, []byte(`{"nodes":[],"edges":[]}`), time.Now())

	mock.ExpectQuery(`ROW_NUMBER\(\) OVER`).
		WithArgs(StatusActive, 10, 0).
		WillReturnRows(rows)

	out, err := store.Definitions(context.Background(), StatusActive, 10, 0)
	if err != nil {
		t.Fatalf("definitions: %v", err)
	}
	if len(out) != 2 || out[1].Name != "beta" {
		t.Fatalf("unexpected definitions: %+v", out)
	}
}

func TestPostgresDefinitionVersionsNewestFirst(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`ORDER BY version DESC`).
		WithArgs("wf").
		WillReturnRows(definitionRow("wf", 2, StatusActive))

	out, err := store.DefinitionVersions(context.Background(), "wf")
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(out) != 1 || out[0].Version != 2 {
		t.Fatalf("unexpected versions: %+v", out)
	}
}

func TestPostgresDefinitionVersionsEmpty(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`ORDER BY version DESC`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "version", "status", "graph", "created_at"}))

	if _, err := store.DefinitionVersions(context.Background(), "nope"); !errors.Is(err, ErrNoDefinition) {
		t.Fatalf("expected ErrNoDefinition, got %v", err)
	}
}

func TestPostgresRunsFilters(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectQuery(`FROM tract.workflow_runs WHERE`).
		WithArgs("wf", "failed", 5, 0).
		WillReturnRows(runRow("r1", "failed"))

	out, err := store.Runs(context.Background(), "wf", "failed", 5, 0)
	if err != nil {
		t.Fatalf("runs: %v", err)
	}
	if len(out) != 1 || out[0].Status != RunFailed {
		t.Fatalf("unexpected runs: %+v", out)
	}
}

func TestPostgresUpdateRunAndAppendStep(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_runs`).
		WithArgs("r1", "running", sqlmock.AnyArg(), "pay", "", nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO tract.workflow_steps`).
		WithArgs("r1", "pay", 1, "running", sqlmock.AnyArg(), "", "r1:pay", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	ctx := context.Background()
	if err := store.UpdateRun(ctx, &Run{
		ID: "r1", Status: RunRunning, CurrentNode: "pay", Context: map[string]any{},
	}); err != nil {
		t.Fatalf("update run: %v", err)
	}
	if err := store.AppendStep(ctx, &Step{
		RunID: "r1", NodeID: "pay", Attempt: 1, Status: StepRunning,
		IdempotencyKey: "r1:pay", StartedAt: time.Now(),
	}); err != nil {
		t.Fatalf("append step: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresUpdateRunMissing(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_runs`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT EXISTS \(SELECT 1 FROM tract.workflow_runs`).
		WithArgs("nope").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	if err := store.UpdateRun(context.Background(), &Run{ID: "nope"}); !errors.Is(err, ErrNoRun) {
		t.Fatalf("expected ErrNoRun, got %v", err)
	}
}

// A run that already finished must not be rewritten by a straggler, and the
// caller has to be told the difference between "gone" and "too late".
func TestPostgresUpdateRunRefusesTerminalRun(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`UPDATE tract.workflow_runs`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT EXISTS \(SELECT 1 FROM tract.workflow_runs`).
		WithArgs("r1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	err := store.UpdateRun(context.Background(), &Run{ID: "r1", Status: RunCompleted})
	if !errors.Is(err, ErrRunTerminal) {
		t.Fatalf("expected ErrRunTerminal, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// The guard has to live in the SQL, not in Go: another worker can flip the row
// between the read and the write, and only the WHERE clause closes that window.
func TestPostgresUpdateRunGuardExemptsCompensation(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	// The pattern proves both halves of the rule are in the statement.
	mock.ExpectExec(`status NOT IN .*compensating', 'compensated'`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := store.UpdateRun(context.Background(), &Run{ID: "r1", Status: RunCompensating}); err != nil {
		t.Fatalf("compensation must be writable over a cancelled run: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresCreateVersionConflict(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`INSERT INTO tract.workflow_definitions`).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := store.CreateVersion(context.Background(), &Definition{
		ID: "wf", Name: "pay", Version: 2,
	})
	if !errors.Is(err, ErrDefinitionConflict) {
		t.Fatalf("expected ErrDefinitionConflict, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresCreateVersionInserts(t *testing.T) {
	store, mock, done := newPGStore(t)
	defer done()

	mock.ExpectExec(`ON CONFLICT \(id, version\) DO NOTHING`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	def := &Definition{ID: "wf", Name: "pay", Version: 2}
	if err := store.CreateVersion(context.Background(), def); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if def.Status != StatusDraft {
		t.Fatalf("an unspecified status must default to draft, got %q", def.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
