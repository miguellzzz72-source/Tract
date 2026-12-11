package paymentevents

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

var projectionNow = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func projectionRecord(id string, recognized bool, state providers.PaymentState, ids ...providers.ExternalID) Record {
	return Record{
		Provider:    "stripe",
		EventID:     id,
		Type:        "payment_intent.succeeded",
		State:       state,
		Recognized:  recognized,
		ResourceIDs: ids,
		ReceivedAt:  projectionNow.Add(-time.Minute),
	}
}

func TestProjectProcessesSkipsAndQuarantines(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	if _, err := store.Record(ctx, projectionRecord("evt_ok", true,
		providers.PaymentStateSettled, "pi_1", "cs_1")); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if _, err := store.Record(ctx, projectionRecord("evt_unknown", false, "")); err != nil {
		t.Fatalf("Record: %v", err)
	}
	broken := projectionRecord("evt_broken", true, providers.PaymentStateSettled)
	if _, err := store.Record(ctx, broken); err != nil {
		t.Fatalf("Record: %v", err)
	}

	report, err := Project(ctx, store, 10, 2, projectionNow)
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	if report.Pending != 3 || report.Projected != 1 || report.Skipped != 1 || report.Failed != 1 {
		t.Fatalf("report = %+v", report)
	}
	if _, ok := store.states["stripe\x00pi_1"]; !ok {
		t.Fatal("pi_1 state was not projected")
	}
	if _, ok := store.states["stripe\x00cs_1"]; !ok {
		t.Fatal("cs_1 state was not projected")
	}
	if !store.processed["stripe\x00evt_ok"] || !store.processed["stripe\x00evt_unknown"] {
		t.Fatal("processed events were not marked")
	}
	if store.processed["stripe\x00evt_broken"] {
		t.Fatal("a failed event was marked as processed")
	}
	if store.attempts["stripe\x00evt_broken"] != 1 {
		t.Fatalf("attempts = %d, want 1", store.attempts["stripe\x00evt_broken"])
	}

	// Second run hits the attempt limit: the event is quarantined, not retried.
	if _, err := Project(ctx, store, 10, 2, projectionNow); err != nil {
		t.Fatalf("Project: %v", err)
	}
	report, err = Project(ctx, store, 10, 2, projectionNow)
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	if report.Pending != 0 || report.Failed != 0 {
		t.Fatalf("quarantined event was selected again: %+v", report)
	}
}

type failingApplyStore struct {
	*MemoryStore
	failOn providers.ExternalID
}

func (f *failingApplyStore) ApplyState(ctx context.Context, rec StateRecord) error {
	if rec.ResourceID == f.failOn {
		return errors.New("state store unavailable")
	}
	return f.MemoryStore.ApplyState(ctx, rec)
}

func TestProjectDoesNotMarkEventProcessedWhenOneStateFails(t *testing.T) {
	store := &failingApplyStore{MemoryStore: NewMemoryStore(), failOn: "pi_bad"}
	ctx := context.Background()
	if _, err := store.Record(ctx, projectionRecord("evt_partial", true,
		providers.PaymentStateSettled, "pi_ok", "pi_bad")); err != nil {
		t.Fatalf("Record: %v", err)
	}

	report, err := Project(ctx, store, 10, 3, projectionNow)
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	if report.Failed != 1 || report.Projected != 0 {
		t.Fatalf("report = %+v", report)
	}
	if store.processed["stripe\x00evt_partial"] {
		t.Fatal("event with a failed resource was marked processed")
	}
	if store.attempts["stripe\x00evt_partial"] != 1 {
		t.Fatalf("attempts = %d, want 1", store.attempts["stripe\x00evt_partial"])
	}
}

type failingPendingStore struct {
	*MemoryStore
}

func (f *failingPendingStore) Pending(context.Context, int, int) ([]Record, error) {
	return nil, errors.New("queue unavailable")
}

func TestProjectReturnsQueueErrors(t *testing.T) {
	store := &failingPendingStore{MemoryStore: NewMemoryStore()}
	if _, err := Project(context.Background(), store, 10, 3, projectionNow); err == nil {
		t.Fatal("Project swallowed a queue error")
	}
}

func TestMemoryStoreProjectionPrimitives(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	first := projectionRecord("evt_1", true, providers.PaymentStateSettled, "pi_1")
	first.ReceivedAt = projectionNow.Add(-2 * time.Minute)
	second := projectionRecord("evt_2", true, providers.PaymentStateSettled, "pi_2")
	second.ReceivedAt = projectionNow.Add(-time.Minute)
	for _, rec := range []Record{second, first} {
		if _, err := store.Record(ctx, rec); err != nil {
			t.Fatalf("Record: %v", err)
		}
	}

	pending, err := store.Pending(ctx, 1, 10)
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	if len(pending) != 1 || pending[0].EventID != "evt_1" {
		t.Fatalf("pending = %+v, want oldest first", pending)
	}

	if err := store.MarkProcessed(ctx, first.Provider, first.EventID, projectionNow); err != nil {
		t.Fatalf("MarkProcessed: %v", err)
	}
	if err := store.MarkProcessed(ctx, first.Provider, first.EventID, projectionNow); err != nil {
		t.Fatalf("repeated MarkProcessed: %v", err)
	}
	pending, _ = store.Pending(ctx, 10, 10)
	if len(pending) != 1 || pending[0].EventID != "evt_2" {
		t.Fatalf("pending after mark = %+v", pending)
	}

	if err := store.ApplyState(ctx, StateRecord{Provider: "stripe", ResourceID: "", State: providers.PaymentStateSettled}); !errors.Is(err, providers.ErrInvalidWebhook) {
		t.Fatalf("ApplyState accepted an empty resource id: %v", err)
	}
	if err := store.ApplyState(ctx, StateRecord{
		Provider: "stripe", ResourceID: "pi_2", State: providers.PaymentStateSettled,
		EventType: "payment_intent.succeeded", EventID: "evt_2", UpdatedAt: projectionNow,
	}); err != nil {
		t.Fatalf("ApplyState: %v", err)
	}
}

func TestProjectSkipsWhenAnotherWorkerHoldsTheLock(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	rec := projectionRecord("evt_1", true, providers.PaymentStateSettled, "pi_1")
	if _, err := store.Record(ctx, rec); err != nil {
		t.Fatalf("Record: %v", err)
	}

	if acquired, err := store.TryLock(ctx); err != nil || !acquired {
		t.Fatalf("TryLock = (%v, %v), want (true, nil)", acquired, err)
	}

	// A second worker must do nothing rather than project the same batch twice.
	if _, err := Project(ctx, store, 10, 5, projectionNow); !errors.Is(err, ErrProjectionBusy) {
		t.Fatalf("Project while locked = %v, want ErrProjectionBusy", err)
	}

	// The event is still pending: the locked run did not touch it.
	pending, err := store.Pending(ctx, 10, 5)
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %d, want 1 (untouched by the skipped run)", len(pending))
	}

	if err := store.Unlock(ctx); err != nil {
		t.Fatalf("Unlock: %v", err)
	}

	report, err := Project(ctx, store, 10, 5, projectionNow)
	if err != nil {
		t.Fatalf("Project after unlock: %v", err)
	}
	if report.Projected != 1 {
		t.Fatalf("Projected = %d, want 1", report.Projected)
	}
}
