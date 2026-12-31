package reconciliation

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// matchGroup looks for a set of ledger transactions whose sum explains one
// external record. This is the settlement case: a provider pays out one amount
// that nets several captures.
//
// Smaller groups are tried first and the first hit wins, so the answer is
// deterministic and also the most plausible one: two rows summing to the target
// is far less likely to be a coincidence than four.
// groupPoolEntry is one candidate that may take part in a sum, with the
// reference evidence and time distance precomputed for ordering.
type groupPoolEntry struct {
	e      candEntry
	refPts int
	dist   time.Duration
}

// groupChoice is one candidate sum with the evidence behind it. The search
// builds it without formatting prose; only the winning choice becomes a Pair
// with signals.
type groupChoice struct {
	idx           []int
	sum           *big.Int
	diff          *big.Int
	points        int
	nearest       time.Duration
	refPts        int
	refShorter    string
	allReferenced bool
}

func matchGroup(rec *Record, recFeat partyFeatures, candidates []candEntry, consumed map[string]string, cfg MatchConfig, requireReference bool) *Pair {
	// Bound the pool to the ones near in time; a settlement never nets a
	// capture from another quarter. Start small: callers pass the whole
	// currency bucket, and preallocating its length per record was gigabytes
	// of garbage on a 10k-line close while the pool that survives is tiny.
	pool := make([]groupPoolEntry, 0, 16)
	referenced := 0
	for i := range candidates {
		e := candidates[i]
		if _, taken := consumed[e.c.ID]; taken {
			continue
		}
		dist := absDuration(rec.OccurredAt.Sub(e.c.OccurredAt))
		if cfg.Window > 0 && dist > cfg.Window {
			continue
		}
		refPts, _, _ := referenceEvidence(recFeat, e.feat)
		if requireReference && refPts == 0 {
			continue
		}
		// Same-scheme different references are different documents; adding
		// one to a sum would launder an unrelated row into a payout.
		if refPts == 0 && recFeat.conflicts(e.feat) {
			continue
		}
		if refPts > 0 {
			referenced++
		}
		pool = append(pool, groupPoolEntry{e: e, refPts: refPts, dist: dist})
	}
	if requireReference && referenced < 2 {
		return nil
	}
	// A record that references a document can only be the sum of entries tied
	// to that document: mixing in an unrelated row because it happens to
	// complete the arithmetic is how a coincidence becomes a payout.
	if referenced > 0 {
		filtered := pool[:0]
		for _, p := range pool {
			if p.refPts > 0 {
				filtered = append(filtered, p)
			}
		}
		pool = filtered
	}
	return searchGroupPair(rec, recFeat, pool, cfg)
}

// searchGroupPair sorts and caps a collected candidate pool, searches the
// best sum inside the node budget, and builds the winning pair.
func searchGroupPair(rec *Record, recFeat partyFeatures, pool []groupPoolEntry, cfg MatchConfig) *Pair {
	if len(pool) < 2 {
		return nil
	}
	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].refPts != pool[j].refPts {
			return pool[i].refPts > pool[j].refPts
		}
		if pool[i].dist != pool[j].dist {
			return pool[i].dist < pool[j].dist
		}
		return pool[i].e.c.ID < pool[j].e.c.ID
	})
	if len(pool) > DefaultGroupPool {
		pool = pool[:DefaultGroupPool]
	}

	tol := cfg.toleranceFor(rec.Amount)
	budget := groupNodeBudget
	maxSize := cfg.MaxGroupSize
	if maxSize > len(pool) {
		maxSize = len(pool)
	}
	chosen := make([]int, 0, maxSize)
	var best *groupChoice
	var walk func(start int)
	walk = func(start int) {
		if budget <= 0 {
			return
		}
		budget--
		if len(chosen) >= 2 {
			if c := groupScore(rec, recFeat, pool, chosen, cfg, tol); c != nil {
				if best == nil || betterGroupChoice(c, best) {
					best = c
				}
			}
		}
		if len(chosen) == maxSize {
			return
		}
		for i := start; i < len(pool); i++ {
			if budget <= 0 {
				return
			}
			chosen = append(chosen, i)
			walk(i + 1)
			chosen = chosen[:len(chosen)-1]
		}
	}
	walk(0)
	if best == nil {
		return nil
	}
	return buildGroupPair(rec, pool, best, cfg)
}

// groupScore evaluates one candidate sum without formatting any prose. An
// exact sum beats a within-tolerance partial sum at equal score: omitting a
// small item must not look as good as explaining every item.
func groupScore(rec *Record, recFeat partyFeatures, pool []groupPoolEntry, idx []int, cfg MatchConfig, tol *big.Int) *groupChoice {
	sum := new(big.Int)
	nearest := time.Duration(0)
	refPts := 0
	refShorter := ""
	allReferenced := true
	words := make(map[string]bool, 8)

	for n, i := range idx {
		e := pool[i].e
		sum.Add(sum, e.c.Amount)
		if d := rec.OccurredAt.Sub(e.c.OccurredAt); n == 0 || absDuration(d) < absDuration(nearest) {
			nearest = d
		}
		pts, shorter, _ := referenceEvidence(recFeat, e.feat)
		if pts == 0 {
			allReferenced = false
		} else if refPts == 0 || pts < refPts {
			refPts = pts
			refShorter = shorter
		}
		for w := range e.feat.words {
			words[w] = true
		}
	}

	diff := new(big.Int).Sub(rec.Amount, sum)
	amountPts := amountPoints(diff, tol)
	if amountPts <= 0 {
		return nil
	}
	penalty := groupPenalty * (len(idx) - 1)
	if allReferenced {
		// A member carrying the same document reference is not a coincidence,
		// so the arithmetic-risk penalty does not apply to it.
		penalty = 0
	} else {
		refPts = 0
		refShorter = ""
	}
	points := amountPts + datePoints(nearest, cfg) + descriptionPoints(recFeat.words, words) - penalty + refPts
	if points < cfg.MinScore {
		return nil
	}
	return &groupChoice{
		idx:           append([]int(nil), idx...),
		sum:           sum,
		diff:          diff,
		points:        points,
		nearest:       nearest,
		refPts:        refPts,
		refShorter:    refShorter,
		allReferenced: allReferenced && refPts > 0,
	}
}

// betterGroupChoice orders two sums: an exact sum beats one that only fits the
// tolerance (leaving a small sibling behind must not look as good as closing
// the sum), then more evidence, then a closer sum, then fewer members. Equal
// choices keep the first found, which is deterministic because the pool is
// sorted.
func betterGroupChoice(a, b *groupChoice) bool {
	aExact := a.diff.Sign() == 0
	bExact := b.diff.Sign() == 0
	if aExact != bExact {
		return aExact
	}
	if a.points != b.points {
		return a.points > b.points
	}
	if c := a.diff.CmpAbs(b.diff); c != 0 {
		return c < 0
	}
	return len(a.idx) < len(b.idx)
}

// buildGroupPair writes the named signals behind the winning sum.
func buildGroupPair(rec *Record, pool []groupPoolEntry, choice *groupChoice, cfg MatchConfig) *Pair {
	idx := choice.idx
	ids := make([]string, 0, len(idx))
	var descriptions []string
	for _, i := range idx {
		e := pool[i].e
		ids = append(ids, e.c.ID)
		if e.c.Description != "" {
			descriptions = append(descriptions, e.c.Description)
		}
	}
	signals := make([]Signal, 0, 5)
	points := 0

	if s := amountSignal(rec, choice.diff, cfg, len(idx)); s != nil {
		// Restate the detail as a sum, which is what actually happened.
		s.Detail = fmt.Sprintf("%d transactions sum to %s, matching %s within %s",
			len(idx), FormatAmount(choice.sum, rec.Precision),
			FormatAmount(rec.Amount, rec.Precision),
			FormatAmount(cfg.toleranceFor(rec.Amount), rec.Precision))
		signals = append(signals, *s)
		points += s.Points
	} else {
		return nil
	}

	if choice.allReferenced && choice.refPts > 0 {
		detail := fmt.Sprintf("reference %q is contained in all %d transactions", choice.refShorter, len(idx))
		if choice.refPts == pointsReferenceExact {
			detail = fmt.Sprintf("reference %q matches all %d transactions", choice.refShorter, len(idx))
		}
		signals = append(signals, Signal{Name: SignalReference, Points: choice.refPts, Detail: detail})
		points += choice.refPts
	}
	if s := dateSignal(choice.nearest, cfg); s != nil {
		signals = append(signals, *s)
		points += s.Points
	}
	if s := descriptionSignal(rec.Description, strings.Join(descriptions, " ")); s != nil {
		signals = append(signals, *s)
		points += s.Points
	}

	penalty := 0
	detail := fmt.Sprintf("%d transactions grouped; no penalty because every member carries the reference", len(idx))
	if !choice.allReferenced {
		penalty = groupPenalty * (len(idx) - 1)
		detail = fmt.Sprintf("%d transactions grouped; %d point(s) deducted because a sum of %d is easier to hit by chance",
			len(idx), penalty, len(idx))
	}
	points -= penalty
	signals = append(signals, Signal{
		Name:   SignalGroup,
		Points: -penalty,
		Detail: detail,
	})

	if points < cfg.MinScore {
		return nil
	}
	return &Pair{
		ExternalID:  rec.ID,
		InternalIDs: ids,
		Score:       points,
		Status:      statusFor(points, cfg),
		Signals:     signals,
		AmountDiff:  choice.diff,
		TimeDiff:    choice.nearest,
		Grouped:     true,
	}
}
