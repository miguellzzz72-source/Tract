package reconciliation

// A close is the moment a reconciliation stops being a working document and
// becomes a record. It is an immutable snapshot of one run: the numbers, the
// findings that were open when somebody signed it, and who signed.
//
// Two things make it worth having rather than recomputing later:
//
//   - It cannot lie. Every number is copied from the run at the instant of the
//     close and frozen there. A month later the ledger has moved and the pairs
//     have aged; recomputing would answer "what would this look like today",
//     which is not the question an auditor asks.
//   - It cannot be signed over an open question. A close refuses to run while a
//     high-severity finding is unexplained or a pair nobody judged is still
//     waiting, and it names exactly which ones. "Closed" with a 999.00 line
//     nobody looked at is worse than "not closed".
//
// The close also states the arithmetic it accepted. After the approved
// adjustments, the statement and the books should differ by zero; when they do
// not, the residual is recorded and a sentence explaining it is required. That
// is the difference between a formality and a reconciliation: the number is on
// the record, in front of whoever signed.

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// CloseClosed is the only status a close has. It is not a state machine: a
// close is either signed or it does not exist.
const CloseClosed = "closed"

// Close is a signed, immutable snapshot of one run.
type Close struct {
	ID        string `json:"close_id"`
	RunID     string `json:"run_id"`
	SourceID  string `json:"source_id"`
	Currency  string `json:"currency"`
	Precision int    `json:"precision"`
	// PeriodStart and PeriodEnd are the days the statement covers, widened to
	// whole days so a close names a period and not an instant.
	PeriodStart time.Time `json:"-"`
	PeriodEnd   time.Time `json:"-"`

	// The arithmetic the closer accepted, in minor units.
	StatementTotal  *big.Int `json:"-"` // sum of every statement line
	LedgerTotal     *big.Int `json:"-"` // sum of the ledger side of every pair
	Difference      *big.Int `json:"-"` // statement − ledger
	AdjustmentTotal *big.Int `json:"-"` // corrections already approved
	Residual        *big.Int `json:"-"` // difference − adjustments: what is left unexplained

	// What the run looked like at the instant of the close.
	//
	// Matched counts every paired line, including the ones a human confirmed
	// after review; AutoMatched counts only the ones the matcher accepted with
	// no human in the loop. The pilot report's "automatic match rate" needs the
	// second number: a run where every pair was confirmed by hand did not match
	// anything automatically, however correct the pairs turned out to be.
	Matched     int `json:"matched"`
	AutoMatched int `json:"auto_matched"`
	Review      int `json:"review"`
	Ambiguous   int `json:"ambiguous"`
	Unmatched   int `json:"unmatched"`

	ExceptionsTotal  int `json:"exceptions_total"`
	ExceptionsOpen   int `json:"exceptions_open"`
	ExceptionsHigh   int `json:"exceptions_high"`
	ExceptionsMedium int `json:"exceptions_medium"`
	ExceptionsLow    int `json:"exceptions_low"`

	AdjustmentsDraft    int `json:"adjustments_draft"`
	AdjustmentsApproved int `json:"adjustments_approved"`
	AdjustmentsRejected int `json:"adjustments_rejected"`

	// The identifiers behind the counts, so the snapshot is checkable rather
	// than merely plausible.
	OpenExceptionIDs      []string `json:"open_exception_ids"`
	ApprovedAdjustmentIDs []string `json:"approved_adjustment_ids"`

	Note     string `json:"note,omitempty"`
	ClosedBy string `json:"closed_by"`
	// ClosedByKey is the API key that signed, when the deployment uses named keys.
	// See Actor for why the two are kept apart.
	ClosedByKey string    `json:"closed_by_key,omitempty"`
	ClosedAt    time.Time `json:"closed_at"`
	Status      string    `json:"status"`
}

// CloseInput is everything a close is computed from. One run's outcome, in full.
type CloseInput struct {
	Run         *Run
	Source      *Source
	Records     []*Record
	Pairs       []*StoredPair
	Exceptions  []*Exception
	Adjustments []*AdjustmentDraft
	ClosedBy    string
	ClosedByKey string
	Note        string
	Now         time.Time
}

// ComputeClose derives the snapshot, or refuses to.
//
// It is pure: the same run and the same moment always produce the same close, so
// two people checking the same period see the same numbers.
func ComputeClose(in CloseInput) (*Close, error) {
	if in.Run == nil {
		return nil, ErrNoRun
	}
	if strings.TrimSpace(in.ClosedBy) == "" {
		return nil, fmt.Errorf("%w: a close must name who signed it", ErrMissingActor)
	}

	precision := 100
	if in.Source != nil && in.Source.Precision > 0 {
		precision = in.Source.Precision
	}

	close := &Close{
		ID:          newID("cls_"),
		RunID:       in.Run.ID,
		SourceID:    in.Run.SourceID,
		Precision:   precision,
		ClosedBy:    strings.TrimSpace(in.ClosedBy),
		ClosedByKey: strings.TrimSpace(in.ClosedByKey),
		Note:        strings.TrimSpace(in.Note),
		ClosedAt:    in.Now,
		Status:      CloseClosed,
	}
	if in.Source != nil {
		close.Currency = in.Source.Currency
	}

	byRecord := make(map[string]*Record, len(in.Records))
	for _, r := range in.Records {
		byRecord[r.ID] = r
	}
	close.PeriodStart, close.PeriodEnd = periodOf(in.Records)
	if close.PeriodStart.IsZero() {
		// A statement with no lines still covers a day. Refusing here would make
		// an account with no movement on the date unclosable, which is the
		// opposite of what a close is for — and the day the run was made is the
		// only date the evidence supports. It is stated, not guessed silently.
		day := in.Run.CreatedAt.UTC()
		if day.IsZero() {
			day = in.Now.UTC()
		}
		close.PeriodStart = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
		close.PeriodEnd = close.PeriodStart.Add(24*time.Hour - time.Nanosecond)
	}

	// --- what is still open ------------------------------------------------
	//
	// Collected before anything is computed, because a close that refuses must
	// say precisely what it is refusing over.
	var pendingPairs, openHigh []string
	for _, p := range in.Pairs {
		switch p.Status {
		case PairReview, PairAmbiguous:
			pendingPairs = append(pendingPairs, p.ID+" ("+p.ExternalID+", "+p.Status+")")
		case PairMatched:
			close.Matched++
			close.AutoMatched++
		case PairConfirmed:
			close.Matched++
		case PairRejected:
			close.Review++
		case PairUnmatched:
			close.Unmatched++
		}
		if p.Status == PairReview {
			close.Review++
		}
		if p.Status == PairAmbiguous {
			close.Ambiguous++
		}
	}

	for _, e := range in.Exceptions {
		close.ExceptionsTotal++
		switch e.Severity {
		case SeverityHigh:
			close.ExceptionsHigh++
		case SeverityMedium:
			close.ExceptionsMedium++
		case SeverityLow:
			close.ExceptionsLow++
		}
		if e.Status != ExcOpen {
			continue
		}
		close.ExceptionsOpen++
		close.OpenExceptionIDs = append(close.OpenExceptionIDs, e.ID)
		if e.Severity == SeverityHigh {
			openHigh = append(openHigh, e.ID+" ("+e.Kind+")")
		}
	}
	sort.Strings(close.OpenExceptionIDs)

	if in.Run.Status != RunCompleted {
		return nil, fmt.Errorf("%w: the run is %s, not completed", ErrCloseBlocked, in.Run.Status)
	}
	if len(openHigh) > 0 {
		return nil, fmt.Errorf("%w: %d high-severity finding(s) still open: %s",
			ErrCloseBlocked, len(openHigh), strings.Join(openHigh, ", "))
	}
	if len(pendingPairs) > 0 {
		return nil, fmt.Errorf("%w: %d pair(s) nobody judged yet: %s",
			ErrCloseBlocked, len(pendingPairs), strings.Join(pendingPairs, ", "))
	}

	// --- the arithmetic ----------------------------------------------------
	//
	// statement − ledger is what the bank and the books disagree about. An
	// approved adjustment moves the ledger, so the residual is the part nobody
	// has dealt with: it must be zero, or explained.
	//
	// Everything summed below has to be in the same unit. A record's amount is
	// minor units at its own precision, captured when it was parsed, so a source
	// whose precision changed mid-history holds rows that are not comparable.
	// Adding them would produce a total that looks like a total — the one error
	// a signed record cannot carry.
	recordPrecisions := make([]int, 0, len(in.Records))
	recordIDs := make([]string, 0, len(in.Records))
	for _, r := range in.Records {
		recordPrecisions = append(recordPrecisions, r.Precision)
		recordIDs = append(recordIDs, r.ID)
	}
	if err := checkPrecision("statement line", precision, recordPrecisions, recordIDs); err != nil {
		return nil, err
	}

	statement := new(big.Int)
	for _, r := range in.Records {
		if r.Amount != nil {
			statement.Add(statement, r.Amount)
		}
	}

	ledger := new(big.Int)
	for _, p := range in.Pairs {
		if p.Status == PairUnmatched || p.Status == PairRejected {
			continue
		}
		rec := byRecord[p.RecordID]
		if rec == nil || rec.Amount == nil {
			continue
		}
		// The pair stores external − internal, so the ledger side is the
		// statement's amount minus that difference. A group's difference is
		// against the sum of its members, so the same subtraction holds.
		if p.AmountDiff != nil {
			ledger.Add(ledger, new(big.Int).Sub(rec.Amount, p.AmountDiff))
		} else {
			ledger.Add(ledger, rec.Amount)
		}
	}

	adjustments := new(big.Int)
	for _, d := range in.Adjustments {
		switch d.Status {
		case AdjDraft:
			close.AdjustmentsDraft++
		case AdjApproved:
			close.AdjustmentsApproved++
			close.ApprovedAdjustmentIDs = append(close.ApprovedAdjustmentIDs, d.ID)
			delta := d.LedgerDelta()
			if delta == nil {
				// An approved entry whose ledger side cannot be identified is a
				// row that does not say what it does. Skipping it would produce
				// a residual that is wrong and looks authoritative — the one
				// failure mode a signed record must not have.
				return nil, fmt.Errorf("%w: approved adjustment %s does not name its ledger side (account %q)",
					ErrCloseBlocked, d.ID, d.LedgerAccount)
			}
			adjustments.Add(adjustments, delta)
		case AdjRejected:
			close.AdjustmentsRejected++
		}
	}
	sort.Strings(close.ApprovedAdjustmentIDs)

	close.StatementTotal = statement
	close.LedgerTotal = ledger
	close.Difference = new(big.Int).Sub(statement, ledger)
	close.AdjustmentTotal = adjustments
	// The adjustment moves the ledger, so it closes the gap from the other
	// side: residual = difference − adjustments.
	close.Residual = new(big.Int).Sub(close.Difference, adjustments)

	if close.Residual.Sign() != 0 && close.Note == "" {
		return nil, fmt.Errorf("%w: %s is still unexplained (statement %s, ledger %s, adjustments %s)",
			ErrCloseNeedsNote, FormatAmount(close.Residual, precision),
			FormatAmount(statement, precision), FormatAmount(ledger, precision),
			FormatAmount(adjustments, precision))
	}

	return close, nil
}

// LedgerDelta is the signed correction an approved draft makes to the ledger.
//
// It is found by account, not by position. The ledger side is whichever line
// names the account the correction lands in, and asking for it by identity is
// what keeps the arithmetic of a signed close independent of the order two
// lines happened to be serialised in. A draft whose lines arrive reversed still
// reports the same delta, which is the property that matters: the number on the
// record must not depend on how the array was built.
//
// Rows written before the account was recorded fall back to the first line,
// which is the order PrepareAdjustment has always produced. The fallback is
// named here rather than hidden because it is a weaker guarantee, and it exists
// only for history.
func (d *AdjustmentDraft) LedgerDelta() *big.Int {
	if d == nil || len(d.Lines) == 0 || d.Lines[0].Amount == nil {
		return nil
	}
	if account := strings.TrimSpace(d.LedgerAccount); account != "" {
		for _, l := range d.Lines {
			if strings.TrimSpace(l.Account) == account && l.Amount != nil {
				return new(big.Int).Set(l.Amount)
			}
		}
		// The account is recorded but no line matches it. Returning the first
		// line would be a guess about money; returning nil makes the close
		// treat the draft as contributing nothing and say so.
		return nil
	}
	return new(big.Int).Set(d.Lines[0].Amount)
}

// CloseRun computes and stores the close of one run.
//
// The order matters: the blockers are checked against the run as it is now, and
// the close is written once. A second call finds the run already closed and says
// so instead of overwriting a signed statement.
func (s *Service) CloseRun(ctx context.Context, src *Source, runID string, actor Actor, note string) (*Close, error) {
	if src == nil {
		return nil, ErrNoSource
	}

	run, err := s.Store.Run(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.SourceID != src.ID {
		return nil, fmt.Errorf("%w: run %s belongs to source %s", ErrInvalidSource, runID, run.SourceID)
	}
	// Refusing early gives the caller a clean error instead of a unique-index
	// violation dressed up as a conflict — and it lets the error name the close
	// that already exists, so the caller can go and read the record instead of
	// retrying a request that will never succeed.
	if existing, err := s.Store.CloseForRun(ctx, runID); err == nil {
		return nil, fmt.Errorf("%w: %s (close %s, signed by %s)",
			ErrAlreadyClosed, runID, existing.ID, existing.ClosedBy)
	} else if !isNoClose(err) {
		return nil, err
	}

	records, err := s.loadRecords(ctx, src, run.IngestID)
	if err != nil {
		return nil, err
	}
	pairs, err := s.allPairs(ctx, runID)
	if err != nil {
		return nil, err
	}
	exceptions, err := s.allExceptions(ctx, runID)
	if err != nil {
		return nil, err
	}
	adjustments, err := s.allAdjustments(ctx, runID)
	if err != nil {
		return nil, err
	}

	close, err := ComputeClose(CloseInput{
		Run:         run,
		Source:      src,
		Records:     records,
		Pairs:       pairs,
		Exceptions:  exceptions,
		Adjustments: adjustments,
		ClosedBy:    strings.TrimSpace(actor.Name),
		ClosedByKey: strings.TrimSpace(actor.Key),
		Note:        note,
		Now:         s.now(),
	})
	if err != nil {
		return nil, err
	}

	if err := s.Store.CreateClose(ctx, close); err != nil {
		return nil, err
	}
	return close, nil
}

// allPairs drains every pair of a run.
func (s *Service) allPairs(ctx context.Context, runID string) ([]*StoredPair, error) {
	var out []*StoredPair
	for offset := 0; ; offset += pageSize {
		batch, err := s.Store.Pairs(ctx, runID, "", pageSize, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < pageSize {
			return out, nil
		}
	}
}

// allExceptions drains every finding of a run.
func (s *Service) allExceptions(ctx context.Context, runID string) ([]*Exception, error) {
	var out []*Exception
	for offset := 0; ; offset += pageSize {
		batch, err := s.Store.Exceptions(ctx, runID, "", "", pageSize, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < pageSize {
			return out, nil
		}
	}
}

// allAdjustments drains every draft of a run.
func (s *Service) allAdjustments(ctx context.Context, runID string) ([]*AdjustmentDraft, error) {
	var out []*AdjustmentDraft
	for offset := 0; ; offset += pageSize {
		batch, err := s.Store.AdjustmentsByRun(ctx, runID, "", pageSize, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < pageSize {
			return out, nil
		}
	}
}

// isNoClose reports whether err means "there is no close", as opposed to a
// failure to read one.
//
// errors.Is rather than a substring match: a store that wraps the sentinel with
// context ("read close of run x: ...") must still be recognised, and a genuine
// failure whose message happens to quote the sentinel must not be mistaken for
// an absence.
func isNoClose(err error) bool {
	return errors.Is(err, ErrNoClose)
}
