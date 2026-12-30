package reconciliation

import (
	"fmt"
	"math/big"
	"strings"
	"testing"
)

func BenchmarkMatchPipeline(b *testing.B) {
	for _, width := range []int{8, 32} {
		b.Run(fmt.Sprintf("ref%d", width), func(b *testing.B) {
			var records []*Record
			var candidates []*Candidate
			for i := range 1000 {
				id := fmt.Sprintf("%0*x", width, uint64(i+1)*2654435761&0xffffffff)
				amt := big.NewInt(10000)
				records = append(records, &Record{Precision: 100, ID: id, Amount: amt, Reference: id, Currency: "BRL"})
				candidates = append(candidates, &Candidate{ID: id, Amount: amt, Reference: id, Currency: "BRL"})
			}
			b.ReportAllocs()
			for b.Loop() {
				if len(Match(records, candidates, MatchConfig{}).Pairs) != len(records) {
					b.Fatal("lost matches")
				}
			}
		})
	}
}

func TestMatchPartitions(t *testing.T) {
	for _, auto := range []int{75, 95} {
		for _, tc := range []struct {
			left, right, cur, other string
			want                    int
		}{
			{"", DefaultLedgerID, "brl", " BRL ", 1},
			{" ledger ", "LEDGER", "brl", "BRL", 1},
			{"a", "b", "BRL", "BRL", 0},
			{"a", "a", "BRL", "USD", 0},
			{"a\x00b", "a", "c", "b\x00c", 0},
		} {
			r := &Record{Precision: 100, ID: "r", LedgerID: tc.left, Currency: tc.cur, Amount: big.NewInt(100), Reference: "order123"}
			c := &Candidate{ID: "c", LedgerID: tc.right, Currency: tc.other, Amount: big.NewInt(100), Reference: r.Reference}
			got := Match([]*Record{nil, r, {}}, []*Candidate{{}, c, nil}, MatchConfig{AutoScore: auto})
			if len(got.Pairs) != tc.want || len(got.Consumed) != tc.want || len(got.Unmatched) != 1-tc.want {
				t.Errorf("auto=%d %+v got %+v", auto, tc, got)
			}
		}
	}
}

func TestReferenceIndexCoverage(t *testing.T) {
	refs := []string{"abc", "abcd", "zzabcd12345", "12345", "aaaaaaa", "pedido00123", strings.Repeat("xy", 40) + "abcd", ""}
	var entries []candEntry
	for _, s := range refs {
		entries = append(entries, candEntry{c: &Candidate{Amount: big.NewInt(1)}, feat: featuresFor(s, "pedido 12345")})
	}
	bucket := newFastBucket(entries)
	for _, s := range refs {
		f := featuresFor(s, "pedido 00123")
		seen := make([]int32, len(entries))
		for _, i := range bucket.lookupRefCandidates(f, seen, 1, nil) {
			if seen[i] != 1 {
				t.Fatal("unmarked hit")
			}
		}
		for i, e := range entries {
			if pts, _, _ := referenceEvidence(f, e.feat); pts > 0 && seen[i] != 1 {
				t.Fatalf("missed %q against %q", s, e.feat.ref)
			}
		}
	}
}

func TestMatchSiblingScope(t *testing.T) {
	sale := &Record{LedgerID: "a", Currency: "BRL", Reference: "doc123", Description: "pedido 00123"}
	fee := &Record{LedgerID: " A ", Currency: "brl", Reference: "doc123"}
	otherLedger := &Record{LedgerID: "b", Currency: "BRL", Reference: "doc123"}
	otherCurrency := &Record{LedgerID: "a", Currency: "USD", Reference: "doc123"}
	f := statementFeatures([]*Record{sale, fee, otherLedger, otherCurrency})
	if len(f[1].docRefs) == 0 || len(f[2].docRefs) != 0 || len(f[3].docRefs) != 0 {
		t.Fatalf("unexpected sibling evidence: %+v", f)
	}
}

func TestMatchStrategyParityAcrossScopes(t *testing.T) {
	records, candidates := fastEquivalenceFixture(t)
	for i, r := range records {
		r.LedgerID = []string{"", "Sales", "ops"}[i%3]
		if i%5 == 0 {
			r.Currency = "USD"
		}
	}
	for i, c := range candidates {
		c.LedgerID = []string{DefaultLedgerID, " sales ", "OPS"}[i%3]
		if i%5 == 0 {
			c.Currency = "usd"
		}
	}
	originalRecords := append([]*Record(nil), records...)
	originalCandidates := append([]*Candidate(nil), candidates...)
	for _, groups := range []bool{true, false} {
		cfg := MatchConfig{AllowGroups: groups, ToleranceBps: 400, Window: DefaultWindow}.withDefaults()
		want := matchFull(records, candidates, cfg)
		assertSameMatch(t, want, Match(records, candidates, cfg))
		for i, r := range records {
			if originalRecords[i] != r {
				t.Fatal("record order changed")
			}
		}
		for i, c := range candidates {
			if originalCandidates[i] != c {
				t.Fatal("candidate order changed")
			}
		}
	}
}
