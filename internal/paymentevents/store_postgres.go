package paymentevents

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// projectionLockKey is the advisory lock that keeps two workers from projecting
// the same batch. The value is arbitrary but must never change: it is the
// identity of the lock, not a setting.
const projectionLockKey int64 = 7712345678901

// PostgresStore keeps deliveries in tract.payment_webhook_events.
type PostgresStore struct {
	db *sql.DB
	// mu serialises the lock bookkeeping so one store instance shared by two
	// goroutines cannot both believe they hold the advisory lock.
	mu sync.Mutex
	// lockConn holds the session that owns the advisory lock. pg_advisory_lock is
	// session-scoped, so the lock must be taken and released on the same
	// connection — taking it through the pool and releasing it through another
	// would leave it held until the pool closed the session.
	lockConn *sql.Conn
}

// NewPostgresStore returns a store backed by db.
func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

// Record inserts one delivery. ON CONFLICT DO NOTHING makes a concurrent retry
// a duplicate instead of an error; zero rows affected is what "already seen"
// looks like at the database.
func (s *PostgresStore) Record(ctx context.Context, rec Record) (bool, error) {
	if err := rec.Validate(); err != nil {
		return false, err
	}

	// A nil slice marshals to JSON null, which would bypass the column's
	// '[]'::jsonb default; the consumer expects an array either way.
	ids := rec.ResourceIDs
	if ids == nil {
		ids = []providers.ExternalID{}
	}
	resourceIDs, err := json.Marshal(ids)
	if err != nil {
		return false, fmt.Errorf("encode resource ids: %w", err)
	}
	// An empty json.RawMessage is not valid JSONB; the column is NULL when the
	// adapter had no raw payload.
	var raw any
	if len(rec.Raw) > 0 {
		raw = []byte(rec.Raw)
	}

	res, err := s.db.ExecContext(ctx, `INSERT INTO tract.payment_webhook_events
		(provider, event_id, event_type, state, recognized, resource_ids, raw, received_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (provider, event_id) DO NOTHING`,
		rec.Provider, rec.EventID, rec.Type, string(rec.State), rec.Recognized,
		resourceIDs, raw, rec.ReceivedAt.UTC(),
	)
	if err != nil {
		return false, fmt.Errorf("record payment webhook event: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count recorded payment webhook event: %w", err)
	}
	return affected == 0, nil
}

// Pending lists unprocessed deliveries oldest first, skipping quarantined ones.
func (s *PostgresStore) Pending(ctx context.Context, limit, maxAttempts int) ([]Record, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT provider, event_id, event_type, state,
		recognized, resource_ids, raw, received_at
		FROM tract.payment_webhook_events
		WHERE processed_at IS NULL AND attempts < $2
		ORDER BY received_at, provider, event_id
		LIMIT $1`, limit, maxAttempts)
	if err != nil {
		return nil, fmt.Errorf("list pending payment events: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Record
	for rows.Next() {
		var (
			rec         Record
			recognized  bool
			resourceIDs []byte
			raw         []byte
		)
		if err := rows.Scan(&rec.Provider, &rec.EventID, &rec.Type, &rec.State,
			&recognized, &resourceIDs, &raw, &rec.ReceivedAt); err != nil {
			return nil, fmt.Errorf("scan pending payment event: %w", err)
		}
		rec.Recognized = recognized
		if len(resourceIDs) > 0 {
			if err := json.Unmarshal(resourceIDs, &rec.ResourceIDs); err != nil {
				return nil, fmt.Errorf("decode pending payment event resource ids: %w", err)
			}
		}
		rec.Raw = json.RawMessage(raw)
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending payment events: %w", err)
	}
	return out, nil
}

// MarkProcessed records one projected or skipped delivery; the WHERE clause
// makes a repeated call a no-op.
func (s *PostgresStore) MarkProcessed(ctx context.Context, provider, eventID string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tract.payment_webhook_events
		SET processed_at = $3
		WHERE provider = $1 AND event_id = $2 AND processed_at IS NULL`,
		provider, eventID, at.UTC())
	if err != nil {
		return fmt.Errorf("mark payment event processed: %w", err)
	}
	return nil
}

// RecordFailure counts one failed attempt.
func (s *PostgresStore) RecordFailure(ctx context.Context, provider, eventID, message string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tract.payment_webhook_events
		SET attempts = attempts + 1, last_error = $3
		WHERE provider = $1 AND event_id = $2 AND processed_at IS NULL`,
		provider, eventID, message)
	if err != nil {
		return fmt.Errorf("record payment event failure: %w", err)
	}
	return nil
}

// ApplyState upserts the latest state for one resource.
func (s *PostgresStore) ApplyState(ctx context.Context, rec StateRecord) error {
	if err := rec.Validate(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO tract.payment_states
		(provider, resource_id, state, event_type, event_id, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (provider, resource_id) DO UPDATE SET
			state = EXCLUDED.state,
			event_type = EXCLUDED.event_type,
			event_id = EXCLUDED.event_id,
			updated_at = EXCLUDED.updated_at
		-- Mirrors wouldRegress in store.go: once a resource has an outcome it
		-- only moves forward (settled -> refunded/disputed, disputed ->
		-- settled/refunded, refunded -> disputed); cancelled and expired are
		-- terminal, and a late failed/waiting event never overwrites an outcome.
		WHERE NOT (
			(tract.payment_states.state = 'settled'
			 AND EXCLUDED.state NOT IN ('settled','refunded','disputed'))
			OR (tract.payment_states.state = 'disputed'
			 AND EXCLUDED.state NOT IN ('disputed','settled','refunded'))
			OR (tract.payment_states.state = 'refunded'
			 AND EXCLUDED.state NOT IN ('refunded','disputed'))
			OR (tract.payment_states.state IN ('cancelled','expired')
			 AND EXCLUDED.state <> tract.payment_states.state)
		)`,
		rec.Provider, string(rec.ResourceID), string(rec.State), rec.EventType,
		rec.EventID, rec.UpdatedAt.UTC())
	if err != nil {
		return fmt.Errorf("apply payment state: %w", err)
	}
	return nil
}

// Prune forgets processed deliveries received before the cutoff. An unprocessed
// delivery is kept: deleting it would discard state that was never projected.
func (s *PostgresStore) Prune(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM tract.payment_webhook_events
		 WHERE received_at < $1 AND processed_at IS NOT NULL`, before.UTC())
	if err != nil {
		return 0, fmt.Errorf("prune payment webhook events: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count pruned payment webhook events: %w", err)
	}
	return affected, nil
}

// PruneQuarantined gives up on deliveries that will never be projected: still
// unprocessed, past the cutoff, and already at the attempt ceiling.
func (s *PostgresStore) PruneQuarantined(ctx context.Context, before time.Time, maxAttempts int) (int64, error) {
	if maxAttempts <= 0 {
		return 0, nil
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM tract.payment_webhook_events
		WHERE received_at < $1 AND processed_at IS NULL AND attempts >= $2`,
		before.UTC(), maxAttempts)
	if err != nil {
		return 0, fmt.Errorf("prune quarantined payment events: %w", err)
	}
	abandoned, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count quarantined payment events: %w", err)
	}
	return abandoned, nil
}

// TryLock takes the projection lock, reporting false when another worker holds
// it. The lock lives on a dedicated connection, held until Unlock.
func (s *PostgresStore) TryLock(ctx context.Context) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lockConn != nil {
		// Already held by this store: a second caller did not acquire it.
		return false, nil
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return false, fmt.Errorf("acquire projection lock connection: %w", err)
	}
	var acquired bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, projectionLockKey).Scan(&acquired); err != nil {
		_ = conn.Close()
		return false, fmt.Errorf("try projection lock: %w", err)
	}
	if !acquired {
		_ = conn.Close()
		return false, nil
	}
	s.lockConn = conn
	return true, nil
}

// Unlock releases the projection lock and its connection.
func (s *PostgresStore) Unlock(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lockConn == nil {
		return nil
	}
	conn := s.lockConn
	s.lockConn = nil
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, projectionLockKey); err != nil {
		return fmt.Errorf("release projection lock: %w", err)
	}
	return nil
}
