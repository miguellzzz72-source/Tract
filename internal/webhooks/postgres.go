package webhooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// PostgresStore is the durable Store. It shares the API's connection pool.
type PostgresStore struct{ db *sql.DB }

// NewPostgresStore wraps an existing pool.
func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

const webhookColumns = `w.webhook_id, w.owner_id, w.url, w.description, w.events, w.active, w.gave_up_at, w.failing_since, w.created_at, w.updated_at, w.secret`

func webhookFields(w *Webhook) []any {
	return []any{&w.ID, &w.OwnerID, &w.URL, &w.Description, pq.Array(&w.Events), &w.Active, &w.GaveUpAt, &w.FailingSince, &w.CreatedAt, &w.UpdatedAt, &w.sealed}
}

const deliveryColumns = `d.delivery_id, d.webhook_id, d.event_id, d.event, d.status, d.attempts, d.response, d.problem, d.next_at, d.last_at, d.created_at`

func deliveryFields(d *Delivery) []any {
	return []any{&d.ID, &d.WebhookID, &d.EventID, &d.Event, &d.Status, &d.Attempts, &d.Response, &d.Problem, &d.NextAt, &d.LastAt, &d.CreatedAt}
}

// found turns no row into ErrNotFound, and says what was being done in any other error.
func found(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("webhooks: %s: %w", what, err)
	}
	return nil
}

func (s *PostgresStore) inTx(ctx context.Context, what string, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("webhooks: %s: %w", what, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		if errors.Is(err, ErrLimit) || errors.Is(err, ErrNotFound) {
			return err
		}
		return fmt.Errorf("webhooks: %s: %w", what, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("webhooks: %s: %w", what, err)
	}
	return nil
}

func (s *PostgresStore) Create(ctx context.Context, w *Webhook, limit int) error {
	return s.inTx(ctx, "create", func(tx *sql.Tx) error {
		// Two at once would both see room for one.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('tract.account_webhooks ' || $1))`, w.OwnerID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tract.account_webhooks WHERE owner_id = $1`, w.OwnerID).Scan(&n); err != nil {
			return err
		}
		if n >= limit {
			return ErrLimit
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO tract.account_webhooks (webhook_id, owner_id, url, description, events, active, secret, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			w.ID, w.OwnerID, w.URL, w.Description, pq.Array(w.Events), w.Active, w.sealed, w.CreatedAt, w.UpdatedAt)
		return err
	})
}

func (s *PostgresStore) List(ctx context.Context, ownerID string) ([]*Webhook, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+webhookColumns+` FROM tract.account_webhooks w WHERE w.owner_id = $1 ORDER BY w.created_at, w.webhook_id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("webhooks: list: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []*Webhook{}
	for rows.Next() {
		var w Webhook
		if err := rows.Scan(webhookFields(&w)...); err != nil {
			return nil, fmt.Errorf("webhooks: list: %w", err)
		}
		out = append(out, &w)
	}
	return out, found(rows.Err(), "list")
}

func (s *PostgresStore) Get(ctx context.Context, ownerID, id string) (*Webhook, error) {
	var w Webhook
	err := s.db.QueryRowContext(ctx, `SELECT `+webhookColumns+` FROM tract.account_webhooks w WHERE w.owner_id = $1 AND w.webhook_id = $2`, ownerID, id).Scan(webhookFields(&w)...)
	return &w, found(err, "load")
}

const stopDeliveries = `UPDATE tract.account_webhook_deliveries SET status = 'failed', problem = '` + offProblem + `', next_at = NULL
	WHERE webhook_id = $1 AND status = 'pending'`

func (s *PostgresStore) Update(ctx context.Context, w *Webhook) error {
	return s.inTx(ctx, "update", func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE tract.account_webhooks
			SET url = $3, description = $4, events = $5, active = $6, gave_up_at = $7, failing_since = $8, secret = $9, updated_at = $10
			WHERE owner_id = $1 AND webhook_id = $2`,
			w.OwnerID, w.ID, w.URL, w.Description, pq.Array(w.Events), w.Active, w.GaveUpAt, w.FailingSince, w.sealed, w.UpdatedAt)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, ErrNotFound)
		}
		if !w.Active {
			_, err = tx.ExecContext(ctx, stopDeliveries, w.ID)
		}
		return err
	})
}

func (s *PostgresStore) Delete(ctx context.Context, ownerID, id string) (*Webhook, error) {
	var w Webhook
	err := s.db.QueryRowContext(ctx, `DELETE FROM tract.account_webhooks w WHERE w.owner_id = $1 AND w.webhook_id = $2 RETURNING `+webhookColumns, ownerID, id).Scan(webhookFields(&w)...)
	return &w, found(err, "delete")
}

func (s *PostgresStore) AddDeliveries(ctx context.Context, list []*Delivery) error {
	return s.inTx(ctx, "add deliveries", func(tx *sql.Tx) error {
		for _, d := range list {
			// An address that was deleted a moment ago has nothing to get.
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO tract.account_webhook_deliveries (delivery_id, webhook_id, event_id, event, status, next_at, created_at, payload)
				SELECT $1, w.webhook_id, $3, $4, $5, $6, $7, $8 FROM tract.account_webhooks w WHERE w.webhook_id = $2`,
				d.ID, d.WebhookID, d.EventID, d.Event, d.Status, d.NextAt, d.CreatedAt, string(d.Payload)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *PostgresStore) query(ctx context.Context, what, query string, args ...any) ([]*Delivery, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("webhooks: %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	out := []*Delivery{}
	for rows.Next() {
		var d Delivery
		if err := rows.Scan(deliveryFields(&d)...); err != nil {
			return nil, fmt.Errorf("webhooks: %s: %w", what, err)
		}
		out = append(out, &d)
	}
	return out, found(rows.Err(), what)
}

func (s *PostgresStore) Deliveries(ctx context.Context, webhookID, status, before string, limit int) ([]*Delivery, error) {
	return s.query(ctx, "list deliveries", `
		SELECT `+deliveryColumns+` FROM tract.account_webhook_deliveries d
		WHERE d.webhook_id = $1 AND ($2 = '' OR d.status = $2)
			AND ($3 = '' OR d.seq < (SELECT seq FROM tract.account_webhook_deliveries WHERE delivery_id = $3))
		ORDER BY d.seq DESC LIMIT $4`, webhookID, status, before, limit)
}

func (s *PostgresStore) Delivery(ctx context.Context, ownerID, webhookID, id string) (*Delivery, error) {
	var d Delivery
	var payload string
	err := s.db.QueryRowContext(ctx, `
		SELECT `+deliveryColumns+`, d.payload FROM tract.account_webhook_deliveries d
		JOIN tract.account_webhooks w ON w.webhook_id = d.webhook_id
		WHERE w.owner_id = $1 AND d.webhook_id = $2 AND d.delivery_id = $3`, ownerID, webhookID, id).Scan(append(deliveryFields(&d), &payload)...)
	d.Payload = json.RawMessage(payload)
	return &d, found(err, "load a delivery")
}

func (s *PostgresStore) Claim(ctx context.Context, id string, attempt int, now time.Time) (*Delivery, *Webhook, error) {
	var d Delivery
	var w Webhook
	var payload string
	err := s.db.QueryRowContext(ctx, `
		UPDATE tract.account_webhook_deliveries d SET attempts = d.attempts + 1, next_at = $3
		FROM tract.account_webhooks w
		WHERE d.delivery_id = $1 AND d.attempts = $2 AND d.status = 'pending' AND w.webhook_id = d.webhook_id AND w.active
		RETURNING `+deliveryColumns+`, d.payload, `+webhookColumns, id, attempt, now).
		Scan(append(append(deliveryFields(&d), &payload), webhookFields(&w)...)...)
	d.Payload = json.RawMessage(payload)
	return &d, &w, found(err, "claim a delivery")
}

func (s *PostgresStore) Settle(ctx context.Context, d *Delivery, w *Webhook) error {
	return s.inTx(ctx, "settle a delivery", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			UPDATE tract.account_webhook_deliveries SET status = $2, response = $3, problem = $4, next_at = $5, last_at = $6
			WHERE delivery_id = $1`, d.ID, d.Status, d.Response, d.Problem, d.NextAt, d.LastAt); err != nil {
			return err
		}
		if w.Active {
			_, err := tx.ExecContext(ctx, `
				UPDATE tract.account_webhooks SET failing_since = $2
				WHERE webhook_id = $1 AND failing_since IS DISTINCT FROM $2`, w.ID, w.FailingSince)
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tract.account_webhooks SET active = FALSE, gave_up_at = $2 WHERE webhook_id = $1 AND active`, w.ID, w.GaveUpAt); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, stopDeliveries, w.ID)
		return err
	})
}

func (s *PostgresStore) Retry(ctx context.Context, id string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tract.account_webhook_deliveries SET status = 'pending', attempts = 0, next_at = $2 WHERE delivery_id = $1`, id, now)
	return found(err, "retry a delivery")
}

func (s *PostgresStore) Overdue(ctx context.Context, before time.Time, limit int) ([]*Delivery, error) {
	return s.query(ctx, "list overdue deliveries", `
		SELECT `+deliveryColumns+` FROM tract.account_webhook_deliveries d
		WHERE d.status = 'pending' AND d.next_at < $1 ORDER BY d.next_at LIMIT $2`, before, limit)
}

func (s *PostgresStore) Prune(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tract.account_webhook_deliveries WHERE created_at < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("webhooks: prune: %w", err)
	}
	return res.RowsAffected()
}
