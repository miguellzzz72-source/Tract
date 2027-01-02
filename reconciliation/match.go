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
	"math/big"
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
	// SignalOnly says that nothing else has the amount in those days. See match_settle.go.
	SignalOnly = "only"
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
	// RequireReference keeps for review what only the amount and the day tie together, even
	// when nothing else could be the pair. See match_settle.go.
	RequireReference bool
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
	// only is how many rows of this amount were paired together by settle.
	only int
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

	run := prepareMatch(externals, internals)
	records, recFeats, recKeys := run.records, run.features, run.scopes
	assigned, result := run.assigned, run.result
	byCurrency := run.buckets
	byAmount := make(map[matchScope][]candEntry, len(byCurrency))
	for key, entries := range byCurrency {
		if cfg.AllowGroups {
			entries = append([]candEntry(nil), entries...)
		}
		byAmount[key] = entries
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
	for ri, rec := range records {
		entries := byAmount[recKeys[ri]]
		if len(entries) == 0 {
			continue
		}
		tol := cfg.toleranceFor(rec.Amount)
		feat := recFeats[ri]
		for _, e := range amountBand(entries, rec.Amount, tol) {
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
	for _, p := range all {
		if p.Status == PairMatched {
			run.claim(p)
		}
	}
	if !cfg.AllowGroups {
		run.settle(cfg)
		for _, p := range all {
			run.claim(p)
		}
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
			key := recKeys[ri]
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
			run.assign(g)
		}

		run.settle(cfg)

		// The remaining single pairs are claimed now, best score first, from
		// the candidates the groups did not need.
		for _, p := range all {
			if p.Status == PairMatched {
				continue
			}
			run.claim(p)
		}

		// Whatever is still unexplained may be a sum with no reference tying
		// it: the original opt-in behaviour, only tried when no single pair
		// passed the minimum score.
		for ri, rec := range records {
			if _, done := assigned[rec.ID]; done {
				continue
			}
			recFeat := recFeats[ri]
			key := recKeys[ri]
			g := matchGroup(rec, recFeat, byCurrency[key], result.Consumed, cfg, false)
			if g == nil {
				continue
			}
			run.assign(g)
		}
	}

	return run.report(cfg, func(i int, p *Pair) []Alternative {
		return rivalAlternatives(p, byRecord[records[i].ID], result.Consumed)
	})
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
