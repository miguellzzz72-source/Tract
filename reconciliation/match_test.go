package reconciliation

import (
	"math/big"
	"strings"
	"testing"
	"time"
)

// money parses a decimal string into minor units at precision 100.
func money(t *testing.T, s string) *big.Int {
	t.Helper()
	v, err := ParseAmount(s, 100, FormatPlain)
	if err != nil {
		t.Fatalf("money(%q): %v", s, err)
	}
	return v
}

// record builds an external record.
func record(t *testing.T, id, amount, reference, description string, at time.Time) *Record {
	t.Helper()
	return &Record{
		ID:          id,
		ExternalID:  "ext-" + id,
		Reference:   reference,
		Amount:      money(t, amount),
		Precision:   100,
		Currency:    "BRL",
		Description: description,
		OccurredAt:  at,
	}
}

// candidate builds a ledger-side candidate.
func candidate(t *testing.T, id, amount, reference, description string, at time.Time) *Candidate {
	t.Helper()
	return &Candidate{
		ID:          id,
		Amount:      money(t, amount),
		Currency:    "BRL",
		OccurredAt:  at,
		Reference:   reference,
		Description: description,
	}
}

var day0 = time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)

// midnight is the instant a date-only CSV parses to.
var midnight = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

// TestMatchExactPairScoresFull checks the happy path: everything agrees, so the
// score is 100 and no human is needed.
func TestMatchExactPairScoresFull(t *testing.T) {
	rec := record(t, "r1", "1234.56", "DOC-1", "pix recebido cliente", day0)
	cand := candidate(t, "t1", "1234.56", "DOC-1", "pix recebido cliente", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected 1 pair, got %d (unmatched=%v)", len(res.Pairs), res.Unmatched)
	}
	p := res.Pairs[0]
	if p.Score != 100 {
		t.Fatalf("score = %d, want 100 (signals: %+v)", p.Score, p.Signals)
	}
	if p.Status != PairMatched {
		t.Fatalf("status = %q, want %q", p.Status, PairMatched)
	}
	if len(p.InternalIDs) != 1 || p.InternalIDs[0] != "t1" {
		t.Fatalf("internal ids = %v", p.InternalIDs)
	}
	if res.Consumed["t1"] != "r1" {
		t.Fatalf("t1 was not recorded as consumed: %v", res.Consumed)
	}
	if p.AmountDiff.Sign() != 0 {
		t.Fatalf("amount diff = %s, want 0", p.AmountDiff)
	}
	if len(res.Unmatched) != 0 {
		t.Fatalf("unmatched = %v", res.Unmatched)
	}
}

// TestMatchConsumesLedgerTransaction is the property the old engine lacked: a
// ledger entry can back exactly one record. Without it, two external rows pair
// with the same transaction and both report matched.
func TestMatchConsumesLedgerTransaction(t *testing.T) {
	recs := []*Record{
		record(t, "r1", "10.00", "", "", day0),
		record(t, "r2", "10.00", "", "", day0),
	}
	cands := []*Candidate{candidate(t, "t1", "10.00", "", "", day0)}

	res := Match(recs, cands, MatchConfig{})

	if len(res.Pairs) != 1 {
		t.Fatalf("expected exactly 1 pair, got %d", len(res.Pairs))
	}
	if res.Pairs[0].ExternalID != "r1" {
		t.Fatalf("the first record should take the transaction, got %s", res.Pairs[0].ExternalID)
	}
	if len(res.Unmatched) != 1 || res.Unmatched[0] != "r2" {
		t.Fatalf("the second record must be unmatched, got %v", res.Unmatched)
	}
}

// TestMatchFlagsAmbiguity covers the honest case: two ledger entries explain the
// record equally well. Picking one and looking certain is worse than saying so.
func TestMatchFlagsAmbiguity(t *testing.T) {
	rec := record(t, "r1", "10.00", "", "", day0)
	cands := []*Candidate{
		candidate(t, "t1", "10.00", "", "", day0),
		candidate(t, "t2", "10.00", "", "", day0),
	}

	res := Match([]*Record{rec}, cands, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected 1 pair, got %d", len(res.Pairs))
	}
	if res.Pairs[0].Status != PairAmbiguous {
		t.Fatalf("status = %q, want %q", res.Pairs[0].Status, PairAmbiguous)
	}
	if res.Pairs[0].InternalIDs[0] != "t1" {
		t.Fatalf("tie should break to the lowest id, got %v", res.Pairs[0].InternalIDs)
	}
}

// TestMatchToleranceExplainsTheFee covers the settlement case: 100.00 charged,
// 97.10 settled, 2.90 of fee. The pair is accepted and the explanation says why.
func TestMatchToleranceExplainsTheFee(t *testing.T) {
	rec := record(t, "r1", "97.10", "", "", day0)
	cand := candidate(t, "t1", "100.00", "", "", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{
		Tolerance: money(t, "2.90"),
	})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected the fee to be tolerated, unmatched=%v", res.Unmatched)
	}
	p := res.Pairs[0]
	if got := p.AmountDiff.String(); got != "-290" {
		t.Fatalf("amount diff = %s, want -290", got)
	}
	if p.Score != 65 {
		t.Fatalf("score = %d, want 65 (50 tolerance floor + 15 date)", p.Score)
	}
	detail := signalDetail(p, SignalAmount)
	if !strings.Contains(detail, "differs by 2.90") {
		t.Fatalf("amount explanation does not state the fee: %q", detail)
	}
}

// TestMatchRejectsOutsideTolerance checks the tolerance is a gate, not a hint.
func TestMatchRejectsOutsideTolerance(t *testing.T) {
	rec := record(t, "r1", "90.00", "", "", day0)
	cand := candidate(t, "t1", "100.00", "", "", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{
		Tolerance: money(t, "2.90"),
	})
	if len(res.Pairs) != 0 {
		t.Fatalf("a 10.00 gap must not match under a 2.90 tolerance")
	}
	if len(res.Unmatched) != 1 {
		t.Fatalf("unmatched = %v", res.Unmatched)
	}
}

// TestMatchNeverCrossesCurrencies checks the currency gate. A same-numbered
// match across currencies is always a coincidence.
func TestMatchNeverCrossesCurrencies(t *testing.T) {
	rec := record(t, "r1", "10.00", "", "", day0)
	cand := candidate(t, "t1", "10.00", "", "", day0)
	cand.Currency = "USD"

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 0 {
		t.Fatalf("BRL record matched a USD candidate")
	}
}

// TestMatchWindowIsAGate checks that a match three days away is refused when the
// caller declared a one-hour window.
func TestMatchWindowIsAGate(t *testing.T) {
	rec := record(t, "r1", "10.00", "DOC-1", "", day0)
	cand := candidate(t, "t1", "10.00", "DOC-1", "", day0.Add(72*time.Hour))

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{Window: time.Hour})
	if len(res.Pairs) != 0 {
		t.Fatalf("matched across a 72h gap with a 1h window")
	}

	// With no window the date is only evidence, so the pair survives on the
	// reference and the amount.
	res = Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a match without a window, unmatched=%v", res.Unmatched)
	}
	if res.Pairs[0].Score != 94 {
		t.Fatalf("score = %d, want 94 (60 amount + 20 reference + 14 date at 72h of 45 days)", res.Pairs[0].Score)
	}
}

// TestMatchGroupsSettlementAcrossCaptures covers one external amount explained by
// several ledger entries — the daily settlement of many captures.
func TestMatchGroupsSettlementAcrossCaptures(t *testing.T) {
	rec := record(t, "r1", "300.00", "", "", day0)
	cands := []*Candidate{
		candidate(t, "t1", "100.00", "", "", day0.Add(-2*time.Hour)),
		candidate(t, "t2", "200.00", "", "", day0.Add(-3*time.Hour)),
	}

	res := Match([]*Record{rec}, cands, MatchConfig{AllowGroups: true, Window: 24 * time.Hour})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a grouped pair, unmatched=%v", res.Unmatched)
	}
	p := res.Pairs[0]
	if !p.Grouped {
		t.Fatalf("pair is not flagged as grouped")
	}
	if len(p.InternalIDs) != 2 {
		t.Fatalf("grouped pair has %d members: %v", len(p.InternalIDs), p.InternalIDs)
	}
	if p.Score != 68 {
		t.Fatalf("score = %d, want 68 (60 amount + 13 date - 5 group penalty)", p.Score)
	}
	if signalDetail(p, SignalGroup) == "" {
		t.Fatalf("grouped pair does not explain the grouping: %+v", p.Signals)
	}
	if res.Consumed["t1"] != "r1" || res.Consumed["t2"] != "r1" {
		t.Fatalf("group members not consumed: %v", res.Consumed)
	}
}

// TestMatchGroupingIsOptIn checks a simple config never invents a sum.
func TestMatchGroupingIsOptIn(t *testing.T) {
	rec := record(t, "r1", "300.00", "", "", day0)
	cands := []*Candidate{
		candidate(t, "t1", "100.00", "", "", day0),
		candidate(t, "t2", "200.00", "", "", day0),
	}
	res := Match([]*Record{rec}, cands, MatchConfig{Window: 24 * time.Hour})
	if len(res.Pairs) != 0 {
		t.Fatalf("grouped without AllowGroups")
	}
}

// TestMatchPrefersTheSmallestGroup checks the search order: two rows summing to
// the target is a better explanation than four, and is tried first.
func TestMatchPrefersTheSmallestGroup(t *testing.T) {
	rec := record(t, "r1", "300.00", "", "", day0)
	cands := []*Candidate{
		candidate(t, "t1", "100.00", "", "", day0),
		candidate(t, "t2", "100.00", "", "", day0),
		candidate(t, "t3", "100.00", "", "", day0),
		candidate(t, "t4", "200.00", "", "", day0),
	}

	res := Match([]*Record{rec}, cands, MatchConfig{AllowGroups: true, Window: 24 * time.Hour})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a grouped pair, unmatched=%v", res.Unmatched)
	}
	if len(res.Pairs[0].InternalIDs) != 2 {
		t.Fatalf("expected a 2-member group, got %v", res.Pairs[0].InternalIDs)
	}
}

// TestMatchGroupRequiresTightWindow checks grouping respects the window gate.
func TestMatchGroupRequiresTightWindow(t *testing.T) {
	rec := record(t, "r1", "300.00", "", "", day0)
	cands := []*Candidate{
		candidate(t, "t1", "100.00", "", "", day0.Add(-10*24*time.Hour)),
		candidate(t, "t2", "200.00", "", "", day0.Add(-11*24*time.Hour)),
	}
	res := Match([]*Record{rec}, cands, MatchConfig{AllowGroups: true, Window: time.Hour})
	if len(res.Pairs) != 0 {
		t.Fatalf("grouped captures from ten days earlier under a one hour window")
	}
}

// TestMatchIsDeterministic checks that input order does not change the outcome.
// A close has to be reproducible months later.
func TestMatchIsDeterministic(t *testing.T) {
	build := func() ([]*Record, []*Candidate) {
		recs := []*Record{
			record(t, "r1", "10.00", "", "", day0),
			record(t, "r2", "20.00", "", "", day0),
			record(t, "r3", "30.00", "", "", day0),
		}
		cands := []*Candidate{
			candidate(t, "t1", "30.00", "", "", day0),
			candidate(t, "t2", "10.00", "", "", day0),
			candidate(t, "t3", "20.00", "", "", day0),
		}
		return recs, cands
	}

	firstRecs, firstCands := build()
	first := Match(firstRecs, firstCands, MatchConfig{})
	for i := 0; i < 5; i++ {
		recs, cands := build()
		// Reverse both slices; the pairing must not change.
		for a, b := 0, len(recs)-1; a < b; a, b = a+1, b-1 {
			recs[a], recs[b] = recs[b], recs[a]
		}
		for a, b := 0, len(cands)-1; a < b; a, b = a+1, b-1 {
			cands[a], cands[b] = cands[b], cands[a]
		}
		again := Match(recs, cands, MatchConfig{})
		if len(again.Pairs) != len(first.Pairs) {
			t.Fatalf("pair count changed: %d vs %d", len(again.Pairs), len(first.Pairs))
		}
		for n := range again.Pairs {
			if again.Pairs[n].ExternalID != first.Pairs[n].ExternalID ||
				again.Pairs[n].InternalIDs[0] != first.Pairs[n].InternalIDs[0] {
				t.Fatalf("run %d differs: %s->%v vs %s->%v", i,
					again.Pairs[n].ExternalID, again.Pairs[n].InternalIDs,
					first.Pairs[n].ExternalID, first.Pairs[n].InternalIDs)
			}
		}
	}
}

// TestMatchExplanationAccountsForTheScore checks the explanation is the score.
// If the parts do not add up, the number is decoration.
func TestMatchExplanationAccountsForTheScore(t *testing.T) {
	rec := record(t, "r1", "1234.56", "DOC-1", "pix recebido cliente", day0)
	cand := candidate(t, "t1", "1234.56", "DOC-1", "pix recebido cliente", day0.Add(2*time.Hour))

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{Window: 24 * time.Hour})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a pair")
	}
	p := res.Pairs[0]
	sum := 0
	for _, s := range p.Signals {
		sum += s.Points
		if s.Detail == "" {
			t.Fatalf("signal %q has no explanation", s.Name)
		}
	}
	if sum != p.Score {
		t.Fatalf("signals sum to %d but the score is %d: %+v", sum, p.Score, p.Signals)
	}
}

// TestMatchBelowThresholdIsUnmatched checks the threshold is honoured: the same
// pair that is a proposal at 60 is dropped when the caller demands 90.
func TestMatchBelowThresholdIsUnmatched(t *testing.T) {
	rec := record(t, "r1", "10.00", "", "", day0)
	cand := candidate(t, "t1", "10.00", "", "", day0)

	// Amount + date = 75, a proposal under the default threshold.
	if res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{}); len(res.Pairs) != 1 {
		t.Fatalf("expected a proposal at the default threshold")
	}

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{MinScore: 90})
	if len(res.Pairs) != 0 {
		t.Fatalf("score 75 was accepted under a 90 threshold")
	}
	if len(res.Unmatched) != 1 {
		t.Fatalf("unmatched = %v", res.Unmatched)
	}
}

// TestMatchPartialReferenceScoresLess covers truncated references: banks cut them
// at a fixed width, so containment is evidence, just weaker than equality.
func TestMatchPartialReferenceScoresLess(t *testing.T) {
	rec := record(t, "r1", "10.00", "DOC-123456", "", day0)
	cand := candidate(t, "t1", "10.00", "DOC-123456-0001", "", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a partial-reference match")
	}
	if got := res.Pairs[0].Score; got != 87 {
		t.Fatalf("score = %d, want 87 (60 amount + 12 partial reference + 15 date)", got)
	}
	if d := signalDetail(res.Pairs[0], SignalReference); !strings.Contains(d, "contained in") {
		t.Fatalf("reference explanation = %q", d)
	}
}

// TestMatchStopWordsDoNotInflateDescription checks the description signal cannot
// be earned by words every row contains.
func TestMatchStopWordsDoNotInflateDescription(t *testing.T) {
	rec := record(t, "r1", "10.00", "", "pix recebido", day0)
	cand := candidate(t, "t1", "10.00", "", "pix enviado", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a pair")
	}
	if d := signalDetail(res.Pairs[0], SignalDescription); d != "" {
		t.Fatalf("description signal fired on stop words alone: %q", d)
	}
}

// TestMatchEmptyInputsDoNotPanic covers the degenerate calls.
func TestMatchEmptyInputsDoNotPanic(t *testing.T) {
	if res := Match(nil, nil, MatchConfig{}); res == nil || len(res.Pairs) != 0 {
		t.Fatalf("nil inputs should return an empty result, got %+v", res)
	}
	rec := record(t, "r1", "10.00", "", "", day0)
	if res := Match([]*Record{rec, nil}, []*Candidate{nil}, MatchConfig{}); len(res.Pairs) != 0 {
		t.Fatalf("nil entries should be skipped")
	}
}

// TestMatchReviewBand checks a mid-strength pair lands in the review band rather
// than being auto-accepted.
func TestMatchReviewBand(t *testing.T) {
	// Amount + date only: 60 + 15 = 75.
	rec := record(t, "r1", "10.00", "", "", day0)
	cand := candidate(t, "t1", "10.00", "", "", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{RequireReference: true})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a pair")
	}
	if res.Pairs[0].Status != PairReview {
		t.Fatalf("status = %q, want %q", res.Pairs[0].Status, PairReview)
	}
}

// signalDetail returns the explanation of one signal, or "" when absent.
func signalDetail(p *Pair, name string) string {
	for _, s := range p.Signals {
		if s.Name == name {
			return s.Detail
		}
	}
	return ""
}

// TestMatchIsScopedByLedger proves that an identical amount, currency and date
// in another ledger cannot be paired with this source's record. Before the
// scope existed, that row scored as a perfect match and a close could balance
// by borrowing a transaction that belonged to a different ledger.
func TestMatchIsScopedByLedger(t *testing.T) {
	rec := record(t, "r1", "10.00", "same-ref", "same description", day0)
	rec.LedgerID = "LEDGER_A"

	own := candidate(t, "t-own", "10.00", "same-ref", "same description", day0)
	own.LedgerID = "LEDGER_A"
	foreign := candidate(t, "t-foreign", "10.00", "same-ref", "same description", day0)
	foreign.LedgerID = "LEDGER_B"

	res := Match([]*Record{rec}, []*Candidate{foreign, own}, MatchConfig{LedgerID: "LEDGER_A"})
	if len(res.Pairs) != 1 {
		t.Fatalf("pairs = %d, want one", len(res.Pairs))
	}
	if res.Pairs[0].InternalIDs[0] != "t-own" {
		t.Fatalf("paired with %q, want the ledger A candidate", res.Pairs[0].InternalIDs[0])
	}
	if _, taken := res.Consumed["t-foreign"]; taken {
		t.Fatal("transaction from ledger B was consumed")
	}
}

// TestMatchDefaultLedgerKeepsOldCallers working without a LedgerID: an
// unstamped record and an unstamped candidate still pair on the seeded ledger.
func TestMatchDefaultLedgerKeepsOldCallers(t *testing.T) {
	rec := record(t, "r1", "10.00", "ref", "desc", day0)
	cand := candidate(t, "t1", "10.00", "ref", "desc", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("pairs = %d, want one", len(res.Pairs))
	}
}

// TestScopedLedgerIDDefault proves an existing source without ledger_id keeps
// reconciling against the seeded ledger, and a source with one is normalised.
func TestScopedLedgerIDDefault(t *testing.T) {
	if got := (Source{}).ScopedLedgerID(); got != DefaultLedgerID {
		t.Fatalf("empty source ledger = %q, want %q", got, DefaultLedgerID)
	}
	src := Source{Config: SourceConfig{LedgerID: " ledger_b "}}
	if got := src.ScopedLedgerID(); got != "LEDGER_B" {
		t.Fatalf("scoped ledger = %q, want LEDGER_B", got)
	}
}
