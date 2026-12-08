package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	migrate "github.com/rubenv/sql-migrate"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/dsl"
	"github.com/miguellzzz72-source/tract/internal/cache"
	"github.com/miguellzzz72-source/tract/internal/workflowactivities"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/workflow"
)

func dslTestLedger(t *testing.T) (*tract.Tract, *sql.DB) {
	t.Helper()
	if os.Getenv("TRACT_TEST_POSTGRES_DSN") == "" {
		t.Skip("set TRACT_TEST_POSTGRES_DSN to run the split integration test against a scratch database")
	}
	dsn := createScratchDatabase(t)

	redis, err := miniredis.Run()
	require.NoError(t, err)
	t.Cleanup(redis.Close)
	cfg := &config.Configuration{
		DataSource: config.DataSourceConfig{Dns: dsn},
		Redis:      config.RedisConfig{Dns: redis.Addr()},
	}
	config.MockConfig(cfg)
	_, err = runMigrations(migrate.Up)
	require.NoError(t, err)
	db, err := database.ConnectDB(cfg.DataSource)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	c, err := cache.NewCache()
	require.NoError(t, err)
	engine, err := tract.NewTract(&database.Datasource{Conn: db, Cache: c})
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close() })
	return engine, db
}

func TestDSLAtomicSplitPostsAndReversesPersistedLegs(t *testing.T) {
	engine, db := dslTestLedger(t)
	ctx := t.Context()
	ledger, err := engine.CreateLedger(model.Ledger{Name: "DSL marketplace test"})
	require.NoError(t, err)
	account := func() string {
		balance, err := engine.CreateBalance(ctx, model.Balance{Currency: "BRL", LedgerID: ledger.LedgerID})
		require.NoError(t, err)
		return balance.BalanceID
	}
	buyer, seller, platform, treasury := account(), account(), account(), account()
	fund := func(amount float64, ref string) {
		_, err := engine.QueueTransaction(ctx, &model.Transaction{
			Source: treasury, Destination: buyer, Currency: "BRL", Precision: 100, Amount: amount,
			Reference: ref, AllowOverdraft: true, SkipQueue: true,
		})
		require.NoError(t, err)
	}
	assertBalances := func(wantBuyer, wantSeller, wantPlatform string) {
		t.Helper()
		for _, pair := range [][2]string{{buyer, wantBuyer}, {seller, wantSeller}, {platform, wantPlatform}} {
			var actual string
			require.NoError(t, db.QueryRowContext(ctx, `SELECT balance::text FROM tract.balances WHERE balance_id = $1`, pair[0]).Scan(&actual))
			require.Equal(t, pair[1], actual, "balance %s", pair[0])
		}
	}

	yaml, err := os.ReadFile("../demo/marketplace_payment.yaml")
	require.NoError(t, err)
	source := strings.NewReplacer("@tract_demo_buyer", buyer, "@tract_demo_seller", seller, "@tract_demo_platform", platform).Replace(string(yaml))
	def, diagnostics := dsl.Compile(ctx, []byte(source), nil)
	require.Empty(t, diagnostics)
	settle, ok := def.Node("settle")
	require.True(t, ok)
	actions := workflowactivities.New(engine)
	in := workflow.ActivityInput{Config: settle.Config, IdempotencyKey: workflow.StepKey("run_demo", settle.ID)}

	fund(900, "fund_initial")
	// Enough for the seller's leg but not for the whole split. No partial
	// transfer may survive this error, and the same step can resume later.
	_, err = actions[settle.Activity](ctx, in)
	require.Error(t, err)
	assertBalances("90000", "0", "0")

	fund(100, "fund_remaining")
	posted, err := actions[settle.Activity](ctx, in)
	require.NoError(t, err)
	assertBalances("0", "85000", "15000")
	replayed, err := actions[settle.Activity](ctx, in)
	require.NoError(t, err)
	require.Equal(t, posted["transaction_id"], replayed["transaction_id"])
	require.Equal(t, posted["transaction_ids"], replayed["transaction_ids"])
	assertBalances("0", "85000", "15000")

	// Simulate a crash after only the last leg's refund committed. The
	// retry must recognize that refund and still reverse the seller's leg.
	legs, ok := posted["transaction_ids"].([]any)
	require.True(t, ok)
	require.Len(t, legs, 2)
	_, err = engine.RefundTransaction(ctx, legs[1].(string), true)
	require.NoError(t, err)
	assertBalances("15000", "85000", "0")

	// Round-trip the output as the real workflow journal does, and also
	// retry again after both legs have been reversed.
	data, err := json.Marshal(posted)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &in.PriorOutput))
	for i := 0; i < 2; i++ {
		_, err := actions[settle.Compensate](ctx, in)
		require.NoError(t, err)
		assertBalances("100000", "0", "0")
	}

	// This is a legal separate node ID. It must not collide with the first
	// leg's reference and silently reuse an unrelated posting.
	single := workflow.ActivityInput{
		Config:         json.RawMessage(fmt.Sprintf(`{"source":%q,"destination":%q,"currency":"BRL","amount":1,"precision":100}`, buyer, platform)),
		IdempotencyKey: workflow.StepKey("run_demo", "settle-1"),
	}
	_, err = actions[settle.Activity](ctx, single)
	require.NoError(t, err)
	assertBalances("99900", "0", "100")
}
