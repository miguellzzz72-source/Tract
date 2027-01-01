package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

const (
	recurrenceColumns = `r.recurrence_id, r.owner_id, r.plan_id, r.interval, r.amount_cents, r.payer_name, r.payer_email, r.first_due, r.created_at, r.ended_at, r.extra_users, r.extra_connections`
	chargeColumns     = `c.charge_id, c.recurrence_id, c.due, c.status, c.claimed_at, c.settled_at, c.settled_by, c.reminded_at, c.bank_line, c.kind, c.amount_cents, c.lines`
	receiptQuery      = `SELECT ` + chargeColumns + `, ` + recurrenceColumns + `
		FROM tract.billing_charges c JOIN tract.billing_recurrences r ON r.recurrence_id = c.recurrence_id `
)

// Days come back in the session's time zone, and are compared as days in UTC.
func recurrenceFields(r *Recurrence) []any {
	return []any{&r.ID, &r.OwnerID, &r.PlanID, &r.Interval, &r.AmountCents, &r.Payer.Name, &r.Payer.Email, utc{&r.FirstDue}, &r.CreatedAt, &r.EndedAt,
		&r.Extras.Users, &r.Extras.Connections}
}

func chargeFields(c *Charge) []any {
	return []any{&c.ID, &c.RecurrenceID, utc{&c.Due}, &c.Status, &c.ClaimedAt, &c.SettledAt, &c.SettledBy, &c.RemindedAt, &c.BankLine, &c.Kind, &c.AmountCents, &c.Lines}
}

type utc struct{ at *time.Time }

func (u utc) Scan(value any) error {
	at, ok := value.(time.Time)
	if !ok {
		return fmt.Errorf("a due date came as %T", value)
	}
	*u.at = at.UTC()
	return nil
}

func (s *PostgresStore) StartRecurrence(ctx context.Context, r *Recurrence, first *Charge) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("start recurrence: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO tract.billing_recurrences
			(recurrence_id, owner_id, plan_id, interval, amount_cents, payer_name, payer_email, first_due, created_at, extra_users, extra_connections)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		r.ID, r.OwnerID, r.PlanID, r.Interval, r.AmountCents, r.Payer.Name, r.Payer.Email, r.FirstDue, r.CreatedAt, r.Extras.Users, r.Extras.Connections)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Constraint == "billing_recurrences_open_key" {
		return ErrRecurrenceOpen
	}
	if err != nil {
		return fmt.Errorf("start recurrence: %w", err)
	}
	if err := addCharge(ctx, tx, first); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("start recurrence: %w", err)
	}
	return nil
}

func addCharge(ctx context.Context, db interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}, c *Charge) error {
	if _, err := db.ExecContext(ctx, `
		INSERT INTO tract.billing_charges (charge_id, recurrence_id, due, amount_cents) VALUES ($1, $2, $3, $4)
		ON CONFLICT (recurrence_id, due) WHERE kind = 'plan' DO NOTHING`, c.ID, c.RecurrenceID, c.Due, c.AmountCents); err != nil {
		return fmt.Errorf("add charge: %w", err)
	}
	return nil
}

func (s *PostgresStore) AddCharge(ctx context.Context, c *Charge) error {
	return addCharge(ctx, s.db, c)
}

// listRows runs a query and reads each row into what fields points at.
func listRows[T any](ctx context.Context, db *sql.DB, fields func(*T) []any, query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list charges: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []T{}
	for rows.Next() {
		var item T
		if err := rows.Scan(fields(&item)...); err != nil {
			return nil, fmt.Errorf("read charge: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list charges: %w", err)
	}
	return out, nil
}

func (s *PostgresStore) openRecurrences(ctx context.Context, where string, args ...any) ([]*Recurrence, error) {
	found, err := listRows(ctx, s.db, recurrenceFields, `
		SELECT `+recurrenceColumns+` FROM tract.billing_recurrences r WHERE r.ended_at IS NULL`+where+` ORDER BY r.created_at`, args...)
	out := make([]*Recurrence, len(found))
	for i := range found {
		out[i] = &found[i]
	}
	return out, err
}

func (s *PostgresStore) OpenRecurrence(ctx context.Context, ownerID string) (*Recurrence, error) {
	found, err := s.openRecurrences(ctx, ` AND r.owner_id = $1`, ownerID)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return found[0], nil
}

func (s *PostgresStore) OpenRecurrences(ctx context.Context) ([]*Recurrence, error) {
	return s.openRecurrences(ctx, ``)
}

func (s *PostgresStore) EndRecurrence(ctx context.Context, id string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, `
		WITH ended AS (
			UPDATE tract.billing_recurrences SET ended_at = COALESCE(ended_at, $2) WHERE recurrence_id = $1
		)
		DELETE FROM tract.billing_charges WHERE recurrence_id = $1 AND kind = 'plan' AND status = 'open' AND claimed_at IS NULL`, id, at); err != nil {
		return fmt.Errorf("end recurrence: %w", err)
	}
	return nil
}

func (s *PostgresStore) Charges(ctx context.Context, recurrenceID string) ([]Charge, error) {
	return listRows(ctx, s.db, chargeFields,
		`SELECT `+chargeColumns+` FROM tract.billing_charges c WHERE c.recurrence_id = $1 AND c.kind = 'plan' ORDER BY c.due DESC`, recurrenceID)
}

func receiptFields(r *Receipt) []any {
	return append(chargeFields(&r.Charge), recurrenceFields(&r.Recurrence)...)
}

func (s *PostgresStore) Receipt(ctx context.Context, chargeID string) (*Receipt, error) {
	found, err := listRows(ctx, s.db, receiptFields, receiptQuery+`WHERE c.charge_id = $1`, chargeID)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, ErrNoCharge
	}
	return &found[0], nil
}

func (s *PostgresStore) Receipts(ctx context.Context, limit int) ([]Receipt, error) {
	return listRows(ctx, s.db, receiptFields, receiptQuery+`
		ORDER BY c.status <> 'open', c.claimed_at IS NULL, c.settled_at DESC NULLS LAST, c.due, c.charge_id LIMIT $1`, limit)
}

func (s *PostgresStore) ClaimCharge(ctx context.Context, ownerID, chargeID string, at time.Time) error {
	return s.changeCharge(ctx, `
		UPDATE tract.billing_charges c SET claimed_at = COALESCE(c.claimed_at, $3)
		FROM tract.billing_recurrences r
		WHERE r.recurrence_id = c.recurrence_id AND r.owner_id = $1 AND c.charge_id = $2 AND c.status = 'open'`, ownerID, chargeID, at)
}

func (s *PostgresStore) SettleCharge(ctx context.Context, found Charge, due *time.Time) error {
	err := s.changeCharge(ctx, `
		WITH moved AS (
			UPDATE tract.billing_recurrences r SET first_due = $5::timestamptz
			FROM tract.billing_charges c
			WHERE c.charge_id = $1 AND r.recurrence_id = c.recurrence_id AND $5::timestamptz IS NOT NULL
		)
		UPDATE tract.billing_charges SET status = $2, settled_by = $3, settled_at = $4,
			due = COALESCE($5::timestamptz, due), claimed_at = CASE WHEN $2 = 'open' THEN NULL ELSE claimed_at END, bank_line = $6
		WHERE charge_id = $1`, found.ID, string(found.Status), found.SettledBy, found.SettledAt, nullTime(due), found.BankLine)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Constraint == "billing_charges_bank_line_key" {
		return ErrLineUsed
	}
	return err
}

func (s *PostgresStore) UsedLines(ctx context.Context) (map[string]bool, error) {
	lines, err := listRows(ctx, s.db, func(line *string) []any { return []any{line} },
		`SELECT bank_line FROM tract.billing_charges WHERE bank_line <> ''`)
	used := make(map[string]bool, len(lines))
	for _, line := range lines {
		used[line] = true
	}
	return used, err
}

func (s *PostgresStore) MarkReminded(ctx context.Context, chargeID string, at time.Time) error {
	return s.changeCharge(ctx, `UPDATE tract.billing_charges SET reminded_at = $2 WHERE charge_id = $1`, chargeID, at)
}

func (s *PostgresStore) changeCharge(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("change charge: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("change charge: %w", err)
	} else if n == 0 {
		return ErrNoCharge
	}
	return nil
}
