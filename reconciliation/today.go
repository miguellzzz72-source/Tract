package reconciliation

import (
	"cmp"
	"context"
	"math/big"
	"slices"
	"time"
)

// SampleSourceName is the source the console makes to show a result before there is one. It is
// not money of the account. console/src/sample.js has the same name.
const SampleSourceName = "Exemplo: conta de pagamentos"

// Today is how an account stands, and what changed since a moment: what fits in a notice, and
// what the home screen says first.
type Today struct {
	// Lines and Matched are of the statements reconciled since that moment.
	Lines   int `json:"lines"`
	Matched int `json:"matched"`
	// New are the cases of those statements that are still open.
	New CaseMoney `json:"new"`
	// Open are all the open cases, and Found everything that did not add up: open, or settled by
	// somebody. What somebody said was nothing is not in it, and neither is what came late.
	Open    CaseMoney `json:"open"`
	Found   CaseMoney `json:"found"`
	Settled CaseMoney `json:"settled"`
	// Since is when the first of those statements was reconciled.
	Since *time.Time `json:"since"`
	// Failed are the connected sources whose last fetch failed.
	Failed []string `json:"failed"`
}

// CaseMoney counts cases and adds up their money, the largest currency first.
type CaseMoney struct {
	Cases int     `json:"cases"`
	Money []Money `json:"money"`
}

// Money is an amount as text, in major units.
type Money struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

// Anything reports whether there is something to tell since the last time.
func (t *Today) Anything() bool { return t.Lines > 0 || len(t.Failed) > 0 }

// dayTally adds up the cases of one currency.
type dayTally struct {
	currency  string
	precision int
	cases     [4]int // new, open, found, settled
	money     [4]*big.Int
}

func (t *Today) fill(tallies []dayTally) {
	slices.SortFunc(tallies, func(a, b dayTally) int { return cmp.Or(b.cases[2]-a.cases[2], cmp.Compare(a.currency, b.currency)) })
	for i, into := range []*CaseMoney{&t.New, &t.Open, &t.Found, &t.Settled} {
		into.Money = []Money{}
		for _, c := range tallies {
			into.Cases += c.cases[i]
			if c.cases[i] > 0 && c.money[i].Sign() > 0 {
				into.Money = append(into.Money, Money{FormatAmount(c.money[i], c.precision), c.currency})
			}
		}
	}
	if t.Failed == nil {
		t.Failed = []string{}
	}
}

// Today is the in-memory version of the queries in store_postgres_today.go.
func (m *MemoryStore) Today(_ context.Context, since time.Time) (*Today, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out, byCurrency := &Today{}, map[string]*dayTally{}
	for _, run := range m.standingRuns() {
		if src := m.sources[run.SourceID]; src == nil || src.Name == SampleSourceName {
			continue
		}
		recent := !run.CreatedAt.Before(since)
		if recent {
			out.Lines, out.Matched = out.Lines+run.RecordCount, out.Matched+run.Matched
		}
		if out.Since == nil || run.CreatedAt.Before(*out.Since) {
			at := run.CreatedAt
			out.Since = &at
		}
		for _, c := range m.casesByRun[run.ID] {
			open, found := false, false
			for _, id := range c.Findings {
				e := m.exceptions[id]
				open = open || e != nil && e.Status == ExcOpen
				found = found || e != nil && (e.Status == ExcOpen || e.Status == ExcResolved && (e.ResolvedBy != settledBy || e.ResolvedByKey != ""))
			}
			tally := byCurrency[c.Currency]
			if tally == nil {
				tally = &dayTally{currency: c.Currency, precision: c.Precision, money: [4]*big.Int{new(big.Int), new(big.Int), new(big.Int), new(big.Int)}}
				byCurrency[c.Currency] = tally
			}
			money := new(big.Int).Add(new(big.Int).Abs(c.UnrecordedMinor), new(big.Int).Abs(c.UnconfirmedMinor))
			for i, counts := range []bool{open && recent, open, found, found && !open} {
				if counts {
					tally.cases[i]++
					tally.money[i].Add(tally.money[i], money)
				}
			}
		}
	}
	for _, id := range m.order {
		src := m.sources[id]
		if src == nil || !src.Active || !isPullable(src.Kind) {
			continue
		}
		var last *Ingest
		for _, ingestID := range m.ingOrder {
			if i := m.ingests[ingestID]; i.SourceID == id {
				last = i
			}
		}
		if last != nil && last.Status == IngestFailed && !last.CreatedAt.Before(since) {
			out.Failed = append(out.Failed, src.Name)
		}
	}
	tallies := make([]dayTally, 0, len(byCurrency))
	for _, t := range byCurrency {
		tallies = append(tallies, *t)
	}
	out.fill(tallies)
	return out, nil
}

// standingRuns are the runs that say how things are now: the last of each statement, unless one
// over the whole source came later. The caller holds m.mu.
func (m *MemoryStore) standingRuns() []*Run {
	last, whole := map[[2]string]*Run{}, map[string]*Run{}
	later := func(a, b *Run) bool {
		return b == nil || a.CreatedAt.After(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID > b.ID
	}
	for _, r := range m.runs {
		if r.Status != RunCompleted {
			continue
		}
		if key := [2]string{r.SourceID, r.IngestID}; later(r, last[key]) {
			last[key] = r
		}
		if r.IngestID == "" && later(r, whole[r.SourceID]) {
			whole[r.SourceID] = r
		}
	}
	out := make([]*Run, 0, len(last))
	for _, r := range last {
		if w := whole[r.SourceID]; w == nil || w == r || later(r, w) {
			out = append(out, r)
		}
	}
	return out
}
