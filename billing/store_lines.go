package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *PostgresStore) StartCounting(ctx context.Context, ownerID, period string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE tract.billing_usage SET before_plan = lines, updated_at = $3 WHERE owner_id = $1 AND period = $2`, ownerID, period, at.UTC()); err != nil {
		return fmt.Errorf("start counting: %w", err)
	}
	return nil
}

// LicenseKey answers the sealed key that signs licences, which is fresh the first time.
func (s *PostgresStore) LicenseKey(ctx context.Context, fresh string) (kept string, err error) {
	if _, err = s.db.ExecContext(ctx, `INSERT INTO tract.billing_license_key (private_key) VALUES ($1) ON CONFLICT DO NOTHING`, fresh); err == nil {
		err = s.db.QueryRowContext(ctx, `SELECT private_key FROM tract.billing_license_key`).Scan(&kept)
	}
	if err != nil {
		return "", fmt.Errorf("license key: %w", err)
	}
	return kept, nil
}

const toCharge = ` FROM tract.billing_usage WHERE over_cents > 0 AND over_charge = '' AND period < $1`

func (s *PostgresStore) Owing(ctx context.Context, before string) ([]string, error) {
	return listRows(ctx, s.db, func(owner *string) []any { return []any{owner} }, `SELECT DISTINCT owner_id`+toCharge, before)
}

func (s *PostgresStore) ChargeLines(ctx context.Context, ownerID, before string, least int64, c *Charge) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Two requests at once: the second waits here for the rows and then finds none.
	err = tx.QueryRowContext(ctx, `
		WITH taken AS (
			UPDATE tract.billing_usage SET over_charge = $3
			WHERE owner_id = $2 AND over_cents > 0 AND over_charge = '' AND period < $1
			RETURNING over_lines, over_cents
		)
		INSERT INTO tract.billing_charges (charge_id, recurrence_id, due, kind, amount_cents, lines)
		SELECT $3, (SELECT recurrence_id FROM tract.billing_recurrences WHERE owner_id = $2 ORDER BY created_at DESC LIMIT 1),
			$4, 'lines', SUM(over_cents), SUM(over_lines)
		FROM taken
		HAVING SUM(over_cents) >= $5 AND EXISTS (SELECT 1 FROM tract.billing_recurrences WHERE owner_id = $2)
		RETURNING recurrence_id, amount_cents, lines`, before, ownerID, c.ID, c.Due, least).
		Scan(&c.RecurrenceID, &c.AmountCents, &c.Lines)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *PostgresStore) LineReceipts(ctx context.Context, ownerID string) ([]Receipt, error) {
	return listRows(ctx, s.db, receiptFields, receiptQuery+`
		WHERE c.kind = 'lines' AND ($1 = '' OR r.owner_id = $1) ORDER BY c.due DESC, c.charge_id LIMIT $2`, ownerID, maxReceipts)
}
