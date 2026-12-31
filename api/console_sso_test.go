package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/internal/consoleauth/ssotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

const ssoConsole = "https://app.tract.test/app/"

// newSSOWorld is an isolation world whose console knows its address and whose DNS has
// whatever record is asked for.
func newSSOWorld(t *testing.T) *isolationWorld {
	t.Helper()
	w := newIsolationWorld(t, nil, false)
	var record string
	svc, err := consoleauth.NewService(consoleauth.NewMemoryStore(), consoleauth.Config{HashCost: bcrypt.MinCost,
		SSO: consoleauth.SSOConfig{ConsoleURL: ssoConsole, AllowPrivate: true,
			LookupTXT: func(context.Context, string) ([]string, error) { return []string{record}, nil }}})
	require.NoError(t, err)
	w.console = svc
	w.router = NewAPI(w.core).WithConsole(svc).Router()
	w.dnsRecord = &record
	return w
}

func ssoBody(p *ssotest.IdP, required bool) string {
	return fmt.Sprintf(`{"issuer":%q,"client_id":%q,"client_secret":%q,"domain":"acme.com","default_role":"viewer","required":%t}`,
		p.URL, ssotest.ClientID, ssotest.ClientSecret, required)
}

// setUpSSO goes through the screens an owner goes through.
func setUpSSO(t *testing.T, w *isolationWorld, owner *browser) *ssotest.IdP {
	t.Helper()
	p := ssotest.New()
	t.Cleanup(p.Close)
	p.Redirect = stringField(t, owner.do(http.MethodGet, "/console/sso", "").Body.Bytes(), "return_url")
	rec := owner.do(http.MethodPut, "/console/sso", ssoBody(p, false))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), ssotest.ClientSecret)
	assertErrorCode(t, owner.do(http.MethodPost, "/console/sso/verify", ""), http.StatusConflict, apierror.ErrConDomainPending)
	var saved struct {
		Record struct{ Name, Value string } `json:"dns_record"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &saved))
	assert.Equal(t, "_tract.acme.com", saved.Record.Name)
	*w.dnsRecord = saved.Record.Value
	rec = owner.do(http.MethodPost, "/console/sso/verify", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"domain_verified_at"`)
	return p
}

// comeBack follows a sign-in to the provider and back, with the cookies of the browser
// that left. It returns the answer of this API.
func comeBack(t *testing.T, b *browser, begin *httptest.ResponseRecorder, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	require.Equal(t, http.StatusOK, begin.Code, begin.Body.String())
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(stringField(t, begin.Body.Bytes(), "url"))
	require.NoError(t, err)
	_ = res.Body.Close()
	back, err := url.Parse(res.Header.Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "app.tract.test", back.Host)
	header := map[string]string{"Content-Type": ""}
	for _, c := range cookies {
		header["Cookie"] = c.Name + "=" + c.Value
	}
	return b.request(http.MethodGet, back.RequestURI(), "", header)
}

func TestConsoleSSO(t *testing.T) {
	w := newSSOWorld(t)
	owner := w.signIn(t, "acct_acme", "dona@acme.com", consoleauth.RoleOwner)
	p := setUpSSO(t, w, owner)
	p.SignedIn(map[string]any{"sub": "ana-1", "email": "ana@acme.com", "email_verified": true, "name": "Ana"})

	visitor := &browser{w: w, address: "10.9.0.1"}
	assert.Contains(t, visitor.do(http.MethodGet, "/console/auth/status", "").Body.String(), `"sso_enabled":true`)
	begin := visitor.do(http.MethodPost, "/console/auth/sso", `{"email":"ana@acme.com"}`)
	require.Equal(t, http.StatusOK, begin.Code, begin.Body.String())
	left := begin.Result().Cookies()
	require.Len(t, left, 1)
	assert.Equal(t, "tract_sso", left[0].Name)
	assert.True(t, left[0].HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, left[0].SameSite)

	rec := comeBack(t, visitor, begin, left[0])
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	assert.Equal(t, ssoConsole, rec.Header().Get("Location"))
	assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	visitor.cookie = sessionCookie(t, rec).Value
	assert.Equal(t, http.SameSiteStrictMode, sessionCookie(t, rec).SameSite)
	me := visitor.do(http.MethodGet, "/console/auth/me", "")
	assert.Contains(t, me.Body.String(), `"owner_id":"acct_acme"`)
	assert.Contains(t, me.Body.String(), `"via_sso":true`)
	assert.Contains(t, me.Body.String(), `"sso_only":true`)

	// Somebody else's browser ends without a session, whoever it was started by.
	stranger := &browser{w: w, address: "10.9.0.2"}
	rec = comeBack(t, stranger, visitor.do(http.MethodPost, "/console/auth/sso", `{"email":"ana@acme.com"}`))
	assert.Equal(t, ssoConsole+"#/login-da-empresa/expirou", rec.Header().Get("Location"))
	for _, c := range rec.Result().Cookies() {
		assert.Empty(t, c.Value, c.Name)
	}

	// What the visitor sees never repeats what came in the address.
	rec = stranger.do(http.MethodGet, "/console/auth/sso/callback/x?state=%3Cscript%3E&error=%3Cscript%3E", "")
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, ssoConsole+"#/login-da-empresa/expirou", rec.Header().Get("Location"))

	assertErrorCode(t, stranger.do(http.MethodPost, "/console/auth/sso", `{"email":"x@nada.com"}`), http.StatusNotFound, apierror.ErrConSSONotFound)
	assertErrorCode(t, stranger.do(http.MethodPost, "/console/auth/sso", `{"email":"acme.com"}`), http.StatusBadRequest, apierror.ErrGenValidation)

	// The company makes it the only way in.
	leo := w.signIn(t, "acct_acme", "leo@acme.com", consoleauth.RoleFinance)
	rec = owner.do(http.MethodPut, "/console/sso", ssoBody(p, true))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assertErrorCode(t, leo.do(http.MethodGet, "/console/auth/me", ""), http.StatusUnauthorized, apierror.ErrAuthSessionExpired)
	assertErrorCode(t, stranger.do(http.MethodPost, "/console/auth/login", credentials("leo@acme.com", consolePassword)),
		http.StatusForbidden, apierror.ErrConSSORequired)

	// Unlinking and turning it off.
	id := visitor.userID(t)
	assertErrorCode(t, owner.do(http.MethodPut, "/console/users/"+id, `{"sso_linked":true}`), http.StatusBadRequest, apierror.ErrGenValidation)
	assert.Equal(t, http.StatusNoContent, owner.do(http.MethodPut, "/console/users/"+id, `{"sso_linked":false}`).Code)
	assert.Equal(t, http.StatusUnauthorized, visitor.do(http.MethodGet, "/console/auth/me", "").Code)
	assert.Equal(t, http.StatusNoContent, owner.do(http.MethodDelete, "/console/sso", "").Code)
	assert.Contains(t, owner.do(http.MethodGet, "/console/sso", "").Body.String(), `"connection":null`)
}

func TestConsoleSSOBelongsToOwners(t *testing.T) {
	w := newSSOWorld(t)
	owner := w.signIn(t, "acct_acme", "dona@acme.com", consoleauth.RoleOwner)
	p := setUpSSO(t, w, owner)
	other := w.signIn(t, "acct_outra", "dono@outra.com", consoleauth.RoleOwner)
	assert.Contains(t, other.do(http.MethodGet, "/console/sso", "").Body.String(), `"connection":null`)
	assertErrorCode(t, other.do(http.MethodDelete, "/console/sso", ""), http.StatusNotFound, apierror.ErrConSSONotFound)

	key, err := w.keys.CreateAPIKey(t.Context(), "k", "acct_acme", []string{"*:*"}, time.Now().Add(time.Hour))
	require.NoError(t, err)
	finance := w.signIn(t, "acct_acme", "leo@acme.com", consoleauth.RoleFinance)
	nobody := &browser{w: w}
	for _, route := range [][2]string{{http.MethodGet, "/console/sso"}, {http.MethodPut, "/console/sso"},
		{http.MethodDelete, "/console/sso"}, {http.MethodPost, "/console/sso/verify"}} {
		assert.Equal(t, http.StatusForbidden, finance.do(route[0], route[1], ssoBody(p, false)).Code, route)
		assert.Equal(t, http.StatusUnauthorized, nobody.do(route[0], route[1], ssoBody(p, false)).Code, route)
		assert.Equal(t, http.StatusForbidden, nobody.request(route[0], route[1], ssoBody(p, false),
			map[string]string{middleware.KeyHeader: key.Key}).Code, "%v with an API key", route)
		if route[0] != http.MethodGet {
			assert.Equal(t, http.StatusForbidden, owner.request(route[0], route[1], ssoBody(p, false),
				map[string]string{middleware.CSRFHeader: ""}).Code, "%v without the CSRF token", route)
		}
	}
}

func TestConsoleSSOLimitsAnAddress(t *testing.T) {
	w := newSSOWorld(t)
	b := &browser{w: w, address: "10.9.1.1"}
	for range ssoLimitAddress {
		require.Equal(t, http.StatusNotFound, b.do(http.MethodPost, "/console/auth/sso", `{"email":"x@nada.com"}`).Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, b.do(http.MethodPost, "/console/auth/sso", `{"email":"x@nada.com"}`).Code)
	b.address = "10.9.2.1"
	assert.Equal(t, http.StatusNotFound, b.do(http.MethodPost, "/console/auth/sso", `{"email":"x@nada.com"}`).Code)
}

func TestConsoleSSOWithoutAnAddress(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	owner := w.signIn(t, "acct_acme", "dona@acme.com", consoleauth.RoleOwner)
	assert.True(t, strings.Contains(owner.do(http.MethodGet, "/console/sso", "").Body.String(), `"return_url":""`))
	assertErrorCode(t, owner.do(http.MethodPut, "/console/sso", `{"issuer":"https://idp.acme.com","client_id":"x","client_secret":"y","domain":"acme.com"}`),
		http.StatusServiceUnavailable, apierror.ErrConSSOUnavailable)
	assertErrorCode(t, owner.do(http.MethodPost, "/console/auth/sso", `{"email":"ana@acme.com"}`), http.StatusNotFound, apierror.ErrConSSONotFound)
	assertErrorCode(t, owner.do(http.MethodGet, "/console/auth/sso/callback/x", ""), http.StatusNotFound, apierror.ErrConSSONotFound)
}
