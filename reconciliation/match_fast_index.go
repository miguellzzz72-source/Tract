package reconciliation

// The reference index and compact phase-3 edge used by matchFast.

import (
	"math"
	"math/big"
	"sort"
)

type refHit struct {
	e   candEntry
	pts int
}

// fastBucket is one ledger/currency candidate set with a reference index
// beside the amount-sorted entries used for band scans.
type fastBucket struct {
	entries  []candEntry
	byRef    map[string][]int32
	byGram   map[string][]int32
	byDocTok map[string][]int32
	byNumber map[string][]int32
	refLens  []int
	docLens  []int
	longRefs []int32
}

func newFastBucket(entries []candEntry) *fastBucket {
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].c.Amount.Cmp(entries[j].c.Amount) < 0
	})
	b := &fastBucket{
		entries:  entries,
		byRef:    make(map[string][]int32, len(entries)),
		byGram:   make(map[string][]int32, len(entries)*4),
		byDocTok: make(map[string][]int32),
		byNumber: make(map[string][]int32),
	}
	lens := map[int]bool{}
	docLens := map[int]bool{}
	for i := range entries {
		e := &entries[i]
		ref := e.feat.ref
		if ref != "" {
			b.byRef[ref] = append(b.byRef[ref], int32(i))
			if number := trailingNumber(ref); number != "" && len(number) < minFreeNumber {
				b.byNumber[number] = append(b.byNumber[number], int32(i))
			}
			if len(ref) > maxIndexedRefLen {
				b.longRefs = append(b.longRefs, int32(i))
			} else {
				if len(ref) >= 4 {
					lens[len(ref)] = true
				}
				// Every contained reference has all its four-byte windows in
				// the longer reference. Store each window once per candidate.
				for start := 0; start+4 <= len(ref); start++ {
					gram := ref[start : start+4]
					list := b.byGram[gram]
					if len(list) == 0 || list[len(list)-1] != int32(i) {
						b.byGram[gram] = append(list, int32(i))
					}
				}

			}
		}
		for _, tok := range e.feat.docRefs {
			b.byDocTok[tok] = append(b.byDocTok[tok], int32(i))
			docLens[len(tok)] = true
		}
	}
	b.refLens = sortedIntKeys(lens)
	b.docLens = sortedIntKeys(docLens)
	return b
}

func sortedIntKeys(set map[int]bool) []int {
	out := make([]int, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

// lookupRefCandidates returns a superset of the candidates for which
// referenceEvidence(recFeat, candFeat) > 0. It mirrors the three comparisons
// referenceEvidence performs: explicit references (equal or one contained in
// the other), a description number of the record inside the candidate
// reference, and a description number of the candidate inside the record
// reference. Callers verify each hit with referenceEvidence.
func (b *fastBucket) lookupRefCandidates(recFeat partyFeatures, seen []int32, stamp int32, dst []int32) []int32 {
	dst = dst[:0]
	add := func(list []int32) {
		for _, i := range list {
			if seen[i] != stamp {
				seen[i] = stamp
				dst = append(dst, i)
			}
		}
	}
	// The rarest window bounds the candidate set. The caller always
	// verifies full containment before scoring, so false positives are safe.
	contained := func(s string) {
		if len(s) < 4 || len(s) > maxIndexedRefLen {
			return
		}
		best := b.byGram[s[:4]]
		for i := 1; i+4 <= len(s) && len(best) > 0; i++ {
			if list := b.byGram[s[i:i+4]]; len(list) < len(best) {
				best = list
			}
		}
		add(best)
	}
	s := recFeat.ref
	if s != "" {
		add(b.byRef[s])
		// A candidate reference of length L inside the record reference.
		for _, l := range b.refLens {
			if l > len(s) {
				break
			}
			for start := 0; start+l <= len(s); start++ {
				add(b.byRef[s[start:start+l]])
			}
		}
		// The record reference inside a candidate reference.
		if len(s) >= 4 {
			contained(s)
		}
		// A description number of the candidate inside the record reference.
		for _, l := range b.docLens {
			if l > len(s) {
				break
			}
			for start := 0; start+l <= len(s); start++ {
				add(b.byDocTok[s[start:start+l]])
			}
		}
	}
	// A description number of the record inside the candidate reference.
	for _, tok := range recFeat.docRefs {
		if len(tok) < minFreeNumber {
			add(b.byNumber[trailingNumber(tok)])
			continue
		}
		contained(tok)
	}
	if len(b.longRefs) > 0 {
		add(b.longRefs)
	}
	return dst
}

// reviewEdge is one phase-3 candidate pair stored without heap objects. A
// month-sized close produces over a million of these; *Pair + big.Int per edge
// was the remaining GC cost. bigDiff is non-nil only when the difference does
// not fit int64.
type reviewEdge struct {
	recIdx  int32
	score   int16
	cand    *Candidate
	diffAbs int64
	timeAbs int64
	bigDiff *big.Int
}

func subInt64(a, b int64) (int64, bool) {
	d := a - b
	if (b > 0 && d > a) || (b < 0 && d < a) {
		return 0, false
	}
	return d, true
}

// amountEvidencePoints mirrors score's amount gate and amountPoints without
// allocating for the normal int64 case.
func amountEvidencePoints(recAmt, candAmt, tol *big.Int) (points int, abs int64, bigAbs *big.Int, ok bool) {
	const span = pointsAmountExact - pointsAmountTolerance
	if recAmt.IsInt64() && candAmt.IsInt64() && tol.IsInt64() {
		r, c, t := recAmt.Int64(), candAmt.Int64(), tol.Int64()
		if d, fits := subInt64(r, c); fits {
			if d == 0 {
				return pointsAmountExact, 0, nil, true
			}
			ad := d
			if ad < 0 {
				ad = -ad
			}
			if ad > 0 {
				if t <= 0 || ad > t {
					return 0, 0, nil, false
				}
				if t <= math.MaxInt64/span {
					return pointsAmountTolerance + int((t-ad)*span/t), ad, nil, true
				}
			}
		}
	}
	diff := new(big.Int).Sub(recAmt, candAmt)
	absBig := new(big.Int).Abs(diff)
	if absBig.Cmp(tol) > 0 {
		return 0, 0, nil, false
	}
	return amountPoints(diff, tol), 0, absBig, true
}

// reviewEdgeScore scores one pair for phase 3. It returns false when a gate
// rejects the pair or the score is below MinScore.
func reviewEdgeScore(rec *Record, rf, cf partyFeatures, cand *Candidate, cfg MatchConfig, tol *big.Int) (reviewEdge, bool) {
	amtPts, abs, bigAbs, ok := amountEvidencePoints(rec.Amount, cand.Amount, tol)
	if !ok {
		return reviewEdge{}, false
	}
	td := rec.OccurredAt.Sub(cand.OccurredAt)
	if absDuration(td) > cfg.Window {
		return reviewEdge{}, false
	}
	refPts, _, _ := referenceEvidence(rf, cf)
	if refPts == 0 && rf.conflicts(cf) {
		return reviewEdge{}, false
	}
	points := amtPts + refPts + datePoints(td, cfg) + descriptionPoints(rf.words, cf.words)
	if points < cfg.MinScore {
		return reviewEdge{}, false
	}
	return reviewEdge{
		score:   int16(points),
		cand:    cand,
		diffAbs: abs,
		timeAbs: int64(absDuration(td)),
		bigDiff: bigAbs,
	}, true
}

// compareReviewEdges is pairBefore over reviewEdge, returning -1/0/1.
func compareReviewEdges(a, b reviewEdge, records []*Record) int {
	if a.score != b.score {
		if a.score > b.score {
			return -1
		}
		return 1
	}
	if a.bigDiff == nil && b.bigDiff == nil {
		if a.diffAbs != b.diffAbs {
			if a.diffAbs < b.diffAbs {
				return -1
			}
			return 1
		}
	} else {
		ad, bd := a.bigDiff, b.bigDiff
		if ad == nil {
			ad = new(big.Int).SetInt64(a.diffAbs)
		}
		if bd == nil {
			bd = new(big.Int).SetInt64(b.diffAbs)
		}
		if c := ad.Cmp(bd); c != 0 {
			return c
		}
	}
	if a.timeAbs != b.timeAbs {
		if a.timeAbs < b.timeAbs {
			return -1
		}
		return 1
	}
	aid, bid := records[a.recIdx].ID, records[b.recIdx].ID
	if aid != bid {
		if aid < bid {
			return -1
		}
		return 1
	}
	if a.cand.ID < b.cand.ID {
		return -1
	}
	if a.cand.ID > b.cand.ID {
		return 1
	}
	return 0
}

// bestFreeSingle returns the highest-priority free single pair for rec among
// entries sorted by amount. Only used when a reference-backed group exists
// for a record that has no claimed single pair yet.
func bestFreeSingle(rec *Record, rf partyFeatures, entries []candEntry, consumed map[string]string, cfg MatchConfig, tol *big.Int) *Pair {
	var best *Pair
	for _, e := range amountBand(entries, rec.Amount, tol) {
		if _, taken := consumed[e.c.ID]; taken {
			continue
		}
		if p := score(rec, e.c, rf, e.feat, cfg, tol); p != nil {
			if best == nil || pairBefore(p, best) {
				best = p
			}
		}
	}
	return best
}
