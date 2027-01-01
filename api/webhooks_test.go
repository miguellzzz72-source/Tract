package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/internal/webhooks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// webhookRouteCases attacks where somebody else hears about their account.
func webhookRouteCases() map[string]routeCase {
	webhook := func(v *tenant) string { return v.webhook }
	// Somebody else's delivery, behind their webhook and behind one's own.
	delivery := func(suffix string) routeCase {
		return func(_ *isolationWorld, v, b *tenant) []attempt {
			return []attempt{
				{path: "/webhooks/" + v.webhook + "/deliveries/" + v.delivery + suffix, want: http.StatusNotFound, foreign: v.webhook},
				{path: "/webhooks/" + b.webhook + "/deliveries/" + v.delivery + suffix, want: http.StatusNotFound, foreign: v.delivery},
			}
		}
	}
	return map[string]routeCase{
		"GET /webhooks": func(_ *isolationWorld, _, b *tenant) []attempt {
			return []attempt{{path: "/webhooks", want: http.StatusOK, contains: []string{b.webhook}}}
		},
		"POST /webhooks": func(_ *isolationWorld, v, _ *tenant) []attempt {
			// An id or an owner in the body is not an upsert.
			return []attempt{{path: "/webhooks", want: http.StatusCreated,
				body: `{"webhook_id":"` + v.webhook + `","owner_id":"` + v.owner + `","url":"https://b.example.com/x","events":["source.failed"]}`}}
		},
		"GET /webhooks/:id":                              byID("/webhooks/:id", "", webhook),
		"PUT /webhooks/:id":                              byID("/webhooks/:id", `{"active":false}`, webhook),
		"DELETE /webhooks/:id":                           byID("/webhooks/:id", "", webhook),
		"POST /webhooks/:id/secret":                      byID("/webhooks/:id/secret", "", webhook),
		"POST /webhooks/:id/test":                        byID("/webhooks/:id/test", "", webhook),
		"GET /webhooks/:id/deliveries":                   byID("/webhooks/:id/deliveries", "", webhook),
		"GET /webhooks/:id/deliveries/:delivery":         delivery(""),
		"POST /webhooks/:id/deliveries/:delivery/resend": delivery("/resend"),
	}
}

func TestWebhooksOfAnAccount(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.router = NewAPI(w.core).WithReconciliation(w.stores).WithReconciliationLedger(w.ledger).WithConsole(w.console).WithWebhooks(w.webhooks).
		WithAudit(&audit.MemoryStore{}).Router()
	ana := w.signIn(t, "acct_loja", "ana@loja.com", consoleauth.RoleOwner)
	leo := w.signIn(t, "acct_loja", "leo@loja.com", consoleauth.RoleFinance)

	rec := ana.do(http.MethodPost, "/webhooks", `{"url":"https://erp.loja.com/tract","events":["reconciliation.completed","source.failed"]}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	id, secret := stringField(t, rec.Body.Bytes(), "webhook_id"), stringField(t, rec.Body.Bytes(), "secret")
	assert.True(t, strings.HasPrefix(secret, "whsec_"))
	for _, path := range []string{"/webhooks", "/webhooks/" + id} {
		assert.NotContains(t, ana.do(http.MethodGet, path, "").Body.String(), secret, "it is shown once")
		assert.Equal(t, http.StatusForbidden, leo.do(http.MethodGet, path, "").Code, "only owners")
	}
	for _, body := range []string{`{"url":"http://erp.loja.com","events":["source.failed"]}`, `{"url":"https://10.0.0.1/x","events":["source.failed"]}`,
		`{"url":"https://erp.loja.com","events":["nothing"]}`, `{"url":"https://erp.loja.com"}`} {
		assertErrorCode(t, ana.do(http.MethodPost, "/webhooks", body), http.StatusBadRequest, apierror.ErrGenValidation)
	}

	// A reconciliation with something open is told with what somebody needs to know.
	call := func(method, path, body string) []byte {
		t.Helper()
		rec := ana.do(method, path, body)
		require.Less(t, rec.Code, 300, rec.Body.String())
		return rec.Body.Bytes()
	}
	src := stringField(t, call(http.MethodPost, "/reconciliation/sources", sourceBody("Banco")), "source_id")
	ingest := stringField(t, call(http.MethodPost, "/reconciliation/sources/"+src+"/records",
		`[{"external_id":"T1","amount":"77.00","date":"2026-12-05","occurred_at":"2026-12-05T00:00:00Z","reference":"P1","description":"Pix"}]`), "ingest_id")
	run := stringField(t, call(http.MethodPost, "/reconciliation/sources/"+src+"/match", `{"ingest_id":"`+ingest+`"}`), "run_id")
	var list struct {
		Deliveries []webhooks.Delivery
		More       bool
	}
	require.NoError(t, json.Unmarshal(call(http.MethodGet, "/webhooks/"+id+"/deliveries", ""), &list))
	require.Len(t, list.Deliveries, 1)
	assert.Equal(t, "pending", list.Deliveries[0].Status)
	var one struct{ Payload struct{ Data map[string]any } }
	require.NoError(t, json.Unmarshal(call(http.MethodGet, "/webhooks/"+id+"/deliveries/"+list.Deliveries[0].ID, ""), &one))
	data := one.Payload.Data
	assert.Equal(t, run, data["run_id"])
	assert.Equal(t, "Banco", data["source_name"])
	assert.Equal(t, "2026-12-05", data["period_start"])
	assert.EqualValues(t, 1, data["open_cases"])
	assert.Equal(t, "77.00", data["open_money"].([]any)[0].(map[string]any)["amount"])

	call(http.MethodPost, "/webhooks/"+id+"/test", "")
	assert.Len(t, w.told.jobs, 2)
	call(http.MethodPut, "/webhooks/"+id, `{"active":false}`)
	assertErrorCode(t, ana.do(http.MethodPost, "/webhooks/"+id+"/test", ""), http.StatusBadRequest, apierror.ErrGenValidation)
	renewed := stringField(t, call(http.MethodPost, "/webhooks/"+id+"/secret", ""), "secret")
	assert.Equal(t, http.StatusNoContent, ana.do(http.MethodDelete, "/webhooks/"+id, "").Code)
	log := string(call(http.MethodGet, "/console/activity?kind=webhook", ""))
	for _, action := range []string{"webhook.created", "webhook.changed", "webhook.secret_renewed", "webhook.removed"} {
		assert.Contains(t, log, action)
	}
	assert.NotContains(t, log, secret)
	assert.NotContains(t, log, renewed)
}

func TestAnAccountSendsSoManyAtOnce(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	key := w.issueKey(t, "acct_loja")
	body := `{"transactions":[` + strings.TrimSuffix(strings.Repeat(
		`{"source":"@a","destination":"@b","reference":"r","description":"d","amount":1,"precision":100,"currency":"BRL"},`, maxAccountBatch+1), ",") + `]}`
	assertErrorCode(t, w.do(http.MethodPost, "/transactions/bulk", key, body, "", nil), http.StatusBadRequest, apierror.ErrTxnBulkLimitExceeded)
}
