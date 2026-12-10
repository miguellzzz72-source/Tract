package paymentevents

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/miguellzzz72-source/tract/internal/providers"
)

func testRecord(eventID string) Record {
	return Record{
		Provider:    "abacatepay",
		EventID:     eventID,
		Type:        "transparent.completed",
		State:       providers.PaymentStateSettled,
		Recognized:  true,
		ResourceIDs: []providers.ExternalID{"pix_char_456"},
		Raw:         json.RawMessage(`{"id":"pix_char_456"}`),
		ReceivedAt:  time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC),
	}
}

func TestMemoryStoreRecordIsIdempotent(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	if dup, err := store.Record(ctx, testRecord("log_1")); err != nil || dup {
		t.Fatalf("first Record = (%v, %v), want (false, nil)", dup, err)
	}
	if dup, err := store.Record(ctx, testRecord("log_1")); err != nil || !dup {
		t.Fatalf("duplicate Record = (%v, %v), want (true, nil)", dup, err)
	}
	if dup, err := store.Record(ctx, testRecord("log_2")); err != nil || dup {
		t.Fatalf("new event Record = (%v, %v), want (false, nil)", dup, err)
	}
}

func TestMemoryStoreRejectsInvalidRecords(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	cases := map[string]func(*Record){
		"missing provider":  func(r *Record) { r.Provider = " " },
		"missing event id":  func(r *Record) { r.EventID = "" },
		"missing timestamp": func(r *Record) { r.ReceivedAt = time.Time{} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			rec := testRecord("log_1")
			mutate(&rec)
			if _, err := store.Record(ctx, rec); !errors.Is(err, providers.ErrInvalidWebhook) {
				t.Fatalf("Record error = %v, want ErrInvalidWebhook", err)
			}
		})
	}
}

func TestMemoryStorePrune(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	old := testRecord("old")
	old.ReceivedAt = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	recent := testRecord("recent")
	recent.ReceivedAt = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	for _, rec := range []Record{old, recent} {
		if _, err := store.Record(ctx, rec); err != nil {
			t.Fatalf("Record(%s): %v", rec.EventID, err)
		}
	}

	cutoff := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	deleted, err := store.Prune(ctx, cutoff)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("Prune deleted %d, want 1", deleted)
	}
	// The pruned event is forgotten: recording it again is new, not a duplicate.
	if dup, err := store.Record(ctx, old); err != nil || dup {
		t.Fatalf("Record after prune = (%v, %v), want (false, nil)", dup, err)
	}
}

func TestMemoryStoreConcurrentDuplicate(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	rec := testRecord("log_1")

	const workers = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	newInserts, duplicates := 0, 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dup, err := store.Record(ctx, rec)
			if err != nil {
				t.Errorf("Record: %v", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if dup {
				duplicates++
			} else {
				newInserts++
			}
		}()
	}
	wg.Wait()

	if newInserts != 1 || duplicates != workers-1 {
		t.Fatalf("new inserts = %d, duplicates = %d; want 1 and %d", newInserts, duplicates, workers-1)
	}
}

func TestPostgresStoreRecordAndPrune(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db)
	ctx := context.Background()
	rec := testRecord("log_1")
	resourceIDs, err := json.Marshal(rec.ResourceIDs)
	if err != nil {
		t.Fatalf("marshal resource ids: %v", err)
	}

	insert := `INSERT INTO tract\.payment_webhook_events`
	args := []driver.Value{
		rec.Provider, rec.EventID, rec.Type, string(rec.State), rec.Recognized,
		resourceIDs, []byte(rec.Raw), rec.ReceivedAt,
	}

	mock.ExpectExec(insert).WithArgs(args...).WillReturnResult(sqlmock.NewResult(0, 1))
	if dup, err := store.Record(ctx, rec); err != nil || dup {
		t.Fatalf("first Record = (%v, %v), want (false, nil)", dup, err)
	}

	mock.ExpectExec(insert).WithArgs(args...).WillReturnResult(sqlmock.NewResult(0, 0))
	if dup, err := store.Record(ctx, rec); err != nil || !dup {
		t.Fatalf("duplicate Record = (%v, %v), want (true, nil)", dup, err)
	}

	cutoff := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectExec(`DELETE FROM tract\.payment_webhook_events`).
		WithArgs(cutoff).
		WillReturnResult(sqlmock.NewResult(0, 3))
	if deleted, err := store.Prune(ctx, cutoff); err != nil || deleted != 3 {
		t.Fatalf("Prune = (%d, %v), want (3, nil)", deleted, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestPostgresStoreNilResourceIDsIsEmptyArray(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db)
	rec := testRecord("log_1")
	rec.ResourceIDs = nil

	mock.ExpectExec(`INSERT INTO tract\.payment_webhook_events`).
		WithArgs(rec.Provider, rec.EventID, rec.Type, string(rec.State), rec.Recognized,
			[]byte("[]"), []byte(rec.Raw), rec.ReceivedAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if _, err := store.Record(context.Background(), rec); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestPostgresStoreEmptyRawIsNull(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db)
	rec := testRecord("log_1")
	rec.Raw = nil
	resourceIDs, err := json.Marshal(rec.ResourceIDs)
	if err != nil {
		t.Fatalf("marshal resource ids: %v", err)
	}

	mock.ExpectExec(`INSERT INTO tract\.payment_webhook_events`).
		WithArgs(rec.Provider, rec.EventID, rec.Type, string(rec.State), rec.Recognized,
			resourceIDs, nil, rec.ReceivedAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if _, err := store.Record(context.Background(), rec); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestPostgresStorePending(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db)
	received := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	rows := sqlmock.NewRows([]string{
		"provider", "event_id", "event_type", "state",
		"recognized", "resource_ids", "raw", "received_at",
	}).AddRow("stripe", "evt_1", "payment_intent.succeeded", "settled",
		true, []byte(`["pi_1","cs_1"]`), []byte(`{"id":"pi_1"}`), received)

	mock.ExpectQuery(`SELECT provider, event_id, event_type, state`).
		WithArgs(50, 30).
		WillReturnRows(rows)

	pending, err := store.Pending(context.Background(), 50, 30)
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %d, want 1", len(pending))
	}
	rec := pending[0]
	if rec.Provider != "stripe" || rec.EventID != "evt_1" || !rec.Recognized ||
		rec.State != providers.PaymentStateSettled || len(rec.ResourceIDs) != 2 ||
		rec.ResourceIDs[0] != "pi_1" || !rec.ReceivedAt.Equal(received) {
		t.Fatalf("record = %+v", rec)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestPostgresStoreMarkProcessedAndRecordFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db)
	at := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	mock.ExpectExec(`UPDATE tract\.payment_webhook_events`).
		WithArgs("stripe", "evt_1", at).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := store.MarkProcessed(context.Background(), "stripe", "evt_1", at); err != nil {
		t.Fatalf("MarkProcessed: %v", err)
	}

	mock.ExpectExec(`UPDATE tract\.payment_webhook_events`).
		WithArgs("stripe", "evt_1", "boom").
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := store.RecordFailure(context.Background(), "stripe", "evt_1", "boom"); err != nil {
		t.Fatalf("RecordFailure: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestPostgresStoreApplyState(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db)
	at := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	mock.ExpectExec(`INSERT INTO tract\.payment_states`).
		WithArgs("stripe", "pi_1", "settled", "payment_intent.succeeded", "evt_1", at).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := store.ApplyState(context.Background(), StateRecord{
		Provider: "stripe", ResourceID: "pi_1", State: providers.PaymentStateSettled,
		EventType: "payment_intent.succeeded", EventID: "evt_1", UpdatedAt: at,
	}); err != nil {
		t.Fatalf("ApplyState: %v", err)
	}

	if err := store.ApplyState(context.Background(), StateRecord{
		Provider: "stripe", ResourceID: "", State: providers.PaymentStateSettled,
	}); !errors.Is(err, providers.ErrInvalidWebhook) {
		t.Fatalf("ApplyState accepted an empty resource id: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestPostgresStoreRejectsInvalidRecordBeforeSQL(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	store := NewPostgresStore(db)
	rec := testRecord("")
	if _, err := store.Record(context.Background(), rec); !errors.Is(err, providers.ErrInvalidWebhook) {
		t.Fatalf("Record error = %v, want ErrInvalidWebhook", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("invalid record reached SQL: %v", err)
	}
}
