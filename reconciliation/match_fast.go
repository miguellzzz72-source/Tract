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
	"math/big"
	"slices"
)

// maxScoreWithoutReference is the most points a pair can earn without any
// reference evidence: exact amount + full date + shared description.
const maxScoreWithoutReference = pointsAmountExact + pointsDate + pointsDescription

// maxIndexedRefLen bounds window indexing of one candidate reference.
// Longer references are rare and checked through longRefs, so a pathological
// input cannot generate unbounded index entries.
const maxIndexedRefLen = 64

// canUseFastMatch reports whether auto pairs necessarily carry a reference,
// leaving enough margin that a non-reference rival cannot come within one
// point of an auto pair.
func canUseFastMatch(cfg MatchConfig) bool {
	return cfg.AutoScore > maxScoreWithoutReference+ambiguousTolerance
}

// matchFast is the default path. See the file comment for the invariant.
func matchFast(externals []*Record, internals []*Candidate, cfg MatchConfig) *MatchResult {
	run := prepareMatch(externals, internals)
	records, recFeats, recKeys := run.records, run.features, run.scopes
	assigned, result := run.assigned, run.result
	rawBuckets := run.buckets
	buckets := make(map[matchScope]*fastBucket, len(rawBuckets))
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

	refHitsByRec := make([][]refHit, len(records))
	refPairsByRec := make([][]*Pair, len(records))
	var autoAll []*Pair

	// Phase 1: reference-positive pairs. With the default thresholds only
	// these can reach AutoScore, and they are also the only rivals that can
	// come within one point of an auto pair.
	for ri, rec := range records {
		key := recKeys[ri]
		rf := recFeats[ri]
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
		var hits []refHit
		for _, ci := range hitsBuf {
			e := b.entries[ci]
			pts, _, _ := referenceEvidence(rf, e.feat)
			if pts == 0 {
				continue
			}
			if cfg.AllowGroups {
				hits = append(hits, refHit{e: e, pts: pts})
			}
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

	sortPairs(autoAll)
	for _, p := range autoAll {
		run.claim(p)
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
			run.assign(g)
		}
	}

	// Phase 3: what can only be one pair, and then the remaining single pairs. Only the records and candidates not
	// claimed above are scored, and only against each other. An unassigned
	// record cannot have a free auto pair left: it would have been claimed in
	// phase 1.
	run.settle(cfg)
	freeByKey := run.freeCandidates()
	// Size the edge slice from the free bands first: the upper bound is a
	// cheap binary search per remaining record, and it avoids the repeated
	// doubling-and-copying of a million-element slice.
	type reviewBand struct {
		entries []candEntry
		tol     *big.Int
	}
	bands := make([]reviewBand, len(records))
	edgeCap := 0
	for ri, rec := range records {
		if assigned[rec.ID] != nil {
			continue
		}
		entries := freeByKey[recKeys[ri]]
		if len(entries) == 0 {
			continue
		}
		tol := cfg.toleranceFor(rec.Amount)
		band := amountBand(entries, rec.Amount, tol)
		bands[ri] = reviewBand{band, tol}
		// Bound speculative allocation when most candidates fail later gates.
		edgeCap = min(1<<20, edgeCap+len(band))
	}
	reviewEdges := make([]reviewEdge, 0, edgeCap)
	for ri, band := range bands {
		if len(band.entries) == 0 {
			continue
		}
		rec, tol := records[ri], band.tol
		rf := recFeats[ri]
		for _, e := range band.entries {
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
		run.assign(p)
		reviewAssigned[e.recIdx] = true
	}

	// Phase 4: sums with no reference tying them, only for records no single
	// pair explains.
	if cfg.AllowGroups {
		freeAfter := run.freeCandidates()
		for ri, rec := range records {
			if _, done := assigned[rec.ID]; done {
				continue
			}
			g := matchGroup(rec, recFeats[ri], freeAfter[recKeys[ri]], result.Consumed, cfg, false)
			if g == nil {
				continue
			}
			run.assign(g)
		}
	}

	// Free rivals for each review-assigned record, in the order matchFull
	// reports them. reviewEdges is sorted by pairBefore, so one scan yields
	// every alternative for every record without a second pass.
	rivalAlts := make([][]Alternative, len(records))
	for i := range reviewEdges {
		e := &reviewEdges[i]
		if !reviewAssigned[e.recIdx] {
			continue
		}
		if _, taken := result.Consumed[e.cand.ID]; taken {
			continue
		}
		rec := records[e.recIdx]
		p := assigned[rec.ID]
		if p == nil || int(e.score) < p.Score-ambiguousTolerance {
			continue
		}
		rivalAlts[e.recIdx] = append(rivalAlts[e.recIdx], Alternative{
			InternalID: e.cand.ID,
			Score:      int(e.score),
			AmountDiff: new(big.Int).Sub(rec.Amount, e.cand.Amount),
			TimeDiff:   rec.OccurredAt.Sub(e.cand.OccurredAt),
		})
	}

	return run.report(cfg, func(ri int, p *Pair) []Alternative {
		rec := records[ri]
		switch {
		case p.Grouped:
			// Recompute rivals over the final free set; group records are
			// few and the band scan is cheap.
			b := buckets[recKeys[ri]]
			if b != nil {
				tol := cfg.toleranceFor(rec.Amount)
				var rivals []*Pair
				for _, e := range amountBand(b.entries, rec.Amount, tol) {
					if _, taken := result.Consumed[e.c.ID]; taken {
						continue
					}
					if rival := score(rec, e.c, recFeats[ri], e.feat, cfg, tol); rival != nil {
						rivals = append(rivals, rival)
					}
				}
				sortPairs(rivals)
				return rivalAlternatives(p, rivals, result.Consumed)
			}
			return nil
		case reviewAssigned[ri]:
			return rivalAlts[ri]
		default:
			// Auto pair: only reference-positive rivals can come within one
			// point (a non-reference pair scores at most 80).
			var rivals []*Pair
			for _, rival := range refPairsByRec[ri] {
				if rival.InternalIDs[0] == p.InternalIDs[0] {
					continue
				}
				if _, taken := result.Consumed[rival.InternalIDs[0]]; taken {
					continue
				}
				rivals = append(rivals, rival)
			}
			sortPairs(rivals)
			return rivalAlternatives(p, rivals, result.Consumed)
		}
	})
}

// freeCandidates takes a snapshot in amount order. Keep the original buckets
// intact for the final ambiguity check and skip fully claimed scopes.
func (run *matchRun) freeCandidates() map[matchScope][]candEntry {
	free := make(map[matchScope][]candEntry)
	for key, entries := range run.buckets {
		var available []candEntry
		for i, e := range entries {
			if _, taken := run.result.Consumed[e.c.ID]; taken {
				continue
			}
			if available == nil {
				available = make([]candEntry, 0, len(entries)-i)
			}
			available = append(available, e)
		}
		if len(available) > 0 {
			free[key] = available
		}
	}
	return free
}
