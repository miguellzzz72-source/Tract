package reconciliation

import (
	"fmt"
	"math/big"
	"reflect"
	"testing"
	"time"
)

// TestMatchFastAgreesWithFullPath runs both implementations over the cases
// that matter to the index and phase order: reference exact/embedded/contained,
// fee tolerance, conflicting references, duplicates, groups and unpaired rows.
func TestMatchFastAgreesWithFullPath(t *testing.T) {
	records, candidates := fastEquivalenceFixture(t)
	for _, groups := range []bool{false, true} {
		cfg := MatchConfig{
			Tolerance:    money(t, "0.50"),
			ToleranceBps: 400,
			Window:       DefaultWindow,
			AllowGroups:  groups,
		}.withDefaults()
		if !canUseFastMatch(cfg) {
			t.Fatalf("default auto score %d should take the fast path", cfg.AutoScore)
		}
		full := matchFull(records, candidates, cfg)
		fast := matchFast(records, candidates, cfg)
		t.Run(fmt.Sprintf("groups=%v", groups), func(t *testing.T) {
			assertSameMatch(t, full, fast)
		})
	}
}

func assertSameMatch(t *testing.T, full, fast *MatchResult) {
	t.Helper()
	if !reflect.DeepEqual(full.Unmatched, fast.Unmatched) {
		t.Fatalf("unmatched differs: full=%v fast=%v", full.Unmatched, fast.Unmatched)
	}
	if !reflect.DeepEqual(full.Consumed, fast.Consumed) {
		t.Fatalf("consumed differs: full=%d fast=%d", len(full.Consumed), len(fast.Consumed))
	}
	if len(full.Pairs) != len(fast.Pairs) {
		t.Fatalf("pair count differs: full=%d fast=%d", len(full.Pairs), len(fast.Pairs))
	}
	for i := range full.Pairs {
		a, b := full.Pairs[i], fast.Pairs[i]
		same := a.ExternalID == b.ExternalID && reflect.DeepEqual(a.InternalIDs, b.InternalIDs) &&
			a.Score == b.Score && a.Status == b.Status && reflect.DeepEqual(a.Signals, b.Signals) &&
			a.TimeDiff == b.TimeDiff && a.Grouped == b.Grouped && a.AmountDiff.Cmp(b.AmountDiff) == 0 &&
			sameAlternatives(a.Alternatives, b.Alternatives)
		if !same {
			t.Fatalf("pair %d differs:\n full=%+v\n fast=%+v", i, a, b)
		}
	}
}

func sameAlternatives(a, b []Alternative) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].InternalID != b[i].InternalID || a[i].Score != b[i].Score || a[i].TimeDiff != b[i].TimeDiff {
			return false
		}
		if (a[i].AmountDiff == nil) != (b[i].AmountDiff == nil) {
			return false
		}
		if a[i].AmountDiff != nil && a[i].AmountDiff.Cmp(b[i].AmountDiff) != 0 {
			return false
		}
	}
	return true
}

func fastEquivalenceFixture(t *testing.T) ([]*Record, []*Candidate) {
	t.Helper()
	var records []*Record
	var candidates []*Candidate
	add := func(rec *Record, cands ...*Candidate) {
		records = append(records, rec)
		candidates = append(candidates, cands...)
	}
	for i := 0; i < 64; i++ {
		day := day0.Add(time.Duration(i%8) * 24 * time.Hour)
		ref := fmt.Sprintf("PED-%05d", i)
		id := func(prefix string) string { return fmt.Sprintf("%s%03d", prefix, i) }
		switch i % 8 {
		case 0: // exact pair
			add(record(t, id("r"), "100.00", ref, "Pix recebido", day),
				candidate(t, id("s"), "100.00", ref, "Venda pedido", day))
		case 1: // net ledger: fee within 4% + fixed tolerance, same reference
			add(record(t, id("r"), "100.00", ref, "Pix recebido", day),
				candidate(t, id("n"), "97.10", ref, "Venda líquida", day))
			candidates = append(candidates, candidate(t, id("x"), "97.10", fmt.Sprintf("PED-%05d", i+500), "Outro", day))
		case 2: // no reference at all: ambiguous proposal
			add(record(t, id("r"), "77.70", fmt.Sprintf("E12345678%05d", i), "Pix recebido", day),
				candidate(t, id("a"), "77.70", fmt.Sprintf("PED-%05d", i+100), "Venda pedido", day),
				candidate(t, id("b"), "77.70", fmt.Sprintf("PED-%05d", i+200), "Venda pedido", day))
		case 3: // order number embedded in the description
			add(record(t, id("r"), "55.00", fmt.Sprintf("E12345678%05d", i), fmt.Sprintf("Pix recebido - Pedido #%05d", i+300), day),
				candidate(t, id("e"), "55.00", fmt.Sprintf("PED-%05d", i+300), "Venda pedido", day))
		case 4: // order paid in one credit, items booked separately under the same ref
			batch := fmt.Sprintf("PED-%05d", i+700)
			add(record(t, id("r"), "150.00", batch, "Recebimento em lote - Pedido", day),
				candidate(t, id("m1"), "100.00", batch, "Venda pedido item 1", day),
				candidate(t, id("m2"), "50.00", batch, "Venda pedido item 2", day))
		case 5: // reference containment (bank truncation) and a conflicting PED row
			trunc := fmt.Sprintf("DOC-%05d", i)
			add(record(t, id("r"), "81.00", trunc, "Recebimento cliente", day),
				candidate(t, id("c"), "81.00", trunc+"999", "Recebimento cliente", day),
				candidate(t, id("z"), "81.00", fmt.Sprintf("PED-%05d", i+900), "Outro", day))
		case 6: // candidate description number matches the statement reference
			add(record(t, id("r"), "63.50", fmt.Sprintf("PED-%05d", i+400), "Pix recebido", day),
				candidate(t, id("d"), "63.50", "", fmt.Sprintf("Recebimento pedido %05d", i+400), day))
		case 7: // missing statement line, with an orphan candidate of the same price
			add(record(t, id("r"), "44.40", ref, "Pix recebido", day),
				candidate(t, id("o"), "44.40", fmt.Sprintf("PED-%05d", i+800), "Venda pedido", day))
		}
	}
	// Duplicate identical candidates make an auto pair ambiguous in both paths.
	add(record(t, "r_twin", "123.45", "PED-TWIN", "Pix recebido", day0),
		candidate(t, "t_twin_1", "123.45", "PED-TWIN", "Venda pedido", day0),
		candidate(t, "t_twin_2", "123.45", "PED-TWIN", "Venda pedido", day0))
	return records, candidates
}

// TestLookupRefCandidatesMatchesBruteForce checks the reference index returns a
// superset of every candidate for which referenceEvidence is positive, for
// exact, contained, embedded and long references.
func TestLookupRefCandidatesMatchesBruteForce(t *testing.T) {
	longRef := "1234567890" + "1234567890" + "1234567890" + "1234567890" + "1234567890" + "1234567890" + "12345678"
	cands := []*Candidate{
		candidate(t, "c1", "10.00", "PED-00123", "Venda pedido 00123", day0),
		candidate(t, "c2", "10.00", "", "Recebimento pedido 00456", day0),
		candidate(t, "c3", "10.00", "DOC-00123999", "Recebimento cliente", day0),
		candidate(t, "c4", "10.00", "LOTE-0099", "", day0),
		candidate(t, "c5", "10.00", longRef, "longo", day0),
		candidate(t, "c6", "10.00", "outro", "sem número", day0),
		candidate(t, "c7", "10.00", "57", "Venda", day0),
		candidate(t, "c8", "10.00", "PED-0057", "Venda", day0),
		candidate(t, "c9", "10.00", "157", "Venda", day0),
		candidate(t, "c10", "10.00", "", "Pedido nº 1001", day0),
	}
	entries := make([]candEntry, len(cands))
	for i, c := range cands {
		entries[i] = candEntry{c: c, feat: featuresFor(c.Reference, c.Description)}
	}
	b := newFastBucket(entries)
	records := []partyFeatures{
		featuresFor("PED-00123", "Pix recebido"),
		featuresFor("PED-001234", "Pix recebido"),
		featuresFor("E1234567820261101120000000001234", "Pix recebido - Pedido #00123"),
		featuresFor("DOC-00123", "Recebimento"),
		featuresFor("DOC-00123", ""),
		featuresFor("PED-00456", ""),
		featuresFor("12345678901234567890", "x"),
		featuresFor("", "Recebimento pedido 00456"),
		featuresFor("LOTE-0099", ""),
		featuresFor("PED-00456", "Pedido #00456"),
		featuresFor(longRef[:20], ""),
		featuresFor("E99", "PIX PEDIDO 57"),
		featuresFor("1001", "Pix"),
		featuresFor("PED-1001", "Pix"),
		featuresFor("21001", "Pix"),
	}
	seen := make([]int32, len(entries))
	for n, rf := range records {
		hits := b.lookupRefCandidates(rf, seen, int32(n+1), nil)
		got := map[int32]bool{}
		for _, i := range hits {
			if pts, _, _ := referenceEvidence(rf, entries[i].feat); pts > 0 {
				got[i] = true
			}
		}
		want := map[int32]bool{}
		for i := range entries {
			if pts, _, _ := referenceEvidence(rf, entries[i].feat); pts > 0 {
				want[int32(i)] = true
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("record %d (%q/%q): lookup=%v want=%v", n, rf.ref, rf.docRefs, got, want)
		}
	}
}

func TestAmountEvidencePointsMatchesAmountPoints(t *testing.T) {
	bigA, _ := new(big.Int).SetString("10000000000000000000000", 10)
	bigB, _ := new(big.Int).SetString("9999999999999999999000", 10)
	cases := []struct {
		name string
		rec  *big.Int
		cand *big.Int
		tol  *big.Int
		ok   bool
	}{
		{"exact", big.NewInt(10000), big.NewInt(10000), big.NewInt(450), true},
		{"inside", big.NewInt(10000), big.NewInt(9710), big.NewInt(450), true},
		{"negative diff", big.NewInt(9710), big.NewInt(10000), big.NewInt(450), true},
		{"outside", big.NewInt(10000), big.NewInt(9500), big.NewInt(450), false},
		{"zero tolerance exact", big.NewInt(100), big.NewInt(100), big.NewInt(0), true},
		{"zero tolerance gap", big.NewInt(100), big.NewInt(101), big.NewInt(0), false},
		{"big fallback", bigA, bigB, new(big.Int).Sub(bigA, bigB), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pts, abs, bigAbs, ok := amountEvidencePoints(tc.rec, tc.cand, tc.tol)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if !ok {
				return
			}
			diff := new(big.Int).Sub(tc.rec, tc.cand)
			if want := amountPoints(diff, tc.tol); pts != want {
				t.Fatalf("points = %d, want %d", pts, want)
			}
			wantAbs := new(big.Int).Abs(diff)
			if bigAbs != nil {
				if bigAbs.Cmp(wantAbs) != 0 {
					t.Fatalf("big abs = %s, want %s", bigAbs, wantAbs)
				}
			} else if big.NewInt(abs).Cmp(wantAbs) != 0 {
				t.Fatalf("abs = %d, want %s", abs, wantAbs)
			}
		})
	}
}

func TestMatchFastTwinCandidatesAreAmbiguous(t *testing.T) {
	rec := record(t, "r1", "123.45", "PED-TWIN", "Pix recebido", day0)
	cands := []*Candidate{
		candidate(t, "t1", "123.45", "PED-TWIN", "Venda pedido", day0),
		candidate(t, "t2", "123.45", "PED-TWIN", "Venda pedido", day0),
	}
	res := Match([]*Record{rec}, cands, MatchConfig{})
	if len(res.Pairs) != 1 || res.Pairs[0].Status != PairAmbiguous {
		t.Fatalf("pairs = %+v, want one ambiguous pair", res.Pairs)
	}
	detail := signalDetail(res.Pairs[0], SignalAmbiguity)
	if detail != "another free candidate scored 95, within 1 point(s)" {
		t.Fatalf("ambiguity detail = %q", detail)
	}
}

// TestMatchAutoScoreWithoutReferenceUsesFullPath pins the fast-path boundary:
// at or below 81 an exact amount + date + description pair (80 points) can be
// within one point of an auto pair, so the full scorer must decide.
func TestMatchAutoScoreWithoutReferenceUsesFullPath(t *testing.T) {
	for score, wantFast := range map[int]bool{81: false, 82: true, 85: true} {
		cfg := MatchConfig{AutoScore: score}.withDefaults()
		if got := canUseFastMatch(cfg); got != wantFast {
			t.Errorf("canUseFastMatch(auto=%d) = %v, want %v", score, got, wantFast)
		}
	}
	rec := record(t, "r1", "100.00", "", "Recebimento cliente", day0)
	cand := candidate(t, "t1", "100.00", "", "Recebimento cliente", day0)
	res := Match([]*Record{rec}, []*Candidate{cand}, MatchConfig{AutoScore: 80})
	if len(res.Pairs) != 1 || res.Pairs[0].Status != PairMatched || res.Pairs[0].Score != 80 {
		t.Fatalf("auto=80 without reference: pairs=%+v", res.Pairs)
	}
}

// TestStatementFeaturesRejectGenericReferences checks that labels and
// placeholders shared across many rows do not lend one row's identifiers to
// unrelated rows, while a real document reference still does.
func TestStatementFeaturesRejectGenericReferences(t *testing.T) {
	for _, ref := range []string{"PIX", "NA", "0000", "111111"} {
		records := []*Record{
			record(t, "r_sale", "100.00", ref, "Pix recebido - Pedido #00123", day0),
			record(t, "r_fee", "-0.99", ref, "Taxa Pix", day0),
		}
		feats := statementFeatures(records)
		if len(feats[1].docRefs) != 0 {
			t.Fatalf("ref %q: fee inherited identifiers %v", ref, feats[1].docRefs)
		}
	}
	records := []*Record{record(t, "r_sale", "100.00", "PED-00042", "Pix recebido - Pedido #00123", day0)}
	for i := 0; i <= maxSiblingLines; i++ {
		records = append(records, record(t, fmt.Sprintf("r_fee_%d", i), "-0.99", "PED-00042", "Taxa Pix", day0))
	}
	feats := statementFeatures(records)
	for i := 1; i < len(feats); i++ {
		if len(feats[i].docRefs) != 0 {
			t.Fatalf("oversized group row %d inherited identifiers %v", i, feats[i].docRefs)
		}
	}

	valid := statementFeatures([]*Record{
		record(t, "r_sale", "100.00", "PED-00042", "Pix recebido - Pedido #00123", day0),
		record(t, "r_fee", "-0.99", "PED-00042", "Taxa Pix", day0),
	})
	if len(valid[1].docRefs) == 0 {
		t.Fatal("a real document reference stopped sharing identifiers")
	}
}

// TestMatchSharesIdentifiersAcrossSiblingDocumentLines covers the Pix fee
// whose only reference is the sale's E2E id: the order number printed on the
// sale description is shared with its sibling fee line, so the fee matches the
// ledger entry booked under the order reference instead of tying with every
// same-priced fee of the day.
func TestMatchSharesIdentifiersAcrossSiblingDocumentLines(t *testing.T) {
	e2e := "E1234567820261101120000000000123"
	records := []*Record{
		record(t, "r_sale", "100.00", e2e, "Pix recebido - Pedido #00123", day0),
		record(t, "r_fee", "-0.99", e2e, "Taxa Pix", day0),
	}
	candidates := []*Candidate{
		candidate(t, "t_sale", "100.00", "PED-00123", "Venda pedido 00123", day0),
		candidate(t, "t_fee", "-0.99", "PED-00123", "Taxa pedido 00123", day0),
		// Same amount and day under another order: without the inherited
		// order number the fee would be ambiguous against this rival.
		candidate(t, "t_fee_other", "-0.99", "PED-00999", "Taxa pedido 00999", day0),
	}
	cfg := MatchConfig{Tolerance: money(t, "0.50"), ToleranceBps: 400, Window: DefaultWindow}.withDefaults()
	full := matchFull(records, candidates, cfg)
	fast := matchFast(records, candidates, cfg)
	assertSameMatch(t, full, fast)

	byRec := map[string]*Pair{}
	for _, p := range fast.Pairs {
		byRec[p.ExternalID] = p
	}
	fee := byRec["r_fee"]
	if fee == nil {
		t.Fatalf("fee was not paired: pairs=%+v unmatched=%v", fast.Pairs, fast.Unmatched)
	}
	if fee.Status != PairMatched || fee.Score != 87 || len(fee.InternalIDs) != 1 || fee.InternalIDs[0] != "t_fee" {
		t.Fatalf("fee pair = %+v, want matched 87 -> t_fee", fee)
	}
	if detail := signalDetail(fee, SignalReference); detail == "" {
		t.Fatalf("fee pair does not explain the inherited reference: %+v", fee.Signals)
	}
}

// TestMatchAmbiguousListsEveryTiedAlternative checks that an ambiguous pair
// carries every free rival within one point, deterministically ordered, and
// that both match paths agree on the list.
func TestMatchAmbiguousListsEveryTiedAlternative(t *testing.T) {
	records := []*Record{record(t, "r1", "77.70", "E12345678901234567890", "Pix recebido", day0)}
	candidates := []*Candidate{
		candidate(t, "c3", "77.70", "PED-00003", "Venda pedido 3", day0),
		candidate(t, "c1", "77.70", "PED-00001", "Venda pedido 1", day0),
		candidate(t, "c2", "77.70", "PED-00002", "Venda pedido 2", day0),
		// Five days away: date evidence drops by two points, so this one is
		// not tied and must stay out of the alternatives.
		candidate(t, "c4", "77.70", "PED-00004", "Venda pedido 4", day0.Add(5*24*time.Hour)),
	}
	for _, groups := range []bool{false, true} {
		cfg := MatchConfig{
			Tolerance:    money(t, "0.50"),
			ToleranceBps: 400,
			Window:       DefaultWindow,
			AllowGroups:  groups,
		}.withDefaults()
		full := matchFull(records, candidates, cfg)
		fast := matchFast(records, candidates, cfg)
		assertSameMatch(t, full, fast)
		if len(fast.Pairs) != 1 {
			t.Fatalf("groups=%v: pairs = %+v, want one", groups, fast.Pairs)
		}
		p := fast.Pairs[0]
		if p.Status != PairAmbiguous || p.Score != 75 || len(p.InternalIDs) != 1 || p.InternalIDs[0] != "c1" {
			t.Fatalf("groups=%v: pair = %+v, want ambiguous 75 -> c1", groups, p)
		}
		if len(p.Alternatives) != 2 || p.Alternatives[0].InternalID != "c2" || p.Alternatives[1].InternalID != "c3" {
			t.Fatalf("groups=%v: alternatives = %+v, want c2 then c3", groups, p.Alternatives)
		}
		for _, alt := range p.Alternatives {
			if alt.Score != 75 || alt.AmountDiff == nil || alt.AmountDiff.Sign() != 0 || alt.TimeDiff != 0 {
				t.Fatalf("groups=%v: alternative = %+v, want score 75 with exact amount/date", groups, alt)
			}
		}
	}
}

// TestMatchAmbiguousKeepsUntiedRivalsOut verifies a rival more than one point
// below the winner does not turn a review pair into an ambiguous one.
func TestMatchAmbiguousKeepsUntiedRivalsOut(t *testing.T) {
	records := []*Record{record(t, "r1", "77.70", "E12345678901234567890", "Pix recebido", day0)}
	candidates := []*Candidate{
		candidate(t, "c1", "77.70", "PED-00001", "Venda pedido 1", day0),
		candidate(t, "c2", "77.70", "PED-00002", "Venda pedido 2", day0.Add(5*24*time.Hour)),
	}
	cfg := MatchConfig{Tolerance: money(t, "0.50"), ToleranceBps: 400, Window: DefaultWindow, RequireReference: true}.withDefaults()
	full := matchFull(records, candidates, cfg)
	fast := matchFast(records, candidates, cfg)
	assertSameMatch(t, full, fast)
	p := fast.Pairs[0]
	if p.Status != PairReview || len(p.Alternatives) != 0 {
		t.Fatalf("pair = %+v, want non-ambiguous review with no alternatives", p)
	}
}

// TestEmbeddedReferencePrefersExactToken guards the case where a row carries
// its full reference as a description token and a sibling adds a shorter
// contained number: the exact match must still win.
func TestEmbeddedReferencePrefersExactToken(t *testing.T) {
	pts, shorter, longer := embeddedReference([]string{"00123", "ped00123"}, "ped00123")
	if pts != pointsReferenceExact || shorter != "ped00123" || longer != "ped00123" {
		t.Fatalf("embeddedReference = (%d, %q, %q), want exact ped00123", pts, shorter, longer)
	}
	pts, shorter, longer = embeddedReference([]string{"00123"}, "ped00123")
	if pts != pointsReferencePart || shorter != "00123" || longer != "ped00123" {
		t.Fatalf("embeddedReference = (%d, %q, %q), want partial 00123 in ped00123", pts, shorter, longer)
	}
}

// TestStatementFeaturesDoNotGroupEmptyReferences checks two anonymous lines do
// not lend identifiers to each other just because both lack a reference.
func TestStatementFeaturesDoNotGroupEmptyReferences(t *testing.T) {
	records := []*Record{
		record(t, "r_sale", "100.00", "", "Pix recebido - Pedido #00123", day0),
		record(t, "r_fee", "-0.99", "", "Taxa Pix", day0),
	}
	feats := statementFeatures(records)
	if len(feats[1].docRefs) != 0 {
		t.Fatalf("an empty-reference fee inherited identifiers: %v", feats[1].docRefs)
	}

	candidates := []*Candidate{
		candidate(t, "t_sale", "100.00", "PED-00123", "Venda pedido 00123", day0),
		candidate(t, "t_fee", "-0.99", "PED-00123", "Taxa pedido 00123", day0),
	}
	cfg := MatchConfig{Tolerance: money(t, "0.50"), ToleranceBps: 400, Window: DefaultWindow, RequireReference: true}.withDefaults()
	res := matchFast(records, candidates, cfg)
	for _, p := range res.Pairs {
		if p.ExternalID == "r_fee" && (p.Status == PairMatched || p.Score != 75) {
			t.Fatalf("fee = %+v, want the review-only 75 without inherited evidence", p)
		}
	}
}

func TestParseTimeCommonShapes(t *testing.T) {
	want := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	for _, raw := range []string{"02/11/2026", "2026-11-02", "02-11-2026", "20261102"} {
		got, err := ParseTime(raw)
		if err != nil || !got.Equal(want) {
			t.Errorf("ParseTime(%q) = %v, %v; want %v", raw, got, err, want)
		}
	}
	if _, err := ParseTime("31/02/2026"); err == nil {
		t.Fatal("an impossible date must still be rejected")
	}
}
