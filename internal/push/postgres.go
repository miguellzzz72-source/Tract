package push

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// PostgresStore is the durable Store. The address of a device and its secret are sealed like
// the credentials of the sources: with them anybody could write to the phone.
type PostgresStore struct{ db *sql.DB }

func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

const deviceColumns = `d.device_id, d.user_id, d.owner_id, d.name, d.show_money, d.endpoint, d.browser_key, d.secret, d.last_day, d.last_sent_at, d.created_at`

func scanDevice(row interface{ Scan(...any) error }) (*Device, error) {
	d := &Device{}
	if err := row.Scan(&d.ID, &d.UserID, &d.OwnerID, &d.Name, &d.ShowMoney, &d.endpoint, &d.key, &d.auth, &d.lastDay, &d.LastSentAt, &d.CreatedAt); err != nil {
		return nil, err
	}
	for _, sealed := range []*string{&d.endpoint, &d.auth} {
		open, err := reconciliation.OpenFromStorage(*sealed)
		if err != nil {
			return nil, fmt.Errorf("open a device: %w", err)
		}
		*sealed = open
	}
	return d, nil
}

func (s *PostgresStore) devices(ctx context.Context, where string, args ...any) ([]*Device, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+deviceColumns+` FROM tract.console_devices d `+where+` ORDER BY d.created_at, d.device_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []*Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PostgresStore) Key(ctx context.Context, fresh string) (kept string, err error) {
	if _, err = s.db.ExecContext(ctx, `INSERT INTO tract.console_notice_key (private_key) VALUES ($1) ON CONFLICT DO NOTHING`, fresh); err == nil {
		err = s.db.QueryRowContext(ctx, `SELECT private_key FROM tract.console_notice_key`).Scan(&kept)
	}
	if err != nil {
		return "", fmt.Errorf("key of the notices: %w", err)
	}
	return kept, nil
}

func (s *PostgresStore) Add(ctx context.Context, d *Device, limit int) error {
	endpoint, err := reconciliation.SealForStorage(d.endpoint)
	if err != nil {
		return err
	}
	secret, err := reconciliation.SealForStorage(d.auth)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(d.endpoint))
	which := hex.EncodeToString(sum[:])

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("add device: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Two at once would both see room for one.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('tract.console_devices ' || $1))`, d.UserID); err != nil {
		return fmt.Errorf("add device: %w", err)
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tract.console_devices WHERE user_id = $1 AND endpoint_hash <> $2`, d.UserID, which).Scan(&n); err != nil {
		return fmt.Errorf("add device: %w", err)
	}
	if n >= limit {
		return ErrLimit
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tract.console_devices (device_id, user_id, owner_id, name, show_money, endpoint_hash, endpoint, browser_key, secret, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (endpoint_hash) DO UPDATE SET device_id = EXCLUDED.device_id, user_id = EXCLUDED.user_id, owner_id = EXCLUDED.owner_id,
			name = EXCLUDED.name, show_money = EXCLUDED.show_money, endpoint = EXCLUDED.endpoint, browser_key = EXCLUDED.browser_key,
			secret = EXCLUDED.secret, created_at = EXCLUDED.created_at, last_day = '', last_sent_at = NULL`,
		d.ID, d.UserID, d.OwnerID, d.Name, d.ShowMoney, which, endpoint, d.key, secret, d.CreatedAt); err != nil {
		return fmt.Errorf("add device: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("add device: %w", err)
	}
	return nil
}

func (s *PostgresStore) List(ctx context.Context, userID string) ([]*Device, error) {
	return s.devices(ctx, `WHERE d.user_id = $1`, userID)
}

func (s *PostgresStore) Get(ctx context.Context, userID, id string) (*Device, error) {
	d, err := scanDevice(s.db.QueryRowContext(ctx, `SELECT `+deviceColumns+` FROM tract.console_devices d WHERE d.user_id = $1 AND d.device_id = $2`, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read device: %w", err)
	}
	return d, nil
}

// one runs a change that has to touch a device.
func (s *PostgresStore) one(ctx context.Context, what, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%s device: %w", what, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

func (s *PostgresStore) SetShowMoney(ctx context.Context, userID, id string, show bool) error {
	return s.one(ctx, "change", `UPDATE tract.console_devices SET show_money = $3 WHERE user_id = $1 AND device_id = $2`, userID, id, show)
}

func (s *PostgresStore) Remove(ctx context.Context, userID, id string) error {
	return s.one(ctx, "remove", `DELETE FROM tract.console_devices WHERE user_id = $1 AND device_id = $2`, userID, id)
}

// canSignIn leaves out who was deactivated, or is in another account now.
const canSignIn = ` JOIN tract.console_users u ON u.user_id = d.user_id AND u.owner_id = d.owner_id AND u.disabled_at IS NULL `

func (s *PostgresStore) Owners(ctx context.Context, day string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT d.owner_id FROM tract.console_devices d`+canSignIn+`WHERE d.last_day < $1 ORDER BY d.owner_id`, day)
	if err != nil {
		return nil, fmt.Errorf("accounts with devices: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var owner string
		if err := rows.Scan(&owner); err != nil {
			return nil, err
		}
		out = append(out, owner)
	}
	return out, rows.Err()
}

func (s *PostgresStore) Due(ctx context.Context, ownerID, day string) ([]*Device, error) {
	return s.devices(ctx, canSignIn+`WHERE d.owner_id = $1 AND d.last_day < $2`, ownerID, day)
}

func (s *PostgresStore) Sent(ctx context.Context, id, day string, at time.Time) error {
	return s.one(ctx, "mark", `UPDATE tract.console_devices SET last_sent_at = $3, last_day = CASE WHEN $2 = '' THEN last_day ELSE $2 END WHERE device_id = $1`, id, day, at)
}
