package reconciliation

import (
	"database/sql"
	"os"
	"slices"
	"testing"
	"time"
)

// testBulkResolve is the contract both stores share: one request decides the open
// findings of one run, and leaves everything else as it was.
func testBulkResolve(t *testing.T, stores Stores, suffix string) {
	ctx := t.Context()
	s := stores.For("acct_a" + suffix)
	a := seedIsolated(t, s, "acct_a"+suffix)
	other := seedIsolated(t, stores.For("acct_b"+suffix), "acct_b"+suffix)

	run := &Run{ID: newID("run_"), SourceID: a.source, Status: RunCompleted, CreatedAt: day0}
	wantErr(t, "run", s.CreateRun(ctx, run), nil)
	list := make([]*Exception, 4)
	for i := range list {
		list[i] = isolationException(run.ID, a.source, "")
	}
	wantErr(t, "findings", s.SaveExceptions(ctx, run.ID, list), nil)
	ids := []string{list[0].ID, list[1].ID, list[2].ID}
	untouched := list[3].ID

	early := day0.Add(time.Hour)
	if _, err := s.ResolveException(ctx, ids[2], ExcIgnored, "antes", Actor{Name: "bia", Key: "k0"}, early); err != nil {
		t.Fatal(err)
	}

	at := day0.Add(2 * time.Hour)
	for what, c := range map[string]struct{ status, note string }{
		"unknown status": {"maybe", "x"}, "still open": {ExcOpen, "x"}, "blank note": {ExcResolved, "  "},
	} {
		if n, err := s.ResolveExceptions(ctx, run.ID, ids, c.status, c.note, Actor{Name: "ana"}, at); n != 0 {
			t.Errorf("%s: changed %d", what, n)
		} else {
			wantErr(t, what, err, ErrInvalidDecision)
		}
	}

	// A decided one, one of another run, one of another account and one that never was.
	n, err := s.ResolveExceptions(ctx, run.ID, append(slices.Clone(ids), a.exception2, other.exception2, "exc_missing"),
		ExcResolved, "lançado em lote", Actor{Name: " ana ", Key: " console:ana "}, at)
	if err != nil || n != 2 {
		t.Fatalf("changed = %d, %v; want 2", n, err)
	}
	for _, id := range ids[:2] {
		e, err := s.Exception(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if e.Status != ExcResolved || e.Resolution != "lançado em lote" || e.ResolvedBy != "ana" ||
			e.ResolvedByKey != "console:ana" || e.ResolvedAt == nil || !e.ResolvedAt.Equal(at) {
			t.Errorf("finding = %+v", e)
		}
	}
	if e, err := s.Exception(ctx, ids[2]); err != nil || e.Status != ExcIgnored || e.ResolvedBy != "bia" || e.Resolution != "antes" {
		t.Errorf("the earlier decision was rewritten: %+v, %v", e, err)
	}
	for _, id := range []string{untouched, a.exception2} {
		if e, err := s.Exception(ctx, id); err != nil || e.Status != ExcOpen {
			t.Errorf("%s = %+v, %v; nobody asked for it", id, e, err)
		}
	}
	if e, err := stores.For(other.owner).Exception(ctx, other.exception2); err != nil || e.Status != ExcOpen {
		t.Errorf("another account's finding = %+v, %v", e, err)
	}

	if n, err := s.ResolveExceptions(ctx, run.ID, ids, ExcResolved, "de novo", Actor{Name: "ana"}, at); err != nil || n != 0 {
		t.Errorf("repeat = %d, %v; want nothing changed", n, err)
	}
	if n, err := s.ResolveExceptions(ctx, run.ID, nil, ExcResolved, "x", Actor{Name: "ana"}, at); err != nil || n != 0 {
		t.Errorf("no ids = %d, %v", n, err)
	}
}

func TestMemoryBulkResolve(t *testing.T) { testBulkResolve(t, NewMemoryStores(), "") }

// TestPostgresBulkResolve needs a migrated database, like TestPostgresStoresIsolation.
func TestPostgresBulkResolve(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	suffix := newID("_")
	t.Cleanup(func() {
		defer func() { _ = db.Close() }()
		for _, table := range []string{"sources", "candidates", "adjustment_rules", "closes", "webhook_events"} {
			if _, err := db.Exec(`DELETE FROM tract.reconciliation_`+table+` WHERE owner_id IN ($1, $2)`,
				"acct_a"+suffix, "acct_b"+suffix); err != nil {
				t.Errorf("clean %s: %v", table, err)
			}
		}
	})
	testBulkResolve(t, NewPostgresStores(db), suffix)
}
