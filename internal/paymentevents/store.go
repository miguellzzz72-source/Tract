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
	"strings"
	"sync"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// DefaultRetention is how long a delivery is remembered. Eighteen hours of
// provider retries is the longest a row must live; a month makes an incident
// investigation possible without keeping the table forever.
const DefaultRetention = 30 * 24 * time.Hour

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

// Store records deliveries and forgets old ones.
type Store interface {
	// Record reports whether this delivery is new. A duplicate is a success.
	Record(ctx context.Context, rec Record) (duplicate bool, err error)
	// Prune deletes deliveries received before the cutoff.
	Prune(ctx context.Context, before time.Time) (deleted int64, err error)
}

// MemoryStore is the in-process store used by tests.
type MemoryStore struct {
	mu    sync.Mutex
	byKey map[string]Record
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{byKey: make(map[string]Record)}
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

// Prune forgets deliveries received before the cutoff.
func (s *MemoryStore) Prune(_ context.Context, before time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var deleted int64
	for key, rec := range s.byKey {
		if rec.ReceivedAt.Before(before) {
			delete(s.byKey, key)
			deleted++
		}
	}
	return deleted, nil
}
