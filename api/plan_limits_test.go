package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pullingSource = `{"name":"psp","kind":"http","currency":"BRL","precision":100,"active":true,
	"config":{"url":"https://api.example.com/x","allowed_hosts":["api.example.com"]}}`

// TestPlanLimits: a plan is worth what the server holds back without it, and what somebody
// already has stays when it ends.
func TestPlanLimits(t *testing.T) {
	now := time.Now()
	events := &audit.MemoryStore{}
	w := newIsolationWorld(t, nil, false)
	plans := billing.NewService(billing.NewMemoryStore(), billing.Config{Now: func() time.Time { return now }})
	// Billing before the console: the order must not matter.
	w.router = NewAPI(w.core).WithBilling(plans).WithConsole(w.console).WithReconciliation(w.stores).WithAudit(events).Router()
	owner := w.signIn(t, "acct_a", "dona@loja.com", consoleauth.RoleOwner)
	operator := w.signIn(t, reconciliation.DefaultOwner, "eu@tract.com", consoleauth.RoleOwner)
	person := func(b *browser, email string) int {
		return b.do(http.MethodPost, "/console/users", `{"email":"`+email+`","name":"N","role":"viewer","password":"uma senha secreta"}`).Code
	}
	connect := func(b *browser) int { return b.do(http.MethodPost, "/reconciliation/sources", pullingSource).Code }
	const sso = `{"issuer":"https://login.example.com","client_id":"x","client_secret":"y","domain":"loja.com"}`

	// Free: two people, one connection, no company login.
	require.Equal(t, http.StatusCreated, person(owner, "b@loja.com"))
	assertErrorCode(t, owner.do(http.MethodPost, "/console/users", `{"email":"c@loja.com","name":"N","role":"viewer","password":"uma senha secreta"}`),
		http.StatusPaymentRequired, apierror.ErrBillPlanLimit)
	require.Equal(t, http.StatusCreated, connect(owner))
	assertErrorCode(t, owner.do(http.MethodPost, "/reconciliation/sources", pullingSource), http.StatusPaymentRequired, apierror.ErrBillPlanLimit)
	assertErrorCode(t, owner.do(http.MethodPost, "/reconciliation/connect/stripe", `{"token":"sk"}`), http.StatusPaymentRequired, apierror.ErrBillPlanLimit)
	assertErrorCode(t, owner.do(http.MethodPut, "/console/sso", sso), http.StatusPaymentRequired, apierror.ErrBillPlanLimit)
	// Files are not connections, and one cannot be turned into another by editing it.
	rec := owner.do(http.MethodPost, "/reconciliation/sources", sourceBody("banco"))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	file := stringField(t, rec.Body.Bytes(), "source_id")
	assertErrorCode(t, owner.do(http.MethodPut, "/reconciliation/sources/"+file, pullingSource), http.StatusPaymentRequired, apierror.ErrBillPlanLimit)

	_, _, err := plans.StartTrial(t.Context(), "acct_a")
	require.NoError(t, err)
	for _, email := range []string{"c@loja.com", "d@loja.com", "e@loja.com"} {
		require.Equal(t, http.StatusCreated, person(owner, email))
	}
	require.Equal(t, http.StatusCreated, connect(owner))
	require.Equal(t, http.StatusCreated, connect(owner))
	assert.NotEqual(t, http.StatusPaymentRequired, owner.do(http.MethodPut, "/console/sso", sso).Code)

	// The trial ends. Nobody loses their access, and nobody else comes in.
	now = now.AddDate(0, 0, 20)
	assert.Equal(t, http.StatusPaymentRequired, person(owner, "f@loja.com"))
	assert.Equal(t, http.StatusPaymentRequired, connect(owner))
	people, err := w.console.Users(t.Context(), "acct_a")
	require.NoError(t, err)
	assert.Len(t, people, 5)
	last := "/console/users/" + people[len(people)-1].ID
	require.Equal(t, http.StatusOK, owner.do(http.MethodPut, last, `{"disabled":false}`).Code, "who is active already takes no new place")
	require.Equal(t, http.StatusOK, owner.do(http.MethodPut, last, `{"disabled":true}`).Code)
	assertErrorCode(t, owner.do(http.MethodPut, last, `{"disabled":false}`), http.StatusPaymentRequired, apierror.ErrBillPlanLimit)

	// The free plan shows the last 30 days. The rest is kept.
	assert.NotEmpty(t, activityOf(t, owner, "").Events)
	now = now.AddDate(0, 0, 40)
	assert.Empty(t, activityOf(t, owner, "?from=2020-01-01T00:00:00Z").Events)

	for _, email := range []string{"g@tract.com", "h@tract.com", "i@tract.com"} {
		assert.Equal(t, http.StatusCreated, person(operator, email), "the operator has no plan")
	}
	assert.Equal(t, http.StatusCreated, connect(operator))
	assert.Equal(t, http.StatusCreated, connect(operator))
	assert.NotEmpty(t, activityOf(t, operator, "").Events)
}

func TestBillingProfile(t *testing.T) {
	events := &audit.MemoryStore{}
	w := auditedWorld(t, events)
	owner := w.signIn(t, "acct_a", "dona@loja.com", consoleauth.RoleOwner)
	finance := w.signIn(t, "acct_a", "leo@loja.com", consoleauth.RoleFinance)
	const body = `{"company":"Loja Azul","country":"BR","tax_id":"529.982.247-25","phone":"81 99999-0000","customers":"1-100"}`

	assert.Contains(t, owner.do(http.MethodGet, "/billing/profile", "").Body.String(), `"complete":false`)
	assert.Equal(t, http.StatusForbidden, finance.do(http.MethodPut, "/billing/profile", body).Code)
	assertErrorCode(t, owner.do(http.MethodPut, "/billing/profile", `{"company":"Loja","country":"BR","tax_id":"1","phone":"81999990000"}`),
		http.StatusBadRequest, apierror.ErrBillInvalidRequest)
	rec := owner.do(http.MethodPut, "/billing/profile", body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"complete":true`)
	assert.Contains(t, finance.do(http.MethodGet, "/billing/profile", "").Body.String(), `"tax_id":"52998224725"`)

	raw := owner.do(http.MethodGet, "/console/activity", "").Body.String()
	assert.Contains(t, raw, "billing.company_changed")
	assert.NotContains(t, raw, "52998224725")
	assert.NotContains(t, raw, "99999")
}
