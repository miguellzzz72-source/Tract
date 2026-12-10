package paymentevents

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// PostgresStore keeps deliveries in tract.payment_webhook_events.
type PostgresStore struct {
	db *sql.DB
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

// Prune forgets deliveries received before the cutoff.
func (s *PostgresStore) Prune(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM tract.payment_webhook_events WHERE received_at < $1`, before.UTC())
	if err != nil {
		return 0, fmt.Errorf("prune payment webhook events: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count pruned payment webhook events: %w", err)
	}
	return affected, nil
}
