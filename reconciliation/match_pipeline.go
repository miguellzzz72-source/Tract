package reconciliation

import (
	"math/big"
	"sort"
	"strings"
)

// candEntry pairs a candidate with its precomputed features inside an
// amount-sorted bucket.
type candEntry struct {
	c    *Candidate
	feat partyFeatures
}

// Use separate fields so even embedded separators cannot alias another scope.
type matchScope struct{ ledger, currency string }

func scopeFor(ledger, currency string) matchScope {
	ledger = strings.TrimSpace(ledger)
	if ledger == "" {
		ledger = DefaultLedgerID
	}
	return matchScope{strings.ToUpper(ledger), strings.ToUpper(strings.TrimSpace(currency))}
}

// Both strategies operate on private slices. Only the fast strategy needs a
// reference index, while the full strategy retains chronological group order.
type matchRun struct {
	records    []*Record
	features   []partyFeatures
	scopes     []matchScope
	buckets    map[matchScope][]candEntry
	candidates map[string]candEntry
	assigned   map[string]*Pair
	result     *MatchResult
}

func prepareMatch(externals []*Record, internals []*Candidate) *matchRun {
	// A stable order for the candidate pool, so tie-breaks do not depend on the
	// order the database happened to return rows in.
	pool := make([]*Candidate, 0, len(internals))
	for _, c := range internals {
		if c != nil && c.Amount != nil {
			pool = append(pool, c)
		}
	}
	sort.SliceStable(pool, func(i, j int) bool {
		if !pool[i].OccurredAt.Equal(pool[j].OccurredAt) {
			return pool[i].OccurredAt.Before(pool[j].OccurredAt)
		}
		return pool[i].ID < pool[j].ID
	})

	// The output order is canonical too, so a client that diffs two runs sees
	// the same sequence.
	records := make([]*Record, 0, len(externals))
	for _, r := range externals {
		if r != nil && r.Amount != nil {
			records = append(records, r)
		}
	}
	sort.SliceStable(records, func(i, j int) bool {
		if !records[i].OccurredAt.Equal(records[j].OccurredAt) {
			return records[i].OccurredAt.Before(records[j].OccurredAt)
		}
		return records[i].ID < records[j].ID
	})
	recFeats := statementFeatures(records)

	run := &matchRun{
		records:    records,
		features:   recFeats,
		scopes:     make([]matchScope, len(records)),
		buckets:    make(map[matchScope][]candEntry),
		candidates: make(map[string]candEntry, len(pool)),
		assigned:   make(map[string]*Pair, len(records)),
		result:     &MatchResult{Consumed: make(map[string]string, len(pool))},
	}
	for i, r := range records {
		run.scopes[i] = scopeFor(r.LedgerID, r.Currency)
	}
	for _, c := range pool {
		key := scopeFor(c.LedgerID, c.Currency)
		e := candEntry{c: c, feat: featuresFor(c.Reference, c.Description)}
		run.buckets[key] = append(run.buckets[key], e)
		run.candidates[c.ID] = e
	}
	return run
}

func (run *matchRun) claim(p *Pair) {
	if _, done := run.assigned[p.ExternalID]; done {
		return
	}
	if _, taken := run.result.Consumed[p.InternalIDs[0]]; taken {
		return
	}
	run.assign(p)
}

// Group searches may replace a single after temporarily releasing its ID.
func (run *matchRun) assign(p *Pair) {
	for _, id := range p.InternalIDs {
		run.result.Consumed[id] = p.ExternalID
	}
	run.assigned[p.ExternalID] = p
}

// Explanations are generated only for winners. The two strategies differ in
// how they find free rivals, but apply the same ambiguity policy.
func (run *matchRun) report(cfg MatchConfig, alternatives func(int, *Pair) []Alternative) *MatchResult {
	for i, r := range run.records {
		p := run.assigned[r.ID]
		if p == nil {
			run.result.Unmatched = append(run.result.Unmatched, r.ID)
			continue
		}
		if !p.Grouped {
			e := run.candidates[p.InternalIDs[0]]
			p.Signals = explainPair(r, e.c, run.features[i], e.feat, cfg, p.AmountDiff, p.TimeDiff)
			if p.only > 0 {
				p.Signals = append(p.Signals, onlySignal(p.only))
			}
		}
		if p.Status != PairAmbiguous {
			if alts := alternatives(i, p); len(alts) > 0 {
				markAmbiguous(p, alts)
			}
		}
		run.result.Pairs = append(run.result.Pairs, p)
	}
	return run.result
}

// amountBand returns an inclusive tolerance window in an amount-sorted bucket.
func amountBand(entries []candEntry, amount, tol *big.Int) []candEntry {
	var lo, hi big.Int
	lo.Sub(amount, tol)
	hi.Add(amount, tol)
	start := sort.Search(len(entries), func(i int) bool { return entries[i].c.Amount.Cmp(&lo) >= 0 })
	end := sort.Search(len(entries), func(i int) bool { return entries[i].c.Amount.Cmp(&hi) > 0 })
	if end <= start {
		return nil
	}
	return entries[start:end]
}
