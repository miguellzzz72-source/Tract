package reconciliation

// Exceptions are the reason a reconciliation is a product rather than a report.
//
// A matching run that explains 98% of a statement has still left 2% that a human
// must decide about, and the value is in saying precisely what is wrong with
// each of those 2% — not in a count. Every exception here carries a kind, a
// severity and a specific sentence naming the numbers involved, because "1
// unmatched" is a status and "EXT-42 has no ledger entry within 2.90 of 999.00
// between 1 and 8 January" is a task.
//
// Detection is deterministic: the same run always yields the same exceptions.
// A reconciliation that reports a different set of problems on a retry cannot be
// used to close anything.

import (
	"fmt"
	"math/big"
	"sort"
	"time"
)

// Exception kinds.
const (
	// ExcMissingInLedger is a statement line with no ledger transaction. The
	// money moved according to the bank and the books never heard about it.
	ExcMissingInLedger = "missing_in_ledger"
	// ExcOrphanInLedger is a ledger transaction inside the statement's own
	// period that no line explains. The books claim money moved and the bank
	// does not.
	ExcOrphanInLedger = "orphan_in_ledger"
	// ExcAmbiguousMatch is a line with more than one equally good candidate.
	ExcAmbiguousMatch = "ambiguous_match"
	// ExcAmountMismatch is a pair whose amounts differ inside the tolerance.
	// Usually a fee; sometimes a partial settlement.
	ExcAmountMismatch = "amount_mismatch"
	// ExcDateMismatch is a pair whose instants are far apart. Usually a capture
	// settling late; sometimes two unrelated rows that happen to share an amount.
	ExcDateMismatch = "date_mismatch"
)

// Severities. They drive ordering in the panel: what an operator must look at
// first, not what is most numerous.
const (
	SeverityHigh   = "high"
	SeverityMedium = "medium"
	SeverityLow    = "low"
)

// Exception statuses.
const (
	ExcOpen     = "open"
	ExcResolved = "resolved"
	ExcIgnored  = "ignored"
)

// dateMismatchThreshold is how far apart a pair may be before the distance
// itself becomes the finding. Two days is beyond the drift a value date
// explains. The finding is only raised for pairs that still need review: a card
// sale settling D+30 is expected inside the default 45-day window, and a pair
// the matcher already auto-confirmed on exact amount and reference is not a
// divergence an operator has to look at.
const dateMismatchThreshold = 48 * time.Hour

// Exception is one thing that does not add up, with an explanation and a
// suggested next step.
type Exception struct {
	ID       string `json:"exception_id"`
	RunID    string `json:"run_id"`
	SourceID string `json:"source_id"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	// RecordID is empty for an orphan, which has no statement line.
	RecordID    string   `json:"record_id,omitempty"`
	ExternalID  string   `json:"external_id,omitempty"`
	InternalIDs []string `json:"internal_ids,omitempty"`
	// Amount is the amount at stake, in minor units at the source precision.
	Amount    *big.Int `json:"-"`
	Currency  string   `json:"currency"`
	Precision int      `json:"precision"`
	// OccurredAt is when the money moved, taken from the record or the ledger
	// transaction the finding is about. It is what dates a prepared adjustment:
	// a correction belongs to the period of the transaction it corrects, not to
	// the day someone reconciled it.
	OccurredAt  time.Time `json:"occurred_at"`
	Explanation string    `json:"explanation"`
	Suggestion  string    `json:"suggestion"`
	Status      string    `json:"status"`
	Resolution  string    `json:"resolution,omitempty"`
	ResolvedBy  string    `json:"resolved_by,omitempty"`
	// ResolvedByKey is the API key that authenticated the resolution, when the
	// deployment uses named keys. Empty means the caller used the master key, which
	// names nobody — and an empty value says so instead of hiding behind a plausible
	// name.
	ResolvedByKey string     `json:"resolved_by_key,omitempty"`
	ResolvedAt    *time.Time `json:"resolved_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// Actor is who stands behind a decision.
//
// Two facts, because each answers a different question. Name is the declaration:
// the person saying "I checked this", which no credential can express. Key is the
// credential that made the call, which is the only part an auditor can verify. A
// record that carries only the first is a claim; only the second is anonymous
// automation. Both together are an audit trail.
type Actor struct {
	Name string
	// Key is the API key's name. Empty when the caller authenticated with the
	// master key, which belongs to the operator and names no individual.
	Key string
}

// ExceptionInput is everything detection needs, so the rules stay a pure
// function of one run's outcome.
type ExceptionInput struct {
	Run       *Run
	Source    *Source
	Records   []*Record
	Pairs     []*Pair
	Unmatched []string
	// Orphans are ledger candidates inside the statement's own period that no
	// pair consumed.
	Orphans []*Candidate
	Now     time.Time
}

// DetectExceptions derives the exception list of one run.
//
// Order is deterministic: severity first, then kind, then the record or
// transaction id. A panel that reorders itself between loads makes an operator
// lose their place in a list they were working through.
func DetectExceptions(in ExceptionInput) []*Exception {
	if in.Run == nil {
		return nil
	}
	precision := 100
	if in.Source != nil && in.Source.Precision > 0 {
		precision = in.Source.Precision
	}

	byID := make(map[string]*Record, len(in.Records))
	for _, r := range in.Records {
		byID[r.ID] = r
	}

	var out []*Exception
	add := func(e *Exception) {
		e.ID = newID("exc_")
		e.RunID = in.Run.ID
		if in.Source != nil {
			e.SourceID = in.Source.ID
			e.Currency = in.Source.Currency
		}
		e.Precision = precision
		e.Status = ExcOpen
		e.CreatedAt = in.Now
		out = append(out, e)
	}

	// A line with no ledger side at all.
	for _, id := range in.Unmatched {
		rec, ok := byID[id]
		if !ok {
			continue
		}
		add(&Exception{
			Kind:       ExcMissingInLedger,
			Severity:   SeverityHigh,
			RecordID:   rec.ID,
			ExternalID: rec.ExternalID,
			Amount:     rec.Amount,
			OccurredAt: rec.OccurredAt,
			Explanation: fmt.Sprintf(
				"statement line %s of %s on %s has no ledger transaction inside the matching window",
				displayRef(rec), FormatAmount(rec.Amount, precision), calendarDate(rec.OccurredAt)),
			Suggestion: "post the missing entry, or widen the window if the ledger date is outside it",
		})
	}

	// Pairs that matched but not cleanly.
	for _, p := range in.Pairs {
		rec := byID[p.ExternalID]
		if rec == nil {
			continue
		}

		switch p.Status {
		case PairAmbiguous:
			add(&Exception{
				Kind:        ExcAmbiguousMatch,
				Severity:    SeverityMedium,
				RecordID:    rec.ID,
				ExternalID:  rec.ExternalID,
				InternalIDs: p.InternalIDs,
				Amount:      rec.Amount,
				OccurredAt:  rec.OccurredAt,
				Explanation: fmt.Sprintf(
					"statement line %s of %s matches more than one ledger transaction equally well; the matcher chose %s but cannot justify it",
					displayRef(rec), FormatAmount(rec.Amount, precision), p.InternalIDs[0]),
				Suggestion: "confirm the intended ledger transaction, or reject the pair and match by hand",
			})
		}

		if p.AmountDiff != nil && p.AmountDiff.Sign() != 0 {
			add(&Exception{
				Kind:        ExcAmountMismatch,
				Severity:    SeverityMedium,
				RecordID:    rec.ID,
				ExternalID:  rec.ExternalID,
				InternalIDs: p.InternalIDs,
				Amount:      p.AmountDiff,
				OccurredAt:  rec.OccurredAt,
				Explanation: fmt.Sprintf(
					"statement line %s differs from ledger %s by %s (statement %s, ledger %s)",
					displayRef(rec), p.InternalIDs[0], FormatAmount(p.AmountDiff, precision),
					FormatAmount(rec.Amount, precision), ledgerTotal(rec, p, precision)),
				Suggestion: "if the difference is a fee, book it; if it is a partial settlement, match the remainder separately",
			})
		}

		if p.Status != PairMatched && absDuration(p.TimeDiff) > dateMismatchThreshold {
			add(&Exception{
				Kind:        ExcDateMismatch,
				Severity:    SeverityLow,
				RecordID:    rec.ID,
				ExternalID:  rec.ExternalID,
				InternalIDs: p.InternalIDs,
				Amount:      rec.Amount,
				OccurredAt:  rec.OccurredAt,
				Explanation: fmt.Sprintf(
					"statement line %s is %s away from ledger %s",
					displayRef(rec), humanDuration(absDuration(p.TimeDiff)), p.InternalIDs[0]),
				Suggestion: "confirm this is the same transaction and not two rows that share an amount",
			})
		}
	}

	// Ledger transactions the statement never mentions.
	for _, c := range in.Orphans {
		add(&Exception{
			Kind:        ExcOrphanInLedger,
			Severity:    SeverityHigh,
			InternalIDs: []string{c.ID},
			Amount:      c.Amount,
			OccurredAt:  c.OccurredAt,
			Explanation: fmt.Sprintf(
				"ledger transaction %s of %s on %s has no statement line",
				displayRef(&Record{Reference: c.Reference}), FormatAmount(c.Amount, precision),
				calendarDate(c.OccurredAt)),
			Suggestion: "confirm whether it belongs to this account and period; if it does, the statement is incomplete",
		})
	}

	sortExceptions(out)
	return out
}

// sortExceptions puts the most urgent first, deterministically.
func sortExceptions(list []*Exception) {
	rank := map[string]int{SeverityHigh: 0, SeverityMedium: 1, SeverityLow: 2}
	internalFirst := func(e *Exception) string {
		if len(e.InternalIDs) > 0 {
			return e.InternalIDs[0]
		}
		return ""
	}
	sort.SliceStable(list, func(i, j int) bool {
		if rank[list[i].Severity] != rank[list[j].Severity] {
			return rank[list[i].Severity] < rank[list[j].Severity]
		}
		if list[i].Kind != list[j].Kind {
			return list[i].Kind < list[j].Kind
		}
		if list[i].ExternalID != list[j].ExternalID {
			return list[i].ExternalID < list[j].ExternalID
		}
		if left, right := internalFirst(list[i]), internalFirst(list[j]); left != right {
			return left < right
		}
		return list[i].RecordID < list[j].RecordID
	})
}

// calendarDate renders an instant as the day it belongs to, in UTC.
//
// Date-only statement lines are stored at UTC midnight. Formatting them in the
// server's local zone moves every one of them a day backwards west of Greenwich:
// a row dated 07/12 in the file would be reported as 06/12, which is the kind of
// off-by-one that makes an operator stop trusting the whole report.
func calendarDate(t time.Time) string {
	return t.UTC().Format("2006-01-02")
}

// displayRef names a row the way a human reads it: the bank's reference when
// there is one, the provider's id otherwise.
func displayRef(r *Record) string {
	if r.Reference != "" {
		return fmt.Sprintf("%q", r.Reference)
	}
	if r.ExternalID != "" {
		return r.ExternalID
	}
	return r.ID
}

// ledgerTotal restates the ledger side of a pair for an explanation.
func ledgerTotal(rec *Record, p *Pair, precision int) string {
	if rec.Amount == nil || p.AmountDiff == nil {
		return FormatAmount(nil, precision)
	}
	// statement = ledger + diff, so ledger = statement - diff.
	ledger := new(big.Int).Sub(rec.Amount, p.AmountDiff)
	return FormatAmount(ledger, precision)
}

// OrphansInPeriod returns the candidates no pair consumed, limited to the
// statement's own period.
//
// The candidate pool is deliberately wider than the statement (it is padded by
// the matching window), so treating everything unconsumed as an orphan would
// report a transaction from the following week as a finding. Restricting to the
// period the statement itself covers keeps the list honest.
func OrphansInPeriod(candidates []*Candidate, consumed map[string]string, from, to time.Time) []*Candidate {
	out := make([]*Candidate, 0, len(candidates))
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if _, taken := consumed[c.ID]; taken {
			continue
		}
		if c.OccurredAt.Before(from) || c.OccurredAt.After(to) {
			continue
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].OccurredAt.Equal(out[j].OccurredAt) {
			return out[i].OccurredAt.Before(out[j].OccurredAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// periodOf is the span of whole days the records themselves cover, without the
// padding.
//
// Whole days, not instants. A statement is a list of days, and date-only lines
// parse to midnight, so taking the raw minimum and maximum would make a
// same-day reconciliation cover exactly one instant: a ledger transaction
// posted at 14:00 on the statement's own date would fall outside the period and
// never be reported as an orphan. That is the finding the panel exists for, so
// the period is widened to the days the statement names.
func periodOf(records []*Record) (time.Time, time.Time) {
	if len(records) == 0 {
		return time.Time{}, time.Time{}
	}
	from, to := records[0].OccurredAt.UTC(), records[0].OccurredAt.UTC()
	for _, r := range records {
		at := r.OccurredAt.UTC()
		if at.Before(from) {
			from = at
		}
		if at.After(to) {
			to = at
		}
	}
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	end := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC).
		Add(24*time.Hour - time.Nanosecond)
	return start, end
}
