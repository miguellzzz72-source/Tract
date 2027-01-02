package reconciliation

// Pairs that can only be what they are.
//
// A Pix on a bank statement does not carry the order number, so the reference that makes a pair
// certain is missing in most real files. What a person does then is look for the same amount on
// the same day: if there is one on each side, that is the pair. Three of 79.90 on each side are
// three pairs, whichever goes with which, because the money and the day are the same.
//
// It stops being true as soon as the counts differ. Then something is missing or repeated, and
// the rows stay for a person to look at.

import (
	"cmp"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"time"
)

const (
	// settleDays is how late the money may arrive: a card paid on the next working day, a sale
	// of Friday that arrives on Monday.
	settleDays = 3
	// settleSet bounds the rows of one amount that are paired together.
	settleSet = 200
)

type settleKey struct {
	scope  matchScope
	amount string
}

// settleGroup is what nobody has claimed of one amount.
type settleGroup struct {
	lines   []int // of run.records
	entries []candEntry
}

// settle claims the rows of an amount when both sides have the same number of them: first those
// of one day, and then those of days next to each other.
func (run *matchRun) settle(cfg MatchConfig) {
	if cfg.RequireReference || cfg.AutoScore > DefaultAutoScore {
		return
	}
	groups := map[settleKey]*settleGroup{}
	for i, r := range run.records {
		if run.assigned[r.ID] != nil {
			continue
		}
		key := settleKey{run.scopes[i], r.Amount.String()}
		if groups[key] == nil {
			groups[key] = &settleGroup{}
		}
		groups[key].lines = append(groups[key].lines, i)
	}
	for scope, entries := range run.buckets {
		for _, e := range entries {
			if g := groups[settleKey{scope, e.c.Amount.String()}]; g != nil && run.result.Consumed[e.c.ID] == "" {
				g.entries = append(g.entries, e)
			}
		}
	}
	for _, g := range groups {
		if len(g.entries) == 0 || len(g.lines) > settleSet || len(g.entries) > settleSet {
			continue
		}
		slices.SortStableFunc(g.entries, func(a, b candEntry) int {
			return cmp.Or(a.c.OccurredAt.Compare(b.c.OccurredAt), cmp.Compare(a.c.ID, b.c.ID))
		})
		run.settleBy(g, 0, cfg)
		run.settleBy(g, settleDays, cfg)
	}
}

// settleBy splits a group where no row happens for more than gap days, and claims each part that
// has as many lines as entries.
func (run *matchRun) settleBy(g *settleGroup, gap int, cfg MatchConfig) {
	type row struct {
		day   time.Time
		line  int
		entry *candEntry
	}
	var rows []row
	for _, i := range g.lines {
		if run.assigned[run.records[i].ID] == nil {
			rows = append(rows, row{day: dayOf(run.records[i].OccurredAt), line: i})
		}
	}
	for i := range g.entries {
		if e := &g.entries[i]; run.result.Consumed[e.c.ID] == "" {
			rows = append(rows, row{day: dayOf(e.c.OccurredAt), entry: e})
		}
	}
	slices.SortStableFunc(rows, func(a, b row) int { return a.day.Compare(b.day) })
	for from := 0; from < len(rows); {
		to := from + 1
		for to < len(rows) && daysBetween(rows[to-1].day, rows[to].day) <= gap {
			to++
		}
		var lines []int
		var entries []candEntry
		for _, r := range rows[from:to] {
			if r.entry != nil {
				entries = append(entries, *r.entry)
			} else {
				lines = append(lines, r.line)
			}
		}
		if len(lines) == len(entries) && len(lines) > 0 {
			run.settleSet(lines, entries, cfg)
		}
		from = to
	}
}

// settleSet pairs as many lines with as many entries, or none of them.
func (run *matchRun) settleSet(lines []int, entries []candEntry, cfg MatchConfig) {
	exact := new(big.Int)
	var pairs []*Pair
	for _, i := range lines {
		rec := run.records[i]
		for _, e := range entries {
			days := daysBetween(e.c.OccurredAt, rec.OccurredAt)
			if days < -1 || days > settleDays {
				continue
			}
			if saysAnotherOrder(rec.Reference, rec.Description, e.c.Reference, e.c.Description) {
				continue
			}
			if p := score(rec, e.c, run.features[i], e.feat, cfg, exact); p != nil {
				pairs = append(pairs, p)
			}
		}
	}
	// A shared name or number first, and then the order they happened in.
	sortPairs(pairs)
	usedLine, usedEntry, chosen := map[string]bool{}, map[string]bool{}, []*Pair{}
	for _, p := range pairs {
		if !usedLine[p.ExternalID] && !usedEntry[p.InternalIDs[0]] {
			usedLine[p.ExternalID], usedEntry[p.InternalIDs[0]] = true, true
			chosen = append(chosen, p)
		}
	}
	if len(chosen) != len(lines) {
		return
	}
	for _, p := range chosen {
		p.only = len(lines)
		p.Score = min(100, p.Score+pointsReferenceExact)
		p.Status = statusFor(p.Score, cfg)
		run.assign(p)
	}
}

var (
	namedOrder = regexp.MustCompile(`\b(?:pedido|order|venda)\W{0,3}(?:n[o.]{0,2}\W{0,2})?0*(\d+)\b`)
	orderRef   = regexp.MustCompile(`^\W*(?:ped|pedido|ord|order|venda)?\W*0*(\d+)$`)
)

// saysAnotherOrder is true when both rows name an order and it is not the same one. Equal
// amounts on the same day do not make those a pair.
func saysAnotherOrder(refA, textA, refB, textB string) bool {
	orders := func(ref, text string) map[string]bool {
		out := map[string]bool{}
		for _, m := range namedOrder.FindAllStringSubmatch(foldText(text), -1) {
			out[m[1]] = true
		}
		// A bare number may be a document of the bank, so it only answers to a named order.
		if m := orderRef.FindStringSubmatch(foldText(ref)); m != nil && len(m[1]) <= 9 {
			out[m[1]] = true
		}
		return out
	}
	named := func(text string) bool { return namedOrder.MatchString(foldText(text)) }
	if !named(textA) && !named(textB) {
		return false
	}
	a, b := orders(refA, textA), orders(refB, textB)
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for number := range a {
		if b[number] {
			return false
		}
	}
	return true
}

func onlySignal(n int) Signal {
	detail := "the only line and the only entry of this amount in these days"
	if n > 1 {
		detail = fmt.Sprintf("%d lines and %d entries of this amount in these days, one for each", n, n)
	}
	return Signal{Name: SignalOnly, Points: pointsReferenceExact, Detail: detail}
}
