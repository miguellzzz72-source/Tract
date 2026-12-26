package reconciliation

// The default matching path.
//
// Scoring every record against every candidate inside the fee tolerance is
// quadratic in a month with repeated price points: at 10,000 orders the band
// holds ~36 million pairs, and allocating a Pair for each one spent most of the
// run in GC. Two facts make the same result reachable without that heap:
//
//  1. With AutoScore above 81, an auto-confirmed pair must carry reference
//     evidence (amount 60 + date 15 + description 5 = 80 at most without it).
//     Reference-positive candidates are few and are found through an index of
//     normalized references and description numbers, not a full band scan.
//  2. Pairs below AutoScore are claimed only after auto pairs and groups have
//     consumed their candidates, so they only need to be scored against the
//     candidates that are still free. After those phases a month-sized close
//     has a few percent of its rows left.
//
// The phase order matches matchFull exactly; the order inside each phase uses
// the same comparator. The full path remains for AutoScore <= 81, where a pair
// without reference evidence can auto-confirm and must compete from the start.

import (
	"fmt"
	"math/big"
	"slices"
	"sort"
	"strings"
)

// maxScoreWithoutReference is the most points a pair can earn without any
// reference evidence: exact amount + full date + shared description.
const maxScoreWithoutReference = pointsAmountExact + pointsDate + pointsDescription

// maxIndexedRefLen bounds substring indexing of one candidate reference.
// Longer references are rare and checked through longRefs, so a pathological
// input cannot grow the index quadratically.
const maxIndexedRefLen = 64

// canUseFastMatch reports whether auto pairs necessarily carry a reference,
// leaving enough margin that a non-reference rival cannot come within one
// point of an auto pair.
func canUseFastMatch(cfg MatchConfig) bool {
	return cfg.AutoScore > maxScoreWithoutReference+ambiguousTolerance
}

// matchFast is the default path. See the file comment for the invariant.
func matchFast(externals []*Record, internals []*Candidate, cfg MatchConfig) *MatchResult {
	result := &MatchResult{Consumed: map[string]string{}}

	// Stable orders, identical to matchFull.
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

	ledgerOf := func(id string) string {
		if v := strings.ToUpper(strings.TrimSpace(id)); v != "" {
			return v
		}
		return DefaultLedgerID
	}
	bucketKey := func(ledgerID, currency string) string {
		return ledgerOf(ledgerID) + "\x00" + strings.ToUpper(strings.TrimSpace(currency))
	}

	rawBuckets := make(map[string][]candEntry)
	candByID := make(map[string]candEntry, len(pool))
	for _, c := range pool {
		key := bucketKey(c.LedgerID, c.Currency)
		e := candEntry{c: c, feat: featuresFor(c.Reference, c.Description)}
		rawBuckets[key] = append(rawBuckets[key], e)
		candByID[c.ID] = e
	}
	buckets := make(map[string]*fastBucket, len(rawBuckets))
	maxBucket := 0
	for key, entries := range rawBuckets {
		b := newFastBucket(entries)
		buckets[key] = b
		if len(entries) > maxBucket {
			maxBucket = len(entries)
		}
	}
	seen := make([]int32, maxBucket)
	var stamp int32
	var hitsBuf []int32

	recFeats := make([]partyFeatures, len(records))
	recKeys := make([]string, len(records))
	refHitsByRec := make([][]refHit, len(records))
	refPairsByRec := make([][]*Pair, len(records))
	var autoAll []*Pair

	// Phase 1: reference-positive pairs. With the default thresholds only
	// these can reach AutoScore, and they are also the only rivals that can
	// come within one point of an auto pair.
	for ri, rec := range records {
		key := bucketKey(rec.LedgerID, rec.Currency)
		recKeys[ri] = key
		rf := featuresFor(rec.Reference, rec.Description)
		recFeats[ri] = rf
		b := buckets[key]
		if b == nil {
			continue
		}
		stamp++
		if stamp == 0 {
			for i := range seen {
				seen[i] = 0
			}
			stamp = 1
		}
		hitsBuf = b.lookupRefCandidates(rf, seen, stamp, hitsBuf)
		if len(hitsBuf) == 0 {
			continue
		}
		tol := cfg.toleranceFor(rec.Amount)
		hits := make([]refHit, 0, len(hitsBuf))
		for _, ci := range hitsBuf {
			e := b.entries[ci]
			pts, _, _ := referenceEvidence(rf, e.feat)
			if pts == 0 {
				continue
			}
			hits = append(hits, refHit{e: e, pts: pts})
			if p := score(rec, e.c, rf, e.feat, cfg, tol); p != nil {
				refPairsByRec[ri] = append(refPairsByRec[ri], p)
				if p.Status == PairMatched {
					autoAll = append(autoAll, p)
				}
			}
		}
		if len(hits) > 0 {
			refHitsByRec[ri] = hits
		}
	}

	assigned := make(map[string]*Pair, len(records))
	claim := func(p *Pair) bool {
		if _, done := assigned[p.ExternalID]; done {
			return false
		}
		if _, taken := result.Consumed[p.InternalIDs[0]]; taken {
			return false
		}
		result.Consumed[p.InternalIDs[0]] = p.ExternalID
		assigned[p.ExternalID] = p
		return true
	}
	sortPairs(autoAll)
	for _, p := range autoAll {
		claim(p)
	}

	// Phase 2: reference-backed groups compete with an assigned pair and with
	// any uncertain single pair the record could still get.
	if cfg.AllowGroups {
		for ri, rec := range records {
			rf := recFeats[ri]
			if rf.ref == "" && len(rf.docRefs) == 0 {
				continue
			}
			cur, done := assigned[rec.ID]
			if done && cur.Status == PairMatched && cur.AmountDiff != nil && cur.AmountDiff.Sign() == 0 {
				continue
			}
			hits := refHitsByRec[ri]
			if len(hits) < 2 {
				continue
			}
			var bestSingle *Pair
			if done {
				bestSingle = cur
				for _, id := range cur.InternalIDs {
					if result.Consumed[id] == rec.ID {
						delete(result.Consumed, id)
					}
				}
			}
			pool := make([]groupPoolEntry, 0, len(hits))
			for _, h := range hits {
				if _, taken := result.Consumed[h.e.c.ID]; taken {
					continue
				}
				dist := absDuration(rec.OccurredAt.Sub(h.e.c.OccurredAt))
				if cfg.Window > 0 && dist > cfg.Window {
					continue
				}
				pool = append(pool, groupPoolEntry{e: h.e, refPts: h.pts, dist: dist})
			}
			g := searchGroupPair(rec, rf, pool, cfg)
			if g == nil {
				if done {
					for _, id := range cur.InternalIDs {
						result.Consumed[id] = rec.ID
					}
				}
				continue
			}
			if !done {
				b := buckets[recKeys[ri]]
				bestSingle = bestFreeSingle(rec, rf, b.entries, result.Consumed, cfg, cfg.toleranceFor(rec.Amount))
			}
			if bestSingle != nil && g.Score <= bestSingle.Score {
				if done {
					for _, id := range cur.InternalIDs {
						result.Consumed[id] = rec.ID
					}
				}
				continue
			}
			for _, id := range g.InternalIDs {
				result.Consumed[id] = rec.ID
			}
			assigned[rec.ID] = g
		}
	}

	// Phase 3: remaining single pairs. Only the records and candidates not
	// claimed above are scored, and only against each other. An unassigned
	// record cannot have a free auto pair left: it would have been claimed in
	// phase 1.
	freeByKey := make(map[string][]candEntry, len(buckets))
	for key, b := range buckets {
		free := make([]candEntry, 0, len(b.entries))
		for _, e := range b.entries {
			if _, taken := result.Consumed[e.c.ID]; !taken {
				free = append(free, e)
			}
		}
		freeByKey[key] = free
	}
	// Size the edge slice from the free bands first: the upper bound is a
	// cheap binary search per remaining record, and it avoids the repeated
	// doubling-and-copying of a million-element slice.
	var lo, hi big.Int
	edgeCap := 0
	for ri, rec := range records {
		if _, done := assigned[rec.ID]; done {
			continue
		}
		entries := freeByKey[recKeys[ri]]
		if len(entries) == 0 {
			continue
		}
		tol := cfg.toleranceFor(rec.Amount)
		lo.Sub(rec.Amount, tol)
		hi.Add(rec.Amount, tol)
		start := sort.Search(len(entries), func(i int) bool {
			return entries[i].c.Amount.Cmp(&lo) >= 0
		})
		end := sort.Search(len(entries), func(i int) bool {
			return entries[i].c.Amount.Cmp(&hi) > 0
		})
		edgeCap += end - start
	}
	reviewEdges := make([]reviewEdge, 0, edgeCap)
	for ri, rec := range records {
		if _, done := assigned[rec.ID]; done {
			continue
		}
		entries := freeByKey[recKeys[ri]]
		if len(entries) == 0 {
			continue
		}
		tol := cfg.toleranceFor(rec.Amount)
		lo.Sub(rec.Amount, tol)
		hi.Add(rec.Amount, tol)
		start := sort.Search(len(entries), func(i int) bool {
			return entries[i].c.Amount.Cmp(&lo) >= 0
		})
		rf := recFeats[ri]
		for i := start; i < len(entries); i++ {
			if entries[i].c.Amount.Cmp(&hi) > 0 {
				break
			}
			e := entries[i]
			if edge, ok := reviewEdgeScore(rec, rf, e.feat, e.c, cfg, tol); ok {
				edge.recIdx = int32(ri)
				reviewEdges = append(reviewEdges, edge)
			}
		}
	}
	slices.SortFunc(reviewEdges, func(a, b reviewEdge) int {
		return compareReviewEdges(a, b, records)
	})
	reviewAssigned := make([]bool, len(records))
	for i := range reviewEdges {
		e := &reviewEdges[i]
		rec := records[e.recIdx]
		if _, done := assigned[rec.ID]; done {
			continue
		}
		if _, taken := result.Consumed[e.cand.ID]; taken {
			continue
		}
		p := &Pair{
			ExternalID:  rec.ID,
			InternalIDs: []string{e.cand.ID},
			Score:       int(e.score),
			Status:      statusFor(int(e.score), cfg),
			AmountDiff:  new(big.Int).Sub(rec.Amount, e.cand.Amount),
			TimeDiff:    rec.OccurredAt.Sub(e.cand.OccurredAt),
		}
		result.Consumed[e.cand.ID] = rec.ID
		assigned[rec.ID] = p
		reviewAssigned[e.recIdx] = true
	}

	// Phase 4: sums with no reference tying them, only for records no single
	// pair explains.
	if cfg.AllowGroups {
		freeAfter := make(map[string][]candEntry, len(buckets))
		for key, b := range buckets {
			free := make([]candEntry, 0, len(b.entries))
			for _, e := range b.entries {
				if _, taken := result.Consumed[e.c.ID]; !taken {
					free = append(free, e)
				}
			}
			freeAfter[key] = free
		}
		for ri, rec := range records {
			if _, done := assigned[rec.ID]; done {
				continue
			}
			g := matchGroup(rec, recFeats[ri], freeAfter[recKeys[ri]], result.Consumed, cfg, false)
			if g == nil {
				continue
			}
			for _, id := range g.InternalIDs {
				result.Consumed[id] = rec.ID
			}
			assigned[rec.ID] = g
		}
	}

	// Highest-scoring free rival for each review-assigned record. The edges are
	// already sorted best-first, so the first free edge for a record is the
	// rival matchFull would report.
	freeRivalScore := make([]int16, len(records))
	for i := range freeRivalScore {
		freeRivalScore[i] = -1
	}
	for i := range reviewEdges {
		e := &reviewEdges[i]
		if !reviewAssigned[e.recIdx] || freeRivalScore[e.recIdx] >= 0 {
			continue
		}
		if _, taken := result.Consumed[e.cand.ID]; taken {
			continue
		}
		freeRivalScore[e.recIdx] = e.score
	}

	markAmbiguous := func(p *Pair, rivalScore int) {
		p.Status = PairAmbiguous
		p.Signals = append(p.Signals, Signal{
			Name:   SignalAmbiguity,
			Points: 0,
			Detail: fmt.Sprintf("another free candidate scored %d, within %d point(s)",
				rivalScore, ambiguousTolerance),
		})
	}

	// Report in canonical order, with the same ambiguity check as matchFull.
	for ri, rec := range records {
		p, ok := assigned[rec.ID]
		if !ok {
			result.Unmatched = append(result.Unmatched, rec.ID)
			continue
		}
		if !p.Grouped {
			if e, found := candByID[p.InternalIDs[0]]; found {
				p.Signals = explainPair(rec, e.c, recFeats[ri], e.feat, cfg, p.AmountDiff, p.TimeDiff)
			}
		}
		if p.Status != PairAmbiguous {
			switch {
			case p.Grouped:
				// Recompute rivals over the final free set; group records are
				// few and the band scan is cheap.
				b := buckets[recKeys[ri]]
				if b != nil {
					tol := cfg.toleranceFor(rec.Amount)
					lo.Sub(rec.Amount, tol)
					hi.Add(rec.Amount, tol)
					entries := b.entries
					start := sort.Search(len(entries), func(i int) bool {
						return entries[i].c.Amount.Cmp(&lo) >= 0
					})
					bestRival := -1
					for i := start; i < len(entries); i++ {
						e := entries[i]
						if e.c.Amount.Cmp(&hi) > 0 {
							break
						}
						if _, taken := result.Consumed[e.c.ID]; taken {
							continue
						}
						rival := score(rec, e.c, recFeats[ri], e.feat, cfg, tol)
						if rival != nil && rival.Score > bestRival {
							bestRival = rival.Score
						}
					}
					if bestRival >= p.Score-ambiguousTolerance {
						markAmbiguous(p, bestRival)
					}
				}
			case reviewAssigned[ri]:
				if rivalScore := int(freeRivalScore[ri]); rivalScore >= p.Score-ambiguousTolerance {
					markAmbiguous(p, rivalScore)
				}
			default:
				// Auto pair: only reference-positive rivals can come within one
				// point (a non-reference pair scores at most 80).
				bestRival := -1
				for _, rival := range refPairsByRec[ri] {
					if rival.InternalIDs[0] == p.InternalIDs[0] {
						continue
					}
					if _, taken := result.Consumed[rival.InternalIDs[0]]; taken {
						continue
					}
					if rival.Score > bestRival {
						bestRival = rival.Score
					}
				}
				if bestRival >= p.Score-ambiguousTolerance {
					markAmbiguous(p, bestRival)
				}
			}
		}
		result.Pairs = append(result.Pairs, p)
	}
	return result
}
