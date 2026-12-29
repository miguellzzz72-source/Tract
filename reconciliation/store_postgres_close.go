package reconciliation

// The durable half of the close store.
//
// Two choices here are worth stating because both of them are about a record
// that has to survive an audit:
//
//   - The five amounts are NUMERIC, not BIGINT. They are aggregates of exact
//     integers, and an aggregate of many amounts can exceed int64 even when no
//     single amount can. NUMERIC is exact and unbounded, so the column cannot
//     silently wrap where the Go value did not.
//   - The period is DATE, not TIMESTAMPTZ. A close covers days; storing an
//     instant invites a reader in another timezone to see the period start on
//     the wrong day, and a period that shifts by a day is a different period.
//
// reconciliation_closes_run_idx is UNIQUE: one run, one close. A second insert
// loses on the index instead of overwriting a signed statement, which is the
// only behaviour that keeps the record trustworthy.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/lib/pq"
)

// closeRunIndex is the unique index guarding one close per run.
const closeRunIndex = "reconciliation_closes_run_idx"

const closeColumns = `id, run_id, source_id, currency, precision,
	period_start, period_end,
	statement_total, ledger_total, difference, adjustment_total, residual,
	matched, review, ambiguous, unmatched,
	exceptions_total, exceptions_open, exceptions_high, exceptions_medium, exceptions_low,
	adjustments_draft, adjustments_approved, adjustments_rejected,
	open_exception_ids, approved_adjustment_ids,
	COALESCE(note, ''), closed_by, COALESCE(closed_by_key, ''), closed_at, status,
	auto_matched`

// CreateClose stores a signed close.
func (s *PostgresStore) CreateClose(ctx context.Context, c *Close) error {
	if c == nil {
		return fmt.Errorf("%w: nil close", ErrCloseBlocked)
	}
	if err := validateClose(c); err != nil {
		return err
	}
	if c.ID == "" {
		c.ID = newID("cls_")
	}
	c.Status = CloseClosed

	if err := s.requireOwned(ctx, s.db, ownedRuns, ErrNoRun, c.RunID); err != nil {
		return err
	}
	if err := s.requireOwned(ctx, s.db, ownedSources, ErrNoSource, c.SourceID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.reconciliation_closes
			(id, run_id, source_id, currency, precision,
			 period_start, period_end,
			 statement_total, ledger_total, difference, adjustment_total, residual,
			 matched, review, ambiguous, unmatched,
			 exceptions_total, exceptions_open, exceptions_high, exceptions_medium,
			 exceptions_low, adjustments_draft, adjustments_approved, adjustments_rejected,
			 open_exception_ids, approved_adjustment_ids,
			 note, closed_by, closed_by_key, closed_at, status, auto_matched, owner_id)
		VALUES ($1,$2,$3,$4,$5,
			$6::date,$7::date,
			$8::numeric,$9::numeric,$10::numeric,$11::numeric,$12::numeric,
			$13,$14,$15,$16,
			$17,$18,$19,$20,$21,$22,$23,$24,
			$25::text[],$26::text[],
			$27,$28,$29,$30,$31,$32,$33)`,
		c.ID, c.RunID, c.SourceID, c.Currency, c.Precision,
		c.PeriodStart.UTC().Format("2006-01-02"), c.PeriodEnd.UTC().Format("2006-01-02"),
		amountString(c.StatementTotal), amountString(c.LedgerTotal),
		amountString(c.Difference), amountString(c.AdjustmentTotal),
		amountString(c.Residual),
		c.Matched, c.Review, c.Ambiguous, c.Unmatched,
		c.ExceptionsTotal, c.ExceptionsOpen, c.ExceptionsHigh, c.ExceptionsMedium,
		c.ExceptionsLow, c.AdjustmentsDraft, c.AdjustmentsApproved,
		c.AdjustmentsRejected,
		pqStringArray(c.OpenExceptionIDs), pqStringArray(c.ApprovedAdjustmentIDs),
		c.Note, c.ClosedBy, c.ClosedByKey, c.ClosedAt, c.Status, c.AutoMatched, s.owner)
	if err != nil {
		if isUniqueViolationOn(err, closeRunIndex) {
			return fmt.Errorf("%w: %s", ErrAlreadyClosed, c.RunID)
		}
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: close %s", ErrAlreadyExists, c.ID)
		}
		return fmt.Errorf("insert close: %w", err)
	}
	return nil
}

// Close returns one close by identifier.
func (s *PostgresStore) Close(ctx context.Context, id string) (*Close, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+closeColumns+` FROM tract.reconciliation_closes WHERE id = $1 AND owner_id = $2`, id, s.owner)
	return scanClose(row)
}

// CloseForRun returns the close of one run.
func (s *PostgresStore) CloseForRun(ctx context.Context, runID string) (*Close, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+closeColumns+` FROM tract.reconciliation_closes WHERE run_id = $1 AND owner_id = $2`, runID, s.owner)
	return scanClose(row)
}

// Closes lists closes, newest first.
func (s *PostgresStore) Closes(ctx context.Context, sourceID string, limit, offset int) ([]*Close, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+closeColumns+`
		FROM tract.reconciliation_closes
		WHERE owner_id = $4 AND ($1 = '' OR source_id = $1)
		ORDER BY closed_at DESC, id DESC
		LIMIT NULLIF($2, 0) OFFSET $3`, sourceID, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list closes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	// make with a negative capacity panics. limit is a caller's parameter, so it is
	// a caller's mistake to survive, not to crash on.
	capHint := limit
	if capHint < 0 {
		capHint = 0
	}
	out := make([]*Close, 0, capHint)
	for rows.Next() {
		c, err := scanClose(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// scanClose reads a close row.
func scanClose(row scanner) (*Close, error) {
	var (
		c                      Close
		periodStart, periodEnd time.Time
		statement, ledger      string
		difference, adjust     string
		residual               string
		openIDs, approvedIDs   pq.StringArray
	)
	err := row.Scan(&c.ID, &c.RunID, &c.SourceID, &c.Currency, &c.Precision,
		&periodStart, &periodEnd,
		&statement, &ledger, &difference, &adjust, &residual,
		&c.Matched, &c.Review, &c.Ambiguous, &c.Unmatched,
		&c.ExceptionsTotal, &c.ExceptionsOpen, &c.ExceptionsHigh, &c.ExceptionsMedium,
		&c.ExceptionsLow, &c.AdjustmentsDraft, &c.AdjustmentsApproved,
		&c.AdjustmentsRejected, &openIDs, &approvedIDs,
		&c.Note, &c.ClosedBy, &c.ClosedByKey, &c.ClosedAt, &c.Status, &c.AutoMatched)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoClose
	}
	if err != nil {
		return nil, fmt.Errorf("scan close: %w", err)
	}

	c.PeriodStart, c.PeriodEnd = periodStart, periodEnd
	c.OpenExceptionIDs = []string(openIDs)
	c.ApprovedAdjustmentIDs = []string(approvedIDs)
	if c.OpenExceptionIDs == nil {
		c.OpenExceptionIDs = []string{}
	}
	if c.ApprovedAdjustmentIDs == nil {
		c.ApprovedAdjustmentIDs = []string{}
	}

	for _, f := range []struct {
		raw  string
		into **big.Int
		name string
	}{
		{statement, &c.StatementTotal, "statement_total"},
		{ledger, &c.LedgerTotal, "ledger_total"},
		{difference, &c.Difference, "difference"},
		{adjust, &c.AdjustmentTotal, "adjustment_total"},
		{residual, &c.Residual, "residual"},
	} {
		v, ok := new(big.Int).SetString(strings.TrimSpace(f.raw), 10)
		if !ok {
			return nil, fmt.Errorf("scan close %s: %s is not an integer (%q)", c.ID, f.name, f.raw)
		}
		*f.into = v
	}
	return &c, nil
}

// amountString renders an amount for a NUMERIC column. It sends the exact
// integer as text so nothing downstream can reinterpret it as a float.
func amountString(v *big.Int) string {
	if v == nil {
		return "0"
	}
	return v.String()
}
