package reconciliation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeLedger is a CandidateSource backed by a slice.
type fakeLedger struct {
	candidates []*Candidate
	err        error
	from, to   time.Time
	calls      int
	precision  int
}

func (f *fakeLedger) Candidates(_ context.Context, _ string, precision int, from, to time.Time) ([]*Candidate, error) {
	f.calls++
	f.from, f.to = from, to
	f.precision = precision
	if f.err != nil {
		return nil, f.err
	}
	return f.candidates, nil
}

// seedSource creates a source and ingests a CSV of records.
func seedSource(t *testing.T, store *MemoryStore, csvBody string) *Source {
	t.Helper()
	ctx := context.Background()

	src := &Source{
		Name:      "Banco",
		Kind:      KindFile,
		Config:    SourceConfig{AmountFormat: FormatBR},
		Currency:  "BRL",
		Precision: 100,
		Active:    true,
	}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatalf("save source: %v", err)
	}

	svc := &Service{Store: store}
	if _, err := svc.IngestFile(ctx, src, strings.NewReader(csvBody), "csv"); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	return src
}

// TestMatchRunPersistsProposals covers the whole orchestration: records in,
// proposals out, both stored.
func TestMatchRunPersistsProposals(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store,
		"data;valor;documento;id\n"+
			"05/01/2026;100,00;DOC-1;TX-1\n"+
			"05/01/2026;250,00;DOC-2;TX-2\n")

	ledger := &fakeLedger{candidates: []*Candidate{
		{ID: "t1", Amount: money(t, "100.00"), Currency: "BRL", OccurredAt: midnight, Reference: "DOC-1"},
		{ID: "t2", Amount: money(t, "250.00"), Currency: "BRL", OccurredAt: midnight, Reference: "DOC-2"},
	}}

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, ledger)
	if err != nil {
		t.Fatalf("MatchRun: %v", err)
	}

	if run.Status != RunCompleted {
		t.Fatalf("status = %q, want %q (error=%q)", run.Status, RunCompleted, run.Error)
	}
	if run.RecordCount != 2 {
		t.Fatalf("record count = %d", run.RecordCount)
	}
	if run.CandidateCnt != 2 {
		t.Fatalf("candidate count = %d", run.CandidateCnt)
	}
	if run.Matched+run.Review+run.Ambiguous != 2 {
		t.Fatalf("counts do not add up: %+v", run)
	}
	if run.Unmatched != 0 {
		t.Fatalf("unmatched = %d", run.Unmatched)
	}
	if run.FinishedAt == nil {
		t.Fatalf("finished_at was not set")
	}

	// The run is readable afterwards.
	storedRun, err := store.Run(ctx, run.ID)
	if err != nil {
		t.Fatalf("read run: %v", err)
	}
	if storedRun.Matched != run.Matched {
		t.Fatalf("stored matched = %d, want %d", storedRun.Matched, run.Matched)
	}

	pairs, err := store.Pairs(ctx, run.ID, "", 50, 0)
	if err != nil {
		t.Fatalf("list pairs: %v", err)
	}
	if len(pairs) != 2 {
		t.Fatalf("stored %d pairs, want 2", len(pairs))
	}
	for _, p := range pairs {
		if p.ExternalID == "" {
			t.Fatalf("pair %s has no provider id attached", p.ID)
		}
		if len(p.Signals) == 0 {
			t.Fatalf("pair %s has no explanation", p.ID)
		}
		sum := 0
		for _, s := range p.Signals {
			sum += s.Points
		}
		if sum != p.Score {
			t.Fatalf("pair %s: signals sum to %d, score is %d", p.ID, sum, p.Score)
		}
		if p.RunID != run.ID {
			t.Fatalf("pair %s belongs to run %s", p.ID, p.RunID)
		}
	}
}

// TestMatchRunReportsUnmatched checks an unexplained record is counted, not
// dropped: the count is what tells an operator how much of the statement is
// still open.
func TestMatchRunReportsUnmatched(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n05/01/2026;999,00;TX-2\n")

	ledger := &fakeLedger{candidates: []*Candidate{
		{ID: "t1", Amount: money(t, "100.00"), Currency: "BRL", OccurredAt: midnight},
	}}

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, ledger)
	if err != nil {
		t.Fatalf("MatchRun: %v", err)
	}
	if run.Unmatched != 1 {
		t.Fatalf("unmatched = %d, want 1", run.Unmatched)
	}
	if run.RecordCount != 2 {
		t.Fatalf("record count = %d, want 2", run.RecordCount)
	}
}

// TestMatchRunLoadsTheRightWindow checks the ledger query is bounded by the
// records' own range, widened by the matcher window. Loading the whole ledger
// would make a one-month statement scan years of history.
func TestMatchRunLoadsTheRightWindow(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	ledger := &fakeLedger{}
	svc := &Service{Store: store}
	if _, err := svc.MatchRun(ctx, src, "", RunConfig{Window: time.Hour}, ledger); err != nil {
		t.Fatalf("MatchRun: %v", err)
	}
	if ledger.calls != 1 {
		t.Fatalf("ledger was queried %d times, want 1", ledger.calls)
	}
	if got := ledger.to.Sub(ledger.from); got != 2*time.Hour {
		t.Fatalf("window = %s, want 2h (record instant widened by 1h each side)", got)
	}
}

// TestMatchRunToleranceIsParsedAgainstTheSource checks the decimal tolerance is
// converted with the source's precision.
func TestMatchRunToleranceIsParsedAgainstTheSource(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;97,10;TX-1\n")

	ledger := &fakeLedger{candidates: []*Candidate{
		{ID: "t1", Amount: money(t, "100.00"), Currency: "BRL", OccurredAt: midnight},
	}}

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{Tolerance: "2.90"}, ledger)
	if err != nil {
		t.Fatalf("MatchRun: %v", err)
	}
	if run.Matched+run.Review+run.Ambiguous != 1 {
		t.Fatalf("the fee was not tolerated: %+v", run)
	}

	pairs, err := store.Pairs(ctx, run.ID, "", 10, 0)
	if err != nil {
		t.Fatalf("list pairs: %v", err)
	}
	if got := pairs[0].AmountDiff.String(); got != "-290" {
		t.Fatalf("amount diff = %s, want -290", got)
	}
}

// TestMatchRunRejectsBadTolerance checks a malformed tolerance is refused before
// anything is stored.
func TestMatchRunRejectsBadTolerance(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	svc := &Service{Store: store}
	_, err := svc.MatchRun(ctx, src, "", RunConfig{Tolerance: "dois reais"}, &fakeLedger{})
	if !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("err = %v, want ErrInvalidSource", err)
	}
	_, err = svc.MatchRun(ctx, src, "", RunConfig{TolerancePercent: "abc"}, &fakeLedger{})
	if !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("malformed tolerance_percent: err = %v, want ErrInvalidSource", err)
	}
}

// TestMatchRunProportionalToleranceCoversTheNetLedger checks tolerance_percent
// is parsed into basis points and added to the absolute tolerance, covering a
// fee that is a percentage plus a fixed cent amount.
func TestMatchRunProportionalToleranceCoversTheNetLedger(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	ledger := &fakeLedger{candidates: []*Candidate{
		{ID: "t1", Amount: money(t, "95.62"), Currency: "BRL", OccurredAt: midnight},
	}}

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{Tolerance: "0.50", TolerancePercent: "4"}, ledger)
	if err != nil {
		t.Fatalf("MatchRun: %v", err)
	}
	if run.Matched+run.Review+run.Ambiguous != 1 {
		t.Fatalf("a 4.38 fee on 100.00 must fit 0.50 + 4%%: %+v", run)
	}
	if run.Config.TolerancePercent != "4" {
		t.Fatalf("run config did not keep tolerance_percent: %+v", run.Config)
	}
	pairs, err := store.Pairs(ctx, run.ID, "", 10, 0)
	if err != nil {
		t.Fatalf("list pairs: %v", err)
	}
	if got := pairs[0].AmountDiff.String(); got != "438" {
		t.Fatalf("amount diff = %s, want 438", got)
	}
}

// TestMatchRunRefusesEmptySelection checks a pass with nothing to match is an
// error rather than a run reporting zero of zero.
func TestMatchRunRefusesEmptySelection(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := &Source{Name: "empty", Kind: KindFile, Currency: "BRL", Precision: 100, Active: true}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatal(err)
	}

	svc := &Service{Store: store}
	if _, err := svc.MatchRun(ctx, src, "", RunConfig{}, &fakeLedger{}); !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("err = %v, want ErrInvalidSource", err)
	}
}

// TestMatchRunRefusesForeignIngest checks a run cannot borrow another source's
// ingest, which would attribute one client's statement to another's settings.
func TestMatchRunRefusesForeignIngest(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	mine := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	other := &Source{Name: "other", Kind: KindFile, Config: SourceConfig{AmountFormat: FormatBR},
		Currency: "BRL", Precision: 100, Active: true}
	if err := store.SaveSource(ctx, other); err != nil {
		t.Fatal(err)
	}
	otherSvc := &Service{Store: store}
	foreignIngest, err := otherSvc.IngestFile(ctx, other,
		strings.NewReader("data;valor;id\n05/01/2026;50,00;TX-9\n"), "csv")
	if err != nil {
		t.Fatal(err)
	}

	svc := &Service{Store: store}
	_, err = svc.MatchRun(ctx, mine, foreignIngest.ID, RunConfig{}, &fakeLedger{})
	if !errors.Is(err, ErrInvalidSource) {
		t.Fatalf("err = %v, want ErrInvalidSource", err)
	}
}

// TestMatchRunRecordsFailure checks a ledger failure leaves a readable run
// saying so, instead of an orphan error.
func TestMatchRunRecordsFailure(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, &fakeLedger{err: errors.New("ledger down")})
	if err == nil {
		t.Fatalf("expected an error")
	}
	if run == nil || run.Status != RunFailed {
		t.Fatalf("run = %+v, want a failed run", run)
	}
	if !strings.Contains(run.Error, "ledger down") {
		t.Fatalf("run error = %q", run.Error)
	}

	stored, err := store.Run(ctx, run.ID)
	if err != nil {
		t.Fatalf("the failed run must still be readable: %v", err)
	}
	if stored.Status != RunFailed {
		t.Fatalf("stored status = %q", stored.Status)
	}
}

// TestMatchRunScopesToOneIngest checks ingest_id narrows the selection.
func TestMatchRunScopesToOneIngest(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	svc := &Service{Store: store}
	second, err := svc.IngestFile(ctx, src,
		strings.NewReader("data;valor;id\n06/01/2026;200,00;TX-2\n"), "csv")
	if err != nil {
		t.Fatal(err)
	}

	ledger := &fakeLedger{}
	run, err := svc.MatchRun(ctx, src, second.ID, RunConfig{}, ledger)
	if err != nil {
		t.Fatalf("MatchRun: %v", err)
	}
	if run.RecordCount != 1 {
		t.Fatalf("record count = %d, want 1", run.RecordCount)
	}
}

// TestReviewPairLifecycle covers confirm, the refusal to re-decide, and the
// rejection of a status that is not a verdict.
func TestReviewPairLifecycle(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, &fakeLedger{candidates: []*Candidate{
		{ID: "t1", Amount: money(t, "100.00"), Currency: "BRL", OccurredAt: midnight},
	}})
	if err != nil {
		t.Fatal(err)
	}
	pairs, err := store.Pairs(ctx, run.ID, "", 10, 0)
	if err != nil || len(pairs) != 1 {
		t.Fatalf("pairs = %v, err = %v", pairs, err)
	}
	pairID := pairs[0].ID

	confirmed, err := store.ReviewPair(ctx, pairID, PairConfirmed,
		Actor{Name: "ana@finance", Key: "ana-notebook"}, time.Now())
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.Status != PairConfirmed {
		t.Fatalf("status = %q", confirmed.Status)
	}
	if confirmed.ReviewedBy != "ana@finance" || confirmed.ReviewedAt == nil {
		t.Fatalf("reviewer not recorded: %+v", confirmed)
	}
	// The credential is stored beside the declaration, so the record says which
	// is which: "ana@finance" is what she typed, "ana-notebook" authenticated.
	if confirmed.ReviewedByKey != "ana-notebook" {
		t.Fatalf("reviewed_by_key = %q, want the credential", confirmed.ReviewedByKey)
	}

	// A second decision must be refused: the first one is signed.
	if _, err := store.ReviewPair(ctx, pairID, PairRejected, Actor{Name: "bia@finance"}, time.Now()); !errors.Is(err, ErrPairReviewed) {
		t.Fatalf("err = %v, want ErrPairReviewed", err)
	}

	// A status that is not a verdict must be refused on an open pair.
	run2, err := svc.MatchRun(ctx, src, "", RunConfig{}, &fakeLedger{candidates: []*Candidate{
		{ID: "t1", Amount: money(t, "100.00"), Currency: "BRL", OccurredAt: midnight},
	}})
	if err != nil {
		t.Fatal(err)
	}
	pairs2, _ := store.Pairs(ctx, run2.ID, "", 10, 0)
	if _, err := store.ReviewPair(ctx, pairs2[0].ID, PairMatched, Actor{Name: "x"}, time.Now()); !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("err = %v, want ErrInvalidDecision", err)
	}

	// And a missing pair is reported as missing, not as already reviewed.
	if _, err := store.ReviewPair(ctx, "pair_missing", PairConfirmed, Actor{Name: "x"}, time.Now()); !errors.Is(err, ErrNoPair) {
		t.Fatalf("err = %v, want ErrNoPair", err)
	}
}

// TestPairsCanBeFilteredByStatus checks the review queue can be read on its own.
func TestPairsCanBeFilteredByStatus(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store,
		"data;valor;documento;id\n05/01/2026;100,00;DOC-1;TX-1\n05/01/2026;200,00;DOC-2;TX-2\n")

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{RequireReference: true}, &fakeLedger{candidates: []*Candidate{
		// Amount + reference + date: auto. Amount + date only: review.
		{ID: "t1", Amount: money(t, "100.00"), Currency: "BRL", OccurredAt: midnight, Reference: "DOC-1"},
		{ID: "t2", Amount: money(t, "200.00"), Currency: "BRL", OccurredAt: midnight},
	}})
	if err != nil {
		t.Fatal(err)
	}

	all, _ := store.Pairs(ctx, run.ID, "", 10, 0)
	if len(all) != 2 {
		t.Fatalf("pairs = %d", len(all))
	}
	if all[0].Score < all[1].Score {
		t.Fatalf("pairs are not ordered by score: %d then %d", all[0].Score, all[1].Score)
	}

	review, err := store.Pairs(ctx, run.ID, PairReview, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(review) != 1 {
		t.Fatalf("review pairs = %d, want 1", len(review))
	}
}

// TestRunsAreListedNewestFirst checks the run index ordering and filters.
func TestRunsAreListedNewestFirst(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	svc := &Service{Store: store}
	ledger := &fakeLedger{}
	for i := 0; i < 3; i++ {
		if _, err := svc.MatchRun(ctx, src, "", RunConfig{}, ledger); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}

	runs, err := store.Runs(ctx, src.ID, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 {
		t.Fatalf("runs = %d, want 3", len(runs))
	}
	for i := 1; i < len(runs); i++ {
		if runs[i].CreatedAt.After(runs[i-1].CreatedAt) {
			t.Fatalf("runs are not newest first")
		}
	}

	if filtered, _ := store.Runs(ctx, src.ID, RunFailed, 10, 0); len(filtered) != 0 {
		t.Fatalf("failed filter returned %d runs", len(filtered))
	}
}

// TestMatchRunStoresUnmatchedRecords checks a record nobody could explain is
// stored with no ledger side. A count says how much of the statement is open; a
// row says which line, and that is the question an operator actually asks.
func TestMatchRunStoresUnmatchedRecords(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n05/01/2026;999,00;TX-2\n")

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, &fakeLedger{candidates: []*Candidate{
		{ID: "t1", Amount: money(t, "100.00"), Currency: "BRL", OccurredAt: midnight},
	}})
	if err != nil {
		t.Fatalf("MatchRun: %v", err)
	}
	if run.Unmatched != 1 {
		t.Fatalf("unmatched = %d, want 1", run.Unmatched)
	}

	all, err := store.Pairs(ctx, run.ID, "", 50, 0)
	if err != nil {
		t.Fatalf("list pairs: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("stored %d rows, want one per record (2)", len(all))
	}

	unmatched, err := store.Pairs(ctx, run.ID, PairUnmatched, 50, 0)
	if err != nil {
		t.Fatalf("filter unmatched: %v", err)
	}
	if len(unmatched) != 1 {
		t.Fatalf("unmatched rows = %d, want 1", len(unmatched))
	}
	u := unmatched[0]
	if u.ExternalID != "TX-2" {
		t.Fatalf("the wrong record was marked unmatched: %s", u.ExternalID)
	}
	if len(u.InternalIDs) != 0 {
		t.Fatalf("an unmatched row must have no ledger side, got %v", u.InternalIDs)
	}
	if u.Score != 0 {
		t.Fatalf("score = %d, want 0", u.Score)
	}
	if u.AmountDiff == nil || u.AmountDiff.String() != "99900" {
		t.Fatalf("the record's amount should be carried for the exception panel")
	}
}
