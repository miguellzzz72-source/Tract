package main

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/brianvoe/gofakeit/v6"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/stretchr/testify/require"
)

func testPostgresDSN() string {
	if dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN"); dsn != "" {
		return dsn
	}
	return "postgres://postgres:@localhost:5432/tract?sslmode=disable"
}

func testRedisAddr() string {
	if addr := os.Getenv("TRACT_TEST_REDIS_ADDR"); addr != "" {
		return addr
	}
	return "localhost:6379"
}

// createScratchDatabase preserves the test connection's host, credentials and
// options but points it at a database created for this test, never a shared
// migration database that another test run might be using.
func createScratchDatabase(t *testing.T) string {
	t.Helper()
	dsn := testPostgresDSN()
	address, err := url.Parse(dsn)
	if err != nil || (address.Scheme != "postgres" && address.Scheme != "postgresql") {
		t.Fatal("TRACT_TEST_POSTGRES_DSN must be a PostgreSQL URL for scratch databases")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })

	// SQL identifiers cannot be parameters. This one is generated locally
	// with a fixed prefix and decimal suffix, not taken from the DSN.
	name := fmt.Sprintf("tract_cmd_test_%d", time.Now().UnixNano())
	_, err = admin.ExecContext(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP DATABASE " + name); err != nil {
			t.Errorf("drop scratch database: %v", err)
		}
	})

	address.Path = "/" + name
	address.RawPath = ""
	query := address.Query()
	query.Del("dbname") // An explicit dbname must not override the scratch path.
	address.RawQuery = query.Encode()
	return address.String()
}

// realInfraConfig installs configuration for the same test services used by
// CI, with optional PostgreSQL and Redis overrides for a local test stack.
func realInfraConfig(t *testing.T) *config.Configuration {
	t.Helper()
	cfg := &config.Configuration{
		DataSource: config.DataSourceConfig{Dns: testPostgresDSN()},
		Redis:      config.RedisConfig{Dns: testRedisAddr()},
		Queue: config.QueueConfig{
			TransactionQueue:    "transaction_queue_cmd_test",
			NumberOfQueues:      1,
			WebhookQueue:        "webhook_queue_cmd_test",
			IndexQueue:          "index_queue_cmd_test",
			InflightExpiryQueue: "inflight_expiry_cmd_test",
			InflightCommitQueue: "inflight_commit_cmd_test",
			MonitoringPort:      "5117",
		},
		Transaction: config.TransactionConfig{
			BatchSize:    100,
			MaxQueueSize: 1000,
			MaxWorkers:   2,
			// MockConfig runs validateAndAddDefaults, which interprets a
			// non-zero LockDuration as SECONDS and multiplies by time.Second.
			LockDuration: 30,
		},
	}
	config.MockConfig(cfg)
	fetched, err := config.Fetch()
	require.NoError(t, err)
	return fetched
}

// newCmdTestInstance builds a tractInstance backed by the real local Postgres
// and Redis, mirroring how preRun wires the production instance.
func newCmdTestInstance(t *testing.T) *tractInstance {
	t.Helper()
	cfg := realInfraConfig(t)

	newTract, err := setupTract(cfg)
	require.NoError(t, err, "Postgres and Redis must be running for the cmd test suite")

	return &tractInstance{tract: newTract, cnf: cfg}
}

// createBalancePair creates two USD balances in the general ledger.
func createBalancePair(t *testing.T, b *tractInstance) (*model.Balance, *model.Balance) {
	t.Helper()
	ds := b.tract.GetDataSource()
	src, err := ds.CreateBalance(model.Balance{Currency: "USD", LedgerID: "general_ledger_id"})
	require.NoError(t, err)
	dst, err := ds.CreateBalance(model.Balance{Currency: "USD", LedgerID: "general_ledger_id"})
	require.NoError(t, err)
	return &src, &dst
}

// queuedTransaction builds a QUEUED-status transaction payload exactly like
// the queue producer would put on the wire for processTransaction.
func queuedTransaction(src, dst string, amount float64, allowOverdraft bool) *model.Transaction {
	txn := &model.Transaction{
		TransactionID:  model.GenerateUUIDWithSuffix("txn"),
		Reference:      "ref_" + gofakeit.UUID(),
		Source:         src,
		Destination:    dst,
		Amount:         amount,
		Precision:      100,
		Currency:       "USD",
		AllowOverdraft: allowOverdraft,
		Status:         "QUEUED",
		CreatedAt:      time.Now(),
	}
	model.ApplyPrecision(txn)
	// The queue producer ships AmountString on the wire; the rejection path
	// persists it verbatim into the numeric amount column.
	txn.AmountString = strconv.FormatFloat(amount, 'f', -1, 64)
	return txn
}
