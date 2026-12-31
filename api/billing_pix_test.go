package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPixPaymentIsConfirmedByTheOperator goes from choosing a plan to having it, and makes
// sure that no customer can do the operator's part.
func TestPixPaymentIsConfirmedByTheOperator(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.router = NewAPI(w.core).WithConsole(w.console).WithBilling(billing.NewService(billing.NewMemoryStore(), billing.Config{
		Pix: &billing.PixReceiver{Key: "chave@exemplo.com", Name: "Joao", City: "Recife"}})).Router()
	customer := w.signIn(t, "acct_a", "dona@loja.com", consoleauth.RoleOwner)
	other := w.signIn(t, "acct_b", "dono@outra.com", consoleauth.RoleOwner)
	operator := w.signIn(t, reconciliation.DefaultOwner, "eu@tract.com", consoleauth.RoleOwner)
	reader := w.signIn(t, "acct_a", "leo@loja.com", consoleauth.RoleFinance)

	const checkout = `{"plan_id":"starter","interval":"monthly","payer":{"name":"Loja","email":"f@loja.com"}}`
	assert.Equal(t, http.StatusForbidden, reader.do(http.MethodPost, "/billing/checkout", checkout).Code)
	rec := customer.do(http.MethodPost, "/billing/checkout", checkout)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var billed struct {
		Invoices []struct {
			ID      string             `json:"charge_id"`
			PixCode string             `json:"pix_code"`
			QR      struct{ Size int } `json:"qr"`
		} `json:"invoices"`
	}
	require.NoError(t, json.Unmarshal(customer.do(http.MethodGet, "/billing/invoices", "").Body.Bytes(), &billed))
	require.Len(t, billed.Invoices, 1)
	charge := billed.Invoices[0]
	assert.Contains(t, charge.PixCode, "5406497.00")
	assert.Contains(t, charge.PixCode, charge.ID)
	assert.Positive(t, charge.QR.Size)
	assert.Contains(t, other.do(http.MethodGet, "/billing/invoices", "").Body.String(), `"recurrence":null`)

	claim, settle := "/billing/invoices/"+charge.ID+"/claim", "/billing/receipts/"+charge.ID
	assertErrorCode(t, other.do(http.MethodPost, claim, ""), http.StatusNotFound, apierror.ErrBillNoCharge)
	assert.Equal(t, http.StatusForbidden, reader.do(http.MethodPost, claim, "").Code)
	assert.Equal(t, http.StatusNoContent, customer.do(http.MethodPost, claim, "").Code)
	assert.Contains(t, customer.do(http.MethodGet, "/billing/subscription", "").Body.String(), `"confirms_payments":false`)

	// Confirming one's own payment is a free plan.
	for _, b := range []*browser{customer, other} {
		assertErrorCode(t, b.do(http.MethodPut, settle, `{"status":"paid"}`), http.StatusForbidden, apierror.ErrAuthInsufficientPermissions)
		assertErrorCode(t, b.do(http.MethodGet, "/billing/receipts", ""), http.StatusForbidden, apierror.ErrAuthInsufficientPermissions)
	}
	assert.Contains(t, customer.do(http.MethodGet, "/billing/subscription", "").Body.String(), `"plan_id":"free"`)

	assert.Contains(t, operator.do(http.MethodGet, "/billing/subscription", "").Body.String(), `"confirms_payments":true`)
	assert.Contains(t, operator.do(http.MethodGet, "/billing/receipts", "").Body.String(), charge.ID)
	assertErrorCode(t, operator.do(http.MethodPut, settle, `{"status":"grátis"}`), http.StatusBadRequest, apierror.ErrBillInvalidRequest)
	rec = operator.do(http.MethodPut, settle, `{"status":"paid"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, customer.do(http.MethodGet, "/billing/subscription", "").Body.String(), `"status":"active"`)
	assert.Equal(t, http.StatusOK, customer.do(http.MethodPost, "/billing/cancel", "").Code)
	assertErrorCode(t, customer.do(http.MethodPost, "/billing/cancel", ""), http.StatusNotFound, apierror.ErrBillNoRecurrence)
}
