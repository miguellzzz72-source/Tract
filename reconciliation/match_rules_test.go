package reconciliation

import (
	"strings"
	"testing"
	"time"
)

// TestMatchFindsOrderNumberInDescription covers a PSP statement whose reference
// field is an E2E id while the order number is only in the description, against
// a ledger that keeps the order number as the reference. The embedded number is
// enough evidence to auto-match.
func TestMatchFindsOrderNumberInDescription(t *testing.T) {
	rec := record(t, "r1", "19.90", "E1234567820261101120000000000524",
		"Pix recebido - Pedido #00524", day0)
	cand := candidate(t, "t1", "19.90", "PED-00524", "Venda pedido 00524", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a pair, unmatched=%v", res.Unmatched)
	}
	p := res.Pairs[0]
	if p.Score != 92 {
		t.Fatalf("score = %d, want 92 (60 amount + 12 embedded ref + 15 date + 5 description): %+v", p.Score, p.Signals)
	}
	if p.Status != PairMatched {
		t.Fatalf("status = %q, want %q", p.Status, PairMatched)
	}
	detail := signalDetail(p, SignalReference)
	if !strings.Contains(detail, "00524") || !strings.Contains(detail, "ped00524") {
		t.Fatalf("reference explanation does not quote the embedded number: %q", detail)
	}
}

// TestMatchDescriptionNumberDoesNotMatchLongE2E is the failure mode on the other
// side: the ledger description says "pedido 00524", and the statement's E2E id
// happens to contain those digits. A short order number must not be accepted as
// a reference match against a 32-character end-to-end id.
func TestMatchDescriptionNumberDoesNotMatchLongE2E(t *testing.T) {
	rec := record(t, "r1", "0.49", "E1234567820261101120000000000524", "Taxa Pix", day0)
	cand := candidate(t, "t1", "0.49", "PED-00524", "Taxa pedido 00524", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{RequireReference: true})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected an amount+date proposal, unmatched=%v", res.Unmatched)
	}
	p := res.Pairs[0]
	if d := signalDetail(p, SignalReference); d != "" {
		t.Fatalf("reference signal fired from an E2E digit collision: %q (score %d)", d, p.Score)
	}
	if p.Score != 75 {
		t.Fatalf("score = %d, want 75 (60 amount + 15 date)", p.Score)
	}
	if p.Status != PairReview {
		t.Fatalf("status = %q, want %q", p.Status, PairReview)
	}
}

// TestMatchRejectsConflictingReferences covers the pair that used to hide a
// missing ledger entry behind an orphan of the same price: both sides carry a
// PED number and they disagree, so amount, date and a shared generic word must
// not pair them.
func TestMatchRejectsConflictingReferences(t *testing.T) {
	rec := record(t, "r1", "2499.90", "PED-00497",
		"Pix recebido - Pedido #00497", day0)
	cand := candidate(t, "t1", "2499.90", "PED-02855",
		"Venda pedido 02855", day0.Add(5*24*time.Hour))

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 0 {
		t.Fatalf("conflicting PED references were paired: score=%d signals=%+v",
			res.Pairs[0].Score, res.Pairs[0].Signals)
	}
	if len(res.Unmatched) != 1 || res.Unmatched[0] != "r1" {
		t.Fatalf("unmatched = %v, want [r1]", res.Unmatched)
	}
}

// TestMatchDifferentReferenceSchemesCanStillPair keeps the compatibility case:
// an E2E id on the statement and an order id on the ledger are different
// namespaces, not a conflict, so amount and date still propose the pair.
func TestMatchDifferentReferenceSchemesCanStillPair(t *testing.T) {
	rec := record(t, "r1", "89.90", "E1234567820261101120000000000517",
		"Pix recebido", day0)
	cand := candidate(t, "t1", "89.90", "PED-00517", "Venda pedido 00517", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{RequireReference: true})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a proposal across different reference schemes, unmatched=%v", res.Unmatched)
	}
	p := res.Pairs[0]
	if p.Score != 75 || p.Status != PairReview {
		t.Fatalf("score = %d status = %q, want 75 review", p.Score, p.Status)
	}
}

// TestMatchGenericPaymentWordsDoNotScoreDescription covers the expanded
// stopword list: "pedido", "venda" and "taxa" appear in nearly every row and
// used to hand out points to unrelated transactions.
func TestMatchGenericPaymentWordsDoNotScoreDescription(t *testing.T) {
	rec := record(t, "r1", "10.00", "", "pedido 123", day0)
	cand := candidate(t, "t1", "10.00", "", "pedido 456", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a pair")
	}
	if d := signalDetail(res.Pairs[0], SignalDescription); d != "" {
		t.Fatalf("description signal fired on generic payment words: %q", d)
	}
	if res.Pairs[0].Score != 75 {
		t.Fatalf("score = %d, want 75 (60 amount + 15 date)", res.Pairs[0].Score)
	}
}
