package reconciliation

import (
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// How often the causes are right.
//
// Each month is invented with mistakes whose cause is known, among sales that were paid as they
// should and differences that have no explanation. The whole reconciliation runs over it, and the
// answers are compared with what was done to the data. The amounts are drawn like those of a
// shop, and a third of the sales cost a round price, which is where luck fools arithmetic.

type invented struct {
	rng        *rand.Rand
	statement  []*Record
	ledger     []*Record
	truth      map[string]string // external id of a row to its cause; "none" for no cause
	n          int
	start      time.Time
	rateBps    int
	unpaidDays map[int]bool
}

func (m *invented) price() *big.Int {
	cents := int64(math.Exp(m.rng.NormFloat64()*0.9+4.6) * 100)
	cents = min(max(cents, 500), 900_000)
	if m.rng.Intn(3) == 0 {
		cents = (cents/1000 + 1) * 1000
	}
	return big.NewInt(cents)
}

func (m *invented) row(day int, amount *big.Int, ref, text, truth string) *Record {
	m.n++
	r := &Record{ExternalID: fmt.Sprintf("x%05d", m.n), Reference: ref, Description: text, Amount: new(big.Int).Set(amount),
		Precision: 100, Currency: "BRL", OccurredAt: m.start.AddDate(0, 0, day)}
	if truth != "" {
		m.truth[r.ExternalID] = truth
	}
	return r
}

func (m *invented) sale(day int, amount *big.Int, ref, truth string) *Record {
	r := m.row(day, amount, ref, "Venda "+ref, truth)
	m.ledger = append(m.ledger, r)
	return r
}

func (m *invented) line(day int, amount *big.Int, ref, text, truth string) *Record {
	r := m.row(day, amount, ref, text, truth)
	m.statement = append(m.statement, r)
	return r
}

func (m *invented) paid(amount *big.Int) *big.Int {
	if m.rateBps == 0 {
		return amount
	}
	return netOf(amount, m.rateBps)
}

func newRand(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }

func neg(v *big.Int) *big.Int { return new(big.Int).Neg(v) }

// inventMonth makes one month. With a rate, the provider keeps it from every sale.
func inventMonth(seed int64, rateBps int) *invented {
	m := &invented{rng: newRand(seed), truth: map[string]string{}, start: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), rateBps: rateBps}
	rng := m.rng
	lump := 3 + rng.Intn(18)
	for i := range 110 {
		day, ref, amount := rng.Intn(27), fmt.Sprintf("PED-%d-%d", seed, i), m.price()
		if day == lump || day == lump+1 {
			continue
		}
		m.sale(day, amount, ref, "")
		m.line(day+1+rng.Intn(2), m.paid(amount), ref, "PIX "+ref, "")
	}
	// A deposit that pays two whole days.
	total := new(big.Int)
	for i := range 4 + rng.Intn(9) {
		amount := m.price()
		m.sale(lump+i%2, amount, fmt.Sprintf("LOTE-%d-%d", seed, i), CausePaidTogether)
		total.Add(total, m.paid(amount))
	}
	m.line(lump+3, total, "", "REPASSE", CausePaidTogether)
	// A fee, and a refund with the amount of one sale.
	m.line(rng.Intn(28), neg(big.NewInt(int64(900+rng.Intn(6000)))), "", "TARIFA PACOTE DE SERVICOS", CauseFee)
	given := m.price()
	m.sale(5, given, "DEV-"+fmt.Sprint(seed), "")
	m.line(6, m.paid(given), "DEV-"+fmt.Sprint(seed), "PIX", "")
	m.line(12+rng.Intn(10), neg(m.paid(given)), "", "ESTORNO PIX", CauseRefund)
	// Money that came by mistake and went back.
	lost := m.price()
	m.line(8, lost, "", "TED RECEBIDA", CauseReturned)
	m.line(8+rng.Intn(5), neg(lost), "", "TED ENVIADA", CauseReturned)
	// Two digits swapped, and a comma out of place. Nobody wrote the reference.
	for _, mistake := range []string{"swapped", "decimal"} {
		right := m.price()
		for slices.Contains([]int64{0}, new(big.Int).Mod(right, big.NewInt(10)).Int64()) {
			right.Add(right, big.NewInt(int64(1+rng.Intn(8))))
		}
		wrong := new(big.Int).Mul(right, big.NewInt(10))
		if mistake == "swapped" {
			s := []byte(right.String())
			i := rng.Intn(len(s) - 1)
			for range 20 {
				if s[i] != s[i+1] && (i > 0 || s[i+1] != '0') {
					break
				}
				i = rng.Intn(len(s) - 1)
			}
			if s[i] == s[i+1] || (i == 0 && s[1] == '0') {
				continue
			}
			s[i], s[i+1] = s[i+1], s[i]
			wrong.SetString(string(s), 10)
		}
		day := 2 + rng.Intn(20)
		m.sale(day, wrong, "", CauseTyping)
		m.line(day+1, right, "", "PIX RECEBIDO", CauseTyping)
	}
	// One payment for two sales, with the number of the first.
	a, c := m.price(), m.price()
	m.sale(14, a, "DUPLA-"+fmt.Sprint(seed), CausePaidTogether)
	m.sale(14, c, "OUTRA-"+fmt.Sprint(seed), "any")
	m.line(15, new(big.Int).Add(a, c), "DUPLA-"+fmt.Sprint(seed), "PIX", CausePaidTogether)
	// What has no explanation in the files.
	for range 2 {
		m.line(rng.Intn(28), m.price(), "", "PIX RECEBIDO", "none")
	}
	m.line(rng.Intn(28), neg(m.price()), "", "PIX ENVIADO", "none")
	for i := range 3 {
		m.sale(rng.Intn(22), m.price(), fmt.Sprintf("FALTA-%d-%d", seed, i), "none")
	}
	return m
}

type tallied struct{ right, wrong, silent int }

func TestCausesAreRight(t *testing.T) {
	months := 400
	if testing.Short() {
		months = 60
	}
	said := map[string]*tallied{CauseProved: {}, CauseLikely: {}}
	byKind := map[string]*tallied{}
	none := tallied{}
	for seed := range months {
		rate := 0
		if seed%4 == 3 {
			rate = 199 + seed%250
		}
		m := inventMonth(int64(seed), rate)
		report, err := ReconcileLocal(LocalInput{Statement: m.statement, Ledger: m.ledger,
			Options: LocalOptions{Tolerance: big.NewInt(50), ToleranceBps: 0, AllowGroups: false, Now: m.start}})
		require.NoError(t, err)
		for _, c := range report.Cases {
			truth := ""
			for _, r := range c.Statement {
				truth = cmpOr(truth, m.truth[r.ExternalID])
			}
			for _, r := range c.Ledger {
				truth = cmpOr(truth, m.truth[r.ExternalID])
			}
			if truth == "" || truth == "any" {
				continue
			}
			if truth == "none" {
				if len(c.Causes) == 0 || c.Causes[0].Kind == CauseStillToCome {
					none.right++
				} else {
					none.wrong++
					said[c.Causes[0].Certainty].wrong++
				}
				continue
			}
			k := byKind[truth]
			if k == nil {
				k = &tallied{}
				byKind[truth] = k
			}
			switch {
			case len(c.Causes) == 0 || c.Causes[0].Kind == CauseStillToCome:
				k.silent++
			case c.Causes[0].Kind == truth:
				k.right++
				said[c.Causes[0].Certainty].right++
			default:
				k.wrong++
				said[c.Causes[0].Certainty].wrong++
				if k.wrong < 4 {
					t.Logf("month %d: %s read as %s: %s", seed, truth, c.Causes[0].Kind, c.Causes[0].Explanation)
				}
			}
		}
	}
	rate := func(s tallied) float64 { return 100 * float64(s.right) / float64(max(1, s.right+s.wrong)) }
	for _, kind := range []string{CausePaidTogether, CauseFee, CauseRefund, CauseReturned, CauseTyping} {
		s := *byKind[kind]
		t.Logf("%-20s right %5d  wrong %3d  silent %4d  found %.1f%%", kind, s.right, s.wrong, s.silent, 100*float64(s.right)/float64(s.right+s.wrong+s.silent))
	}
	t.Logf("no cause: kept quiet %d, invented one %d (%.1f%% quiet)", none.right, none.wrong, rate(none))
	t.Logf("said proved: %d right, %d wrong, %.2f%%", said[CauseProved].right, said[CauseProved].wrong, rate(*said[CauseProved]))
	t.Logf("said likely: %d right, %d wrong, %.2f%%", said[CauseLikely].right, said[CauseLikely].wrong, rate(*said[CauseLikely]))
	assert.GreaterOrEqual(t, rate(*said[CauseProved]), 99.5, "proved has to mean it")
	assert.GreaterOrEqual(t, rate(*said[CauseLikely]), 85.0)
	assert.GreaterOrEqual(t, rate(none), 95.0, "a cause that is not there is worse than none")
}

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
