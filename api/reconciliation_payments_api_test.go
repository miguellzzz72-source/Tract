package api

import (
	"net/http"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type paymentAnswer struct {
	PaymentID string `json:"payment_id"`
	Provider  string `json:"provider"`
	Status    string `json:"status"`
	Method    string `json:"method"`
	Gross     string `json:"gross"`
	Fee       string `json:"fee"`
	Net       string `json:"net"`
	Book      string `json:"book"`
	Movements []struct {
		Movement string `json:"movement"`
		Amount   string `json:"amount"`
		Book     string `json:"book"`
		Entries  []struct {
			ExternalID string `json:"external_id"`
		} `json:"ledger_entries"`
	} `json:"movements"`
}

// TestPushedPaymentsAreListed: a system of the customer's own can say which payment each
// line is part of, and the list follows the run.
func TestPushedPaymentsAreListed(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	v := w.signUp(t, "a", "7331")
	do := func(method, path, body string, want int) []byte {
		t.Helper()
		rec := w.do(method, path, v.key, body, "", nil)
		require.Equal(t, want, rec.Code, rec.Body.String())
		return rec.Body.Bytes()
	}
	src := stringField(t, do(http.MethodPost, "/reconciliation/sources", `{"name":"psp","kind":"push","currency":"BRL","precision":100}`, http.StatusCreated), "source_id")
	do(http.MethodPost, "/reconciliation/ledger/entries",
		`{"currency":"BRL","precision":100,"entries":[{"external_id":"VENDA-77","amount":"150.00","occurred_at":"2026-01-05T00:00:00Z","reference":"PED-77"}]}`, http.StatusCreated)
	do(http.MethodPost, "/reconciliation/sources/"+src+"/records", `[
		{"external_id":"m1","amount":"150.00","date":"2026-01-05","reference":"PED-77","payment_id":"pg_1","movement":"payment","method":"pix"},
		{"external_id":"m2","amount":"-1.50","date":"2026-01-05","reference":"PED-77","payment_id":"pg_1","movement":"fee"},
		{"external_id":"m3","amount":"-20.00","date":"2026-01-06","payment_id":"pg_2","movement":"refund"},
		{"external_id":"m4","amount":"9.00","date":"2026-01-06"}]`, http.StatusCreated)
	do(http.MethodPost, "/reconciliation/sources/"+src+"/match", `{}`, http.StatusCreated)

	list := readJSON[[]paymentAnswer](t, do(http.MethodGet, "/reconciliation/payments?source_id="+src, "", http.StatusOK))
	require.Len(t, list, 2)
	assert.Equal(t, "refunded", list[0].Status)
	assert.Equal(t, "missing", list[0].Book)
	paid := list[1]
	assert.Equal(t, [7]string{"pg_1", "push", "paid", "pix", "150.00", "1.50", "148.50"},
		[7]string{paid.PaymentID, paid.Provider, paid.Status, paid.Method, paid.Gross, paid.Fee, paid.Net})
	assert.Equal(t, "recorded", paid.Book)
	require.Len(t, paid.Movements, 2)
	for _, m := range paid.Movements {
		if m.Movement == "payment" {
			require.Len(t, m.Entries, 1)
			assert.Equal(t, "VENDA-77", m.Entries[0].ExternalID)
		} else {
			assert.Equal(t, "missing", m.Book)
		}
	}

	assert.Len(t, readJSON[[]paymentAnswer](t, do(http.MethodGet, "/reconciliation/payments?search=ped-77", "", http.StatusOK)), 1)
	assert.Len(t, readJSON[[]paymentAnswer](t, do(http.MethodGet, "/reconciliation/payments?search=150,00", "", http.StatusOK)), 1)
	assert.Len(t, readJSON[[]paymentAnswer](t, do(http.MethodGet, "/reconciliation/payments?from=2026-01-05&to=2026-01-05&source_id="+src, "", http.StatusOK)), 1)
	assert.JSONEq(t, `[{"currency":"BRL","count":2,"gross":"150.00","fee":"1.50","refunded":"20.00","disputed":"0.00","other":"0.00","net":"128.50",
		"pending":"0.00","overdue":"0.00","receivable":"0.00"}]`,
		string(do(http.MethodGet, "/reconciliation/payments/summary?source_id="+src, "", http.StatusOK)))

	open := "/reconciliation/sources/" + src + "/open-payments"
	do(http.MethodPut, open, `[
		{"payment_id":"pg_1","status":"receivable","amount":"300.00","created_at":"2026-01-05","due_at":"2026-02-05"},
		{"payment_id":"pg_9","status":"overdue","amount":"40.00","reference":"PED-99","method":"boleto","created_at":"2026-01-02","due_at":"2026-01-04"}]`, http.StatusOK)
	late := readJSON[[]map[string]any](t, do(http.MethodGet, "/reconciliation/payments?status=overdue", "", http.StatusOK))
	require.Len(t, late, 1)
	assert.Equal(t, [4]any{"PED-99", "40.00", "0.00", "2026-01-04T00:00:00Z"}, [4]any{late[0]["reference"], late[0]["open"], late[0]["net"], late[0]["due_at"]})
	assert.Contains(t, string(do(http.MethodGet, "/reconciliation/payments/summary?source_id="+src, "", http.StatusOK)),
		`"net":"128.50","pending":"0.00","overdue":"40.00","receivable":"300.00"`)
	for _, bad := range []string{
		`[{"payment_id":"x","status":"paid","amount":"1.00","created_at":"2026-01-01"}]`, `[{"payment_id":"","status":"failed","amount":"1.00","created_at":"2026-01-01"}]`,
		`[{"payment_id":"x","status":"failed","amount":"-1.00","created_at":"2026-01-01"}]`, `[{"payment_id":"x","status":"failed","amount":"1.00"}]`,
	} {
		assertErrorCode(t, w.do(http.MethodPut, open, v.key, bad, "", nil), http.StatusBadRequest, apierror.ErrGenValidation)
	}
	do(http.MethodPut, open, `[]`, http.StatusOK)
	assert.JSONEq(t, `[]`, string(do(http.MethodGet, "/reconciliation/payments?status=overdue", "", http.StatusOK)), "a new picture replaces the last")

	for _, bad := range []string{"status=open", "from=05/01/2026", "to=x", "limit=0"} {
		assertErrorCode(t, w.do(http.MethodGet, "/reconciliation/payments?"+bad, v.key, "", "", nil), http.StatusBadRequest, apierror.ErrGenValidation)
	}
	// A kind Tract does not know is refused instead of being read as something else.
	refused := do(http.MethodPost, "/reconciliation/sources/"+src+"/records",
		`[{"external_id":"m5","amount":"1.00","date":"2026-01-07","payment_id":"pg_3","movement":"tarifa"},{"external_id":"m6","amount":"1.00","date":"2026-01-07"}]`, http.StatusCreated)
	assert.Contains(t, string(refused), `"rejected_count":1`)
}
