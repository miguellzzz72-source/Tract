package reconciliation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// exceptionRun builds a run and source for detection tests.
func exceptionRun() (*Run, *Source) {
	return &Run{ID: "run_test", SourceID: "src_test", Status: RunCompleted},
		&Source{ID: "src_test", Currency: "BRL", Precision: 100}
}

// TestDetectMissingInLedger covers the most common finding: money moved at the
// bank and the books never heard about it.
func TestDetectMissingInLedger(t *testing.T) {
	run, src := exceptionRun()
	rec := &Record{ID: "r1", ExternalID: "EXT-1", Reference: "DOC-7",
		Amount: money(t, "999.00"), Precision: 100, OccurredAt: midnight}

	out := DetectExceptions(ExceptionInput{
		Run: run, Source: src, Records: []*Record{rec},
		Unmatched: []string{"r1"}, Now: day0,
	})

	if len(out) != 1 {
		t.Fatalf("got %d exceptions, want 1", len(out))
	}
	e := out[0]
	if e.Kind != ExcMissingInLedger {
		t.Fatalf("kind = %q", e.Kind)
	}
	if e.Severity != SeverityHigh {
		t.Fatalf("severity = %q, want high", e.Severity)
	}
	// The explanation has to name the reference, the amount and the date, or it
	// is not a task an operator can act on.
	for _, want := range []string{"DOC-7", "999.00", "2026-01-05"} {
		if !strings.Contains(e.Explanation, want) {
			t.Fatalf("explanation %q does not mention %q", e.Explanation, want)
		}
	}
	if e.Suggestion == "" {
		t.Fatalf("no suggestion")
	}
	if e.Status != ExcOpen {
		t.Fatalf("status = %q", e.Status)
	}
	if e.Amount == nil || e.Amount.String() != "99900" {
		t.Fatalf("amount = %v", e.Amount)
	}
}

// TestDetectAmountMismatch covers a fee: the pair is accepted but the gap is a
// finding, because somebody has to book it.
func TestDetectAmountMismatch(t *testing.T) {
	run, src := exceptionRun()
	rec := &Record{ID: "r1", ExternalID: "EXT-1", Reference: "DOC-1",
		Amount: money(t, "97.10"), Precision: 100, OccurredAt: midnight}

	out := DetectExceptions(ExceptionInput{
		Run: run, Source: src, Records: []*Record{rec},
		Pairs: []*Pair{{
			ExternalID: "r1", InternalIDs: []string{"t1"}, Score: 80,
			Status: PairReview, AmountDiff: money(t, "-2.90"), TimeDiff: time.Hour,
		}},
		Now: day0,
	})

	if len(out) != 1 || out[0].Kind != ExcAmountMismatch {
		t.Fatalf("expected one amount mismatch, got %+v", out)
	}
	e := out[0]
	if e.Severity != SeverityMedium {
		t.Fatalf("severity = %q", e.Severity)
	}
	// The explanation must state both sides, not just the difference.
	for _, want := range []string{"2.90", "97.10", "100.00"} {
		if !strings.Contains(e.Explanation, want) {
			t.Fatalf("explanation %q does not mention %q", e.Explanation, want)
		}
	}
	if e.Amount.String() != "-290" {
		t.Fatalf("the amount at stake should be the difference, got %s", e.Amount)
	}
}

// TestDetectAmbiguousMatch checks a tie is reported as a finding.
func TestDetectAmbiguousMatch(t *testing.T) {
	run, src := exceptionRun()
	rec := &Record{ID: "r1", ExternalID: "EXT-1", Amount: money(t, "10.00"),
		Precision: 100, OccurredAt: midnight}

	out := DetectExceptions(ExceptionInput{
		Run: run, Source: src, Records: []*Record{rec},
		Pairs: []*Pair{{
			ExternalID: "r1", InternalIDs: []string{"t1"}, Score: 75,
			Status: PairAmbiguous, AmountDiff: money(t, "0.00"),
		}},
		Now: day0,
	})

	if len(out) != 1 || out[0].Kind != ExcAmbiguousMatch {
		t.Fatalf("expected one ambiguity, got %+v", out)
	}
	if out[0].Severity != SeverityMedium {
		t.Fatalf("severity = %q", out[0].Severity)
	}
}

// TestDetectDateMismatch checks a far-apart pair is flagged, and a close one is
// not. Without the second half the rule would fire on everything.
func TestDetectDateMismatch(t *testing.T) {
	run, src := exceptionRun()
	rec := &Record{ID: "r1", ExternalID: "EXT-1", Amount: money(t, "10.00"),
		Precision: 100, OccurredAt: midnight}

	far := DetectExceptions(ExceptionInput{
		Run: run, Source: src, Records: []*Record{rec},
		Pairs: []*Pair{{
			ExternalID: "r1", InternalIDs: []string{"t1"}, Score: 70,
			Status: PairReview, AmountDiff: money(t, "0.00"), TimeDiff: 5 * 24 * time.Hour,
		}},
		Now: day0,
	})
	if len(far) != 1 || far[0].Kind != ExcDateMismatch {
		t.Fatalf("a five day gap should be a finding, got %+v", far)
	}
	if far[0].Severity != SeverityLow {
		t.Fatalf("severity = %q, want low", far[0].Severity)
	}

	// A pair the matcher already auto-confirmed does not need a date finding
	// for a settlement lag inside the window: exact amount and reference
	// already answered the question the finding would ask.
	farMatched := DetectExceptions(ExceptionInput{
		Run: run, Source: src, Records: []*Record{rec},
		Pairs: []*Pair{{
			ExternalID: "r1", InternalIDs: []string{"t1"}, Score: 85,
			Status: PairMatched, AmountDiff: money(t, "0.00"), TimeDiff: 30 * 24 * time.Hour,
		}},
		Now: day0,
	})
	if len(farMatched) != 0 {
		t.Fatalf("an auto-matched D+30 card pair is not a finding: %+v", farMatched)
	}

	close := DetectExceptions(ExceptionInput{
		Run: run, Source: src, Records: []*Record{rec},
		Pairs: []*Pair{{
			ExternalID: "r1", InternalIDs: []string{"t1"}, Score: 90,
			Status: PairMatched, AmountDiff: money(t, "0.00"), TimeDiff: 2 * time.Hour,
		}},
		Now: day0,
	})
	if len(close) != 0 {
		t.Fatalf("a two hour gap is not a finding: %+v", close)
	}
}

// TestDetectOrphanInLedger covers money in the books that the statement never
// mentions — the finding nobody notices without this.
func TestDetectOrphanInLedger(t *testing.T) {
	run, src := exceptionRun()

	out := DetectExceptions(ExceptionInput{
		Run: run, Source: src,
		Orphans: []*Candidate{{
			ID: "t9", Reference: "RECON-X", Amount: money(t, "500.00"), OccurredAt: midnight,
		}},
		Now: day0,
	})

	if len(out) != 1 || out[0].Kind != ExcOrphanInLedger {
		t.Fatalf("expected one orphan, got %+v", out)
	}
	e := out[0]
	if e.Severity != SeverityHigh {
		t.Fatalf("severity = %q", e.Severity)
	}
	if e.RecordID != "" {
		t.Fatalf("an orphan has no statement line, got record %q", e.RecordID)
	}
	if !strings.Contains(e.Explanation, "500.00") {
		t.Fatalf("explanation = %q", e.Explanation)
	}
}

// TestPeriodOfCoversWholeDays is the same-day guard: a date-only statement line
// parses to midnight, so a raw min/max would make the period a single instant
// and hide every ledger transaction posted later that day — which is exactly
// the orphan the panel exists to report.
func TestPeriodOfCoversWholeDays(t *testing.T) {
	recs := []*Record{
		{ID: "r1", OccurredAt: midnight},
		{ID: "r2", OccurredAt: midnight},
	}
	from, to := periodOf(recs)

	if !from.Equal(midnight) {
		t.Fatalf("from = %s, want the start of the day", from)
	}
	if want := midnight.Add(24*time.Hour - time.Nanosecond); !to.Equal(want) {
		t.Fatalf("to = %s, want %s", to, want)
	}

	// A transaction at 14:00 on the statement's own date is inside the period.
	afternoon := &Candidate{ID: "late", Amount: money(t, "75.00"), OccurredAt: midnight.Add(14 * time.Hour)}
	got := OrphansInPeriod([]*Candidate{afternoon}, nil, from, to)
	if len(got) != 1 {
		t.Fatalf("orphans = %v, want the afternoon transaction", ids(got))
	}

	// And one from the next day is not.
	nextDay := &Candidate{ID: "next", Amount: money(t, "75.00"), OccurredAt: midnight.Add(30 * time.Hour)}
	if got := OrphansInPeriod([]*Candidate{nextDay}, nil, from, to); len(got) != 0 {
		t.Fatalf("orphans = %v, want none from the following day", ids(got))
	}
}

// TestOrphansInPeriodIgnoresPadding checks the candidate pool's padding does not
// become findings. The pool is widened by the matching window on purpose; those
// extra transactions are not part of the statement and must not be reported.
func TestOrphansInPeriodIgnoresPadding(t *testing.T) {
	from := midnight
	to := midnight.Add(24 * time.Hour)

	inside := &Candidate{ID: "in", Amount: money(t, "1.00"), OccurredAt: midnight.Add(time.Hour)}
	before := &Candidate{ID: "before", Amount: money(t, "1.00"), OccurredAt: midnight.Add(-72 * time.Hour)}
	after := &Candidate{ID: "after", Amount: money(t, "1.00"), OccurredAt: midnight.Add(72 * time.Hour)}
	consumed := &Candidate{ID: "used", Amount: money(t, "1.00"), OccurredAt: midnight}

	got := OrphansInPeriod(
		[]*Candidate{inside, before, after, consumed},
		map[string]string{"used": "r1"},
		from, to,
	)
	if len(got) != 1 || got[0].ID != "in" {
		t.Fatalf("orphans = %v, want only the one inside the period", ids(got))
	}
}

// TestDetectIsDeterministicAndOrdered checks the list is stable and puts the most
// urgent findings first. A panel that reorders itself loses an operator's place.
func TestDetectIsDeterministicAndOrdered(t *testing.T) {
	run, src := exceptionRun()
	recs := []*Record{
		{ID: "r1", ExternalID: "E-1", Amount: money(t, "10.00"), Precision: 100, OccurredAt: midnight},
		{ID: "r2", ExternalID: "E-2", Amount: money(t, "20.00"), Precision: 100, OccurredAt: midnight},
	}
	in := ExceptionInput{
		Run: run, Source: src, Records: recs,
		Pairs: []*Pair{{
			ExternalID: "r2", InternalIDs: []string{"t2"}, Score: 70,
			Status: PairReview, AmountDiff: money(t, "0.00"), TimeDiff: 5 * 24 * time.Hour,
		}},
		Unmatched: []string{"r1"},
		Orphans:   []*Candidate{{ID: "t9", Amount: money(t, "1.00"), OccurredAt: midnight}},
		Now:       day0,
	}

	first := DetectExceptions(in)
	if len(first) != 3 {
		t.Fatalf("got %d exceptions, want 3", len(first))
	}
	// High severity first: the missing line and the orphan, then the date gap.
	if first[0].Severity != SeverityHigh || first[1].Severity != SeverityHigh {
		t.Fatalf("high severity findings are not first: %v", severities(first))
	}
	if first[2].Severity != SeverityLow {
		t.Fatalf("the low severity finding should be last: %v", severities(first))
	}

	for i := 0; i < 3; i++ {
		again := DetectExceptions(in)
		for n := range again {
			if again[n].Kind != first[n].Kind || again[n].ExternalID != first[n].ExternalID {
				t.Fatalf("run %d differs at %d: %s/%s vs %s/%s", i, n,
					again[n].Kind, again[n].ExternalID, first[n].Kind, first[n].ExternalID)
			}
		}
	}
}

// TestExceptionLifecycle covers closing a finding: a reason is required, and the
// decision is final.
func TestExceptionLifecycle(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, &fakeLedger{})
	if err != nil {
		t.Fatalf("MatchRun: %v", err)
	}

	list, err := store.Exceptions(ctx, run.ID, "", "", 50, 0)
	if err != nil {
		t.Fatalf("list exceptions: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("got %d exceptions, want 1 (the unmatched record)", len(list))
	}
	id := list[0].ID

	// A closure without a stated reason is refused.
	if _, err := store.ResolveException(ctx, id, ExcResolved, "  ", Actor{Name: "ana"}, time.Now()); !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("err = %v, want ErrInvalidDecision", err)
	}
	// So is a status that is not a closure.
	if _, err := store.ResolveException(ctx, id, ExcOpen, "x", Actor{Name: "ana"}, time.Now()); !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("err = %v, want ErrInvalidDecision", err)
	}

	closed, err := store.ResolveException(ctx, id, ExcResolved,
		"posted the missing entry as TX-99", Actor{Name: "ana@finance", Key: "ana-notebook"}, time.Now())
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if closed.Status != ExcResolved || closed.ResolvedBy != "ana@finance" || closed.ResolvedAt == nil {
		t.Fatalf("closure not recorded: %+v", closed)
	}
	// The credential is stored beside the declaration, so the record says which is
	// which: "ana@finance" is what she typed, "ana-notebook" is what authenticated.
	if closed.ResolvedByKey != "ana-notebook" {
		t.Fatalf("resolved_by_key = %q, want the credential", closed.ResolvedByKey)
	}
	if closed.Resolution == "" {
		t.Fatalf("the resolution text was not kept")
	}

	// A closed finding cannot be re-decided.
	if _, err := store.ResolveException(ctx, id, ExcIgnored, "changed my mind", Actor{Name: "bia"}, time.Now()); !errors.Is(err, ErrExceptionClosed) {
		t.Fatalf("err = %v, want ErrExceptionClosed", err)
	}
}

// TestCountExceptionsIgnoresClosed checks the dashboard counts only open
// findings: a resolved exception is not work left to do.
func TestCountExceptionsIgnoresClosed(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	src := seedSource(t, store, "data;valor;id\n05/01/2026;100,00;TX-1\n")

	svc := &Service{Store: store}
	run, err := svc.MatchRun(ctx, src, "", RunConfig{}, &fakeLedger{})
	if err != nil {
		t.Fatal(err)
	}

	counts, err := store.CountExceptions(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if counts[SeverityHigh] != 1 {
		t.Fatalf("high = %d, want 1", counts[SeverityHigh])
	}

	list, _ := store.Exceptions(ctx, run.ID, "", "", 10, 0)
	if _, err := store.ResolveException(ctx, list[0].ID, ExcIgnored, "expected", Actor{Name: "ana"}, time.Now()); err != nil {
		t.Fatal(err)
	}

	counts, _ = store.CountExceptions(ctx, run.ID)
	if counts[SeverityHigh] != 0 {
		t.Fatalf("a closed finding is still counted: %v", counts)
	}
}

// ids lists candidate ids for failure messages.
func ids(list []*Candidate) []string {
	out := make([]string, 0, len(list))
	for _, c := range list {
		out = append(out, c.ID)
	}
	return out
}

// severities lists severities for failure messages.
func severities(list []*Exception) []string {
	out := make([]string, 0, len(list))
	for _, e := range list {
		out = append(out, e.Severity)
	}
	return out
}

// TestExplanationsRenderDatesInUTC covers the off-by-one that appears west of
// Greenwich. A statement row dated 07/12 is stored at UTC midnight; formatting
// it in a -03:00 zone reports 06/12, and an operator who sees the wrong day in
// the report stops trusting the report.
func TestExplanationsRenderDatesInUTC(t *testing.T) {
	// The test binary may run anywhere, so the check is on the rendering
	// function rather than on a whole explanation.
	at := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if got := calendarDate(at); got != "2026-12-07" {
		t.Fatalf("calendarDate(%s) = %q, want 2026-12-07", at, got)
	}

	// A record parsed from a date-only cell lands at UTC midnight and must read
	// back as the same day it was written.
	records, errs := ParseCSV(strings.NewReader("data;valor\n07/12/2026;10,00\n"),
		ParseOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR})
	if len(errs) != 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	if got := calendarDate(records[0].OccurredAt); got != "2026-12-07" {
		t.Fatalf("a row written as 07/12/2026 reads back as %q", got)
	}

	// And the explanation built from it must agree.
	run, src := exceptionRun()
	out := DetectExceptions(ExceptionInput{
		Run: run, Source: src, Records: records,
		Unmatched: []string{records[0].ID}, Now: day0,
	})
	if len(out) != 1 || !strings.Contains(out[0].Explanation, "2026-12-07") {
		t.Fatalf("explanation does not name the statement's own date: %q",
			out[0].Explanation)
	}
}
