package reconciliation

// Matching pairs external records with ledger transactions.
//
// Two design decisions shape everything here.
//
// First, every pair carries an explanation. A reconciler that says "matched"
// and nothing else forces an operator to re-derive the reasoning by hand, which
// is the manual work the product exists to remove. The score is a sum of named
// signals, and each signal quotes the evidence it used.
//
// Second, a ledger transaction is consumed at most once. The existing engine
// takes the first internal transaction that satisfies the rules and never marks
// it as used, so two external rows can pair with the same ledger entry and both
// look matched. That is how a reconciliation reports a clean close on books
// that do not balance.

import (
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"sort"
	"strings"
	"time"
)

// Pair statuses. A pair is a proposal until a human confirms it; the status
// says how much confidence the matcher had, not whether the books were touched.
const (
	// PairMatched means the score cleared AutoScore and no rival came close.
	PairMatched = "matched"
	// PairReview means the score cleared MinScore but not AutoScore.
	PairReview = "review"
	// PairAmbiguous means another candidate scored within one point, so the
	// choice between them is a coin flip the operator should see.
	PairAmbiguous = "ambiguous"
)

// Signal names. They are stable identifiers so a UI can localize them; the
// Detail string is the human-readable evidence.
const (
	SignalReference   = "reference"
	SignalAmount      = "amount"
	SignalDate        = "date"
	SignalDescription = "description"
	SignalGroup       = "group"
	// SignalAmbiguity carries no points; it records that a rival scored within
	// one point. It is its own name so a UI does not render "amount" twice.
	SignalAmbiguity = "ambiguity"
)

// Points awarded by each signal when it fires at full strength. They sum to 100
// so the score reads as a percentage of available evidence.
//
// Amount carries most of the weight because it is the fact the reconciliation
// exists to verify. The tolerance floor is high on purpose: a caller who
// declared "differences up to 2.90 are fees" has already said that a gap inside
// it is not evidence against the pair, so the floor plus proximity in time must
// still reach MinScore. Reference outranks date because a shared document
// number is much harder to hit by accident than a shared day.
const (
	pointsAmountExact     = 60
	pointsAmountTolerance = 50
	pointsReferenceExact  = 20
	pointsReferencePart   = 12
	pointsDate            = 15
	pointsDescription     = 5
	// groupPenalty is subtracted per member beyond the first. Hitting a target
	// by summing N values is easier to do by coincidence the larger N gets.
	groupPenalty = 5
)

// Defaults for a config that leaves a field unset.
const (
	DefaultMinScore  = 60
	DefaultAutoScore = 85
	DefaultMaxGroup  = 4
	DefaultGroupPool = 15
	// DefaultWindow is the date window when the caller declares none.
	//
	// It is 45 days because card credit settles around D+30: a sale on the 5th
	// is only posted by the ledger on the 4th of the next month. It is bounded
	// rather than infinite because "no window" would let a transaction from last
	// year pair with today's record on amount and reference alone, which is the
	// kind of match that hides a real problem. The width matters for scoring
	// too: at D+30 of 45 days the date signal still awards 5 points, so an exact
	// amount and reference reach the auto-match threshold (60+20+5 = 85).
	DefaultWindow      = 45 * 24 * time.Hour
	groupNodeBudget    = 50000
	ambiguousTolerance = 1
)

// Candidate is a ledger-side transaction the matcher may pair with a record.
//
// Amount is in minor units and must share the record's precision; the matcher
// compares integers, never floats.
type Candidate struct {
	ID       string
	Amount   *big.Int
	Currency string
	// LedgerID is the ledger this transaction belongs to. An empty value means
	// an older caller that never declared one; Match treats it as the default
	// ledger so pre-scope integrations keep working.
	LedgerID    string
	OccurredAt  time.Time
	Reference   string
	Description string
}

// MatchConfig bounds the search.
type MatchConfig struct {
	// LedgerID is the ledger the pass is scoped to. A record or candidate that
	// declares a different ledger is never paired, even when amount, currency
	// and date would otherwise make a perfect match. Empty means the seeded
	// default ledger.
	LedgerID string
	// Tolerance is the largest acceptable difference between the external
	// amount and the ledger amount, in minor units. It exists because a
	// settlement nets a fee: 100.00 charged, 97.10 settled, 2.90 of fee.
	// Nil means the amounts must be equal.
	Tolerance *big.Int
	// ToleranceBps is a proportional tolerance in basis points of the record
	// amount (100 bps = 1%): the allowed difference is Tolerance plus this
	// share, rounded up. It models a fee that is a percentage plus a fixed
	// amount (card acquiring is often 3.99% + 0.39) without declaring a
	// tolerance wide enough to swallow unrelated values. Zero disables it.
	ToleranceBps int
	// Window is the largest acceptable distance between the two instants. It
	// gates the pair and scales the date evidence. Zero means DefaultWindow:
	// an unbounded window would let an old transaction pair on amount alone.
	Window time.Duration
	// MinScore is the lowest score that is still worth proposing.
	MinScore int
	// AutoScore is the score that needs no human review.
	AutoScore int
	// AllowGroups lets one external record be satisfied by several ledger
	// transactions, which is how a daily settlement relates to its captures.
	AllowGroups bool
	// MaxGroupSize caps that search. Defaults to DefaultMaxGroup.
	MaxGroupSize int
}

// Signal is one piece of evidence behind a pair.
type Signal struct {
	Name   string `json:"name"`
	Points int    `json:"points"`
	Detail string `json:"detail"`
}

// Alternative is another free ledger candidate that scored within
// ambiguousTolerance of the assigned pair. It is what makes an ambiguous pair
// actionable: the operator can see every option the matcher could not separate
// instead of only being told that a rival exists.
type Alternative struct {
	InternalID string
	Score      int
	// AmountDiff and TimeDiff use the same sign convention as Pair.
	AmountDiff *big.Int
	TimeDiff   time.Duration
}

// Pair is one proposed relationship between an external record and one or more
// ledger transactions.
type Pair struct {
	// ExternalID is the record's internal id, not the provider's.
	ExternalID string
	// InternalIDs holds one id for a simple pair, several for a grouped one.
	InternalIDs []string
	Score       int
	Status      string
	Signals     []Signal
	// Alternatives lists the free single candidates that tied with (or came
	// within ambiguousTolerance of) this pair. It is populated only when the
	// status is ambiguous, ordered best-first like the pair itself.
	Alternatives []Alternative
	// AmountDiff is external minus internal, in minor units. For a group it is
	// the difference against the sum.
	AmountDiff *big.Int
	// TimeDiff is the distance between the external instant and the nearest
	// internal instant, signed external minus internal.
	TimeDiff time.Duration
	// Grouped is true when more than one ledger transaction satisfied the
	// record.
	Grouped bool
}

// MatchResult is the outcome of one matching pass.
type MatchResult struct {
	Pairs []*Pair
	// Unmatched lists the record ids that produced no proposal at all.
	Unmatched []string
	// Consumed maps a ledger transaction id to the record that took it, so a
	// caller can prove no transaction was used twice.
	Consumed map[string]string
}

// Match pairs records with candidates and explains every pair.
//
// The assignment is a global greedy pass, not a per-record one: every possible
// pair is scored first, then the strongest pair anywhere claims its two sides.
// Scoring record by record and consuming as we go would make the outcome depend
// on the order the records arrived in — the first record would take the best
// candidate even when a later record needed it more, and two runs over the same
// data could disagree. A close has to be reproducible months later, so the
// result is a function of the data alone.
func Match(externals []*Record, internals []*Candidate, cfg MatchConfig) *MatchResult {
	cfg = cfg.withDefaults()
	if canUseFastMatch(cfg) {
		return matchFast(externals, internals, cfg)
	}
	return matchFull(externals, internals, cfg)
}

// matchFull scores every candidate pair up front. It is the reference path
// for configurations where a pair without reference evidence can still clear
// the auto score; the default thresholds use matchFast instead.
func matchFull(externals []*Record, internals []*Candidate, cfg MatchConfig) *MatchResult {
	cfg = cfg.withDefaults()

	result := &MatchResult{Consumed: map[string]string{}}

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

	// The candidate pool is bucketed by ledger first, then currency. A source
	// reconciles one ledger: without this gate a transaction from another
	// ledger with the same amount, currency and date would score as a perfect
	// match, and a close could balance by pairing rows that do not belong
	// together. Empty ledger on either side means the default ledger, which
	// keeps callers written before this field existed working unchanged.
	ledgerOf := func(id string) string {
		if v := strings.ToUpper(strings.TrimSpace(id)); v != "" {
			return v
		}
		return DefaultLedgerID
	}
	byCurrency := map[string][]candEntry{}
	byAmount := map[string][]candEntry{}
	candByID := make(map[string]candEntry, len(pool))
	for _, c := range pool {
		currency := strings.ToUpper(strings.TrimSpace(c.Currency))
		key := ledgerOf(c.LedgerID) + "\x00" + currency
		e := candEntry{c: c, feat: featuresFor(c.Reference, c.Description)}
		byCurrency[key] = append(byCurrency[key], e)
		byAmount[key] = append(byAmount[key], e)
		candByID[c.ID] = e
	}
	// Each bucket is ordered by amount so a record only visits the candidates
	// inside its tolerance band. Scoring every record against every candidate
	// in the ledger is quadratic and makes a real month's close unusable.
	for key := range byAmount {
		entries := byAmount[key]
		sort.SliceStable(entries, func(i, j int) bool {
			return entries[i].c.Amount.Cmp(entries[j].c.Amount) < 0
		})
	}

	// Score every combination that passes the gates.
	all := make([]*Pair, 0, len(records)*2)
	var lo, hi big.Int
	for ri, rec := range records {
		currency := strings.ToUpper(strings.TrimSpace(rec.Currency))
		key := ledgerOf(rec.LedgerID) + "\x00" + currency
		entries := byAmount[key]
		if len(entries) == 0 {
			continue
		}
		// A pair is only scored when the amounts are within tolerance and the
		// instants within the window, so the amount band and the window are
		// applied before scoring rather than inside it.
		tol := cfg.toleranceFor(rec.Amount)
		lo.Sub(rec.Amount, tol)
		hi.Add(rec.Amount, tol)
		start := sort.Search(len(entries), func(i int) bool {
			return entries[i].c.Amount.Cmp(&lo) >= 0
		})
		feat := recFeats[ri]
		for i := start; i < len(entries); i++ {
			e := &entries[i]
			if e.c.Amount.Cmp(&hi) > 0 {
				break
			}
			if absDuration(rec.OccurredAt.Sub(e.c.OccurredAt)) > cfg.Window {
				continue
			}
			if p := score(rec, e.c, feat, e.feat, cfg, tol); p != nil {
				all = append(all, p)
			}
		}
	}
	sortPairs(all)

	// Index the scored pairs by record so the ambiguity check below inspects
	// only this record's rivals instead of rescanning every pair for each
	// record, which was the other quadratic loop on a month-sized close.
	byRecord := make(map[string][]*Pair, len(records))
	for _, p := range all {
		byRecord[p.ExternalID] = append(byRecord[p.ExternalID], p)
	}

	// Claim the strongest pairs first; each side can be used once. When groups
	// are allowed, uncertain single pairs wait: an exact reference on every
	// member of a batch is stronger evidence than an amount-and-date guess,
	// and its members must not be stolen before the sum is tried.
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
	for _, p := range all {
		if cfg.AllowGroups && p.Status != PairMatched {
			continue
		}
		claim(p)
	}

	if cfg.AllowGroups {
		// Reference-backed groups compete with an assigned pair and with any
		// uncertain single pair the record could still get. A statement credit
		// for a whole order can look like a near-equal single item inside the
		// fee tolerance; only the sum carries the full reference evidence.
		for ri, rec := range records {
			recFeat := recFeats[ri]
			if recFeat.ref == "" && len(recFeat.docRefs) == 0 {
				continue
			}
			cur, done := assigned[rec.ID]
			if done && cur.Status == PairMatched && cur.AmountDiff != nil && cur.AmountDiff.Sign() == 0 {
				continue
			}
			key := ledgerOf(rec.LedgerID) + "\x00" + strings.ToUpper(strings.TrimSpace(rec.Currency))
			var bestSingle *Pair
			if done {
				bestSingle = cur
				// The current single candidate is part of the hypothesis being
				// tested: let the group search see it.
				for _, id := range cur.InternalIDs {
					if result.Consumed[id] == rec.ID {
						delete(result.Consumed, id)
					}
				}
			} else {
				for _, rival := range byRecord[rec.ID] {
					if _, taken := result.Consumed[rival.InternalIDs[0]]; !taken {
						bestSingle = rival
						break
					}
				}
			}
			g := matchGroup(rec, recFeat, byCurrency[key], result.Consumed, cfg, true)
			if g == nil || (bestSingle != nil && g.Score <= bestSingle.Score) {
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

		// The remaining single pairs are claimed now, best score first, from
		// the candidates the groups did not need.
		for _, p := range all {
			if p.Status == PairMatched {
				continue
			}
			claim(p)
		}

		// Whatever is still unexplained may be a sum with no reference tying
		// it: the original opt-in behaviour, only tried when no single pair
		// passed the minimum score.
		for ri, rec := range records {
			if _, done := assigned[rec.ID]; done {
				continue
			}
			recFeat := recFeats[ri]
			key := ledgerOf(rec.LedgerID) + "\x00" + strings.ToUpper(strings.TrimSpace(rec.Currency))
			g := matchGroup(rec, recFeat, byCurrency[key], result.Consumed, cfg, false)
			if g == nil {
				continue
			}
			for _, id := range g.InternalIDs {
				result.Consumed[id] = rec.ID
			}
			assigned[rec.ID] = g
		}
	}

	// Report in canonical order, flagging the pairs whose runner-up is still
	// available and scored within one point.
	for ri, rec := range records {
		p, ok := assigned[rec.ID]
		if !ok {
			result.Unmatched = append(result.Unmatched, rec.ID)
			continue
		}
		// Signal details are built here, only for the pairs that won. Building
		// the prose explanation for every rival scored during the pass was
		// pure waste: only the assigned pair is ever reported.
		if !p.Grouped {
			if e, found := candByID[p.InternalIDs[0]]; found {
				p.Signals = explainPair(rec, e.c, recFeats[ri], e.feat, cfg, p.AmountDiff, p.TimeDiff)
			}
		}
		if p.Status != PairAmbiguous {
			alts := rivalAlternatives(p, byRecord[rec.ID], result.Consumed)
			if len(alts) > 0 {
				markAmbiguous(p, alts)
			}
		}
		result.Pairs = append(result.Pairs, p)
	}

	return result
}

// rivalAlternatives returns the free single-candidate rivals that scored within
// ambiguousTolerance of p, in the order rivals are already sorted (best first).
// The scan stops as soon as the score drops below the threshold, which is safe
// because callers pass a slice ordered by pairBefore.
func rivalAlternatives(p *Pair, rivals []*Pair, consumed map[string]string) []Alternative {
	var alts []Alternative
	for _, rival := range rivals {
		if rival.Score < p.Score-ambiguousTolerance {
			break
		}
		if rival.InternalIDs[0] == p.InternalIDs[0] {
			continue
		}
		if _, taken := consumed[rival.InternalIDs[0]]; taken {
			continue
		}
		alts = append(alts, Alternative{
			InternalID: rival.InternalIDs[0],
			Score:      rival.Score,
			AmountDiff: new(big.Int).Set(rival.AmountDiff),
			TimeDiff:   rival.TimeDiff,
		})
	}
	return alts
}

// markAmbiguous turns p into an ambiguous proposal carrying every tied rival.
func markAmbiguous(p *Pair, alts []Alternative) {
	p.Status = PairAmbiguous
	p.Alternatives = alts
	p.Signals = append(p.Signals, Signal{
		Name:   SignalAmbiguity,
		Points: 0,
		Detail: fmt.Sprintf("another free candidate scored %d, within %d point(s)",
			alts[0].Score, ambiguousTolerance),
	})
}

// withDefaults fills in the zero values.
func (c MatchConfig) withDefaults() MatchConfig {
	if strings.TrimSpace(c.LedgerID) == "" {
		c.LedgerID = DefaultLedgerID
	}
	if c.MinScore == 0 {
		c.MinScore = DefaultMinScore
	}
	if c.AutoScore == 0 {
		c.AutoScore = DefaultAutoScore
	}
	if c.MaxGroupSize <= 0 {
		c.MaxGroupSize = DefaultMaxGroup
	}
	if c.Window <= 0 {
		c.Window = DefaultWindow
	}
	// An auto threshold below the minimum would mean nothing needs review.
	if c.AutoScore < c.MinScore {
		c.AutoScore = c.MinScore
	}
	if c.Tolerance == nil {
		c.Tolerance = new(big.Int)
	}
	if c.Tolerance.Sign() < 0 {
		c.Tolerance = new(big.Int).Abs(c.Tolerance)
	}
	if c.ToleranceBps < 0 {
		c.ToleranceBps = -c.ToleranceBps
	}
	if c.ToleranceBps > 10000 {
		c.ToleranceBps = 10000
	}
	return c
}

// toleranceFor is the difference allowed for one record: the declared absolute
// tolerance plus ToleranceBps of the record's amount, rounded up so a fee
// computed with rounding never exceeds the bound by one cent. The record's
// magnitude is used because fees and refunds are negative statement lines.
func (c MatchConfig) toleranceFor(amount *big.Int) *big.Int {
	if c.ToleranceBps <= 0 || amount == nil {
		return c.Tolerance
	}
	abs := new(big.Int).Abs(amount)
	prop := abs.Mul(abs, big.NewInt(int64(c.ToleranceBps)))
	prop.Add(prop, big.NewInt(9999))
	prop.Quo(prop, big.NewInt(10000))
	return prop.Add(prop, c.Tolerance)
}

// partyFeatures caches the normalized reference and description tokens of a
// row so scoring it against many counterparts does not re-parse the same text
// for every pair.
type partyFeatures struct {
	ref string
	// scheme is the leading alphabetic prefix of ref ("ped" for "PED-001"),
	// precomputed here because the reference conflict gate runs per pair.
	scheme string
	words  map[string]bool
	// docRefs holds identifier-like numbers found in the description (order
	// numbers, invoice ids) that can be matched against the other side's
	// reference when the reference fields use different namespaces.
	docRefs []string
}

// featuresFor precomputes the comparable text of one row.
func featuresFor(reference, description string) partyFeatures {
	ref := normalizeToken(reference)
	return partyFeatures{
		ref:     ref,
		scheme:  referenceScheme(ref),
		words:   tokens(description),
		docRefs: descriptionRefTokens(description),
	}
}

// conflicts reports two references of the same document kind ("ped") with
// different numbers. Schemes differ (an E2E id against an order id), which is
// not a conflict.
func (p partyFeatures) conflicts(q partyFeatures) bool {
	return p.scheme != "" && p.scheme == q.scheme
}

// maxSiblingLines bounds how many statement rows may share a reference before
// inheritance stops. A document such as a sale and its fee has a handful of
// rows (even an installment plan stays well under two dozen); a placeholder
// repeated across the whole file is a label, not a document.
const maxSiblingLines = 24

// shareableDocumentRef rejects references that are too short, carry no digit
// or repeat a single character: "PIX", "N/A", "0000" and the like are labels
// or placeholders, and grouping them would lend one row's identifiers to
// unrelated rows.
func shareableDocumentRef(ref string) bool {
	if len(ref) < 3 {
		return false
	}
	hasDigit := false
	allSame := true
	for i := 0; i < len(ref); i++ {
		if ref[i] >= '0' && ref[i] <= '9' {
			hasDigit = true
		}
		if i > 0 && ref[i] != ref[0] {
			allSame = false
		}
	}
	return hasDigit && !allSame
}

// statementFeatures computes the features of the statement side, sharing
// identifier-like numbers between sibling rows that carry the same document
// reference. A fee line often repeats the sale's E2E/transaction id and says
// only "Taxa Pix", while the order number appears on the sale line; the ledger
// books both under the order reference. Without the sibling's identifier the
// fee can only match by amount and date and gets lost among same-priced fees.
// Empty and generic references are never grouped, and every inherited token
// still has to pass the normal reference/amount/window gates.
func statementFeatures(records []*Record) []partyFeatures {
	feats := make([]partyFeatures, len(records))
	byRef := make(map[string][]int)
	for i, rec := range records {
		feats[i] = featuresFor(rec.Reference, rec.Description)
		if !shareableDocumentRef(feats[i].ref) {
			continue
		}
		byRef[feats[i].ref] = append(byRef[feats[i].ref], i)
	}
	for _, idxs := range byRef {
		if len(idxs) < 2 || len(idxs) > maxSiblingLines {
			continue
		}
		union := make(map[string]bool)
		for _, i := range idxs {
			for _, tok := range feats[i].docRefs {
				union[tok] = true
			}
		}
		if len(union) == 0 {
			continue
		}
		merged := make([]string, 0, len(union))
		for tok := range union {
			merged = append(merged, tok)
		}
		sort.Strings(merged)
		for _, i := range idxs {
			feats[i].docRefs = merged
		}
	}
	return feats
}

// candEntry pairs a candidate with its precomputed features inside an
// amount-sorted bucket.
type candEntry struct {
	c    *Candidate
	feat partyFeatures
}

// score evaluates one record against one candidate, returning nil when a gate
// rejects the pair outright. The features are the normalized text of each side;
// the gates are repeated here because the amount band in Match is only an
// index filter and the window check is shared with direct callers.
//
// It returns only the numeric evidence. The human-readable signals are built
// by explainPair once a pair has won its record, which keeps the hot scoring
// loop free of formatting work for the many rivals that are never reported.
func score(rec *Record, cand *Candidate, recFeat, candFeat partyFeatures, cfg MatchConfig, tol *big.Int) *Pair {
	var diff big.Int
	diff.Sub(rec.Amount, cand.Amount)
	if diff.CmpAbs(tol) > 0 {
		return nil
	}

	timeDiff := rec.OccurredAt.Sub(cand.OccurredAt)
	if absDuration(timeDiff) > cfg.Window {
		return nil
	}

	refPoints, _, _ := referenceEvidence(recFeat, candFeat)
	// Two rows that carry the same kind of document id with different numbers
	// are different transactions. Amount and date alone must not pair them, or
	// a missing entry gets hidden behind an unrelated orphan of the same price.
	if refPoints == 0 && recFeat.conflicts(candFeat) {
		return nil
	}

	points := amountPoints(&diff, tol) +
		refPoints +
		datePoints(timeDiff, cfg) +
		descriptionPoints(recFeat.words, candFeat.words)

	if points < cfg.MinScore {
		return nil
	}
	return &Pair{
		ExternalID:  rec.ID,
		InternalIDs: []string{cand.ID},
		Score:       points,
		Status:      statusFor(points, cfg),
		AmountDiff:  new(big.Int).Set(&diff),
		TimeDiff:    timeDiff,
	}
}

// explainPair builds the named signals behind an assigned pair, in the same
// order and with the same wording the scoring pass always used.
func explainPair(rec *Record, cand *Candidate, recFeat, candFeat partyFeatures, cfg MatchConfig, diff *big.Int, timeDiff time.Duration) []Signal {
	signals := make([]Signal, 0, 4)
	if s := amountSignal(rec, diff, cfg, 1); s != nil {
		signals = append(signals, *s)
	}
	if s := referenceSignal(rec, recFeat, candFeat); s != nil {
		signals = append(signals, *s)
	}
	if s := dateSignal(timeDiff, cfg); s != nil {
		signals = append(signals, *s)
	}
	if s := descriptionSignalTokens(recFeat.words, candFeat.words); s != nil {
		signals = append(signals, *s)
	}
	return signals
}

// amountPoints is the point value amountSignal would award for this
// difference: exact match, or a linear decay from full tolerance points down
// to the floor. The common case is integer math with no allocation; the
// 10-point span fits trivially and the exact integer quotient avoids the
// float64 truncation that can lose a point on an exact fraction.
func amountPoints(diff, tolerance *big.Int) int {
	if diff.Sign() == 0 {
		return pointsAmountExact
	}
	if tolerance.Sign() == 0 {
		return 0
	}
	const span = pointsAmountExact - pointsAmountTolerance
	if diff.IsInt64() && tolerance.IsInt64() {
		d, t := diff.Int64(), tolerance.Int64()
		if d != math.MinInt64 && t > 0 && t <= math.MaxInt64/span {
			if d < 0 {
				d = -d
			}
			if d > t {
				return 0
			}
			return pointsAmountTolerance + int((t-d)*span/t)
		}
	}
	abs := new(big.Int).Abs(diff)
	if abs.Cmp(tolerance) > 0 {
		return 0
	}
	remaining := new(big.Int).Sub(tolerance, abs)
	extra := new(big.Int).Mul(remaining, big.NewInt(span))
	extra.Quo(extra, tolerance)
	return pointsAmountTolerance + int(extra.Int64())
}

// referenceEvidence scores the evidence that ties two rows to the same
// document. It compares the explicit references first and, when those do not
// line up, falls back to identifier-like numbers embedded in the descriptions:
// a PSP often writes "Pedido #00524" in the statement's description while the
// ledger keeps "PED-00524", and the statement reference is an E2E id that can
// never match. shorter and longer describe the winning comparison for the
// signal detail.
func referenceEvidence(recFeat, candFeat partyFeatures) (points int, shorter, longer string) {
	if pts, s, l := directReference(recFeat.ref, candFeat.ref); pts > 0 {
		return pts, s, l
	}
	if pts, s, l := embeddedReference(recFeat.docRefs, candFeat.ref); pts > 0 {
		return pts, s, l
	}
	if pts, s, l := embeddedReference(candFeat.docRefs, recFeat.ref); pts > 0 {
		return pts, s, l
	}
	return 0, "", ""
}

// directReference scores two normalized references: exact beats containment.
func directReference(left, right string) (int, string, string) {
	if left == "" || right == "" {
		return 0, "", ""
	}
	if left == right {
		return pointsReferenceExact, left, left
	}
	shorter, longer := left, right
	if len(shorter) > len(longer) {
		shorter, longer = longer, shorter
	}
	if len(shorter) >= 4 && strings.Contains(longer, shorter) {
		return pointsReferencePart, shorter, longer
	}
	return 0, "", ""
}

// embeddedReference matches an identifier-like token from one side's
// description against the other side's reference. The token must cover at
// least half of the reference so a short order number cannot accidentally
// match a long end-to-end id that happens to contain the same digits.
func embeddedReference(tokens []string, otherRef string) (int, string, string) {
	if otherRef == "" {
		return 0, "", ""
	}
	partial := false
	var shorter, longer string
	for _, token := range tokens {
		if len(token)*2 < len(otherRef) {
			continue
		}
		if token == otherRef {
			return pointsReferenceExact, token, token
		}
		if !partial && strings.Contains(otherRef, token) {
			// Keep scanning: an exact token later in the list is worth more
			// than a containment hit, as when a sibling line adds a shorter
			// number to a description that already carried the full reference.
			partial = true
			shorter, longer = token, otherRef
		}
	}
	if partial {
		return pointsReferencePart, shorter, longer
	}
	return 0, "", ""
}

// referenceScheme returns the leading alphabetic prefix of a normalized
// reference, e.g. "ped" for "ped00524". Pure numeric references have no scheme
// because the numeric spaces of two systems can overlap without meaning the
// same document.
func referenceScheme(ref string) string {
	for i := 0; i < len(ref); i++ {
		if ref[i] < 'a' || ref[i] > 'z' {
			return ref[:i]
		}
	}
	return ref
}

// datePoints scales the date evidence by proximity within the window.
//
// Integer arithmetic keeps exact fractions exact: 72h of a 45-day window is
// 14/15 of the window and must award 14 points, while float64 computes
// 13.999999999999998 and truncates a point away. The 128-bit intermediate
// keeps a multi-year window times pointsDate from overflowing int64.
func datePoints(diff time.Duration, cfg MatchConfig) int {
	abs := absDuration(diff)
	if cfg.Window <= 0 || abs > cfg.Window {
		return 0
	}
	hi, lo := bits.Mul64(uint64(pointsDate), uint64(cfg.Window-abs))
	pts, _ := bits.Div64(hi, lo, uint64(cfg.Window))
	return int(pts)
}

// descriptionPoints scores shared description words without building the
// display string.
func descriptionPoints(left, right map[string]bool) int {
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	if len(left) > len(right) {
		left, right = right, left
	}
	shared := 0
	for token := range left {
		if right[token] {
			shared++
		}
	}
	if shared == 0 {
		return 0
	}
	pts := int(float64(pointsDescription) * (float64(shared) / float64(len(left))))
	if pts <= 0 {
		return 0
	}
	return pts
}

// amountSignal scores the money. An exact match is the strongest single fact
// about two rows; a difference inside the tolerance is a fee, and the score
// scales down as the difference grows so a 1-cent fee outranks a 3-real one.
func amountSignal(rec *Record, diff *big.Int, cfg MatchConfig, members int) *Signal {
	if diff.Sign() == 0 {
		return &Signal{
			Name:   SignalAmount,
			Points: pointsAmountExact,
			Detail: fmt.Sprintf("amount %s matches exactly",
				FormatAmount(rec.Amount, rec.Precision)),
		}
	}
	tol := cfg.toleranceFor(rec.Amount)
	pts := amountPoints(diff, tol)
	if pts <= 0 {
		return nil
	}
	abs := new(big.Int).Abs(diff)
	return &Signal{
		Name:   SignalAmount,
		Points: pts,
		Detail: fmt.Sprintf("amount differs by %s, within the %s tolerance",
			FormatAmount(abs, rec.Precision),
			FormatAmount(tol, rec.Precision)),
	}
}

// referenceSignal scores the document reference. Banks truncate references, so
// a containment match counts for less than an exact one rather than not at all.
// Both sides arrive normalized from partyFeatures.
func referenceSignal(rec *Record, recFeat, candFeat partyFeatures) *Signal {
	pts, shorter, longer := referenceEvidence(recFeat, candFeat)
	switch pts {
	case pointsReferenceExact:
		label := rec.Reference
		if shorter != recFeat.ref {
			// The match came from a number in the description, not from the
			// record's reference field; quote what actually matched.
			label = shorter
		}
		return &Signal{
			Name:   SignalReference,
			Points: pts,
			Detail: fmt.Sprintf("reference %q matches", label),
		}
	case pointsReferencePart:
		return &Signal{
			Name:   SignalReference,
			Points: pts,
			Detail: fmt.Sprintf("reference %q is contained in %q", shorter, longer),
		}
	}
	return nil
}

// dateSignal scores how close the two instants are, as a fraction of the window.
//
// The window is always positive by the time this runs: withDefaults installs
// DefaultWindow when the caller declares none, so the same number gates the pair
// and scales the evidence. Two different numbers would mean a pair could pass the
// gate while scoring as if it were ancient.
func dateSignal(diff time.Duration, cfg MatchConfig) *Signal {
	pts := datePoints(diff, cfg)
	if pts <= 0 {
		return nil
	}
	return &Signal{
		Name:   SignalDate,
		Points: pts,
		Detail: fmt.Sprintf("%s apart", humanDuration(absDuration(diff))),
	}
}

// descriptionSignal scores shared words. It is the weakest signal on purpose:
// two unrelated Pix transfers both say "pix recebido".
func descriptionSignal(external, internal string) *Signal {
	return descriptionSignalTokens(tokens(external), tokens(internal))
}

// descriptionSignalTokens is descriptionSignal over precomputed token sets.
func descriptionSignalTokens(left, right map[string]bool) *Signal {
	pts := descriptionPoints(left, right)
	if pts <= 0 {
		return nil
	}
	small, other := left, right
	if len(small) > len(other) {
		small, other = other, small
	}
	shared := make([]string, 0, len(small))
	for token := range small {
		if other[token] {
			shared = append(shared, token)
		}
	}
	sort.Strings(shared)
	return &Signal{
		Name:   SignalDescription,
		Points: pts,
		Detail: fmt.Sprintf("shares %s", strings.Join(shared, ", ")),
	}
}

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

// statusFor turns a score into a review decision.
func statusFor(points int, cfg MatchConfig) string {
	if points >= cfg.AutoScore {
		return PairMatched
	}
	return PairReview
}

// pairBefore is the total order used to claim pairs. The final tie-break is
// the external id, so two records that explain a candidate equally well always
// resolve the same way.
func pairBefore(a, b *Pair) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	if c := a.AmountDiff.CmpAbs(b.AmountDiff); c != 0 {
		return c < 0
	}
	ai := absDuration(a.TimeDiff)
	aj := absDuration(b.TimeDiff)
	if ai != aj {
		return ai < aj
	}
	// A simple pair beats a grouped one at equal evidence: fewer moving
	// parts is the better explanation.
	if len(a.InternalIDs) != len(b.InternalIDs) {
		return len(a.InternalIDs) < len(b.InternalIDs)
	}
	if a.ExternalID != b.ExternalID {
		return a.ExternalID < b.ExternalID
	}
	return a.InternalIDs[0] < b.InternalIDs[0]
}

// sortPairs orders candidates best-first with deterministic tie-breaks.
func sortPairs(pairs []*Pair) {
	sort.SliceStable(pairs, func(i, j int) bool { return pairBefore(pairs[i], pairs[j]) })
}

// normalizeToken lowercases and strips everything that is not alphanumeric, so
// "DOC-1", "doc 1" and "DOC.1" are the same reference.
func normalizeToken(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// tokens splits a description into comparable words.
func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, raw := range splitWords(s) {
		if len(raw) < 3 || stopWords[raw] {
			continue
		}
		out[raw] = true
	}
	return out
}

// splitWords splits on everything that is not an ASCII letter or digit, after
// lowercasing. Non-ASCII letters stay inside a word so "cartão" is one token.
func splitWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r <= 127
	})
}

// descriptionRefTokens returns identifier-like numbers from a description:
// at least five characters and at least one digit. Five because a four-digit
// year ("2026") would otherwise link every row of the month to any reference
// containing that year.
func descriptionRefTokens(desc string) []string {
	var out []string
	seen := map[string]bool{}
	for _, raw := range splitWords(desc) {
		if len(raw) < 5 || seen[raw] || stopWords[raw] {
			continue
		}
		if !strings.ContainsAny(raw, "0123456789") {
			continue
		}
		seen[raw] = true
		out = append(out, raw)
	}
	sort.Strings(out)
	return out
}

// stopWords are the words that appear in almost every financial description and
// therefore prove nothing. Both languages and both accented and unaccented
// spellings are here because a Brazilian ledger routinely mixes them; "pedido"
// and "taxa" in particular used to hand free points to unrelated rows of the
// same price.
var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true,
	"pix": true, "ted": true, "doc": true, "transfer": true, "transfers": true,
	"pagamento": true, "recebido": true, "enviada": true, "enviado": true,
	"credito": true, "debito": true, "tarifa": true, "lancamento": true,
	"conta": true, "corrente": true, "bank": true, "payment": true,
	"pedido": true, "pedidos": true, "venda": true, "vendas": true,
	"taxa": true, "taxas": true, "estorno": true, "estornos": true,
	"cartao": true, "cartão": true, "crédito": true, "débito": true,
	"liquida": true, "líquida": true, "liquido": true, "líquido": true,
	"compra": true, "compras": true, "boleto": true, "boletos": true,
	"transacao": true, "transação": true, "transacoes": true, "transações": true,
	"referente": true, "valor": true, "valores": true,
	"parcela": true, "parcelas": true, "fatura": true,
}

// absDuration returns the magnitude of a duration.
func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// humanDuration renders a duration for a human reading an explanation.
func humanDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}
