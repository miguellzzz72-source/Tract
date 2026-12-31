package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const consoleSignup = "/console/auth/signup"

func signupBody(email, password string) string {
	return fmt.Sprintf(`{"email":%q,"name":"Bia","company":"Loja da Bia","password":%q}`, email, password)
}

// signupWorld is a deployment open to the public, with its operator already in.
func signupWorld(t *testing.T) *isolationWorld {
	t.Helper()
	w := newIsolationWorld(t, nil, true)
	w.signIn(t, reconciliation.DefaultOwner, "operador@tract.com", consoleauth.RoleOwner)
	return w
}

func TestConsoleSignupOpensAnAccountOfItsOwn(t *testing.T) {
	w := signupWorld(t)
	b := &browser{w: w, address: "10.7.0.1"}
	assert.JSONEq(t, `{"setup_required":false,"signup_enabled":true,"email_enabled":false,"sso_enabled":false}`, b.do(http.MethodGet, "/console/auth/status", "").Body.String())

	rec := b.do(http.MethodPost, consoleSignup, signupBody(" Bia@Loja.com", consolePassword))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "api_key", "a key nobody asked for is a key nobody watches")
	b.adopt(t, rec)

	var session struct {
		User       consoleauth.User `json:"user"`
		Deployment map[string]any   `json:"deployment"`
		Scopes     []string         `json:"scopes"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &session))
	assert.Equal(t, "bia@loja.com", session.User.Email)
	assert.Equal(t, consoleauth.RoleOwner, session.User.Role)
	assert.Regexp(t, `^acct_`, session.User.OwnerID)
	assert.Equal(t, "erp", session.Deployment["candidate_source"], "an account matches against the book it imports")

	var plan struct {
		Subscription billing.Subscription `json:"subscription"`
	}
	sub := b.do(http.MethodGet, "/billing/subscription", "")
	require.Equal(t, http.StatusOK, sub.Code, sub.Body.String())
	require.NoError(t, json.Unmarshal(sub.Body.Bytes(), &plan))
	assert.Equal(t, session.User.OwnerID, plan.Subscription.OwnerID)
	assert.Equal(t, billing.StatusTrialing, plan.Subscription.Status)

	// Signing in again works, and the account sees nobody but itself.
	again := &browser{w: w, address: "10.7.0.2"}
	assert.Equal(t, http.StatusOK, again.do(http.MethodPost, "/console/auth/login", credentials("bia@loja.com", consolePassword)).Code)
	people := b.do(http.MethodGet, "/console/users", "")
	assert.Contains(t, people.Body.String(), "bia@loja.com")
	assert.NotContains(t, people.Body.String(), "operador@tract.com")
	assert.Equal(t, http.StatusOK, b.do(http.MethodPost, "/reconciliation/sources",
		`{"name":"Extrato da Bia","kind":"file","currency":"BRL","precision":100}`).Code/100*100)
	assert.NotContains(t, w.do(http.MethodGet, "/reconciliation/sources", isolationMasterKey, "", "", nil).Body.String(), "Extrato da Bia")
}

func TestConsoleSignupRefusals(t *testing.T) {
	w := signupWorld(t)
	b := &browser{w: w, address: "10.7.1.1"}
	assertErrorCode(t, b.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", "curta")),
		http.StatusBadRequest, apierror.ErrConPasswordInvalid)
	assertErrorCode(t, b.do(http.MethodPost, consoleSignup, signupBody("sem-arroba", consolePassword)),
		http.StatusBadRequest, apierror.ErrBillInvalidRequest)
	assertErrorCode(t, b.do(http.MethodPost, consoleSignup, signupBody("operador@tract.com", consolePassword)),
		http.StatusConflict, apierror.ErrConEmailTaken)

	// A page of another site can post a form, but not JSON.
	form := b.request(http.MethodPost, consoleSignup, "email=x", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	assertErrorCode(t, form, http.StatusBadRequest, apierror.ErrGenMalformedRequest)

	// Nothing above left the email taken.
	other := &browser{w: w, address: "10.7.1.2"}
	assert.Equal(t, http.StatusCreated, other.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", consolePassword)).Code)
}

func TestConsoleSignupWaitsForTheOperator(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	b := &browser{w: w, address: "10.7.2.1"}
	assert.JSONEq(t, `{"setup_required":true,"signup_enabled":false,"email_enabled":false,"sso_enabled":false}`, b.do(http.MethodGet, "/console/auth/status", "").Body.String())
	assertErrorCode(t, b.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", consolePassword)),
		http.StatusServiceUnavailable, apierror.ErrBillUnavailable)
	first := b.request(http.MethodPost, "/console/auth/bootstrap", credentials("dono@tract.com", consolePassword), master())
	assert.Equal(t, http.StatusCreated, first.Code, "the visitor must not have taken the operator's place")
}

func TestConsoleSignupIsOffByDefault(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.signIn(t, reconciliation.DefaultOwner, "operador@tract.com", consoleauth.RoleOwner)
	b := &browser{w: w, address: "10.7.3.1"}
	assertErrorCode(t, b.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", consolePassword)),
		http.StatusServiceUnavailable, apierror.ErrBillUnavailable)
}

func TestConsoleSignupIsLimitedPerAddress(t *testing.T) {
	w := signupWorld(t)
	b := &browser{w: w, address: "10.7.4.1"}
	for i := range signupBurst {
		require.Equal(t, http.StatusCreated, b.do(http.MethodPost, consoleSignup, signupBody(fmt.Sprintf("p%d@loja.com", i), consolePassword)).Code)
	}
	assertErrorCode(t, b.do(http.MethodPost, consoleSignup, signupBody("mais@loja.com", consolePassword)),
		http.StatusTooManyRequests, apierror.ErrGenRateLimited)
	neighbour := &browser{w: w, address: "10.7.4.2"}
	assert.Equal(t, http.StatusCreated, neighbour.do(http.MethodPost, consoleSignup, signupBody("mais@loja.com", consolePassword)).Code)
}

// brokenAccounts is a billing store that cannot save an account.
type brokenAccounts struct {
	billing.Store
	err error
}

func (b brokenAccounts) CreateAccount(context.Context, *billing.Account) error { return b.err }

// An account that could not be saved must not keep the email.
func TestConsoleSignupUndoesHalfAnAccount(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		status int
		code   apierror.ErrorCode
	}{
		"the email has an API account": {billing.ErrEmailTaken, http.StatusConflict, apierror.ErrConEmailTaken},
		"the database failed":          {errors.New("connection reset"), http.StatusInternalServerError, apierror.ErrGenInternal},
	} {
		t.Run(name, func(t *testing.T) {
			w := newIsolationWorld(t, nil, false)
			w.signIn(t, reconciliation.DefaultOwner, "operador@tract.com", consoleauth.RoleOwner)
			w.router = NewAPI(w.core).WithReconciliation(w.stores).WithConsole(w.console).WithBilling(billing.NewService(
				brokenAccounts{Store: billing.NewMemoryStore(), err: tc.err}, billing.Config{SignupEnabled: true})).Router()
			b := &browser{w: w, address: "10.7.5.1"}
			assertErrorCode(t, b.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", consolePassword)), tc.status, tc.code)
			assertErrorCode(t, b.do(http.MethodPost, "/console/auth/login", credentials("bia@loja.com", consolePassword)),
				http.StatusUnauthorized, apierror.ErrAuthInvalidCredentials)
			_, err := w.console.CreateUser(t.Context(), "acct_x", consoleauth.NewUser{Email: "bia@loja.com", Role: consoleauth.RoleOwner, Password: consolePassword})
			assert.NoError(t, err, "the email must be free again")
		})
	}
}

// Whoever runs a deployment only for trying Tract has the console say so, before somebody
// signs up and after.
func TestPreviewDeploymentSaysSo(t *testing.T) {
	w := newIsolationWorld(t, nil, true, func(c *config.Configuration) { c.Console.Preview = true })
	w.signIn(t, reconciliation.DefaultOwner, "operador@tract.com", consoleauth.RoleOwner)
	b := &browser{w: w, address: "10.7.0.9"}
	assert.Contains(t, b.do(http.MethodGet, "/console/auth/status", "").Body.String(), `"preview":true`)

	rec := b.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", consolePassword))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"preview":true`)
}
