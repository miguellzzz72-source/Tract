package reconciliation

// One account must never see or change another's data, and both stores have to
// agree on that. The cases in stores_cases_test.go call every method of Store as
// account B with account A's identifiers; TestIsolationCoversEveryStoreMethod
// keeps the list complete when the interface grows.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"
)

// isolationIDs is everything seedIsolated created for one account.
type isolationIDs struct {
	owner      string
	source     string
	ingest     string
	record     string
	run        string
	pair       string
	exception  string // has a draft
	exception2 string // has none
	rule       string
	draft      string
	close      string
}

// Both accounts use these on purpose: order numbers and provider event ids are not
// unique across customers.
const (
	sharedExternalID = "PED-1"
	sharedEventID    = "log_shared"
)

func isolationClose(t *testing.T, run, source string) *Close {
	t.Helper()
	c := mustClose(t)
	c.ID, c.RunID, c.SourceID = newID("cls_"), run, source
	return c
}

func isolationDraft(t *testing.T, exception, run, source, rule string) *AdjustmentDraft {
	t.Helper()
	r := adjRule(ExcMissingInLedger)
	r.ID, r.SourceID = rule, source
	exc := finding(ExcMissingInLedger, "10.00")
	exc.ID, exc.RunID, exc.SourceID = exception, run, source
	d, err := PrepareAdjustment(exc, r, day0)
	if err != nil {
		t.Fatalf("prepare adjustment: %v", err)
	}
	d.ID = newID("adj_")
	return d
}

func isolationRecord(source, ingest string) *Record {
	return &Record{
		ID: newID("rec_"), IngestID: ingest, SourceID: source, ExternalID: newID("ext_"),
		Amount: mustMoney("10.00"), Precision: 100, Currency: "BRL", OccurredAt: day0,
		PaymentID: "pay_shared", Movement: MovementPayment,
	}
}

func isolationPair(run, source, record string) *StoredPair {
	return &StoredPair{
		ID: newID("pair_"), RunID: run, SourceID: source, RecordID: record,
		InternalIDs: []string{"tx_1"}, Score: 90, Status: PairReview, Signals: []Signal{},
		AmountDiff: mustMoney("0.00"), CreatedAt: day0,
	}
}

func isolationException(run, source, record string) *Exception {
	e := finding(ExcMissingInLedger, "10.00")
	e.ID, e.RunID, e.SourceID, e.RecordID = newID("exc_"), run, source, record
	e.CreatedAt = day0
	return e
}

func isolationOpen() *OpenPayment {
	return &OpenPayment{PaymentID: "pay_open", Status: PaymentPending, Amount: mustMoney("5.00"), Precision: 100, Currency: "BRL", CreatedAt: day0}
}

func isolationCaseRow(run string, findings ...string) *Case {
	return &Case{
		LocalCase: LocalCase{ID: "caso_0001", Kind: CaseNotInLedger, Currency: "BRL", MoneyIn: true, Findings: findings, Unrecorded: "10.00", Unconfirmed: "0.00"},
		RunID:     run, Position: 1, Precision: 100, CreatedAt: day0,
		UnrecordedMinor: mustMoney("10.00"), UnconfirmedMinor: mustMoney("0.00"),
	}
}

func isolationCandidate(owner string) *StoredCandidate {
	return &StoredCandidate{
		// The service derives the row id from the label and the external id, so two
		// accounts importing the same order produce the same row id as well.
		ID: "cand_" + hashCandidateID("", sharedExternalID), ExternalID: sharedExternalID,
		Amount: mustMoney("10.00"), Currency: "BRL", Precision: 100, OccurredAt: day0,
		Reference: "DOC-1", Description: "livro de " + owner,
	}
}

// seedIsolated fills one account with one of everything.
func seedIsolated(t *testing.T, s Store, owner string) isolationIDs {
	t.Helper()
	ctx := context.Background()
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("seed %s: %s: %v", owner, what, err)
		}
	}
	ids := isolationIDs{owner: owner}

	src := &Source{ID: newID("src_"), Name: "extrato " + owner, Kind: KindFile, Currency: "BRL", Precision: 100, Active: true}
	must("source", s.SaveSource(ctx, src))
	ids.source = src.ID
	ing := &Ingest{ID: newID("ing_"), SourceID: src.ID, Status: IngestRunning, CreatedAt: day0}
	must("ingest", s.CreateIngest(ctx, ing))
	ids.ingest = ing.ID
	ing.Status, ing.RejectedCount = IngestCompleted, 2
	ing.Rejected = []RejectedLine{{Row: 3, Reason: "linha de " + owner}}
	must("ingest result", s.UpdateIngest(ctx, ing))

	rec := isolationRecord(src.ID, ing.ID)
	stored, _, err := s.AppendRecords(ctx, []*Record{rec})
	must("records", err)
	if stored != 1 {
		t.Fatalf("seed %s: stored %d records, want 1", owner, stored)
	}
	ids.record = rec.ID

	stored, _, err = s.AppendCandidates(ctx, []*StoredCandidate{isolationCandidate(owner)})
	must("candidates", err)
	if stored != 1 {
		t.Fatalf("seed %s: %s was treated as already known", owner, sharedExternalID)
	}

	run := &Run{ID: newID("run_"), SourceID: src.ID, IngestID: ing.ID, Status: RunCompleted, CreatedAt: day0}
	must("run", s.CreateRun(ctx, run))
	ids.run = run.ID
	pair := isolationPair(run.ID, src.ID, rec.ID)
	must("pairs", s.SavePairs(ctx, run.ID, []*StoredPair{pair}))
	ids.pair = pair.ID
	e1 := isolationException(run.ID, src.ID, rec.ID)
	e2 := isolationException(run.ID, src.ID, rec.ID)
	must("exceptions", s.SaveExceptions(ctx, run.ID, []*Exception{e1, e2}))
	ids.exception, ids.exception2 = e1.ID, e2.ID
	must("open payments", s.ReplaceOpenPayments(ctx, src.ID, []*OpenPayment{isolationOpen()}, day0))
	must("cases", s.SaveCases(ctx, run.ID, []*Case{isolationCaseRow(run.ID, e1.ID, e2.ID)}))

	rule := adjRule(ExcMissingInLedger)
	rule.ID, rule.SourceID = newID("arule_"), src.ID
	must("rule", s.SaveAdjustmentRule(ctx, rule))
	ids.rule = rule.ID
	draft := isolationDraft(t, e1.ID, run.ID, src.ID, rule.ID)
	must("draft", s.SaveAdjustment(ctx, draft))
	ids.draft = draft.ID
	cls := isolationClose(t, run.ID, src.ID)
	must("close", s.CreateClose(ctx, cls))
	ids.close = cls.ID

	isNew, err := s.RecordWebhookEvent(ctx, sharedEventID, src.ID, "checkout.completed", day0)
	must("webhook event", err)
	if !isNew {
		t.Fatalf("seed %s: another account's event hid this one", owner)
	}
	return ids
}

// isolationSnapshot reads everything one account owns, to compare before and after.
func isolationSnapshot(t *testing.T, s Store, ids isolationIDs) string {
	t.Helper()
	ctx := context.Background()
	out := map[string]any{}
	read := func(name string, count, want int, v any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("snapshot of %s: %s: %v", ids.owner, name, err)
		}
		if count != want {
			t.Fatalf("%s sees %d %s, want %d", ids.owner, count, name, want)
		}
		out[name] = v
	}
	sources, err := s.Sources(ctx, false, 0, 0)
	read("sources", len(sources), 1, sources, err)
	ingests, err := s.Ingests(ctx, "", "", 0, 0)
	read("ingests", len(ingests), 1, ingests, err)
	if got := ingests[0]; got.RejectedCount != 2 || len(got.Rejected) != 1 || got.Rejected[0] != (RejectedLine{Row: 3, Reason: "linha de " + ids.owner}) {
		t.Fatalf("%s reads its rejected rows as %+v", ids.owner, got)
	}
	records, err := s.RecordsBySource(ctx, ids.source, 0, 0)
	read("records", len(records), 1, records, err)
	cands, err := s.CandidatesInWindow(ctx, "BRL", 100, day0.Add(-time.Hour), day0.Add(time.Hour))
	read("candidates", len(cands), 1, cands, err)
	entries, err := s.LedgerEntries(ctx, []string{isolationCandidate("").ID})
	read("ledger entries", len(entries), 1, entries, err)
	runs, err := s.Runs(ctx, "", "", 0, 0)
	read("runs", len(runs), 1, runs, err)
	pairs, err := s.Pairs(ctx, ids.run, "", 0, 0)
	read("pairs", len(pairs), 1, pairs, err)
	excs, err := s.Exceptions(ctx, ids.run, "", "", 0, 0)
	read("exceptions", len(excs), 2, excs, err)
	open, err := s.Payments(ctx, PaymentFilter{Status: PaymentPending})
	read("open payments", len(open), 1, len(open), err)
	kept, err := s.Cases(ctx, ids.run, "", 0, 0)
	read("cases", len(kept), 1, kept, err)
	rules, err := s.AdjustmentRules(ctx, "", "", false, 0, 0)
	read("rules", len(rules), 1, rules, err)
	drafts, err := s.AdjustmentsByRun(ctx, ids.run, "", 0, 0)
	read("drafts", len(drafts), 1, drafts, err)
	closes, err := s.Closes(ctx, "", 0, 0)
	read("closes", len(closes), 1, closes, err)

	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// testStoreIsolation runs every case against one implementation.
func testStoreIsolation(t *testing.T, stores Stores, suffix string) {
	ctx := context.Background()
	ownerA, ownerB := "acct_a"+suffix, "acct_b"+suffix
	storeA, storeB := stores.For(ownerA), stores.For(ownerB)
	a := seedIsolated(t, storeA, ownerA)
	b := seedIsolated(t, storeB, ownerB)
	before := isolationSnapshot(t, storeA, a)

	for name, attack := range isolationCases() {
		t.Run(name, func(t *testing.T) {
			attack(t, storeB, a, b)
			if after := isolationSnapshot(t, storeA, a); after != before {
				t.Fatalf("%s as B changed A's data\nbefore: %s\nafter:  %s", name, before, after)
			}
		})
	}

	t.Run("prune forgets only the caller's events", func(t *testing.T) {
		if _, err := storeB.PruneWebhookEvents(ctx, day0.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		isNew, err := storeA.RecordWebhookEvent(ctx, sharedEventID, a.source, "checkout.completed", day0)
		if err != nil || isNew {
			t.Fatalf("A's event = new %v, %v; B's prune removed it", isNew, err)
		}
	})

	t.Run("default sees neither account", func(t *testing.T) {
		for _, owner := range []string{"", DefaultOwner} {
			sources, err := stores.For(owner).Sources(ctx, false, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range sources {
				if s.ID == a.source || s.ID == b.source {
					t.Fatalf("owner %q sees source %s", owner, s.ID)
				}
			}
			_, err = stores.For(owner).Source(ctx, a.source)
			wantErr(t, "read A's source as "+owner, err, ErrNoSource)
		}
	})

	t.Run("an empty owner is the default one", func(t *testing.T) {
		src := &Source{ID: newID("src_"), Name: "operador" + suffix, Kind: KindFile, Currency: "BRL", Precision: 100}
		if err := stores.For("").SaveSource(ctx, src); err != nil {
			t.Fatal(err)
		}
		if got, err := stores.SourceOwner(ctx, src.ID); err != nil || got != DefaultOwner {
			t.Fatalf("owner = %q, %v; want %q", got, err, DefaultOwner)
		}
		if _, err := stores.For(DefaultOwner).Source(ctx, src.ID); err != nil {
			t.Fatal(err)
		}
		_, err := storeA.Source(ctx, src.ID)
		wantErr(t, "read the operator's source as A", err, ErrNoSource)
	})

	t.Run("owners", func(t *testing.T) {
		all, err := stores.Owners(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, o := range all {
			// The database may hold accounts of other tests.
			if o == ownerA || o == ownerB {
				got = append(got, o)
			}
		}
		if !reflect.DeepEqual(got, []string{ownerA, ownerB}) {
			t.Fatalf("owners = %v (all: %v)", got, all)
		}
		if got, err := stores.SourceOwner(ctx, a.source); err != nil || got != ownerA {
			t.Fatalf("SourceOwner(A) = %q, %v", got, err)
		}
		_, err = stores.SourceOwner(ctx, "src_missing")
		wantErr(t, "owner of a missing source", err, ErrNoSource)
	})
}

func TestMemoryStoresIsolation(t *testing.T) {
	testStoreIsolation(t, NewMemoryStores(), "")
}

// TestPostgresStoresIsolation needs a migrated database. It skips without one, and
// a skip proves nothing: the CI step that runs it fails when it is skipped.
func TestPostgresStoresIsolation(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	suffix := newID("_")
	// One cleanup, not two: they run in reverse order and the pool has to outlive
	// the deletes. Sources cascade to ingests, records, runs, pairs, exceptions and
	// drafts.
	t.Cleanup(func() {
		defer func() { _ = db.Close() }()
		for _, table := range []string{"sources", "candidates", "adjustment_rules", "closes", "webhook_events"} {
			if _, err := db.Exec(`DELETE FROM tract.reconciliation_`+table+` WHERE owner_id IN ($1, $2)`,
				"acct_a"+suffix, "acct_b"+suffix); err != nil {
				t.Errorf("clean %s: %v", table, err)
			}
		}
		if _, err := db.Exec(`DELETE FROM tract.reconciliation_sources WHERE name = $1`, "operador"+suffix); err != nil {
			t.Errorf("clean the operator's source: %v", err)
		}
	})
	testStoreIsolation(t, NewPostgresStores(db), suffix)
}

// TestIsolationCoversEveryStoreMethod fails when a method is added to Store without
// an isolation case.
func TestIsolationCoversEveryStoreMethod(t *testing.T) {
	cases := isolationCases()
	iface := reflect.TypeOf((*Store)(nil)).Elem()
	for i := 0; i < iface.NumMethod(); i++ {
		name := iface.Method(i).Name
		if _, ok := cases[name]; !ok {
			t.Errorf("Store.%s has no isolation case", name)
		}
		delete(cases, name)
	}
	for name := range cases {
		t.Errorf("case %s names no method of Store", name)
	}
}

func wantErr(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: err = %v, want %v", what, got, want)
	}
}
