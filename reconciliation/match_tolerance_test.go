package reconciliation

import (
	"strings"
	"testing"
	"time"
)

// TestMatchProportionalToleranceCoversFee covers the ledger that books only
// the net amount: the statement's gross sale and the ledger's net value differ
// by a percentage fee, which a fixed tolerance cannot bound across ticket
// sizes. Basis points of the record amount cover it and the explanation quotes
// the effective tolerance.
func TestMatchProportionalToleranceCoversFee(t *testing.T) {
	rec := record(t, "r1", "100.00", "PED-00001", "", day0)
	cand := candidate(t, "t1", "97.10", "PED-00001", "", day0)

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{ToleranceBps: 400})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected a pair inside 4%% of the amount, unmatched=%v", res.Unmatched)
	}
	p := res.Pairs[0]
	// amountPoints(2.90 of 4.00) = 50+2, reference 20, date 15.
	if p.Score != 87 || p.Status != PairMatched {
		t.Fatalf("score = %d status = %q, want 87 matched (signals %+v)", p.Score, p.Status, p.Signals)
	}
	if detail := signalDetail(p, SignalAmount); !strings.Contains(detail, "4.00") {
		t.Fatalf("amount explanation does not quote the effective tolerance: %q", detail)
	}
}

// TestMatchProportionalToleranceIsAGate checks the proportional band is
// computed from the record amount and still refuses a difference above it.
func TestMatchProportionalToleranceIsAGate(t *testing.T) {
	rec := record(t, "r1", "10.00", "", "", day0)
	inside := candidate(t, "t1", "9.60", "", "", day0)
	res := Match([]*Record{rec}, []*Candidate{inside}, MatchConfig{ToleranceBps: 400})
	if len(res.Pairs) != 1 {
		t.Fatalf("a 0.40 gap on 10.00 must fit the 4%% band, unmatched=%v", res.Unmatched)
	}

	outside := candidate(t, "t2", "9.59", "", "", day0)
	res = Match([]*Record{rec}, []*Candidate{outside}, MatchConfig{ToleranceBps: 400})
	if len(res.Pairs) != 0 {
		t.Fatalf("a 0.41 gap on 10.00 must be refused by the 4%% band")
	}
}

// TestMatchToleranceAddsFixedAndProportional covers the typical PSP fee shape:
// a fixed cent amount plus a percentage. On a small ticket the fixed part
// dominates (9.90 with a 0.49 minimum Pix fee is almost 5%), so the two parts
// add: 0.50 + 4% of 9.90 = 0.90.
func TestMatchToleranceAddsFixedAndProportional(t *testing.T) {
	rec := record(t, "r1", "9.90", "PED-00002", "", day0)
	cand := candidate(t, "t1", "9.41", "PED-00002", "", day0)

	cfg := MatchConfig{Tolerance: money(t, "0.50"), ToleranceBps: 400}
	res := Match([]*Record{rec}, []*Candidate{cand}, cfg)
	if len(res.Pairs) != 1 {
		t.Fatalf("expected the 0.49 fee on 9.90 to fit 0.50 + 4%%, unmatched=%v", res.Unmatched)
	}
	if detail := signalDetail(res.Pairs[0], SignalAmount); !strings.Contains(detail, "0.90") {
		t.Fatalf("amount explanation does not quote the combined tolerance: %q", detail)
	}

	far := candidate(t, "t2", "8.95", "PED-00002", "", day0)
	res = Match([]*Record{rec}, []*Candidate{far}, cfg)
	if len(res.Pairs) != 0 {
		t.Fatalf("a 0.95 gap must not fit the 0.90 combined tolerance")
	}
}

// TestMatchGroupUsesProportionalTolerance checks the grouped-settlement path
// applies the same effective tolerance as a single pair.
func TestMatchGroupUsesProportionalTolerance(t *testing.T) {
	rec := record(t, "r1", "100.00", "", "", day0)
	cands := []*Candidate{
		candidate(t, "t1", "60.00", "", "", day0),
		candidate(t, "t2", "38.00", "", "", day0),
	}
	cfg := MatchConfig{AllowGroups: true, Window: 24 * time.Hour, ToleranceBps: 400}
	res := Match([]*Record{rec}, cands, cfg)
	if len(res.Pairs) != 1 || !res.Pairs[0].Grouped {
		t.Fatalf("expected a grouped pair inside the 4%% band, pairs=%+v unmatched=%v", res.Pairs, res.Unmatched)
	}

	cfg.ToleranceBps = 0
	res = Match([]*Record{rec}, cands, cfg)
	if len(res.Pairs) != 0 {
		t.Fatalf("group paired a 2.00 gap with proportional tolerance off")
	}
}

// TestMatchDefaultWindowCoversCardD30 covers the card settlement lag: a sale
// captured on day 0 posts to the ledger 30 days later. The 45-day default
// window accepts it and still awards 5 date points, so exact amount and
// reference reach the auto-match threshold.
func TestMatchDefaultWindowCoversCardD30(t *testing.T) {
	rec := record(t, "r1", "129.90", "PED-00228", "", day0)
	cand := candidate(t, "t1", "129.90", "PED-00228", "", day0.Add(30*24*time.Hour))

	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{})
	if len(res.Pairs) != 1 {
		t.Fatalf("30-day card settlement is outside the default window: unmatched=%v", res.Unmatched)
	}
	p := res.Pairs[0]
	if p.Score != 85 || p.Status != PairMatched {
		t.Fatalf("score = %d status = %q, want 85 matched (60+20+5)", p.Score, p.Status)
	}

	narrow := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{Window: 7 * 24 * time.Hour})
	if len(narrow.Pairs) != 0 {
		t.Fatalf("a 7-day window must still refuse a 30-day gap")
	}
}
