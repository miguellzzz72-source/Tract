package reconciliation

import (
	"strings"
	"testing"
	"time"
)

// TestMatchGroupReferenceBackedOrderAutoMatches covers the order paid in one
// credit and booked as separate items: the statement total is close enough to
// the largest item to look like a fee on a single pair, but every item carries
// the order reference, so the sum is the explanation that reaches matched.
func TestMatchGroupReferenceBackedOrderAutoMatches(t *testing.T) {
	rec := record(t, "r1", "259.80", "PED-00394", "Recebimento em lote - Pedido #00394", day0)
	cands := []*Candidate{
		candidate(t, "t1", "249.90", "PED-00394", "Venda pedido 00394/1", day0),
		candidate(t, "t2", "9.90", "PED-00394", "Venda pedido 00394/2", day0),
	}

	cfg := MatchConfig{AllowGroups: true, Window: 24 * time.Hour, Tolerance: money(t, "0.50"), ToleranceBps: 400}
	res := Match([]*Record{rec}, cands, cfg)
	if len(res.Pairs) != 1 {
		t.Fatalf("expected one grouped pair, got %d (unmatched=%v)", len(res.Pairs), res.Unmatched)
	}
	p := res.Pairs[0]
	if !p.Grouped || len(p.InternalIDs) != 2 {
		t.Fatalf("pair = %+v, want a 2-item group", p)
	}
	if p.Status != PairMatched {
		t.Fatalf("status = %q, want matched (score %d, signals %+v)", p.Status, p.Score, p.Signals)
	}
	if p.Score != 100 {
		t.Fatalf("score = %d, want 100 (60 amount + 20 reference + 15 date + 5 description, no group penalty)", p.Score)
	}
	if detail := signalDetail(p, SignalReference); !strings.Contains(detail, "matches all 2 transactions") {
		t.Fatalf("reference detail = %q, want it to name every grouped transaction", detail)
	}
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

// TestMatchGroupPrefersExactSumOverPartialSubset covers the order with a small
// third item: the two large items alone fit the 4% tolerance, but adding the
// small one that shares the same reference closes the sum exactly.
func TestMatchGroupPrefersExactSumOverPartialSubset(t *testing.T) {
	rec := record(t, "r1", "1437.74", "PED-02229", "Recebimento em lote - Pedido #02229", day0)
	cands := []*Candidate{
		candidate(t, "t1", "1327.94", "PED-02229", "Venda pedido 02229/1", day0),
		candidate(t, "t2", "99.90", "PED-02229", "Venda pedido 02229/2", day0),
		candidate(t, "t3", "9.90", "PED-02229", "Venda pedido 02229/3", day0),
	}

	cfg := MatchConfig{AllowGroups: true, Window: 24 * time.Hour, Tolerance: money(t, "0.50"), ToleranceBps: 400}
	res := Match([]*Record{rec}, cands, cfg)
	if len(res.Pairs) != 1 {
		t.Fatalf("expected one group, got %d (unmatched=%v)", len(res.Pairs), res.Unmatched)
	}
	p := res.Pairs[0]
	if len(p.InternalIDs) != 3 {
		t.Fatalf("internal ids = %v, want all three items (a 2-item subset fits the tolerance)", p.InternalIDs)
	}
	if p.AmountDiff.Sign() != 0 {
		t.Fatalf("amount diff = %s, want an exact sum", p.AmountDiff)
	}
	if p.Status != PairMatched {
		t.Fatalf("status = %q, want matched (score %d)", p.Status, p.Score)
	}
}

// TestMatchGroupDoesNotMixUnreferencedRows checks a record that names a
// document is not completed by an unrelated row just because the arithmetic
// works: only entries tied to the same document can be members.
func TestMatchGroupDoesNotMixUnreferencedRows(t *testing.T) {
	rec := record(t, "r1", "100.00", "PED-00001", "Recebimento em lote", day0)
	cands := []*Candidate{
		candidate(t, "t1", "60.00", "PED-00001", "Venda pedido 00001", day0),
		candidate(t, "t2", "40.00", "", "Outro lançamento", day0),
	}

	res := Match([]*Record{rec}, cands, MatchConfig{AllowGroups: true, Window: 24 * time.Hour})
	if len(res.Pairs) != 0 {
		t.Fatalf("grouped a referenced record with an unreferenced row: %+v", res.Pairs)
	}
	if len(res.Unmatched) != 1 || res.Unmatched[0] != "r1" {
		t.Fatalf("unmatched = %v, want r1 left open", res.Unmatched)
	}
}

// TestMatchGroupMembersAreNotStolenByUncertainSingles checks the phase order:
// an amount-and-date pair with no reference is only a review proposal, and it
// must not consume an item the exact-reference group needs.
func TestMatchGroupMembersAreNotStolenByUncertainSingles(t *testing.T) {
	batch := record(t, "r1", "30.00", "PED-00010", "Recebimento em lote", day0)
	other := record(t, "r2", "20.00", "E1234567820261101120000000001234", "Pix recebido", day0)
	cands := []*Candidate{
		candidate(t, "t1", "20.00", "PED-00010", "Venda pedido 00010/1", day0),
		candidate(t, "t2", "10.00", "PED-00010", "Venda pedido 00010/2", day0),
	}

	res := Match([]*Record{batch, other}, cands, MatchConfig{AllowGroups: true, Window: 24 * time.Hour})
	if len(res.Pairs) != 1 {
		t.Fatalf("expected only the batch group, got %+v (unmatched=%v)", res.Pairs, res.Unmatched)
	}
	p := res.Pairs[0]
	if p.ExternalID != "r1" || !p.Grouped || len(p.InternalIDs) != 2 {
		t.Fatalf("pair = %+v, want r1 grouped over t1 and t2", p)
	}
	if len(res.Unmatched) != 1 || res.Unmatched[0] != "r2" {
		t.Fatalf("unmatched = %v, want r2 without a fabricated single pair", res.Unmatched)
	}
}

func TestGroupReferenceDetailIsPortuguese(t *testing.T) {
	cases := map[string]string{
		`reference "PED-00120" matches all 2 transactions`:                              `referência "PED-00120" confere em todos os 2 lançamentos`,
		`reference "PED-00120" is contained in all 3 transactions`:                      `referência "PED-00120" está contida em todos os 3 lançamentos`,
		`2 transactions grouped; no penalty because every member carries the reference`: `2 lançamentos agrupados; sem desconto porque todos carregam a referência`,
	}
	for in, want := range cases {
		if got := localSignalDetail(Portuguese, Signal{Name: SignalReference, Detail: in}); got != want {
			t.Errorf("localSignalDetail(Portuguese, %q) = %q, want %q", in, got, want)
		}
	}
}
