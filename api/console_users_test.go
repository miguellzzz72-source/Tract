package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConsoleUsersBelongToTheOwner(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	ana := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	newUser := `{"email":"caio@empresa.com","name":"Caio","role":"finance","password":"` + consolePassword + `"}`

	rec := ana.do(http.MethodPost, "/console/users", newUser)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "password")
	caio := stringField(t, rec.Body.Bytes(), "user_id")
	assertErrorCode(t, ana.do(http.MethodPost, "/console/users", newUser), http.StatusConflict, apierror.ErrConEmailTaken)
	assertErrorCode(t, ana.do(http.MethodPost, "/console/users", `{"email":"x@empresa.com","role":"admin","password":"`+consolePassword+`"}`),
		http.StatusBadRequest, apierror.ErrGenValidation)
	// The account is the caller's. It cannot be asked for.
	rec = ana.do(http.MethodPost, "/console/users", `{"email":"y@empresa.com","role":"owner","owner_id":"acct_x","password":"`+consolePassword+`"}`)
	require.Equal(t, http.StatusCreated, rec.Code)
	assert.Contains(t, rec.Body.String(), `"owner_id":"default"`)

	var users []map[string]any
	require.NoError(t, json.Unmarshal(ana.do(http.MethodGet, "/console/users", "").Body.Bytes(), &users))
	assert.Len(t, users, 3)

	for _, role := range []consoleauth.Role{consoleauth.RoleFinance, consoleauth.RoleViewer} {
		b := w.signIn(t, reconciliation.DefaultOwner, string(role)+"@empresa.com", role)
		assert.Equal(t, http.StatusForbidden, b.do(http.MethodGet, "/console/users", "").Code)
		assert.Equal(t, http.StatusForbidden, b.do(http.MethodPost, "/console/users", newUser).Code)
		assert.Equal(t, http.StatusForbidden, b.do(http.MethodPut, "/console/users/"+caio, `{"role":"owner"}`).Code)
	}

	// No API key manages people: a leaked one could otherwise make itself an owner.
	key, err := w.keys.CreateAPIKey(t.Context(), "k", "default", []string{"*:*"}, time.Now().Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, w.do(http.MethodGet, "/console/users", key.Key, "", "", nil).Code)
	assert.Equal(t, http.StatusForbidden, w.do(http.MethodPost, "/console/users", key.Key, newUser, "", nil).Code)
	assert.Equal(t, http.StatusOK, w.do(http.MethodGet, "/console/users", isolationMasterKey, "", "", nil).Code)
}

func TestConsoleUserUpdates(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	ana := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	bia := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleFinance)
	id := func(b *browser) string {
		var me struct {
			User struct {
				ID string `json:"user_id"`
			} `json:"user"`
		}
		require.NoError(t, json.Unmarshal(b.do(http.MethodGet, "/console/auth/me", "").Body.Bytes(), &me))
		return me.User.ID
	}
	anaID, biaID := id(ana), id(bia)

	assertErrorCode(t, ana.do(http.MethodPut, "/console/users/"+anaID, `{"disabled":true}`), http.StatusConflict, apierror.ErrConLastOwner)
	assertErrorCode(t, ana.do(http.MethodPut, "/console/users/"+anaID, `{"role":"viewer"}`), http.StatusConflict, apierror.ErrConLastOwner)
	// Changing one's own password asks for the current one; this route does not.
	assertErrorCode(t, ana.do(http.MethodPut, "/console/users/"+anaID, `{"password":"outra senha bem longa"}`), http.StatusBadRequest, apierror.ErrGenValidation)
	assertErrorCode(t, ana.do(http.MethodPut, "/console/users/usr_x", `{"name":"x"}`), http.StatusNotFound, apierror.ErrConUserNotFound)
	assertErrorCode(t, ana.do(http.MethodPut, "/console/users/"+biaID, `{}`), http.StatusBadRequest, apierror.ErrGenValidation)

	require.Equal(t, http.StatusOK, ana.do(http.MethodPut, "/console/users/"+biaID, `{"role":"viewer"}`).Code)
	assert.Equal(t, http.StatusForbidden, bia.do(http.MethodPost, "/reconciliation/sources", sourceBody("x")).Code, "at once, without a new login")
	require.Equal(t, http.StatusOK, ana.do(http.MethodPut, "/console/users/"+biaID, `{"disabled":true}`).Code)
	assert.Equal(t, http.StatusUnauthorized, bia.do(http.MethodGet, "/reconciliation/sources", "").Code)

	// The master key is how a locked-out owner gets back in.
	rec := w.do(http.MethodPut, "/console/users/"+anaID, isolationMasterKey, `{"password":"outra senha bem longa"}`, "", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusUnauthorized, ana.do(http.MethodGet, "/console/auth/me", "").Code)
	assert.Equal(t, http.StatusOK, ana.do(http.MethodPost, "/console/auth/login", credentials("ana@empresa.com", "outra senha bem longa")).Code)
}

func TestConsoleLogoutAndPassword(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleViewer)
	phone := &browser{w: w, address: "10.9.9.9"}
	login := func(password string) {
		t.Helper()
		phone.adopt(t, phone.do(http.MethodPost, "/console/auth/login", credentials("ana@empresa.com", password)))
	}
	login(consolePassword)

	const path, next = "/console/auth/password", "outra senha bem longa"
	assertErrorCode(t, b.do(http.MethodPost, path, `{"current_password":"senha errada de teste","new_password":"`+next+`"}`),
		http.StatusForbidden, apierror.ErrConWrongPassword)
	assertErrorCode(t, b.do(http.MethodPost, path, `{"current_password":"`+consolePassword+`","new_password":"curta"}`),
		http.StatusBadRequest, apierror.ErrConPasswordInvalid)
	rec := b.do(http.MethodPost, path, `{"current_password":"`+consolePassword+`","new_password":"`+next+`"}`)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Negative(t, sessionCookie(t, rec).MaxAge)
	assert.Equal(t, http.StatusUnauthorized, b.do(http.MethodGet, "/console/auth/me", "").Code)
	assert.Equal(t, http.StatusUnauthorized, phone.do(http.MethodGet, "/console/auth/me", "").Code)

	login(next)
	rec = phone.do(http.MethodPost, "/console/auth/logout", "")
	require.Equal(t, http.StatusNoContent, rec.Code)
	gone := sessionCookie(t, rec)
	assert.Negative(t, gone.MaxAge)
	assert.Empty(t, gone.Value)
	assert.Equal(t, http.StatusUnauthorized, phone.do(http.MethodGet, "/reconciliation/sources", "").Code)
}

// TestConsolePasswordGuessesAreLimited: a stolen session is not a place to guess the
// password without limit.
func TestConsolePasswordGuessesAreLimited(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	last := 0
	for range loginBurst + 1 {
		last = b.do(http.MethodPost, "/console/auth/password", `{"current_password":"senha errada de teste","new_password":"outra senha bem longa"}`).Code
	}
	assert.Equal(t, http.StatusTooManyRequests, last)
}

// TestEveryRouteIsolatesAccountSessions repeats the isolation proof with account B
// signed in to the console instead of using its key.
func TestEveryRouteIsolatesAccountSessions(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	testEveryRouteIsolatesAccounts(t, w, func(b *tenant) {
		session := w.signIn(t, b.owner, "dono@conta-b.com", consoleauth.RoleOwner)
		w.sessions = map[string]*browser{"session of b": session}
		b.key = "session of b"
	})

	// Its users are its own too.
	a := w.signIn(t, "acct_a", "dono@conta-a.com", consoleauth.RoleOwner)
	op := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	listing := a.do(http.MethodGet, "/console/users", "").Body.String()
	assert.Contains(t, listing, "dono@conta-a.com")
	assert.NotContains(t, listing, "dono@conta-b.com")
	assert.NotContains(t, listing, "ana@empresa.com")
	assert.NotContains(t, op.do(http.MethodGet, "/console/users", "").Body.String(), "conta-a")

	users, err := w.console.Users(t.Context(), reconciliation.DefaultOwner)
	require.NoError(t, err)
	rec := a.do(http.MethodPut, "/console/users/"+users[0].ID, `{"role":"viewer"}`)
	assertErrorCode(t, rec, http.StatusNotFound, apierror.ErrConUserNotFound)
	assert.Contains(t, a.do(http.MethodGet, "/console/auth/me", "").Body.String(), `"candidate_source":"erp"`)
}

// TestConsoleBillsTheOperatorAccount: billing.default_owner may rename the account the
// master key bills to. People of the same deployment bill to it as well.
func TestConsoleBillsTheOperatorAccount(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	assert.Contains(t, b.do(http.MethodGet, "/billing/usage", "").Body.String(), `"account_id":"operator_`)
}
