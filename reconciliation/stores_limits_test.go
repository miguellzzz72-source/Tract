package reconciliation

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
)

// testAccountLimits runs against stores whose accounts may have 3 sources and 4
// imported entries.
func testAccountLimits(t *testing.T, stores Stores, suffix string) {
	ctx := t.Context()
	source := func(name string, timeout int) *Source {
		return &Source{Name: name + suffix, Kind: KindFile, Currency: "BRL", Precision: 100, Active: true,
			Config: SourceConfig{TimeoutSec: timeout}}
	}
	entries := func(names ...string) []*StoredCandidate {
		out := make([]*StoredCandidate, 0, len(names))
		for _, n := range names {
			out = append(out, &StoredCandidate{ID: "cand_" + n + suffix, ExternalID: n + suffix,
				Amount: mustMoney("10.00"), Currency: "BRL", Precision: 100, OccurredAt: day0})
		}
		return out
	}
	account, other, operator := stores.For("acct_a"+suffix), stores.For("acct_b"+suffix), stores.For(DefaultOwner)

	t.Run("timeout", func(t *testing.T) {
		wantErr(t, "create", account.SaveSource(ctx, source("slow", 31)), ErrInvalidSource)
		src := source("ok", 30)
		wantErr(t, "create", account.SaveSource(ctx, src), nil)
		src.Config.TimeoutSec = 86400
		wantErr(t, "update", account.UpdateSource(ctx, src), ErrInvalidSource)
		wantErr(t, "operator", operator.SaveSource(ctx, source("operador", 600)), nil)
	})

	t.Run("sources", func(t *testing.T) {
		// Together, so a check that only counts first lets several through.
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Go(func() { _ = account.SaveSource(ctx, source(fmt.Sprint("n", i), 0)) })
		}
		wg.Wait()
		list, err := account.Sources(ctx, false, 0, 0)
		if err != nil || len(list) != 3 {
			t.Fatalf("sources = %d, %v; want 3", len(list), err)
		}
		wantErr(t, "one more", account.SaveSource(ctx, source("extra", 0)), ErrAccountLimit)
		list[0].Active = false
		wantErr(t, "edit at the limit", account.UpdateSource(ctx, list[0]), nil)
		wantErr(t, "another account", other.SaveSource(ctx, source("b", 0)), nil)
		for i := range 5 {
			wantErr(t, "operator", operator.SaveSource(ctx, source(fmt.Sprint("operador", i), 0)), nil)
		}
	})

	t.Run("ledger entries", func(t *testing.T) {
		if stored, _, err := account.AppendCandidates(ctx, entries("1", "2", "3")); err != nil || stored != 3 {
			t.Fatalf("stored %d, %v", stored, err)
		}
		stored, _, err := account.AppendCandidates(ctx, entries("3", "4", "5"))
		wantErr(t, "over the limit", err, ErrAccountLimit)
		if stored != 0 {
			t.Fatalf("stored %d entries of a refused import", stored)
		}
		// Refused whole, so "4" still fits; and a file sent again is not a new entry.
		if stored, skipped, err := account.AppendCandidates(ctx, entries("1", "2", "3", "4")); err != nil || stored != 1 || skipped != 3 {
			t.Fatalf("stored %d, skipped %d, %v; want 1 and 3", stored, skipped, err)
		}
		if _, skipped, err := account.AppendCandidates(ctx, entries("1", "2")); err != nil || skipped != 2 {
			t.Fatalf("import of known entries at the limit: skipped %d, %v", skipped, err)
		}
		if _, _, err := other.AppendCandidates(ctx, entries("1")); err != nil {
			t.Fatalf("another account: %v", err)
		}
		if stored, _, err := operator.AppendCandidates(ctx, entries("1", "2", "3", "4", "5", "6")); err != nil || stored != 6 {
			t.Fatalf("operator: stored %d, %v", stored, err)
		}
	})
}

func TestMemoryAccountLimits(t *testing.T) {
	stores := NewMemoryStores().(*memoryStores)
	stores.limits = accountLimits{sources: 3, ledgerEntries: 4, timeoutSec: 30}
	testAccountLimits(t, stores, "")
}

func TestPostgresAccountLimits(t *testing.T) {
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
		for table, column := range map[string]string{"sources": "name", "candidates": "external_id"} {
			if _, err := db.ExecContext(context.Background(),
				`DELETE FROM tract.reconciliation_`+table+` WHERE `+column+` LIKE $1`, "%"+suffix); err != nil {
				t.Errorf("clean %s: %v", table, err)
			}
		}
	})
	stores := NewPostgresStores(db).(*postgresStores)
	stores.limits = accountLimits{sources: 3, ledgerEntries: 4, timeoutSec: 30}
	testAccountLimits(t, stores, suffix)
}
