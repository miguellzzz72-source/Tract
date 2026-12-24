// Package paymentevents stores payment-provider webhook deliveries durably.
//
// The receiver answers 2xx before projecting anything, so the event has to
// survive a crash between "accepted" and "done". Record is idempotent per
// (provider, event_id), which deduplicates the provider's automatic retries. A
// manual resend carries a new delivery ID, so a future projection consumer must
// be idempotent per (resource, state), not per event.
package paymentevents

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

const (
	// DefaultRetention is how long a delivery is remembered. Eighteen hours of
	// provider retries is the longest a row must live; a month makes an incident
	// investigation possible without keeping the table forever.
	DefaultRetention = 30 * 24 * time.Hour
	// DefaultBatch bounds one projection run.
	DefaultBatch = 100
	// DefaultMaxAttempts quarantines an event that keeps failing, so oldest-first
	// batches cannot starve newer deliveries forever. At one run per minute this
	// is half an hour: long enough to ride out a transient outage, short enough
	// that a genuinely broken delivery stops being retried.
	DefaultMaxAttempts = 30
)

// StateRecord is the latest provider state for one resource.
type StateRecord struct {
	Provider   string
	ResourceID providers.ExternalID
	State      providers.PaymentState
	EventType  string
	EventID    string
	UpdatedAt  time.Time
}

// Validate refuses states that would create an empty identity row or a blank
// state; a resource with no id cannot be projected onto anything.
func (s StateRecord) Validate() error {
	if strings.TrimSpace(s.Provider) == "" {
		return fmt.Errorf("%w: provider is required", providers.ErrInvalidWebhook)
	}
	if strings.TrimSpace(string(s.ResourceID)) == "" {
		return fmt.Errorf("%w: resource id is required", providers.ErrInvalidWebhook)
	}
	if strings.TrimSpace(string(s.State)) == "" {
		return fmt.Errorf("%w: state is required", providers.ErrInvalidWebhook)
	}
	return nil
}

// Record is one delivery, normalized by the adapter.
type Record struct {
	Provider    string
	EventID     string
	Type        string
	State       providers.PaymentState
	Recognized  bool
	ResourceIDs []providers.ExternalID
	Raw         json.RawMessage
	ReceivedAt  time.Time
}

// Validate refuses records the store cannot deduplicate or age out. It runs in
// every implementation so a bug in one caller cannot silently corrupt another
// store.
func (r Record) Validate() error {
	if strings.TrimSpace(r.Provider) == "" {
		return fmt.Errorf("%w: provider is required", providers.ErrInvalidWebhook)
	}
	if strings.TrimSpace(r.EventID) == "" {
		return fmt.Errorf("%w: event id is required", providers.ErrInvalidWebhook)
	}
	if r.ReceivedAt.IsZero() {
		return fmt.Errorf("%w: received time is required", providers.ErrInvalidWebhook)
	}
	return nil
}

// Store records deliveries, forgets old ones, and carries the projection queue.
type Store interface {
	// Record reports whether this delivery is new. A duplicate is a success.
	Record(ctx context.Context, rec Record) (duplicate bool, err error)
	// Prune deletes processed deliveries received before the cutoff.
	Prune(ctx context.Context, before time.Time) (deleted int64, err error)
	// PruneQuarantined gives up on unprocessed deliveries that reached
	// maxAttempts before the cutoff, and reports how many were abandoned. They
	// are deleted on purpose — but counted, so a silent loss is impossible.
	PruneQuarantined(ctx context.Context, before time.Time, maxAttempts int) (abandoned int64, err error)
	// TryLock takes the projection lock, so two workers cannot project the same
	// batch concurrently. It returns false when another worker holds it.
	TryLock(ctx context.Context) (bool, error)
	// Unlock releases the projection lock.
	Unlock(ctx context.Context) error
	// Pending lists unprocessed deliveries oldest first, skipping quarantined
	// events that reached maxAttempts.
	Pending(ctx context.Context, limit, maxAttempts int) ([]Record, error)
	// MarkProcessed records that a delivery was projected or skipped.
	MarkProcessed(ctx context.Context, provider, eventID string, at time.Time) error
	// RecordFailure counts one failed projection attempt.
	RecordFailure(ctx context.Context, provider, eventID, message string) error
	// ApplyState upserts the latest state for one resource.
	ApplyState(ctx context.Context, rec StateRecord) error
}

// MemoryStore is the in-process store used by tests.
type MemoryStore struct {
	mu        sync.Mutex
	byKey     map[string]Record
	processed map[string]bool
	attempts  map[string]int
	lastErr   map[string]string
	states    map[string]StateRecord
	locked    bool
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		byKey:     make(map[string]Record),
		processed: make(map[string]bool),
		attempts:  make(map[string]int),
		lastErr:   make(map[string]string),
		states:    make(map[string]StateRecord),
	}
}

func memoryKey(rec Record) string {
	return rec.Provider + "\x00" + rec.EventID
}

// Record stores one delivery and reports whether it was already present.
func (s *MemoryStore) Record(_ context.Context, rec Record) (bool, error) {
	if err := rec.Validate(); err != nil {
		return false, err
	}
	key := memoryKey(rec)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.byKey[key]; exists {
		return true, nil
	}
	s.byKey[key] = rec
	return false, nil
}

// Prune forgets processed deliveries received before the cutoff. An unprocessed
// delivery is kept: deleting it would discard state that was never projected.
func (s *MemoryStore) Prune(_ context.Context, before time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var deleted int64
	for key, rec := range s.byKey {
		if rec.ReceivedAt.Before(before) && s.processed[key] {
			delete(s.byKey, key)
			delete(s.processed, key)
			delete(s.attempts, key)
			delete(s.lastErr, key)
			deleted++
		}
	}
	return deleted, nil
}

// Pending lists unprocessed deliveries oldest first, skipping quarantined ones.
func (s *MemoryStore) Pending(_ context.Context, limit, maxAttempts int) ([]Record, error) {
	// Mirrors the Postgres `attempts < $2`: a non-positive ceiling selects
	// nothing instead of everything.
	if limit <= 0 || maxAttempts <= 0 {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	keys := make([]string, 0, len(s.byKey))
	for key := range s.byKey {
		if s.processed[key] {
			continue
		}
		if maxAttempts > 0 && s.attempts[key] >= maxAttempts {
			continue
		}
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := s.byKey[keys[i]], s.byKey[keys[j]]
		if !a.ReceivedAt.Equal(b.ReceivedAt) {
			return a.ReceivedAt.Before(b.ReceivedAt)
		}
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		return a.EventID < b.EventID
	})
	if len(keys) > limit {
		keys = keys[:limit]
	}
	out := make([]Record, 0, len(keys))
	for _, key := range keys {
		out = append(out, s.byKey[key])
	}
	return out, nil
}

// MarkProcessed records one projected or skipped delivery. Marking twice is a
// no-op, which is what makes a retried batch safe.
func (s *MemoryStore) MarkProcessed(_ context.Context, provider, eventID string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.processed[memoryKey(Record{Provider: provider, EventID: eventID})] = true
	return nil
}

// RecordFailure counts one failed attempt; Pending stops selecting the event
// after maxAttempts.
func (s *MemoryStore) RecordFailure(_ context.Context, provider, eventID, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := memoryKey(Record{Provider: provider, EventID: eventID})
	s.attempts[key]++
	s.lastErr[key] = message
	return nil
}

// ApplyState upserts the latest state for one resource.
func (s *MemoryStore) ApplyState(_ context.Context, rec StateRecord) error {
	if err := rec.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := rec.Provider + "\x00" + string(rec.ResourceID)
	if existing, ok := s.states[key]; ok && wouldRegress(existing.State, rec.State) {
		return nil
	}
	s.states[key] = rec
	return nil
}

// PruneQuarantined forgets deliveries that will never be projected: still
// unprocessed, past the cutoff, and already at the attempt ceiling.
func (s *MemoryStore) PruneQuarantined(_ context.Context, before time.Time, maxAttempts int) (int64, error) {
	if maxAttempts <= 0 {
		return 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var abandoned int64
	for key, rec := range s.byKey {
		if rec.ReceivedAt.Before(before) && !s.processed[key] && s.attempts[key] >= maxAttempts {
			delete(s.byKey, key)
			delete(s.processed, key)
			delete(s.attempts, key)
			delete(s.lastErr, key)
			abandoned++
		}
	}
	return abandoned, nil
}

// TryLock takes the projection lock, reporting false when it is already held.
func (s *MemoryStore) TryLock(_ context.Context) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return false, nil
	}
	s.locked = true
	return true, nil
}

// Unlock releases the projection lock.
func (s *MemoryStore) Unlock(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.locked = false
	return nil
}

// wouldRegress reports whether applying incoming over existing would move a
// resolved resource backwards.
//
// Two cases matter in practice, and both are real: a provider re-sends an older
// transition after the newer one was projected (settled then a late processing,
// or a succeeded payment intent followed by a late failed attempt), and a
// charge that was refunded, cancelled or expired later receives a stale
// success. Without a provider timestamp there is no total order, so the guard is
// about not undoing a resolved outcome rather than about ordering events.
func wouldRegress(existing, incoming providers.PaymentState) bool {
	if existing == incoming {
		return false
	}
	switch existing {
	case providers.PaymentStateSettled:
		// From settled, only a reversal outcome is a legitimate next state; a
		// late pending, failed, cancelled or expired event cannot undo it.
		return incoming != providers.PaymentStateRefunded && incoming != providers.PaymentStateDisputed
	case providers.PaymentStateDisputed:
		// A dispute resolves to settled (won) or refunded (lost).
		return incoming != providers.PaymentStateSettled && incoming != providers.PaymentStateRefunded
	case providers.PaymentStateRefunded:
		// A dispute can still be opened on a (partially) refunded charge, but a
		// refund is never undone by a settlement, cancellation or failure.
		return incoming != providers.PaymentStateDisputed
	case providers.PaymentStateCancelled, providers.PaymentStateExpired:
		// Cancelled and expired are terminal: no later event turns them into
		// money moved or into a different terminal outcome.
		return true
	}
	return false
}
