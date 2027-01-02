package reconciliation

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// casePool is a ledger given by hand.
type casePool []*Candidate

func (p casePool) Candidates(context.Context, string, int, time.Time, time.Time) ([]*Candidate, error) {
	return p, nil
}

// seedCaseRun reconciles one month where the balances agree and the money does not: a
// refund of 90,00 sent twice and a sale of 90,00 that is in the bank and not in the book
// (the sale and the second refund cancel out), one wrong amount and its opposite.
func seedCaseRun(t *testing.T, s Store, owner string) *Run {
	t.Helper()
	ctx := t.Context()
	src := &Source{ID: newID("src_"), Name: "casos " + owner, Kind: KindFile, Currency: "BRL", Precision: 100, Active: true}
	wantErr(t, "source", s.SaveSource(ctx, src), nil)
	ing := &Ingest{ID: newID("ing_"), SourceID: src.ID, Status: IngestCompleted, CreatedAt: day0}
	wantErr(t, "ingest", s.CreateIngest(ctx, ing), nil)

	var lines []*Record
	for _, l := range [][2]string{{"VENDA-1", "100.00"}, {"EST-1", "-90.00"}, {"EST-1", "-90.00"}, {"VENDA-2", "90.00"}, {"EST-2", "-89.90"}} {
		lines = append(lines, &Record{
			ID: newID("rec_"), IngestID: ing.ID, SourceID: src.ID, ExternalID: newID("ext_"), Reference: l[0],
			Description: "Pix", Amount: mustMoney(l[1]), Precision: 100, Currency: "BRL", OccurredAt: day0,
		})
	}
	if stored, _, err := s.AppendRecords(ctx, lines); err != nil || stored != len(lines) {
		t.Fatalf("stored %d records, %v", stored, err)
	}
	pool := casePool{}
	for i, l := range [][2]string{{"VENDA-1", "100.00"}, {"EST-1", "-90.00"}, {"EST-2", "-8.99"}, {"EST-3", "-80.91"}} {
		pool = append(pool, &Candidate{ID: fmt.Sprintf("tx_%d", i), Reference: l[0], Amount: mustMoney(l[1]), Currency: "BRL", OccurredAt: day0})
	}
	run, err := (&Service{Store: s}).MatchRun(ctx, src, ing.ID, RunConfig{}, pool)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// testCaseStore is the contract both stores share.
func testCaseStore(t *testing.T, stores Stores, suffix string) {
	ctx := t.Context()
	s := stores.For("acct_a" + suffix)
	run := seedCaseRun(t, s, "acct_a"+suffix)

	all, err := s.Cases(ctx, run.ID, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	inCases := map[string]int{}
	for i, c := range all {
		got = append(got, c.Kind+" "+c.Unrecorded+" "+c.Unconfirmed)
		if c.Status != CaseOpen || c.Decision != nil || c.Position != i+1 || c.RunID != run.ID || c.Title == "" ||
			c.StatementCount != len(c.Statement) || c.LedgerCount != len(c.Ledger) || !c.CreatedAt.Equal(run.CreatedAt) {
			t.Errorf("case = %+v", c)
		}
		for _, id := range c.Findings {
			inCases[id]++
		}
	}
	want := []string{"repeated_in_statement 90.00 0.00", "not_in_ledger 90.00 0.00", "amount_differs 80.91 0.00", "not_in_statement 0.00 80.91"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("cases = %q, want %q", got, want)
	}
	findings, err := s.Exceptions(ctx, run.ID, "", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range findings {
		if inCases[e.ID] != 1 {
			t.Errorf("finding %s is in %d cases", e.Kind, inCases[e.ID])
		}
	}

	summary, err := s.SummarizeCases(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Open != 4 || summary.Decided != 0 || !summary.Offsetting || !reflect.DeepEqual(summary.Totals, []LocalCaseTotal{
		{"Entrou sem explicação", "90.00", "BRL", 1},
		{"Saiu sem explicação", "170.91", "BRL", 2},
		{"Registrado, mas não saiu", "80.91", "BRL", 1},
	}) {
		t.Fatalf("summary = %+v", summary)
	}

	// 89,90 recorded as 8,99 is a slip of the comma. Nothing else here has a cause.
	var causes []Cause
	for _, c := range all {
		causes = append(causes, c.Causes...)
	}
	if len(causes) != 1 || causes[0].Kind != CauseTyping || causes[0].Explanation == "" || summary.Explained != 1 {
		t.Errorf("causes = %+v, explained %d", causes, summary.Explained)
	}

	// The wrong amount has two findings. It stays open until both are decided.
	wrong := all[slices.IndexFunc(all, func(c *Case) bool { return c.Kind == CaseAmountDiffers })]
	if len(wrong.Findings) != 2 {
		t.Fatalf("the wrong amount has %d findings", len(wrong.Findings))
	}
	decide := func(id string, at time.Time) {
		t.Helper()
		if _, err := s.ResolveException(ctx, id, ExcResolved, "corrigido", Actor{Name: "ana"}, at); err != nil {
			t.Fatal(err)
		}
	}
	count := func(status string) int {
		t.Helper()
		list, err := s.Cases(ctx, run.ID, status, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	decide(wrong.Findings[0], day0)
	if count(CaseOpen) != 4 || count(CaseDecided) != 0 {
		t.Error("half a decision closed the case")
	}
	at := day0.Add(time.Hour)
	decide(wrong.Findings[1], at)
	decided, err := s.Cases(ctx, run.ID, CaseDecided, 0, 0)
	if err != nil || len(decided) != 1 || count(CaseOpen) != 3 {
		t.Fatalf("decided = %+v, %v", decided, err)
	}
	if d := decided[0].Decision; d == nil || d.Status != ExcResolved || d.Resolution != "corrigido" || d.ResolvedBy != "ana" || !d.ResolvedAt.Equal(at) {
		t.Errorf("decision = %+v", d)
	}
	summary, err = s.SummarizeCases(ctx, run.ID)
	if err != nil || summary.Open != 3 || summary.Decided != 1 || summary.Offsetting {
		t.Errorf("summary after a decision = %+v, %v", summary, err)
	}

	page, err := s.Cases(ctx, run.ID, "", 2, 1)
	if err != nil || len(page) != 2 || page[0].Position != 2 {
		t.Errorf("page = %+v, %v", page, err)
	}
	if _, err := s.Cases(ctx, run.ID, "closed", 0, 0); err == nil {
		t.Error("an unknown status was accepted")
	}
	wantErr(t, "a second set of cases", s.SaveCases(ctx, run.ID, all), ErrAlreadyExists)
	if empty, err := s.SummarizeCases(ctx, "run_missing"); err != nil || empty.Open+empty.Decided != 0 || empty.Offsetting || empty.Totals == nil {
		t.Errorf("summary of nothing = %+v, %v", empty, err)
	}
}

func TestMemoryCases(t *testing.T) { testCaseStore(t, NewMemoryStores(), "") }

// TestPostgresCases needs a migrated database, like TestPostgresStoresIsolation.
func TestPostgresCases(t *testing.T) {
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
		if _, err := db.Exec(`DELETE FROM tract.reconciliation_sources WHERE owner_id = $1`, "acct_a"+suffix); err != nil {
			t.Errorf("clean: %v", err)
		}
		var left int
		if err := db.QueryRow(`SELECT COUNT(*) FROM tract.reconciliation_cases WHERE owner_id = $1`, "acct_a"+suffix).Scan(&left); err != nil || left != 0 {
			t.Errorf("%d cases outlived their source, %v", left, err)
		}
	})
	testCaseStore(t, NewPostgresStores(db), suffix)
}

// A line repeated many times is one case that carries only the first rows.
func TestBuildCasesBoundsTheRows(t *testing.T) {
	const n = 50
	run := &Run{ID: "run_1", CreatedAt: day0}
	var lines []*Record
	var exceptions []*Exception
	for i := range n {
		r := localRecord(fmt.Sprint("S", i), "PED-1", strings.Repeat("x", 10), "10.00", caseDay)
		r.ID = fmt.Sprint("s", i)
		lines = append(lines, r)
		if i > 0 {
			exceptions = append(exceptions, &Exception{ID: "e" + r.ID, Kind: ExcMissingInLedger, Severity: SeverityHigh, RecordID: r.ID})
		}
	}
	pool := []*Candidate{{ID: "tx", Reference: "PED-1", Amount: mustMoney("10.00"), Currency: "BRL", OccurredAt: caseDay}, nil}
	cases := BuildCases(run, lines, pool, []*Pair{{ExternalID: "s0", InternalIDs: []string{"tx"}}}, exceptions, 100)
	if len(cases) != 1 {
		t.Fatalf("%d cases", len(cases))
	}
	if c := cases[0]; len(c.Statement) != maxCaseRows || c.StatementCount != n || c.LedgerCount != 1 || len(c.Findings) != n-1 || c.Unrecorded != "490.00" {
		t.Errorf("case has %d of %d rows, %d findings, %s", len(c.Statement), c.StatementCount, len(c.Findings), c.Unrecorded)
	}
}
