package reconciliation

// The durable half of the pilot report: one query that returns exactly the
// closes a report needs. The run finish time is joined in rather than stored
// on the close, because it belongs to the run and duplicating it would create
// a second copy that could disagree with the first.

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

const pilotCloseColumns = `c.id, c.run_id, c.source_id, c.currency, c.precision,
	c.period_start, c.period_end,
	c.statement_total, c.ledger_total, c.difference, c.adjustment_total, c.residual,
	c.matched, c.review, c.ambiguous, c.unmatched,
	c.exceptions_total, c.exceptions_open, c.exceptions_high, c.exceptions_medium, c.exceptions_low,
	c.adjustments_draft, c.adjustments_approved, c.adjustments_rejected,
	c.open_exception_ids, c.approved_adjustment_ids,
	COALESCE(c.note, ''), c.closed_by, COALESCE(c.closed_by_key, ''), c.closed_at, c.status,
	c.auto_matched, r.finished_at`

// PilotCloses returns the signed closes that overlap [from, to].
func (s *PostgresStore) PilotCloses(ctx context.Context, sourceID string, from, to time.Time) ([]*PilotClose, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+pilotCloseColumns+`
		FROM tract.reconciliation_closes c
		LEFT JOIN tract.reconciliation_runs r ON r.id = c.run_id AND r.owner_id = c.owner_id
		WHERE c.owner_id = $4
		  AND ($1 = '' OR c.source_id = $1)
		  AND c.period_end >= $2::date
		  AND c.period_start <= $3::date
		ORDER BY c.period_start ASC, c.closed_at ASC, c.id ASC`,
		sourceID,
		dateOnly(from).Format("2006-01-02"),
		dateOnly(to).Format("2006-01-02"),
		s.owner)
	if err != nil {
		return nil, fmt.Errorf("list pilot closes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*PilotClose, 0)
	for rows.Next() {
		pc, err := scanPilotClose(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pc)
	}
	return out, rows.Err()
}

// scanPilotClose reads the close columns plus the run finish time. It mirrors
// scanClose rather than sharing it because the extra column changes the scan
// target list, and a misaligned scan is exactly the kind of defect that would
// make a report lie quietly.
func scanPilotClose(row scanner) (*PilotClose, error) {
	var (
		c                      Close
		periodStart, periodEnd time.Time
		statement, ledger      string
		difference, adjust     string
		residual               string
		openIDs, approvedIDs   pq.StringArray
		finishedAt             sql.NullTime
	)
	err := row.Scan(&c.ID, &c.RunID, &c.SourceID, &c.Currency, &c.Precision,
		&periodStart, &periodEnd,
		&statement, &ledger, &difference, &adjust, &residual,
		&c.Matched, &c.Review, &c.Ambiguous, &c.Unmatched,
		&c.ExceptionsTotal, &c.ExceptionsOpen, &c.ExceptionsHigh, &c.ExceptionsMedium,
		&c.ExceptionsLow, &c.AdjustmentsDraft, &c.AdjustmentsApproved,
		&c.AdjustmentsRejected, &openIDs, &approvedIDs,
		&c.Note, &c.ClosedBy, &c.ClosedByKey, &c.ClosedAt, &c.Status,
		&c.AutoMatched, &finishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoClose
	}
	if err != nil {
		return nil, fmt.Errorf("scan pilot close: %w", err)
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
			return nil, fmt.Errorf("scan pilot close %s: %s is not an integer (%q)", c.ID, f.name, f.raw)
		}
		*f.into = v
	}

	pc := &PilotClose{Close: &c}
	if finishedAt.Valid {
		at := finishedAt.Time
		pc.RunFinishedAt = &at
	}
	return pc, nil
}
