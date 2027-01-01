package api

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	coremodel "github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fillLedger gives a tenant a ledger with one person and one balance in it.
func (w *isolationWorld) fillLedger(t *testing.T, v *tenant, secret string) {
	t.Helper()
	create := func(path, body, id string) string {
		t.Helper()
		rec := w.do(http.MethodPost, path, v.key, body, "", nil)
		require.Equal(t, http.StatusCreated, rec.Code, "%s: POST %s: %s", v.name, path, rec.Body.String())
		return stringField(t, rec.Body.Bytes(), id)
	}
	v.ledger = create("/ledgers", fmt.Sprintf(`{"name":%q}`, secret), "ledger_id")
	v.identity = create("/identities", fmt.Sprintf(`{"identity_type":"individual","first_name":%q,"last_name":"x"}`, secret), "identity_id")
	v.balance = create("/balances", fmt.Sprintf(`{"ledger_id":%q,"identity_id":%q,"currency":"BRL","meta_data":{"nota":%q}}`,
		v.ledger, v.identity, secret), "balance_id")
	// Every tenant names things alike, as customers do, so only the ids tell them apart.
	v.reference, v.named = "PED-"+w.tag, "@caixa-"+w.tag
	if w.database {
		v.transaction = create("/transactions", fmt.Sprintf(`{"source":%q,"destination":%q,"reference":%q,"description":%q,
			"amount":10,"precision":100,"currency":"BRL","allow_overdraft":true,"skip_queue":true}`, v.named, v.balance, v.reference, secret), "transaction_id")
	} else {
		v.transaction = w.keys.IDataSource.(*memoryLedger).fake(v.owner, v.named, v.balance, v.reference, secret)
	}
	v.markers = append(v.markers, v.ledger, v.identity, v.balance, v.transaction)
}

func isolationRouteCases() map[string]routeCase {
	cases := reconciliationRouteCases()
	maps.Copy(cases, ledgerRouteCases())
	maps.Copy(cases, webhookRouteCases())
	return cases
}

// ledgerRouteCases attacks what somebody else keeps in the ledger.
func ledgerRouteCases() map[string]routeCase {
	ledger := func(v *tenant) string { return v.ledger }
	balance := func(v *tenant) string { return v.balance }
	identity := func(v *tenant) string { return v.identity }
	transaction := func(v *tenant) string { return v.transaction }

	// asking for somebody else's id, alone and with "or", where a filter that is not kept
	// apart from the owner would reach everybody's.
	filtering := func(path, field string, id func(*tenant) string) routeCase {
		return func(_ *isolationWorld, v, b *tenant) []attempt {
			theirs := fmt.Sprintf(`{"field":%q,"operator":"eq","value":%q}`, field, id(v))
			mine := fmt.Sprintf(`{"field":%q,"operator":"eq","value":%q}`, field, id(b))
			return []attempt{
				{path: path + "/filter", body: `{"filters":[` + theirs + `]}`, want: http.StatusOK, contains: []string{"[]"}},
				{path: path + "/filter", body: `{"logical_operator":"or","include_count":true,"filters":[` + theirs + "," + mine + `]}`,
					want: http.StatusOK, contains: []string{id(b), `"total_count":1`}},
				{path: path + "/filter", body: `{"include_count":true}`, want: http.StatusOK, contains: []string{id(b), `"total_count":`}},
				{path: path + "/filter", body: `{"filters":[{"field":"owner_id","operator":"eq","value":"` + v.owner + `"}]}`, want: http.StatusBadRequest},
			}
		}
	}
	reading := func(path, field string, id func(*tenant) string) routeCase {
		return func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: path, want: http.StatusOK, contains: []string{id(b)}},
				{path: path + "?" + field + "_eq=" + id(v), want: http.StatusOK, contains: []string{"[]"}},
				{path: path + "?logical_operator=or&" + field + "_eq=" + id(v) + "&" + field + "_isnotnull=true", want: http.StatusOK, contains: []string{id(b)}},
			}
		}
	}
	refusedOwn := func(path, body string, id func(*tenant) string) routeCase {
		return func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: fmt.Sprintf(path, id(v)), body: body, want: http.StatusForbidden},
				{path: fmt.Sprintf(path, id(b)), body: body, want: http.StatusForbidden},
			}
		}
	}

	return map[string]routeCase{
		"GET /ledgers":         reading("/ledgers", "ledger_id", ledger),
		"POST /ledgers/filter": filtering("/ledgers", "ledger_id", ledger),
		"GET /ledgers/:id":     byID("/ledgers/:id", "", ledger),
		"PUT /ledgers/:id":     byID("/ledgers/:id", `{"name":"x"}`, ledger),
		"POST /ledgers":        fixed(http.StatusBadRequest, "/ledgers", `{"name":""}`),

		"GET /balances":         reading("/balances", "balance_id", balance),
		"POST /balances/filter": filtering("/balances", "balance_id", balance),
		"GET /balances/:id":     byID("/balances/:id", "", balance),
		"GET /balances/:id/at":  byID("/balances/:id/at", "", balance),
		"POST /balances": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: "/balances", body: `{"ledger_id":"` + v.ledger + `","currency":"BRL"}`, want: http.StatusNotFound, foreign: v.ledger},
				{path: "/balances", body: `{"ledger_id":"` + b.ledger + `","identity_id":"` + v.identity + `","currency":"BRL"}`,
					want: http.StatusNotFound, foreign: v.identity},
				{path: "/balances", body: `{"ledger_id":"` + b.ledger + `","currency":"BRL","track_fund_lineage":true}`, want: http.StatusBadRequest},
				// Asking for the general ledger is asking for one's own.
				{path: "/balances", body: fmt.Sprintf(`{"ledger_id":"general_ledger_id","indicator":"@cofre%d","currency":"BRL"}`, len(v.name)),
					want: http.StatusCreated, contains: []string{fmt.Sprintf(`"indicator":"@cofre%d"`, len(v.name)), b.owner}},
				{path: "/balances", body: `{"ledger_id":"general_ledger_id","indicator":"@` + v.owner + `:caixa","currency":"BRL"}`, want: http.StatusBadRequest},
			}
		},
		"PUT /balances/:id/identity": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: "/balances/" + v.balance + "/identity", body: `{"identity_id":"` + b.identity + `"}`, want: http.StatusNotFound, foreign: v.balance},
				{path: "/balances/" + b.balance + "/identity", body: `{"identity_id":"` + v.identity + `"}`, want: http.StatusNotFound, foreign: v.identity},
			}
		},
		"GET /balances/indicator/:indicator/currency/:currency": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: "/balances/indicator/" + b.named + "/currency/BRL", want: http.StatusOK, contains: []string{`"indicator":"` + b.named + `"`}},
				{path: "/balances/indicator/@" + v.owner + ":" + v.named[1:] + "/currency/BRL", want: http.StatusNotFound},
			}
		},
		"GET /balances/:id/lineage": refusedOwn("/balances/%s/lineage", "", balance),

		"GET /transactions":         reading("/transactions", "transaction_id", transaction),
		"POST /transactions/filter": filtering("/transactions", "transaction_id", transaction),
		"GET /transactions/:id":     byID("/transactions/:id", "", transaction),
		"GET /transactions/reference/:reference": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				// The same order number is a different order in each account.
				{path: "/transactions/reference/" + v.reference, want: http.StatusOK, contains: []string{b.transaction, `"reference":"` + b.reference + `"`}},
				{path: "/transactions/reference/" + v.owner + ":" + v.reference, want: http.StatusNotFound},
				{path: "/transactions/reference/" + v.transaction + "_refund", want: http.StatusNotFound, foreign: v.transaction},
			}
		},
		"POST /transactions": func(_ *isolationWorld, v, b *tenant) []attempt {
			send := func(from, to string) string {
				return fmt.Sprintf(`{"source":%q,"destination":%q,"reference":"r","description":"d","amount":1,"precision":100,"currency":"BRL","allow_overdraft":true,"skip_queue":true}`, from, to)
			}
			split := `{"source":"` + b.balance + `","destinations":[{"identifier":"` + b.named + `","distribution":"50%"},{"identifier":"` + v.balance +
				`","distribution":"left"}],"reference":"r","description":"d","amount":1,"precision":100,"currency":"BRL","allow_overdraft":true,"skip_queue":true}`
			return []attempt{
				{path: "/transactions", body: send(v.balance, b.balance), want: http.StatusNotFound, foreign: v.balance},
				{path: "/transactions", body: send(b.balance, v.balance), want: http.StatusNotFound, foreign: v.balance},
				{path: "/transactions", body: send(v.balance, b.named), want: http.StatusNotFound, foreign: v.balance},
				{path: "/transactions", body: strings.Replace(send(b.balance, v.balance), "{", `{"dry_run":true,`, 1), want: http.StatusNotFound, foreign: v.balance},
				{path: "/transactions", body: split, want: http.StatusNotFound, foreign: v.balance},
				{path: "/transactions", body: send("@"+v.owner+":caixa", b.balance), want: http.StatusBadRequest},
				{path: "/transactions", body: strings.Replace(send(b.balance, b.named), "{", `{"atomic":true,`, 1), want: http.StatusBadRequest},
			}
		},
		"POST /refund-transaction/:id":     byID("/refund-transaction/:id", `{"skip_queue":true}`, transaction),
		"PUT /transactions/inflight/:txID": byID("/transactions/inflight/:id", `{"status":"void","skip_queue":true}`, transaction),
		"POST /transactions/bulk": func(_ *isolationWorld, v, b *tenant) []attempt {
			send := func(from, to string) string {
				pay := `{"source":%q,"destination":%q,"reference":%q,"description":"d","amount":1,"precision":100,"currency":"BRL","allow_overdraft":true}`
				return `{"skip_queue":true,"atomic":true,"transactions":[` + fmt.Sprintf(pay, b.balance, b.named, "r1") + "," + fmt.Sprintf(pay, from, to, "r2") + `]}`
			}
			return []attempt{
				{path: "/transactions/bulk", body: send(v.balance, b.balance), want: http.StatusNotFound, foreign: v.balance},
				{path: "/transactions/bulk", body: send(b.balance, v.balance), want: http.StatusNotFound, foreign: v.balance},
				{path: "/transactions/bulk", body: send(b.balance, "@"+v.owner+":caixa"), want: http.StatusBadRequest},
			}
		},
		"POST /transactions/inflight/bulk/void": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{{path: "/transactions/inflight/bulk/void", body: `{"skip_queue":true,"transaction_ids":["` + b.transaction + `","` + v.transaction + `"]}`,
				want: http.StatusNotFound, foreign: v.transaction}}
		},
		"POST /transactions/inflight/bulk/commit": func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{{path: "/transactions/inflight/bulk/commit", body: `{"skip_queue":true,"transactions":[{"transaction_id":"` + b.transaction + `"},{"transaction_id":"` + v.transaction + `"}]}`,
				want: http.StatusNotFound, foreign: v.transaction}}
		},
		"POST /transactions/recover":    refused("/transactions/recover", ""),
		"GET /transactions/:id/lineage": refusedOwn("/transactions/%s/lineage", "", transaction),

		"GET /identities":         reading("/identities", "identity_id", identity),
		"POST /identities/filter": filtering("/identities", "identity_id", identity),
		"GET /identities/:id":     byID("/identities/:id", "", identity),
		"PUT /identities/:id":     byID("/identities/:id", `{"first_name":"x"}`, identity),
		"DELETE /identities/:id":  byID("/identities/:id", "", identity),
		// Nothing in it can name an account: the owner is the key's.
		"POST /identities": fixed(http.StatusBadRequest, "/identities", `{"first_name":7}`),

		"GET /identities/:id/tokenized-fields":  refusedOwn("/identities/%s/tokenized-fields", "", identity),
		"POST /identities/:id/tokenize/:field":  refusedOwn("/identities/%s/tokenize/FirstName", "", identity),
		"GET /identities/:id/detokenize/:field": refusedOwn("/identities/%s/detokenize/FirstName", "", identity),
		"POST /identities/:id/tokenize":         refusedOwn("/identities/%s/tokenize", `{"fields":["FirstName"]}`, identity),
		"POST /identities/:id/detokenize":       refusedOwn("/identities/%s/detokenize", `{"fields":["FirstName"]}`, identity),
	}
}

// TestTheOperatorDoesNotReachAnAccountsLedger: whoever runs the server is not its customer.
func TestTheOperatorDoesNotReachAnAccountsLedger(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	a := w.signUp(t, "a", "7331")
	operator := w.operator(t, "9449")
	before := w.snapshot(t, a)
	pay := func(from, to string) string {
		return fmt.Sprintf(`{"source":%q,"destination":%q,"reference":"op-%s","description":"d","amount":1,"precision":100,"currency":"BRL","allow_overdraft":true,"skip_queue":true}`, from, to, w.tag)
	}

	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/ledgers/" + a.ledger, ""},
		{http.MethodPut, "/ledgers/" + a.ledger, `{"name":"x"}`},
		{http.MethodGet, "/balances/" + a.balance, ""},
		{http.MethodGet, "/balances/" + a.balance + "/at", ""},
		{http.MethodGet, "/balances/" + a.balance + "/lineage", ""},
		{http.MethodPut, "/balances/" + a.balance + "/identity", `{"identity_id":"` + operator.identity + `"}`},
		{http.MethodPut, "/balances/" + operator.balance + "/identity", `{"identity_id":"` + a.identity + `"}`},
		{http.MethodPost, "/balances", `{"ledger_id":"` + a.ledger + `","currency":"BRL"}`},
		{http.MethodGet, "/identities/" + a.identity, ""},
		{http.MethodPut, "/identities/" + a.identity, `{"first_name":"x"}`},
		{http.MethodDelete, "/identities/" + a.identity, ""},
		{http.MethodGet, "/identities/" + a.identity + "/detokenize/FirstName", ""},
		{http.MethodPost, "/identities/" + a.identity + "/tokenize", `{"fields":["FirstName"]}`},
		{http.MethodPost, "/accounts", `{"bank_name":"b","number":"1","ledger_id":"` + a.ledger + `","identity_id":"` + a.identity + `","currency":"BRL"}`},
		{http.MethodPost, "/balance-monitors", `{"balance_id":"` + a.balance + `","condition":{"field":"balance","operator":">","value":1,"precision":100}}`},
		{http.MethodPost, "/" + a.ledger + "/metadata", `{"meta_data":{"x":"y"}}`},
		{http.MethodPost, "/" + a.balance + "/metadata", `{"meta_data":{"x":"y"}}`},
		{http.MethodPost, "/" + a.identity + "/metadata", `{"meta_data":{"x":"y"}}`},
		{http.MethodPost, "/" + a.transaction + "/metadata", `{"meta_data":{"x":"y"}}`},
		{http.MethodGet, "/transactions/" + a.transaction, ""},
		{http.MethodGet, "/transactions/" + a.transaction + "/lineage", ""},
		{http.MethodGet, "/balances/indicator/@" + a.owner + ":" + a.named[1:] + "/currency/BRL", ""},
		{http.MethodPost, "/refund-transaction/" + a.transaction, `{"skip_queue":true}`},
		{http.MethodPut, "/transactions/inflight/" + a.transaction, `{"status":"void","skip_queue":true}`},
		{http.MethodPost, "/transactions", pay(a.balance, operator.balance)},
		{http.MethodPost, "/transactions", pay(operator.balance, a.balance)},
		{http.MethodPost, "/transactions", pay("@"+a.owner+":caixa", a.balance)},
		{http.MethodPost, "/transactions/bulk", `{"transactions":[` + pay(operator.balance, operator.named) + "," + pay(a.balance, "@op-x") + `]}`},
		{http.MethodPost, "/transactions/bulk", `{"transactions":[` + pay("@"+a.owner+":caixa", operator.balance) + `]}`},
	} {
		rec := w.do(c.method, c.path, isolationMasterKey, c.body, "", nil)
		assert.Equal(t, http.StatusNotFound, rec.Code, "%s %s: %s", c.method, c.path, rec.Body.String())
	}
	for _, path := range []string{"/ledgers", "/balances", "/identities", "/transactions"} {
		body := w.do(http.MethodGet, path, isolationMasterKey, "", "", nil).Body.String()
		for _, marker := range []string{a.ledger, a.balance, a.identity, a.transaction} {
			assert.NotContains(t, body, marker, path)
		}
	}
	assert.Equal(t, before, w.snapshot(t, a))
}

func TestAccountLedgerLimit(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	key := w.issueKey(t, "acct_a")
	previous := ledgerLimits
	ledgerLimits = map[coremodel.Owned]int64{coremodel.OwnedLedger: 2, coremodel.OwnedBalance: 1, coremodel.OwnedIdentity: 1}
	t.Cleanup(func() { ledgerLimits = previous })

	create := func(key, path, body string) int { return w.do(http.MethodPost, path, key, body, "", nil).Code }
	first := w.do(http.MethodPost, "/ledgers", key, `{"name":"caixa"}`, "", nil)
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())
	balance := `{"ledger_id":"` + stringField(t, first.Body.Bytes(), "ledger_id") + `","currency":"BRL"}`
	assert.Equal(t, http.StatusCreated, create(key, "/ledgers", `{"name":"banco"}`))
	assertErrorCode(t, w.do(http.MethodPost, "/ledgers", key, `{"name":"outro"}`, "", nil), http.StatusUnprocessableEntity, apierror.ErrLgrAccountLimit)
	assert.Equal(t, http.StatusCreated, create(key, "/balances", balance))
	assertErrorCode(t, w.do(http.MethodPost, "/balances", key, balance, "", nil), http.StatusUnprocessableEntity, apierror.ErrLgrAccountLimit)
	assert.Equal(t, http.StatusCreated, create(key, "/identities", `{"first_name":"Ana"}`))
	assertErrorCode(t, w.do(http.MethodPost, "/identities", key, `{"first_name":"Bia"}`, "", nil), http.StatusUnprocessableEntity, apierror.ErrLgrAccountLimit)

	for range 4 {
		assert.Equal(t, http.StatusCreated, create(isolationMasterKey, "/ledgers", `{"name":"x"}`), "the operator has no limit")
	}
}

// TestRevealingAnIdentityNeedsAnOperatorKey: the operator's owner reads identities in the
// console, and that is not permission to undo a token.
func TestRevealingAnIdentityNeedsAnOperatorKey(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "dona@tract.com", consoleauth.RoleOwner)
	rec := w.do(http.MethodPost, "/identities", isolationMasterKey, `{"first_name":"Ana"}`, "", nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	id := stringField(t, rec.Body.Bytes(), "identity_id")

	assert.Equal(t, http.StatusOK, b.do(http.MethodGet, "/identities/"+id, "").Code)
	assertErrorCode(t, b.do(http.MethodGet, "/identities/"+id+"/detokenize/FirstName", ""), http.StatusForbidden, apierror.ErrAuthInsufficientPermissions)
	assertErrorCode(t, b.do(http.MethodPost, "/identities/"+id+"/detokenize", `{}`), http.StatusForbidden, apierror.ErrAuthInsufficientPermissions)

	finance := w.signIn(t, reconciliation.DefaultOwner, "financeiro@tract.com", consoleauth.RoleFinance)
	assert.Equal(t, http.StatusForbidden, finance.do(http.MethodGet, "/identities/"+id, "").Code)
}
