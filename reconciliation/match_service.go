package reconciliation

import (
	"context"
	"fmt"
	"math/big"
	"time"
)

// maxMatchRecords bounds one matching pass.
//
// The matcher is quadratic in the worst case (every record against every
// candidate in the window), so an unbounded pass is a memory problem waiting for
// a large month. Refusing loudly is the right failure: silently matching the
// first N rows of a statement would produce a close that looks complete and is
// not.
const maxMatchRecords = 20000

// maxCandidateFetch bounds how many ledger transactions one pass may load.
const maxCandidateFetch = 200000

// pageSize is the read size used while draining records and candidates.
const pageSize = 1000

// CandidateSource supplies the ledger side of the match.
//
// It is an interface rather than a direct dependency on the ledger so this
// package keeps no knowledge of accounts, balances or postings: it compares two
// lists of transactions and says which belong together.
type CandidateSource interface {
	// Candidates returns the ledger transactions in a window, with amounts in
	// minor units at precision. The precision is part of the contract because
	// "minor units" means nothing without it: cents and hundredths of a cent
	// are both minor units, and confusing them is a factor-of-a-hundred error.
	Candidates(ctx context.Context, currency string, precision int, from, to time.Time) ([]*Candidate, error)
}

// LedgerCandidateSource is the scoped form of CandidateSource. A provider that
// can filter by ledger implements both; MatchRun prefers this so the matcher
// never has to discard candidates it could not stamp itself.
type LedgerCandidateSource interface {
	CandidatesForLedger(ctx context.Context, ledgerID, currency string, precision int, from, to time.Time) ([]*Candidate, error)
}

// MatchRun executes one matching pass over a source and stores the result.
//
// ingestID selects one ingest; an empty value means every record of the source.
// The run is persisted before the matcher is called, so a crash mid-pass leaves
// a row that says "running" instead of no trace at all.
func (s *Service) MatchRun(ctx context.Context, src *Source, ingestID string, cfg RunConfig, cands CandidateSource) (*Run, error) {
	if src == nil {
		return nil, ErrNoSource
	}
	if cands == nil {
		return nil, fmt.Errorf("%w: no ledger candidate source", ErrInvalidSource)
	}

	records, err := s.loadRecords(ctx, src, ingestID)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("%w: the selection contains no records", ErrInvalidSource)
	}
	if len(records) > maxMatchRecords {
		return nil, fmt.Errorf("%w: %d records, the limit for one pass is %d; narrow the selection with ingest_id",
			ErrTooManyRecords, len(records), maxMatchRecords)
	}

	tolerance, err := s.toleranceFor(src, cfg)
	if err != nil {
		return nil, err
	}
	toleranceBps, err := toleranceBpsFor(cfg)
	if err != nil {
		return nil, err
	}

	run := &Run{
		ID:          newID("run_"),
		SourceID:    src.ID,
		IngestID:    ingestID,
		Status:      RunRunning,
		Config:      cfg,
		RecordCount: len(records),
		CreatedAt:   s.now(),
	}
	if err := s.Store.CreateRun(ctx, run); err != nil {
		return nil, err
	}

	fail := func(cause error) (*Run, error) {
		run.Status = RunFailed
		run.Error = cause.Error()
		finished := s.now()
		run.FinishedAt = &finished
		if uerr := s.Store.UpdateRun(ctx, run); uerr != nil {
			// Report the original failure; the update failure is secondary and
			// masking the cause would send the caller looking in the wrong place.
			return run, cause
		}
		return run, cause
	}

	from, to := recordSpan(records, cfg.Window)
	precision := src.Precision
	if precision <= 0 {
		precision = 100
	}

	// The pool is fetched at this precision and the records are compared as they
	// were stored. If any record was parsed at another precision the comparison
	// would be between different units, which is a wrong pair that looks like a
	// right one. Better to refuse the pass and say which row.
	recordPrecisions := make([]int, 0, len(records))
	recordIDs := make([]string, 0, len(records))
	for _, r := range records {
		recordPrecisions = append(recordPrecisions, r.Precision)
		recordIDs = append(recordIDs, r.ID)
	}
	if err := checkPrecision("record", precision, recordPrecisions, recordIDs); err != nil {
		return fail(err)
	}

	// A provider that can scope by ledger is preferred. Without this, the pool
	// would contain transactions from every ledger in the database with the
	// same currency, and the matcher's ledger key would silently discard them
	// as unstamped — a pass that looks clean but has no candidates at all.
	ledgerID := src.ScopedLedgerID()
	var pool []*Candidate
	if scoped, ok := cands.(LedgerCandidateSource); ok {
		pool, err = scoped.CandidatesForLedger(ctx, ledgerID, src.Currency, precision, from, to)
	} else {
		pool, err = cands.Candidates(ctx, src.Currency, precision, from, to)
		for _, c := range pool {
			if c != nil && c.LedgerID == "" {
				c.LedgerID = ledgerID
			}
		}
	}
	if err != nil {
		return fail(fmt.Errorf("load ledger candidates: %w", err))
	}
	if len(pool) > maxCandidateFetch {
		return fail(fmt.Errorf("%w: %d ledger candidates, the limit for one pass is %d",
			ErrTooManyRecords, len(pool), maxCandidateFetch))
	}
	run.CandidateCnt = len(pool)

	// A source reconciles one ledger. Records arrived from that source, so
	// their ledger is the source's even when the stored row predates the field;
	// candidates are stamped by their provider when it knows the ledger. An
	// unstamped candidate stays unstamped and is treated as the default ledger,
	// which is what a pre-scope caller intended.
	for _, r := range records {
		if r.LedgerID == "" {
			r.LedgerID = ledgerID
		}
	}

	result := Match(records, pool, MatchConfig{
		LedgerID:     ledgerID,
		Tolerance:    tolerance,
		ToleranceBps: toleranceBps,
		Window:       cfg.Window,
		MinScore:     cfg.MinScore,
		AutoScore:    cfg.AutoScore,
		AllowGroups:  cfg.AllowGroups,
		MaxGroupSize: cfg.MaxGroupSize,
	})

	stored, err := toStoredPairs(run, records, result)
	if err != nil {
		return fail(err)
	}
	if err := s.Store.SavePairs(ctx, run.ID, stored); err != nil {
		return fail(err)
	}

	// The findings come from the same pass, so they can never disagree with the
	// pairs: an exception is a fact about this run, not a second opinion.
	periodFrom, periodTo := periodOf(records)
	exceptions := DetectExceptions(ExceptionInput{
		Run:       run,
		Source:    src,
		Records:   records,
		Pairs:     result.Pairs,
		Unmatched: result.Unmatched,
		Orphans:   OrphansInPeriod(pool, result.Consumed, periodFrom, periodTo),
		Now:       s.now(),
	})
	if err := s.Store.SaveExceptions(ctx, run.ID, exceptions); err != nil {
		return fail(err)
	}
	cases := BuildCases(run, records, pool, result.Pairs, exceptions, precision)
	if err := s.Store.SaveCases(ctx, run.ID, cases); err != nil {
		return fail(err)
	}

	counts := Tally(result.Pairs)
	run.Matched = counts.Matched
	run.Review = counts.Review
	run.Ambiguous = counts.Ambiguous
	run.Unmatched = len(result.Unmatched)
	run.Status = RunCompleted
	finished := s.now()
	run.FinishedAt = &finished
	if err := s.Store.UpdateRun(ctx, run); err != nil {
		return run, err
	}
	return run, nil
}

// loadRecords reads the selection, bounded by maxMatchRecords.
func (s *Service) loadRecords(ctx context.Context, src *Source, ingestID string) ([]*Record, error) {
	if ingestID != "" {
		ing, err := s.Store.Ingest(ctx, ingestID)
		if err != nil {
			return nil, err
		}
		// A run against another source's ingest would attribute one client's
		// statement to another client's configuration.
		if ing.SourceID != src.ID {
			return nil, fmt.Errorf("%w: ingest %s belongs to source %s",
				ErrInvalidSource, ingestID, ing.SourceID)
		}
	}

	var out []*Record
	for offset := 0; ; offset += pageSize {
		var batch []*Record
		var err error
		if ingestID != "" {
			batch, err = s.Store.Records(ctx, ingestID, pageSize, offset)
		} else {
			batch, err = s.Store.RecordsBySource(ctx, src.ID, pageSize, offset)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < pageSize || len(out) > maxMatchRecords {
			break
		}
	}
	return out, nil
}

// toleranceFor turns the configured decimal into exact minor units.
//
// The conversion happens here, at the boundary, and not earlier: a tolerance
// stored as a float would already have lost the precision the comparison
// depends on.
func (s *Service) toleranceFor(src *Source, cfg RunConfig) (*big.Int, error) {
	if cfg.Tolerance == "" {
		return new(big.Int), nil
	}
	precision := src.Precision
	if precision <= 0 {
		precision = 100
	}
	minor, err := ParseAmount(cfg.Tolerance, precision, FormatPlain)
	if err != nil {
		return nil, fmt.Errorf("%w: tolerance %q: %v", ErrInvalidSource, cfg.Tolerance, err)
	}
	return new(big.Int).Abs(minor), nil
}

// toleranceBpsFor turns the configured percentage into basis points,
// rejecting malformed values before a run row is created.
func toleranceBpsFor(cfg RunConfig) (int, error) {
	if cfg.TolerancePercent == "" {
		return 0, nil
	}
	bps, err := ParseTolerancePercent(cfg.TolerancePercent)
	if err != nil {
		return 0, fmt.Errorf("%w: tolerance_percent %q: %v", ErrInvalidSource, cfg.TolerancePercent, err)
	}
	return bps, nil
}

// recordSpan is the window of ledger transactions worth loading: the records'
// own range widened by the matcher's window, because a settlement can post
// before or after the statement line it settles.
func recordSpan(records []*Record, window time.Duration) (time.Time, time.Time) {
	if window <= 0 {
		window = DefaultWindow
	}
	from, to := records[0].OccurredAt, records[0].OccurredAt
	for _, r := range records {
		if r.OccurredAt.Before(from) {
			from = r.OccurredAt
		}
		if r.OccurredAt.After(to) {
			to = r.OccurredAt
		}
	}
	return from.Add(-window), to.Add(window)
}

// toStoredPairs converts matcher output into rows, attaching the provider id so a
// reviewer sees which statement line they are judging.
func toStoredPairs(run *Run, records []*Record, result *MatchResult) ([]*StoredPair, error) {
	byID := make(map[string]*Record, len(records))
	for _, r := range records {
		byID[r.ID] = r
	}

	out := make([]*StoredPair, 0, len(result.Pairs)+len(result.Unmatched))
	for _, p := range result.Pairs {
		rec, ok := byID[p.ExternalID]
		if !ok {
			// The matcher only ever returns ids it was given, so this means a
			// bug upstream. Failing beats storing a pair pointing at nothing.
			return nil, fmt.Errorf("match returned an unknown record %q", p.ExternalID)
		}
		out = append(out, &StoredPair{
			RunID:       run.ID,
			SourceID:    run.SourceID,
			RecordID:    p.ExternalID,
			ExternalID:  rec.ExternalID,
			InternalIDs: p.InternalIDs,
			Score:       p.Score,
			Status:      p.Status,
			Signals:     p.Signals,
			AmountDiff:  p.AmountDiff,
			TimeDiff:    p.TimeDiff,
			Grouped:     p.Grouped,
			CreatedAt:   run.CreatedAt,
		})
	}

	// Every record the matcher could not explain is stored too, with no ledger
	// side. Without these the run knows how many lines are open but not which,
	// and the operator's next question has no answer.
	for _, id := range result.Unmatched {
		rec, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("match reported an unknown unmatched record %q", id)
		}
		out = append(out, &StoredPair{
			RunID:      run.ID,
			SourceID:   run.SourceID,
			RecordID:   id,
			ExternalID: rec.ExternalID,
			Status:     PairUnmatched,
			Signals:    []Signal{},
			AmountDiff: new(big.Int).Set(rec.Amount),
			CreatedAt:  run.CreatedAt,
		})
	}
	return out, nil
}
