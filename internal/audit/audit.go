// Package audit keeps who did what in each account, and when. Events are only ever added.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// ActorKind is what sort of caller did something.
type ActorKind string

const (
	Person    ActorKind = "person"
	APIKey    ActorKind = "api_key"
	MasterKey ActorKind = "master_key"
	// Operator is whoever runs the deployment, as a customer's account sees them.
	Operator ActorKind = "operator"
	// Nobody is a caller of a deployment with authentication off.
	Nobody ActorKind = "nobody"
)

// Actor is who did something, by the name they had then.
type Actor struct {
	Kind ActorKind `json:"kind"`
	ID   string    `json:"id,omitempty"`
	Name string    `json:"name,omitempty"`
}

// Event is one thing somebody did.
type Event struct {
	ID         int64             `json:"event_id"`
	OwnerID    string            `json:"-"`
	At         time.Time         `json:"at"`
	Action     string            `json:"action"`
	Actor      Actor             `json:"actor"`
	TargetID   string            `json:"target_id,omitempty"`
	TargetName string            `json:"target_name,omitempty"`
	Details    map[string]string `json:"details,omitempty"`
	ClientIP   string            `json:"client_ip,omitempty"`
}

// Query picks events of one account, the newest first.
type Query struct {
	OwnerID string
	// Actions are prefixes, like "user.". None means all.
	Actions []string
	// From is inclusive and To is not.
	From, To time.Time
	// Before is the last event already seen, or zero.
	Before int64
	Limit  int
}

// Store keeps the events. It has no way to change or remove one.
type Store interface {
	Record(ctx context.Context, event Event) error
	Events(ctx context.Context, q Query) ([]Event, error)
}

// PostgresStore is the durable Store. It shares the API's connection pool.
type PostgresStore struct{ db *sql.DB }

// NewPostgresStore wraps an existing pool.
func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

func (s *PostgresStore) Record(ctx context.Context, e Event) error {
	if e.Details == nil {
		e.Details = map[string]string{}
	}
	details, err := json.Marshal(e.Details)
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.audit_events
			(owner_id, at, action, actor_kind, actor_id, actor_name, target_id, target_name, details, client_ip)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		e.OwnerID, e.At, e.Action, string(e.Actor.Kind), e.Actor.ID, e.Actor.Name, e.TargetID, e.TargetName, details, e.ClientIP); err != nil {
		return fmt.Errorf("audit: record event: %w", err)
	}
	return nil
}

func (s *PostgresStore) Events(ctx context.Context, q Query) ([]Event, error) {
	query, args := `
		SELECT event_id, at, action, actor_kind, actor_id, actor_name, target_id, target_name, details, client_ip
		FROM tract.audit_events WHERE owner_id = $1`, []any{q.OwnerID}
	and := func(condition string, value any) {
		args = append(args, value)
		query += fmt.Sprintf(" AND "+condition, len(args))
	}
	if q.Before > 0 {
		and("event_id < $%d", q.Before)
	}
	if !q.From.IsZero() {
		and("at >= $%d", q.From)
	}
	if !q.To.IsZero() {
		and("at < $%d", q.To)
	}
	if len(q.Actions) > 0 {
		var any []string
		for _, prefix := range q.Actions {
			args = append(args, prefix)
			any = append(any, fmt.Sprintf("starts_with(action, $%d)", len(args)))
		}
		query += " AND (" + strings.Join(any, " OR ") + ")"
	}
	args = append(args, q.Limit)
	rows, err := s.db.QueryContext(ctx, query+fmt.Sprintf(" ORDER BY event_id DESC LIMIT $%d", len(args)), args...)
	if err != nil {
		return nil, fmt.Errorf("audit: list events: %w", err)
	}
	defer func() { _ = rows.Close() }()
	events := []Event{}
	for rows.Next() {
		e, details := Event{OwnerID: q.OwnerID}, []byte{}
		if err := rows.Scan(&e.ID, &e.At, &e.Action, &e.Actor.Kind, &e.Actor.ID, &e.Actor.Name, &e.TargetID, &e.TargetName, &details, &e.ClientIP); err != nil {
			return nil, fmt.Errorf("audit: read event: %w", err)
		}
		if err := json.Unmarshal(details, &e.Details); err != nil {
			return nil, fmt.Errorf("audit: read event %d: %w", e.ID, err)
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("audit: list events: %w", err)
	}
	return events, nil
}

// MemoryStore keeps everything in the process. It is for tests.
type MemoryStore struct {
	mu     sync.Mutex
	events []Event
}

func (m *MemoryStore) Record(_ context.Context, e Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e.ID = int64(len(m.events) + 1)
	m.events = append(m.events, e)
	return nil
}

func (m *MemoryStore) Events(_ context.Context, q Query) ([]Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Event{}
	for _, e := range slices.Backward(m.events) {
		wanted := len(q.Actions) == 0 || slices.ContainsFunc(q.Actions, func(p string) bool { return strings.HasPrefix(e.Action, p) })
		if e.OwnerID == q.OwnerID && wanted && (q.Before == 0 || e.ID < q.Before) &&
			(q.From.IsZero() || !e.At.Before(q.From)) && (q.To.IsZero() || e.At.Before(q.To)) && len(out) < q.Limit {
			out = append(out, e)
		}
	}
	return out, nil
}
