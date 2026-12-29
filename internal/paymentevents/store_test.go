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

func TestMemoryStorePruneKeepsUnprocessed(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	old := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	cutoff := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	processedRec := testRecord("processed-old")
	processedRec.ReceivedAt = old
	unprocessedRec := testRecord("unprocessed-old")
	unprocessedRec.ReceivedAt = old
	recentRec := testRecord("recent")
	recentRec.ReceivedAt = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	for _, rec := range []Record{processedRec, unprocessedRec, recentRec} {
		if _, err := store.Record(ctx, rec); err != nil {
			t.Fatalf("Record(%s): %v", rec.EventID, err)
		}
	}
	if err := store.MarkProcessed(ctx, processedRec.Provider, processedRec.EventID, old); err != nil {
		t.Fatalf("MarkProcessed: %v", err)
	}

	// Prune forgets only what was already projected. Deleting an unprocessed
	// delivery would discard state that never reached the read model.
	deleted, err := store.Prune(ctx, cutoff)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("Prune deleted %d, want 1 (only the processed one)", deleted)
	}
	// The pruned event is forgotten: recording it again is new, not a duplicate.
	if dup, err := store.Record(ctx, processedRec); err != nil || dup {
		t.Fatalf("Record after prune = (%v, %v), want (false, nil)", dup, err)
	}

	// The unprocessed old delivery survived Prune, so it is still pending.
	pending, err := store.Pending(ctx, 10, 5)
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	found := false
	for _, rec := range pending {
		if rec.EventID == unprocessedRec.EventID {
			found = true
		}
	}
	if !found {
		t.Fatal("Prune must not delete an unprocessed delivery")
	}

	// Below the attempt ceiling, quarantine pruning leaves it alone.
	if abandoned, err := store.PruneQuarantined(ctx, cutoff, 5); err != nil || abandoned != 0 {
		t.Fatalf("PruneQuarantined = (%d, %v), want (0, nil) below the ceiling", abandoned, err)
	}

	// At the ceiling it is abandoned, and the count says so.
	for i := 0; i < 5; i++ {
		if err := store.RecordFailure(ctx, unprocessedRec.Provider, unprocessedRec.EventID, "boom"); err != nil {
			t.Fatalf("RecordFailure: %v", err)
		}
	}
	abandoned, err := store.PruneQuarantined(ctx, cutoff, 5)
	if err != nil {
		t.Fatalf("PruneQuarantined: %v", err)
	}
	if abandoned != 1 {
		t.Fatalf("PruneQuarantined abandoned %d, want 1", abandoned)
	}
}

func TestApplyStateRefusesToRegress(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	now := time.Now().UTC()

	apply := func(state providers.PaymentState, eventID string) {
		t.Helper()
		if err := store.ApplyState(ctx, StateRecord{
			Provider: "stripe", ResourceID: "pi_1", State: state,
			EventType: "test", EventID: eventID, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("ApplyState(%s): %v", state, err)
		}
	}
	current := func() providers.PaymentState {
		t.Helper()
		for key, rec := range store.states {
			if key == "stripe\x00pi_1" {
				return rec.State
			}
		}
		return ""
	}

	apply(providers.PaymentStateSettled, "evt_1")
	// A late, older transition must not undo a settlement.
	apply(providers.PaymentStatePending, "evt_2")
	if got := current(); got != providers.PaymentStateSettled {
		t.Errorf("state = %q after a late pending, want settled", got)
	}

	// A refund is a legitimate move forward from settled.
	apply(providers.PaymentStateRefunded, "evt_3")
	if got := current(); got != providers.PaymentStateRefunded {
		t.Errorf("state = %q after refund, want refunded", got)
	}

	// A stale success must not resurrect a refunded charge.
	apply(providers.PaymentStateSettled, "evt_4")
	if got := current(); got != providers.PaymentStateRefunded {
		t.Errorf("state = %q after stale settled, want refunded", got)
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
	defer func() { _ = db.Close() }()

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
	defer func() { _ = db.Close() }()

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
	defer func() { _ = db.Close() }()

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
	defer func() { _ = db.Close() }()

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
	defer func() { _ = db.Close() }()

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
	defer func() { _ = db.Close() }()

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
	defer func() { _ = db.Close() }()

	store := NewPostgresStore(db)
	rec := testRecord("")
	if _, err := store.Record(context.Background(), rec); !errors.Is(err, providers.ErrInvalidWebhook) {
		t.Fatalf("Record error = %v, want ErrInvalidWebhook", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("invalid record reached SQL: %v", err)
	}
}

func TestPostgresPruneKeepsUnprocessedAndQuarantineIsExplicit(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer func() { _ = db.Close() }()

	store := NewPostgresStore(db)
	ctx := context.Background()
	cutoff := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	// Prune must not delete a delivery that was never projected.
	mock.ExpectExec(`DELETE FROM tract\.payment_webhook_events\s+WHERE received_at < \$1 AND processed_at IS NOT NULL`).
		WithArgs(cutoff).
		WillReturnResult(sqlmock.NewResult(0, 2))
	deleted, err := store.Prune(ctx, cutoff)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("Prune deleted %d, want 2", deleted)
	}

	// Abandoning a quarantined delivery is a separate, explicit operation.
	mock.ExpectExec(`DELETE FROM tract\.payment_webhook_events\s+WHERE received_at < \$1 AND processed_at IS NULL AND attempts >= \$2`).
		WithArgs(cutoff, 30).
		WillReturnResult(sqlmock.NewResult(0, 1))
	abandoned, err := store.PruneQuarantined(ctx, cutoff, 30)
	if err != nil {
		t.Fatalf("PruneQuarantined: %v", err)
	}
	if abandoned != 1 {
		t.Fatalf("PruneQuarantined abandoned %d, want 1", abandoned)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestPostgresApplyStateCarriesTheRegressionGuard(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer func() { _ = db.Close() }()

	store := NewPostgresStore(db)
	ctx := context.Background()

	// The guard lives in SQL for Postgres and in wouldRegress for the memory
	// store; this asserts the SQL one is actually in the statement.
	mock.ExpectExec(`ON CONFLICT \(provider, resource_id\) DO UPDATE.*WHERE NOT \(.*settled.*refunded.*`).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := store.ApplyState(ctx, StateRecord{
		Provider: "stripe", ResourceID: "pi_1", State: providers.PaymentStateSettled,
		EventType: "payment_intent.succeeded", EventID: "evt_1", UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("ApplyState: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestWouldRegressCoversLateFailedAndTerminalOutcomes(t *testing.T) {
	blocked := []struct{ existing, incoming providers.PaymentState }{
		{providers.PaymentStateSettled, providers.PaymentStateFailed},
		{providers.PaymentStateSettled, providers.PaymentStateCancelled},
		{providers.PaymentStateSettled, providers.PaymentStateExpired},
		{providers.PaymentStateSettled, providers.PaymentStatePending},
		{providers.PaymentStateRefunded, providers.PaymentStateFailed},
		{providers.PaymentStateRefunded, providers.PaymentStateSettled},
		{providers.PaymentStateDisputed, providers.PaymentStateFailed},
		{providers.PaymentStateCancelled, providers.PaymentStateSettled},
		{providers.PaymentStateCancelled, providers.PaymentStateRefunded},
		{providers.PaymentStateExpired, providers.PaymentStateSettled},
		{providers.PaymentStateExpired, providers.PaymentStateDisputed},
	}
	for _, tc := range blocked {
		if !wouldRegress(tc.existing, tc.incoming) {
			t.Errorf("wouldRegress(%s -> %s) = false, want true", tc.existing, tc.incoming)
		}
	}
	allowed := []struct{ existing, incoming providers.PaymentState }{
		{providers.PaymentStateSettled, providers.PaymentStateRefunded},
		{providers.PaymentStateSettled, providers.PaymentStateDisputed},
		{providers.PaymentStateDisputed, providers.PaymentStateSettled},
		{providers.PaymentStateDisputed, providers.PaymentStateRefunded},
		{providers.PaymentStateRefunded, providers.PaymentStateDisputed},
		{providers.PaymentStateFailed, providers.PaymentStateSettled},
		{providers.PaymentStateSettled, providers.PaymentStateSettled},
		{providers.PaymentStatePending, providers.PaymentStateFailed},
	}
	for _, tc := range allowed {
		if wouldRegress(tc.existing, tc.incoming) {
			t.Errorf("wouldRegress(%s -> %s) = true, want false", tc.existing, tc.incoming)
		}
	}
}

func TestApplyStateKeepsSettledAgainstLateFailedEvent(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	now := time.Now().UTC()
	apply := func(state providers.PaymentState, eventID string) {
		t.Helper()
		if err := store.ApplyState(ctx, StateRecord{
			Provider: "stripe", ResourceID: "pi_9", State: state, EventType: "test", EventID: eventID, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("ApplyState(%s): %v", state, err)
		}
	}
	apply(providers.PaymentStateSettled, "evt_1")
	apply(providers.PaymentStateFailed, "evt_2")
	if got := store.states["stripe\x00pi_9"].State; got != providers.PaymentStateSettled {
		t.Fatalf("state = %q after a late failed event, want settled", got)
	}
}
