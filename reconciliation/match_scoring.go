package reconciliation

import (
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"sort"
	"strings"
	"time"
)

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
// match a long end-to-end id that happens to contain the same digits. A number shorter
// than minFreeNumber must be the whole number of the reference.
func embeddedReference(tokens []string, otherRef string) (int, string, string) {
	if otherRef == "" {
		return 0, "", ""
	}
	partial := false
	var shorter, longer string
	for _, token := range tokens {
		if len(token) < minFreeNumber {
			if !endsInNumber(otherRef, token) {
				continue
			}
		} else if len(token)*2 < len(otherRef) {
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
