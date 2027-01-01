package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLinesOverThePlanArePaidByPix goes from using more than the plan to paying for it, and
// through what happens to whoever does not.
func TestLinesOverThePlanArePaidByPix(t *testing.T) {
	now := time.Date(2027, 2, 1, 15, 0, 0, 0, time.UTC)
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{Now: func() time.Time { return now },
		Pix: &billing.PixReceiver{Key: "chave@exemplo.com", Name: "Joao", City: "Recife"}})
	w := newIsolationWorld(t, nil, false)
	w.router = NewAPI(w.core).WithReconciliation(w.stores).WithReconciliationLedger(w.ledger).WithConsole(w.console).WithBilling(svc).Router()
	customer := w.signIn(t, "acct_a", "dona@loja.com", consoleauth.RoleOwner)
	operator := w.signIn(t, reconciliation.DefaultOwner, "eu@tract.com", consoleauth.RoleOwner)

	type invoice struct {
		ID      string `json:"charge_id"`
		Kind    string `json:"kind"`
		Cents   int64  `json:"amount_cents"`
		Lines   int64  `json:"lines"`
		PixCode string `json:"pix_code"`
	}
	invoices := func() []invoice {
		t.Helper()
		var billed struct{ Invoices []invoice }
		rec := customer.do(http.MethodGet, "/billing/invoices", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &billed))
		return billed.Invoices
	}
	require.Equal(t, http.StatusCreated, customer.do(http.MethodPost, "/billing/checkout",
		`{"plan_id":"starter","interval":"yearly","payer":{"name":"Loja","email":"f@loja.com"}}`).Code)
	settle := func(id string) {
		t.Helper()
		rec := operator.do(http.MethodPut, "/billing/receipts/"+id, `{"status":"paid"}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}
	settle(invoices()[0].ID)
	use := func(lines int64) {
		t.Helper()
		_, err := svc.RecordUsage(t.Context(), "acct_a", lines)
		require.NoError(t, err)
	}
	use(6_240)

	now = now.AddDate(0, 1, 0)
	all := invoices()
	require.Len(t, all, 2)
	extra := all[1]
	assert.Equal(t, invoice{ID: extra.ID, Kind: "lines", Cents: 6_200, Lines: 1_240, PixCode: extra.PixCode}, extra)
	assert.Contains(t, extra.PixCode, "540562.00")
	assert.Contains(t, operator.do(http.MethodGet, "/billing/receipts", "").Body.String(), extra.ID)

	source := `{"name":"Extrato","kind":"file","currency":"BRL","precision":100}`
	rec := customer.do(http.MethodPost, "/reconciliation/sources", source)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	src := stringField(t, rec.Body.Bytes(), "source_id")
	match := func() int {
		t.Helper()
		rec := customer.do(http.MethodPost, "/reconciliation/sources/"+src+"/match", `{}`)
		if rec.Code == http.StatusPaymentRequired {
			assertErrorCode(t, rec, http.StatusPaymentRequired, apierror.ErrBillQuotaExceeded)
			assert.Contains(t, rec.Body.String(), "lines unpaid")
		}
		return rec.Code
	}
	use(5_000)
	assert.NotEqual(t, http.StatusPaymentRequired, match())
	now = now.AddDate(0, 0, 25)
	assert.Equal(t, http.StatusPaymentRequired, match(), "late, and over the limit")
	settle(extra.ID)
	assert.NotEqual(t, http.StatusPaymentRequired, match())
	assert.Contains(t, customer.do(http.MethodGet, "/billing/subscription", "").Body.String(), `"status":"active"`)
}
