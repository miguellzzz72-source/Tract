package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/paymentevents"
	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests run the real workers. Queueing a task proves nothing: three of these sat
// for ever on a queue that no worker serves.

// backgroundTest is an instance with its database.
func backgroundTest(t *testing.T) (*tractInstance, *sql.DB) {
	t.Helper()
	b := newCmdTestInstance(t)
	ds, err := database.GetDBConnection(b.cnf)
	require.NoError(t, err)
	return b, ds.Conn
}

// runWorkersUntil starts the workers, waits for done and stops them.
func runWorkersUntil(t *testing.T, b *tractInstance, done func() bool, what string) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- runWorkers(ctx, b, b.cnf) }()
	ok := assert.Eventually(t, done, 20*time.Second, 200*time.Millisecond, what)
	stop()
	require.NoError(t, <-stopped)
	require.True(t, ok)
}

// deleteAfter removes test rows from the shared database.
func deleteAfter(t *testing.T, db *sql.DB, query, arg string) {
	t.Helper()
	t.Cleanup(func() {
		_, err := db.Exec(query, arg)
		assert.NoError(t, err)
	})
}

// operatorSource is refused before any connection, so a pull is a failed ingest.
func operatorSource(t *testing.T, db *sql.DB) (string, reconciliation.Store) {
	t.Helper()
	store := reconciliation.NewPostgresStores(db).For(reconciliation.DefaultOwner)
	src := &reconciliation.Source{
		Name: "erp", Kind: reconciliation.KindHTTP, Currency: "BRL", Precision: 100, Active: true,
		Config: reconciliation.SourceConfig{URL: "http://127.0.0.1/", AllowedHosts: []string{"127.0.0.1"}},
	}
	require.NoError(t, store.SaveSource(t.Context(), src))
	deleteAfter(t, db, `DELETE FROM tract.reconciliation_sources WHERE id = $1`, src.ID)
	return src.ID, store
}

func TestWebhookPullIsConsumed(t *testing.T) {
	b, db := backgroundTest(t)
	source, store := operatorSource(t, db)
	enqueue, err := newReconPullEnqueuer(b.cnf)
	require.NoError(t, err)
	require.NoError(t, enqueue(t.Context(), source))

	runWorkersUntil(t, b, func() bool {
		ingests, err := store.Ingests(t.Context(), source, "", 0, 0)
		return err == nil && len(ingests) > 0
	}, "the pull a webhook asked for never ran")
}

func TestScheduledPruneIsConsumed(t *testing.T) {
	b, db := backgroundTest(t)
	b.cnf.Queue.ReconPruneSchedule = "@every 1s"
	source, store := operatorSource(t, db)
	now := time.Now()
	for id, age := range map[string]time.Duration{"old": 31 * 24 * time.Hour, "recent": 29 * 24 * time.Hour} {
		isNew, err := store.RecordWebhookEvent(t.Context(), id, source, "checkout.completed", now.Add(-age))
		require.NoError(t, err)
		require.True(t, isNew)
	}
	kept := func() (ids []string) {
		rows, err := db.Query(`SELECT id FROM tract.reconciliation_webhook_events WHERE source_id = $1`, source)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id string
			require.NoError(t, rows.Scan(&id))
			ids = append(ids, id)
		}
		require.NoError(t, rows.Err())
		return ids
	}

	runWorkersUntil(t, b, func() bool { return len(kept()) < 2 }, "the prune never ran")
	assert.Equal(t, []string{"recent"}, kept())
}

// TestScheduledProjectionIsConsumed starts with deliveries that waited longer than the
// retention, which is what a deployment has where this never ran.
func TestScheduledProjectionIsConsumed(t *testing.T) {
	b, db := backgroundTest(t)
	b.cnf.Queue.PaymentsProjectionSchedule = "@every 1s"
	provider := model.GenerateUUIDWithSuffix("prov")
	deleteAfter(t, db, `DELETE FROM tract.payment_webhook_events WHERE provider = $1`, provider)
	deleteAfter(t, db, `DELETE FROM tract.payment_states WHERE provider = $1`, provider)
	store, now := paymentevents.NewPostgresStore(db), time.Now()
	for id, e := range map[string]struct {
		age   time.Duration
		state providers.PaymentState
	}{
		"paid":     {40 * 24 * time.Hour, providers.PaymentStateSettled},
		"refunded": {time.Hour, providers.PaymentStateRefunded},
	} {
		_, err := store.Record(t.Context(), paymentevents.Record{Provider: provider, EventID: id, Type: "payment",
			State: e.state, Recognized: true, ResourceIDs: []providers.ExternalID{"pay_1", providers.ExternalID("only_" + id)},
			Raw: []byte(`{}`), ReceivedAt: now.Add(-e.age)})
		require.NoError(t, err)
	}
	state := func(resource string) (state string) {
		err := db.QueryRow(`SELECT state FROM tract.payment_states WHERE provider = $1 AND resource_id = $2`,
			provider, resource).Scan(&state)
		if err != sql.ErrNoRows {
			require.NoError(t, err)
		}
		return state
	}

	runWorkersUntil(t, b, func() bool { return state("only_refunded") != "" }, "the projection never ran")
	assert.Equal(t, "settled", state("only_paid"), "an old delivery still counts")
	assert.Equal(t, "refunded", state("pay_1"), "the backlog is applied oldest first")
}

// TestDefaultQueueStaysInert: a deployment may have months of these waiting there. The
// new version must neither run them nor add to them.
func TestDefaultQueueStaysInert(t *testing.T) {
	b, db := backgroundTest(t)
	b.cnf.Queue.ReconPruneSchedule = "@every 1s"
	b.cnf.Queue.PaymentsProjectionSchedule = "@every 1s"
	source, store := operatorSource(t, db)
	connOpt, err := workerRedisConnOpt(b.cnf)
	require.NoError(t, err)
	client, inspector := asynq.NewClient(connOpt), asynq.NewInspector(connOpt)
	t.Cleanup(func() { _, _ = client.Close(), inspector.Close() })
	_, err = client.Enqueue(asynq.NewTask(reconPullSourceQueue, []byte(`{"source_id":"`+source+`"}`)))
	require.NoError(t, err)
	before, err := inspector.GetQueueInfo("default")
	require.NoError(t, err)

	started := time.Now()
	runWorkersUntil(t, b, func() bool { return time.Since(started) > 5*time.Second }, "")
	after, err := inspector.GetQueueInfo("default")
	require.NoError(t, err)
	assert.Equal(t, before.Size, after.Size, "something was run from, or added to, the default queue")
	assert.Zero(t, after.Active+after.Processed)
	ingests, err := store.Ingests(t.Context(), source, "", 0, 0)
	require.NoError(t, err)
	assert.Empty(t, ingests)
}
