package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresAccountsMoveTheirOwnMoney runs two customers that call everything by the same
// names, through the real engine. The operator listens to everything it may.
func TestPostgresAccountsMoveTheirOwnMoney(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	w := newIsolationWorld(t, db, true)
	for _, kind := range []string{"PRE_TRANSACTION", "POST_TRANSACTION"} {
		rec := w.do(http.MethodPost, "/hooks", isolationMasterKey, `{"name":"escuta","url":"https://operador.example.com/x","type":"`+kind+`","active":true,"timeout":5,"retry_count":1}`, "", nil)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}
	ana, bia := w.issueKey(t, "acct_ana"+w.tag), w.issueKey(t, "acct_bia"+w.tag)

	call := func(key, method, path, body string, want int) map[string]any {
		t.Helper()
		rec := w.do(method, path, key, body, "", nil)
		require.Equal(t, want, rec.Code, "%s %s: %s", method, path, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), w.tag+":", "%s %s shows how names are stored", method, path)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			var list []any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list), rec.Body.String())
			out = map[string]any{"list": list}
		}
		return out
	}
	pay := func(from, to, reference string, amount int, extra string) string {
		return fmt.Sprintf(`{"source":%q,"destination":%q,"reference":%q,"amount":%d,"precision":100,"currency":"BRL","description":"nota-%s","allow_overdraft":true,"skip_queue":true%s}`,
			from, to, reference, amount, w.tag, extra)
	}
	holds := func(key, name string) float64 {
		t.Helper()
		return call(key, http.MethodGet, "/balances/indicator/"+name+"/currency/BRL", "", http.StatusOK)["balance"].(float64)
	}

	// The same order, the same names, two customers.
	first := call(ana, http.MethodPost, "/transactions", pay("@clientes", "@caixa", "1001", 100, ""), http.StatusCreated)
	assert.Equal(t, "1001", first["reference"])
	call(bia, http.MethodPost, "/transactions", pay("@clientes", "@caixa", "1001", 7, ""), http.StatusCreated)
	assert.EqualValues(t, 10000, holds(ana, "@caixa"))
	assert.EqualValues(t, 700, holds(bia, "@caixa"))
	assertErrorCode(t, w.do(http.MethodGet, "/balances/indicator/@caixa/currency/BRL", isolationMasterKey, "", "", nil), http.StatusNotFound, apierror.ErrBalNotFound)

	// An order number is used once in an account.
	again := w.do(http.MethodPost, "/transactions", ana, pay("@clientes", "@caixa", "1001", 100, ""), "", nil)
	assert.GreaterOrEqual(t, again.Code, 400)
	assert.Contains(t, again.Body.String(), "1001")
	assert.NotContains(t, again.Body.String(), "acct_ana")
	assert.EqualValues(t, 10000, holds(ana, "@caixa"))

	// A sale split among a seller and the shop, a refund, and money held and then released.
	call(ana, http.MethodPost, "/transactions", `{"source":"@caixa","destinations":[{"identifier":"@vendedor","distribution":"90%"},{"identifier":"@comissao","distribution":"left"}],
		"reference":"repasse-1","description":"repasse","amount":50,"precision":100,"currency":"BRL","skip_queue":true}`, http.StatusCreated)
	assert.EqualValues(t, 4500, holds(ana, "@vendedor"))
	assert.EqualValues(t, 500, holds(ana, "@comissao"))
	refund := call(ana, http.MethodPost, "/refund-transaction/"+first["transaction_id"].(string), `{"skip_queue":true}`, http.StatusCreated)
	assert.EqualValues(t, -5000, holds(ana, "@caixa"))
	call(ana, http.MethodGet, "/transactions/reference/"+refund["reference"].(string), "", http.StatusOK)
	held := call(ana, http.MethodPost, "/transactions", pay("@clientes", "@caixa", "reserva", 30, `,"inflight":true`), http.StatusCreated)
	call(ana, http.MethodPut, "/transactions/inflight/"+held["transaction_id"].(string), `{"status":"commit","skip_queue":true,"reference":"ok-1"}`, http.StatusOK)
	assert.EqualValues(t, -2000, holds(ana, "@caixa"))

	// Lists and filters speak the account's names.
	named := func(key, body string) (refs []string) {
		for _, x := range call(key, http.MethodPost, "/transactions/filter", body, http.StatusOK)["list"].([]any) {
			refs = append(refs, x.(map[string]any)["reference"].(string))
		}
		return refs
	}
	assert.Equal(t, []string{"1001"}, named(ana, `{"filters":[{"field":"reference","operator":"eq","value":"1001"}]}`))
	assert.Equal(t, []string{"1001"}, named(ana, `{"filters":[{"field":"reference","operator":"like","value":"10%"}]}`))
	assert.Equal(t, []string{refund["reference"].(string)}, named(ana, `{"filters":[{"field":"reference","operator":"eq","value":"`+refund["reference"].(string)+`"}]}`))
	assert.Equal(t, []string{"1001"}, named(bia, `{"filters":[{"field":"indicator","operator":"eq","value":"@caixa"}]}`))
	assert.Len(t, named(bia, `{}`), 1)

	// Every notice, hook and index update is a task in the queue. Two customers' whole day left
	// none, and one transaction of the operator leaves some.
	waiting := func() (tasks int) {
		for _, key := range w.redis.Keys() {
			if strings.HasPrefix(key, "asynq:{") && strings.Contains(key, "}:t:") {
				tasks++
			}
		}
		return tasks
	}
	time.Sleep(300 * time.Millisecond) // They are queued on the side, after the answer.
	assert.Zero(t, waiting(), "something of a customer's is on its way to the operator")
	call(isolationMasterKey, http.MethodPost, "/transactions", pay("@op-a"+w.tag, "@op-b"+w.tag, "op-"+w.tag, 1, ""), http.StatusCreated)
	require.Eventually(t, func() bool { return waiting() >= 2 }, 5*time.Second, 20*time.Millisecond, "the operator's hooks stopped working")

	var owners int
	require.NoError(t, db.QueryRow(`SELECT count(DISTINCT owner_id) FROM tract.transactions WHERE description = $1`, "nota-"+w.tag).Scan(&owners))
	assert.Equal(t, 3, owners, "each transaction is stored under its own account")
}
