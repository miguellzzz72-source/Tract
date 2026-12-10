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
	// It is a week rather than a day because statement dates and posting dates
	// drift: a card capture settles days later, and a bank writes the value date,
	// not the instant. It is bounded rather than infinite because "no window"
	// would let a transaction from last year pair with today's record on amount
	// and reference alone, which is the kind of match that hides a real problem.
	DefaultWindow      = 7 * 24 * time.Hour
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
	byCurrency := map[string][]*Candidate{}
	for _, c := range pool {
		currency := strings.ToUpper(strings.TrimSpace(c.Currency))
		key := ledgerOf(c.LedgerID) + "\x00" + currency
		byCurrency[key] = append(byCurrency[key], c)
	}

	// Score every combination that passes the gates.
	all := make([]*Pair, 0, len(records)*2)
	for _, rec := range records {
		currency := strings.ToUpper(strings.TrimSpace(rec.Currency))
		key := ledgerOf(rec.LedgerID) + "\x00" + currency
		for _, c := range byCurrency[key] {
			if p := score(rec, c, cfg); p != nil {
				all = append(all, p)
			}
		}
	}
	sortPairs(all)

	// Claim the best pairs first; each side can be used once.
	assigned := make(map[string]*Pair, len(records))
	for _, p := range all {
		if _, done := assigned[p.ExternalID]; done {
			continue
		}
		if _, taken := result.Consumed[p.InternalIDs[0]]; taken {
			continue
		}
		result.Consumed[p.InternalIDs[0]] = p.ExternalID
		assigned[p.ExternalID] = p
	}

	// Whatever is left may still be explained by a sum of transactions.
	if cfg.AllowGroups {
		for _, rec := range records {
			if _, done := assigned[rec.ID]; done {
				continue
			}
			key := ledgerOf(rec.LedgerID) + "\x00" + strings.ToUpper(strings.TrimSpace(rec.Currency))
			if g := matchGroup(rec, byCurrency[key], result.Consumed, cfg); g != nil {
				for _, id := range g.InternalIDs {
					result.Consumed[id] = rec.ID
				}
				assigned[rec.ID] = g
			}
		}
	}

	// Report in canonical order, flagging the pairs whose runner-up is still
	// available and scored within one point.
	for _, rec := range records {
		p, ok := assigned[rec.ID]
		if !ok {
			result.Unmatched = append(result.Unmatched, rec.ID)
			continue
		}
		if p.Status != PairAmbiguous {
			for _, rival := range all {
				if rival.ExternalID != rec.ID || rival.InternalIDs[0] == p.InternalIDs[0] {
					continue
				}
				if _, taken := result.Consumed[rival.InternalIDs[0]]; taken {
					continue
				}
				if rival.Score >= p.Score-ambiguousTolerance {
					p.Status = PairAmbiguous
					p.Signals = append(p.Signals, Signal{
						Name:   SignalAmbiguity,
						Points: 0,
						Detail: fmt.Sprintf("another free candidate scored %d, within %d point(s)",
							rival.Score, ambiguousTolerance),
					})
					break
				}
			}
		}
		result.Pairs = append(result.Pairs, p)
	}

	return result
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
	return c
}

// score evaluates one record against one candidate, returning nil when a gate
// rejects the pair outright.
func score(rec *Record, cand *Candidate, cfg MatchConfig) *Pair {
	diff := new(big.Int).Sub(rec.Amount, cand.Amount)
	if new(big.Int).Abs(diff).Cmp(cfg.Tolerance) > 0 {
		return nil
	}

	timeDiff := rec.OccurredAt.Sub(cand.OccurredAt)
	if absDuration(timeDiff) > cfg.Window {
		return nil
	}

	signals := make([]Signal, 0, 4)
	points := 0

	if s := amountSignal(rec, diff, cfg, 1); s != nil {
		signals = append(signals, *s)
		points += s.Points
	}
	if s := referenceSignal(rec, cand.Reference); s != nil {
		signals = append(signals, *s)
		points += s.Points
	}
	if s := dateSignal(timeDiff, cfg); s != nil {
		signals = append(signals, *s)
		points += s.Points
	}
	if s := descriptionSignal(rec.Description, cand.Description); s != nil {
		signals = append(signals, *s)
		points += s.Points
	}

	if points < cfg.MinScore {
		return nil
	}
	return &Pair{
		ExternalID:  rec.ID,
		InternalIDs: []string{cand.ID},
		Score:       points,
		Status:      statusFor(points, cfg),
		Signals:     signals,
		AmountDiff:  diff,
		TimeDiff:    timeDiff,
	}
}

// amountSignal scores the money. An exact match is the strongest single fact
// about two rows; a difference inside the tolerance is a fee, and the score
// scales down as the difference grows so a 1-cent fee outranks a 3-real one.
func amountSignal(rec *Record, diff *big.Int, cfg MatchConfig, members int) *Signal {
	abs := new(big.Int).Abs(diff)
	if abs.Sign() == 0 {
		return &Signal{
			Name:   SignalAmount,
			Points: pointsAmountExact,
			Detail: fmt.Sprintf("amount %s matches exactly",
				FormatAmount(rec.Amount, rec.Precision)),
		}
	}

	tolerance := new(big.Int).Set(cfg.Tolerance)
	if tolerance.Sign() == 0 {
		return nil
	}

	// Linear decay from full tolerance points down to the floor.
	span := pointsAmountExact - pointsAmountTolerance
	remaining := new(big.Int).Sub(tolerance, abs)
	pts := pointsAmountTolerance
	if remaining.Sign() > 0 {
		ratio := new(big.Float).Quo(
			new(big.Float).SetInt(remaining),
			new(big.Float).SetInt(tolerance),
		)
		extra, _ := new(big.Float).Mul(ratio, big.NewFloat(float64(span))).Float64()
		pts += int(extra)
	}
	return &Signal{
		Name:   SignalAmount,
		Points: pts,
		Detail: fmt.Sprintf("amount differs by %s, within the %s tolerance",
			FormatAmount(abs, rec.Precision),
			FormatAmount(tolerance, rec.Precision)),
	}
}

// referenceSignal scores the document reference. Banks truncate references, so
// a containment match counts for less than an exact one rather than not at all.
func referenceSignal(rec *Record, candidateRef string) *Signal {
	left := normalizeToken(rec.Reference)
	right := normalizeToken(candidateRef)
	if left == "" || right == "" {
		return nil
	}
	if left == right {
		return &Signal{
			Name:   SignalReference,
			Points: pointsReferenceExact,
			Detail: fmt.Sprintf("reference %q matches", rec.Reference),
		}
	}
	shorter, longer := left, right
	if len(shorter) > len(longer) {
		shorter, longer = longer, shorter
	}
	if len(shorter) >= 4 && strings.Contains(longer, shorter) {
		return &Signal{
			Name:   SignalReference,
			Points: pointsReferencePart,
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
	abs := absDuration(diff)
	if cfg.Window <= 0 || abs > cfg.Window {
		return nil
	}
	ratio := 1 - float64(abs)/float64(cfg.Window)
	pts := int(float64(pointsDate) * ratio)
	if pts <= 0 {
		return nil
	}
	return &Signal{
		Name:   SignalDate,
		Points: pts,
		Detail: fmt.Sprintf("%s apart", humanDuration(abs)),
	}
}

// descriptionSignal scores shared words. It is the weakest signal on purpose:
// two unrelated Pix transfers both say "pix recebido".
func descriptionSignal(external, internal string) *Signal {
	left := tokens(external)
	right := tokens(internal)
	if len(left) == 0 || len(right) == 0 {
		return nil
	}
	shared := make([]string, 0, len(left))
	for token := range left {
		if right[token] {
			shared = append(shared, token)
		}
	}
	if len(shared) == 0 {
		return nil
	}
	smallest := len(left)
	if len(right) < smallest {
		smallest = len(right)
	}
	ratio := float64(len(shared)) / float64(smallest)
	pts := int(float64(pointsDescription) * ratio)
	if pts <= 0 {
		return nil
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
func matchGroup(rec *Record, candidates []*Candidate, consumed map[string]string, cfg MatchConfig) *Pair {
	// Bound the pool to the ones near in time; a settlement never nets a
	// capture from another quarter.
	pool := make([]*Candidate, 0, len(candidates))
	for _, c := range candidates {
		if _, taken := consumed[c.ID]; taken {
			continue
		}
		if cfg.Window > 0 {
			diff := rec.OccurredAt.Sub(c.OccurredAt)
			if diff < 0 {
				diff = -diff
			}
			if diff > cfg.Window {
				continue
			}
		}
		pool = append(pool, c)
	}
	if len(pool) < 2 {
		return nil
	}
	sort.SliceStable(pool, func(i, j int) bool {
		di := rec.OccurredAt.Sub(pool[i].OccurredAt)
		if di < 0 {
			di = -di
		}
		dj := rec.OccurredAt.Sub(pool[j].OccurredAt)
		if dj < 0 {
			dj = -dj
		}
		if di != dj {
			return di < dj
		}
		return pool[i].ID < pool[j].ID
	})
	if len(pool) > DefaultGroupPool {
		pool = pool[:DefaultGroupPool]
	}

	target := rec.Amount
	budget := groupNodeBudget

	for size := 2; size <= cfg.MaxGroupSize && size <= len(pool); size++ {
		chosen := make([]int, 0, size)
		if found := searchGroup(pool, target, cfg.Tolerance, size, 0, chosen, &budget); found != nil {
			return buildGroupPair(rec, pool, found, cfg)
		}
		if budget <= 0 {
			break
		}
	}
	return nil
}

// searchGroup is a depth-first search for `size` pool entries summing to the
// target within tolerance. It prunes on the remaining budget: once the partial
// sum is already above target + tolerance there is no way back, because every
// remaining candidate is added, never subtracted.
func searchGroup(pool []*Candidate, target, tolerance *big.Int, size, start int, chosen []int, budget *int) []int {
	if *budget <= 0 {
		return nil
	}
	*budget--

	if len(chosen) == size {
		sum := new(big.Int)
		for _, i := range chosen {
			sum.Add(sum, pool[i].Amount)
		}
		if new(big.Int).Abs(new(big.Int).Sub(sum, target)).Cmp(tolerance) <= 0 {
			return append([]int(nil), chosen...)
		}
		return nil
	}

	// Not enough entries left to reach the requested size.
	remaining := size - len(chosen)
	if len(pool)-start < remaining {
		return nil
	}

	// Candidates are sorted by time distance, not amount, so no prefix-sum
	// bound is available. The node budget is what keeps this bounded.
	for i := start; i <= len(pool)-remaining; i++ {
		chosen = append(chosen, i)
		if found := searchGroup(pool, target, tolerance, size, i+1, chosen, budget); found != nil {
			return found
		}
		chosen = chosen[:len(chosen)-1]
		if *budget <= 0 {
			return nil
		}
	}
	return nil
}

// buildGroupPair scores a set of ledger transactions against one record.
func buildGroupPair(rec *Record, pool []*Candidate, idx []int, cfg MatchConfig) *Pair {
	sum := new(big.Int)
	ids := make([]string, 0, len(idx))
	nearest := time.Duration(0)
	var descriptions []string

	for n, i := range idx {
		c := pool[i]
		sum.Add(sum, c.Amount)
		ids = append(ids, c.ID)
		if d := rec.OccurredAt.Sub(c.OccurredAt); n == 0 || absDuration(d) < absDuration(nearest) {
			nearest = d
		}
		if c.Description != "" {
			descriptions = append(descriptions, c.Description)
		}
	}

	diff := new(big.Int).Sub(rec.Amount, sum)
	signals := make([]Signal, 0, 4)
	points := 0

	if s := amountSignal(rec, diff, cfg, len(idx)); s != nil {
		// Restate the detail as a sum, which is what actually happened.
		s.Detail = fmt.Sprintf("%d transactions sum to %s, matching %s within %s",
			len(idx), FormatAmount(sum, rec.Precision),
			FormatAmount(rec.Amount, rec.Precision),
			FormatAmount(cfg.Tolerance, rec.Precision))
		signals = append(signals, *s)
		points += s.Points
	} else {
		return nil
	}

	if s := dateSignal(nearest, cfg); s != nil {
		signals = append(signals, *s)
		points += s.Points
	}
	if s := descriptionSignal(rec.Description, strings.Join(descriptions, " ")); s != nil {
		signals = append(signals, *s)
		points += s.Points
	}

	penalty := groupPenalty * (len(idx) - 1)
	points -= penalty
	signals = append(signals, Signal{
		Name:   SignalGroup,
		Points: -penalty,
		Detail: fmt.Sprintf("%d transactions grouped; %d point(s) deducted because a sum of %d is easier to hit by chance",
			len(idx), penalty, len(idx)),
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
		AmountDiff:  diff,
		TimeDiff:    nearest,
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

// sortPairs orders candidates best-first with deterministic tie-breaks. The
// final tie-break is the external id, so two records that explain a candidate
// equally well always resolve the same way.
func sortPairs(pairs []*Pair) {
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].Score != pairs[j].Score {
			return pairs[i].Score > pairs[j].Score
		}
		di := new(big.Int).Abs(pairs[i].AmountDiff)
		dj := new(big.Int).Abs(pairs[j].AmountDiff)
		if c := di.Cmp(dj); c != 0 {
			return c < 0
		}
		ai := absDuration(pairs[i].TimeDiff)
		aj := absDuration(pairs[j].TimeDiff)
		if ai != aj {
			return ai < aj
		}
		// A simple pair beats a grouped one at equal evidence: fewer moving
		// parts is the better explanation.
		if len(pairs[i].InternalIDs) != len(pairs[j].InternalIDs) {
			return len(pairs[i].InternalIDs) < len(pairs[j].InternalIDs)
		}
		if pairs[i].ExternalID != pairs[j].ExternalID {
			return pairs[i].ExternalID < pairs[j].ExternalID
		}
		return pairs[i].InternalIDs[0] < pairs[j].InternalIDs[0]
	})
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
	for _, raw := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r <= 127
	}) {
		if len(raw) < 3 || stopWords[raw] {
			continue
		}
		out[raw] = true
	}
	return out
}

// stopWords are the words that appear in almost every financial description and
// therefore prove nothing. Both languages are here because a Brazilian ledger
// routinely mixes them.
var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true,
	"pix": true, "ted": true, "doc": true, "transfer": true, "transfers": true,
	"pagamento": true, "recebido": true, "enviada": true, "enviado": true,
	"credito": true, "debito": true, "tarifa": true, "lancamento": true,
	"conta": true, "corrente": true, "bank": true, "payment": true,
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
