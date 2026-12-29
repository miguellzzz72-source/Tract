package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDispatchQueuesOneTaskPerAccount(t *testing.T) {
	redis := asynq.RedisClientOpt{Addr: miniredis.RunT(t).Addr()}
	client, inspector := asynq.NewClient(redis), asynq.NewInspector(redis)
	t.Cleanup(func() { _, _ = client.Close(), inspector.Close() })
	stores := reconciliation.NewMemoryStores()
	savePullSource(t, stores, "acct_a", "tok_a")
	savePullSource(t, stores, "acct_b", "tok_b")

	// One account that cannot be queued asks for the dispatch again. Those already
	// queued by it must not be pulled twice.
	failing := func(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
		if strings.Contains(string(task.Payload()), "acct_a") {
			return nil, errors.New("redis: connection pool timeout")
		}
		return client.EnqueueContext(ctx, task, opts...)
	}
	require.Error(t, dispatchPulls(t.Context(), stores, "dispatch_1", failing))
	require.NoError(t, dispatchPulls(t.Context(), stores, "dispatch_1", client.EnqueueContext))

	owners := func(queue string) (out []string, _ []*asynq.TaskInfo) {
		tasks, err := inspector.ListPendingTasks(queue)
		require.NoError(t, err)
		for _, task := range tasks {
			assert.Equal(t, accountPullTask, task.Type)
			var payload accountPullPayload
			require.NoError(t, json.Unmarshal(task.Payload, &payload))
			out = append(out, payload.Owner)
		}
		return out, tasks
	}
	accounts, tasks := owners(accountPullQueue)
	assert.ElementsMatch(t, []string{"acct_a", "acct_b"}, accounts)
	for _, task := range tasks {
		assert.LessOrEqual(t, task.MaxRetry, 2)
		assert.Greater(t, task.Timeout, accountPullTimeout, "the pull has to end by itself, or the queue repeats it")
		assert.LessOrEqual(t, task.Timeout, 10*time.Minute)
	}
	// The operator is not in the accounts' queue, where they could keep it waiting.
	operator, _ := owners(backgroundQueue)
	assert.Equal(t, []string{reconciliation.DefaultOwner}, operator)

	// The next day is another dispatch.
	require.NoError(t, dispatchPulls(t.Context(), stores, "dispatch_2", client.EnqueueContext))
	accounts, _ = owners(accountPullQueue)
	assert.Len(t, accounts, 4)
}

func TestAccountPullHasATimeLimit(t *testing.T) {
	stores := reconciliation.NewMemoryStores()
	savePullSource(t, stores, "acct_a", "tok_a")
	savePullSource(t, stores, reconciliation.DefaultOwner, "tok_operator")
	limit := map[string]time.Duration{}
	deps := reconPullDeps{Ledger: &spyOperatorLedger{}, HTTP: &reconciliation.HTTPProvider{Client: &http.Client{
		Transport: roundTrip(func(r *http.Request) *http.Response {
			if deadline, ok := r.Context().Deadline(); ok {
				limit[r.Header.Get("Authorization")] = time.Until(deadline)
			}
			return &http.Response{StatusCode: http.StatusBadGateway, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: r}
		})}}}

	pullEveryAccount(t, stores, deps, nil)
	require.Len(t, limit, 1, "the operator's own pull has no limit but the queue's")
	assert.InDelta(t, accountPullTimeout, limit["Bearer tok_a"], float64(time.Minute))
}

// TestScheduledPullReachesTheAccounts runs the real workers with a schedule that fires
// at once: a task on a queue that nobody serves is a pull that never happens.
func TestScheduledPullReachesTheAccounts(t *testing.T) {
	b := newCmdTestInstance(t)
	b.cnf.Queue.ReconPullSchedule = "@every 1s"
	ds, err := database.GetDBConnection(b.cnf)
	require.NoError(t, err)
	owner := "acct_" + model.GenerateUUIDWithSuffix("test")
	store := reconciliation.NewPostgresStores(ds.Conn).For(owner)
	require.NoError(t, store.SaveSource(t.Context(), &reconciliation.Source{
		Name: "erp", Kind: reconciliation.KindHTTP, Currency: "BRL", Precision: 100, Active: true,
		// Refused before any connection, which is all this needs: a failed ingest.
		Config: reconciliation.SourceConfig{URL: "http://127.0.0.1/", AllowedHosts: []string{"127.0.0.1"}},
	}))
	t.Cleanup(func() {
		_, err := ds.Conn.Exec(`DELETE FROM tract.reconciliation_sources WHERE owner_id = $1`, owner)
		assert.NoError(t, err)
	})

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runWorkers(ctx, b, b.cnf) }()
	pulled := assert.Eventually(t, func() bool {
		ingests, err := store.Ingests(t.Context(), "", reconciliation.IngestFailed, 0, 0)
		return err == nil && len(ingests) > 0
	}, 20*time.Second, 200*time.Millisecond, "the scheduled pull never ran")
	stop()
	require.NoError(t, <-done)
	require.True(t, pulled)
}
