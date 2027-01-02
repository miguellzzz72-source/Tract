package reconciliation

import (
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func settleRows(rows string, side string) (lines []*Record, entries []*Candidate) {
	var day int
	var cents int64
	for i := 0; len(rows) > 0; i++ {
		n := 0
		_, _ = fmt.Sscanf(rows, "%d:%d", &day, &cents)
		for n < len(rows) && rows[n] != ' ' {
			n++
		}
		rows = rows[min(n+1, len(rows)):]
		at := time.Date(2026, 12, day, 12, 0, 0, 0, time.UTC)
		id := fmt.Sprintf("%s%d", side, i)
		lines = append(lines, &Record{ID: id, Amount: big.NewInt(cents), Precision: 100, Currency: "BRL", OccurredAt: at, Description: "PIX RECEBIDO"})
		entries = append(entries, &Candidate{ID: id, Amount: big.NewInt(cents), Currency: "BRL", OccurredAt: at, Reference: fmt.Sprintf("PED-%d", 7000+i)})
	}
	return lines, entries
}

// Rows are "day:cents". want is how many pairs need nobody.
func TestPairsThatCanOnlyBeWhatTheyAre(t *testing.T) {
	for _, tc := range []struct {
		name, lines, entries string
		want                 int
	}{
		{"one on each side", "5:5778", "5:5778", 1},
		{"it arrives the next day", "6:5778", "5:5778", 1},
		{"a sale of Friday, paid on Monday", "7:5778", "4:5778", 1},
		{"four days are too many", "9:5778", "5:5778", 0},
		{"paid before it was sold", "3:5778", "5:5778", 0},
		{"three of the same price on one day", "5:7990 5:7990 5:7990", "5:7990 5:7990 5:7990", 3},
		{"one of three is missing", "5:7990 5:7990", "5:7990 5:7990 5:7990", 0},
		{"one is paid twice", "5:7990 5:7990", "5:7990", 0},
		{"a missing one does not hold the other days", "5:7990 10:7990", "5:7990 10:7990 10:7990 20:7990", 1},
		{"money out is not money in", "5:-5778", "5:5778", 0},
		{"another amount", "5:5779", "5:5778", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines, _ := settleRows(tc.lines, "l")
			_, entries := settleRows(tc.entries, "e")
			for _, cfg := range []MatchConfig{{}, {AllowGroups: true}} {
				fast, full := Match(lines, entries, cfg), matchFull(lines, entries, cfg)
				matched := 0
				for i, p := range fast.Pairs {
					if p.Status == PairMatched {
						matched++
						assert.Equal(t, SignalOnly, p.Signals[len(p.Signals)-1].Name)
						total := 0
						for _, s := range p.Signals {
							total += s.Points
						}
						assert.Equal(t, p.Score, total, "the signals add up to the score")
					}
					assert.Equal(t, full.Pairs[i].InternalIDs, p.InternalIDs, "both strategies agree")
					assert.Equal(t, full.Pairs[i].Status, p.Status)
				}
				assert.Equal(t, tc.want, matched)
			}
			for _, cfg := range []MatchConfig{{RequireReference: true}, {AutoScore: 90}} {
				for _, p := range Match(lines, entries, cfg).Pairs {
					assert.NotEqual(t, PairMatched, p.Status, "somebody asked for more than that")
				}
			}
		})
	}

	t.Run("a shared name chooses among equals", func(t *testing.T) {
		lines, _ := settleRows("5:7990 5:7990", "l")
		_, entries := settleRows("5:7990 5:7990", "e")
		lines[0].Description, lines[1].Description = "PIX RECEBIDO BRUNO LIMA", "PIX RECEBIDO ANA SOUZA"
		entries[0].Description, entries[1].Description = "Ana Souza", "Bruno Lima"
		for _, p := range Match(lines, entries, MatchConfig{}).Pairs {
			assert.Equal(t, map[string]string{"l0": "e1", "l1": "e0"}[p.ExternalID], p.InternalIDs[0])
		}
	})
	t.Run("two orders are two things, whatever the bank calls its own numbers", func(t *testing.T) {
		for _, tc := range []struct {
			line, lineRef, entry, entryRef string
			want                           string
		}{
			{"PIX PEDIDO 123", "", "Venda", "PED-456", PairReview},
			{"PIX PEDIDO 123", "", "Pedido nº 456", "", PairReview},
			{"PIX PEDIDO 00456", "", "Venda", "PED-456", PairMatched},
			{"PIX RECEBIDO 12345678901", "7000", "Venda pedido 456", "", PairReview},
			{"PIX RECEBIDO 12345678901", "E1234567820261201120000000000517", "Venda pedido 456", "PED-456", PairMatched},
			{"PIX RECEBIDO ANA", "", "Ana", "1001", PairMatched},
		} {
			lines, _ := settleRows("5:5778", "l")
			_, entries := settleRows("5:5778", "e")
			lines[0].Description, lines[0].Reference, entries[0].Description, entries[0].Reference = tc.line, tc.lineRef, tc.entry, tc.entryRef
			assert.Equal(t, tc.want, Match(lines, entries, MatchConfig{}).Pairs[0].Status, tc.line+" / "+tc.entry)
		}
	})
	t.Run("two numbers of the same kind are two things", func(t *testing.T) {
		lines, _ := settleRows("5:5778", "l")
		_, entries := settleRows("5:5778", "e")
		lines[0].Reference = "PED-9999"
		for _, p := range Match(lines, entries, MatchConfig{}).Pairs {
			assert.NotEqual(t, PairMatched, p.Status)
		}
	})
}

// How much work is left for a person when no line has an order number, and how often a pair made
// without one hides something. Two sales in a hundred were never paid, and for every hundred
// there are two payments nobody knows.
func TestPairsWithoutANumberAreRight(t *testing.T) {
	runs := 50
	if testing.Short() {
		runs = 10
	}
	for _, shop := range []struct {
		name   string
		prices []int64
		perDay int
		// At least this share needs nobody, and at most this share of it hides something.
		least, most float64
	}{
		{"any amount", nil, 12, 95, 0.1},
		{"five prices, a small shop", []int64{4990, 7990, 12900, 19900, 24990}, 6, 80, 1},
		{"five prices, a busy shop", []int64{4990, 7990, 12900, 19900, 24990}, 40, 0, 5},
	} {
		sales, accepted, hidden := 0, 0, 0
		for seed := range runs {
			rng := newRand(int64(seed))
			price := func() int64 {
				if shop.prices != nil {
					return shop.prices[rng.Intn(len(shop.prices))]
				}
				return int64(2000 + rng.Intn(60000))
			}
			var lines []*Record
			var entries []*Candidate
			unpaid, unknown := map[string]bool{}, map[string]bool{}
			add := func(id string, day int, cents int64) {
				lines = append(lines, &Record{ID: id, Amount: big.NewInt(cents), Precision: 100, Currency: "BRL", OccurredAt: time.Date(2026, 12, 1+day, 0, 0, 0, 0, time.UTC), Description: "PIX RECEBIDO"})
			}
			for day := range 28 {
				for i := range shop.perDay {
					id, cents := fmt.Sprintf("s%d-%d", day, i), price()
					entries = append(entries, &Candidate{ID: id, Amount: big.NewInt(cents), Currency: "BRL", OccurredAt: time.Date(2026, 12, 1+day, 10, 0, 0, 0, time.UTC)})
					sales++
					if rng.Intn(100) < 2 {
						unpaid[id] = true
						continue
					}
					late := 0
					if rng.Intn(10) == 0 {
						late = 1 + rng.Intn(2)
					}
					add("l"+id, day+late, cents)
				}
			}
			for i := range 28 * shop.perDay / 50 {
				id := fmt.Sprintf("x%d", i)
				unknown[id] = true
				add(id, rng.Intn(28), price())
			}
			for _, p := range Match(lines, entries, MatchConfig{}).Pairs {
				if p.Status != PairMatched {
					continue
				}
				accepted++
				if unpaid[p.InternalIDs[0]] || unknown[p.ExternalID] {
					hidden++
				}
			}
		}
		share, wrong := 100*float64(accepted)/float64(sales), 100*float64(hidden)/float64(max(accepted, 1))
		t.Logf("%s: %.1f%% need nobody, %.2f%% of those hide something", shop.name, share, wrong)
		assert.GreaterOrEqual(t, share, shop.least, shop.name)
		assert.LessOrEqual(t, wrong, shop.most, shop.name)
	}
}
