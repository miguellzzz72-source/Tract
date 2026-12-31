package tract

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database/mocks"
	"github.com/miguellzzz72-source/tract/internal/hooks"
	"github.com/miguellzzz72-source/tract/model"
)

func TestRejectTransaction_QueuesPostTransactionHook(t *testing.T) {
	mr := miniredis.RunT(t)

	webhookQueue := "webhook_reject_hook"
	cnf := &config.Configuration{
		Redis: config.RedisConfig{Dns: mr.Addr()},
		Queue: config.QueueConfig{
			WebhookQueue:   webhookQueue,
			IndexQueue:     "index_reject_hook",
			NumberOfQueues: 1,
		},
		Server: config.ServerConfig{SecretKey: "test-secret"},
	}
	config.ConfigStore.Store(cnf)

	txn := &model.Transaction{
		TransactionID: "txn_reject_hook",
		Reference:     "visa_settlement_hook_q",
		Source:        "bln_source",
		Destination:   "bln_dest",
		Amount:        10,
		Precision:     100,
		Currency:      "MXN",
		Status:        StatusQueued,
		MetaData:      map[string]interface{}{},
	}
	model.ApplyPrecision(txn)

	mockDS := new(mocks.MockDataSource)
	mockDS.On("RecordTransaction", mock.Anything, mock.Anything).Return(txn, nil)
	mockDS.On("OwnerOf", mock.Anything, model.OwnedBalance, "bln_source").Return(model.DefaultOwner, nil)

	b, err := NewTract(mockDS)
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })

	ctx := context.Background()
	// Only enqueue the hook; no worker sends an HTTP request in this test.
	require.NoError(t, b.Hooks.RegisterHook(ctx, &hooks.Hook{
		Name:       "flexo-visa-settlement",
		URL:        "https://hooks.example.invalid/webhooks/visa",
		Type:       hooks.PostTransaction,
		Active:     true,
		Timeout:    30,
		RetryCount: 5,
	}))

	reason := "failed to apply transaction to balances: insufficient funds in source balance"
	rejected, err := b.RejectTransaction(ctx, txn, reason)
	require.NoError(t, err)
	require.Equal(t, StatusRejected, rejected.Status)

	inspector := asynq.NewInspector(asynq.RedisClientOpt{Addr: mr.Addr()})
	t.Cleanup(func() { _ = inspector.Close() })

	tasks, err := inspector.ListPendingTasks(webhookQueue)
	if err != nil {
		tasks = nil
	}

	var found bool
	for _, task := range tasks {
		if task.Type != "new:hook_execution" {
			continue
		}
		var payload hooks.HookTaskPayload
		require.NoError(t, json.Unmarshal(task.Payload, &payload))
		require.Equal(t, hooks.PostTransaction, payload.Payload.HookType)
		require.Equal(t, rejected.TransactionID, payload.Payload.TransactionID)

		var body model.Transaction
		require.NoError(t, json.Unmarshal(payload.Payload.Data, &body))
		require.Equal(t, StatusRejected, body.Status)
		require.Equal(t, reason, body.MetaData["tract_rejection_reason"])
		found = true
	}
	require.True(t, found, "a rejected transaction must queue its POST_TRANSACTION hooks")
}

// TestRejectTransaction_TellsNobodyAboutACustomers: hooks are the operator's, and so they stay
// when it cannot be known whose the transaction is.
func TestRejectTransaction_TellsNobodyAboutACustomers(t *testing.T) {
	for name, owner := range map[string]struct {
		id  string
		err error
	}{"a customer's": {"acct_a", nil}, "unknown": {"", errors.New("the database is away")}} {
		t.Run(name, func(t *testing.T) {
			mr := miniredis.RunT(t)
			config.ConfigStore.Store(&config.Configuration{
				Redis:  config.RedisConfig{Dns: mr.Addr()},
				Queue:  config.QueueConfig{WebhookQueue: "hooks", IndexQueue: "index", NumberOfQueues: 1},
				Server: config.ServerConfig{SecretKey: "test-secret"},
			})
			txn := &model.Transaction{TransactionID: "txn_2", Reference: "txn_1_refund", Source: "bln_source", Destination: "bln_dest",
				Amount: 10, Precision: 100, Currency: "BRL", Status: StatusQueued}
			mockDS := new(mocks.MockDataSource)
			mockDS.On("RecordTransaction", mock.Anything, mock.Anything).Return(txn, nil)
			mockDS.On("OwnerOf", mock.Anything, model.OwnedBalance, "bln_source").Return(owner.id, owner.err)
			b, err := NewTract(mockDS)
			require.NoError(t, err)
			t.Cleanup(func() { _ = b.Close() })
			require.NoError(t, b.Hooks.RegisterHook(t.Context(), &hooks.Hook{Name: "x", URL: "https://hooks.example.invalid/x",
				Type: hooks.PostTransaction, Active: true, Timeout: 30}))

			_, err = b.RejectTransaction(t.Context(), txn, "no funds")
			require.NoError(t, err)
			time.Sleep(100 * time.Millisecond)
			for _, key := range mr.Keys() {
				assert.NotContains(t, key, "}:t:", "a task was queued")
			}
		})
	}
}
