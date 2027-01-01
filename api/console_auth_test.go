package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const consolePassword = "uma senha bem longa"

// browser is one person's browser: it keeps the cookie and, like the console, sends
// the CSRF token it was given.
type browser struct {
	w      *isolationWorld
	cookie string
	csrf   string
	// address is where it connects from, so tests do not share a login limit.
	address string
}

func (b *browser) request(method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if b.address != "" {
		req.RemoteAddr = b.address + ":1234"
	}
	if b.cookie != "" {
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: b.cookie})
	}
	if b.csrf != "" {
		req.Header.Set(middleware.CSRFHeader, b.csrf)
	}
	for k, v := range header {
		if v == "" {
			req.Header.Del(k)
			continue
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	b.w.router.ServeHTTP(rec, req)
	return rec
}

func (b *browser) do(method, path, body string) *httptest.ResponseRecorder {
	return b.request(method, path, body, nil)
}

// assertSecureCookie checks the attributes that make a browser take a __Host- cookie.
func assertSecureCookie(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1, rec.Body.String())
	assert.Equal(t, "__Host-tract_session", cookies[0].Name)
	assert.True(t, cookies[0].Secure)
	assert.True(t, cookies[0].HttpOnly)
	assert.Equal(t, "/", cookies[0].Path)
	assert.Empty(t, cookies[0].Domain)
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == middleware.SessionCookie {
			return c
		}
	}
	t.Fatalf("no session cookie in %d %s", rec.Code, rec.Body.String())
	return nil
}

func (b *browser) adopt(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	b.cookie = sessionCookie(t, rec).Value
	b.csrf = stringField(t, rec.Body.Bytes(), "csrf_token")
}

func (b *browser) adoptSecure(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	require.Len(t, rec.Result().Cookies(), 1, rec.Body.String())
	b.cookie = rec.Result().Cookies()[0].Value
	b.csrf = stringField(t, rec.Body.Bytes(), "csrf_token")
}

func credentials(email, password string) string {
	return fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
}

// signIn creates a user directly and signs them in through the API.
func (w *isolationWorld) signIn(t *testing.T, owner, email string, role consoleauth.Role) *browser {
	t.Helper()
	_, err := w.console.CreateUser(t.Context(), owner, consoleauth.NewUser{
		Email: email, Name: "Nome de " + email, Role: role, Password: consolePassword})
	require.NoError(t, err)
	b := &browser{w: w, address: fmt.Sprintf("10.1.%d.%d", len(email), w.browsers)}
	w.browsers++
	rec := b.do(http.MethodPost, "/console/auth/login", credentials(email, consolePassword))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	b.adopt(t, rec)
	return b
}

// signInAs signs in a finance person with a name of their own choosing.
func (w *isolationWorld) signInAs(t *testing.T, email, name string) *browser {
	t.Helper()
	b := w.signIn(t, reconciliation.DefaultOwner, email, consoleauth.RoleFinance)
	_, err := w.console.UpdateUser(t.Context(), reconciliation.DefaultOwner, b.userID(t), consoleauth.UserChange{Name: &name})
	require.NoError(t, err)
	return b
}

func master() map[string]string { return map[string]string{middleware.KeyHeader: isolationMasterKey} }

func TestConsoleBootstrap(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := &browser{w: w}
	const path = "/console/auth/bootstrap"
	body := `{"email":"Ana@Empresa.com","name":"Ana","password":"` + consolePassword + `"}`

	assert.JSONEq(t, `{"setup_required":true,"signup_enabled":false,"email_enabled":false,"sso_enabled":false}`, b.do(http.MethodGet, "/console/auth/status", "").Body.String())
	assertErrorCode(t, b.do(http.MethodPost, path, body), http.StatusUnauthorized, apierror.ErrAuthMissingAPIKey)
	assertErrorCode(t, b.request(http.MethodPost, path, body, map[string]string{middleware.KeyHeader: "wrong"}),
		http.StatusUnauthorized, apierror.ErrAuthInvalidAPIKey)

	// A key with every scope is still not the master key.
	key, err := w.keys.CreateAPIKey(t.Context(), "k", "ana@finance", []string{"*:*"}, time.Now().Add(time.Hour))
	require.NoError(t, err)
	rec := b.request(http.MethodPost, path, body, map[string]string{middleware.KeyHeader: key.Key})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = b.request(http.MethodPost, path, `{"email":"ana@empresa.com","password":"curta"}`, master())
	assertErrorCode(t, rec, http.StatusBadRequest, apierror.ErrConPasswordInvalid)

	rec = b.request(http.MethodPost, path, body, master())
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"role":"owner"`)
	assert.NotContains(t, rec.Body.String(), "password")
	b.adopt(t, rec)
	assert.Equal(t, http.StatusOK, b.do(http.MethodGet, "/console/auth/me", "").Code, "the first user is signed in")

	assertErrorCode(t, b.request(http.MethodPost, path, strings.Replace(body, "Ana@", "bia@", 1), master()),
		http.StatusConflict, apierror.ErrConAlreadySetUp)
	assert.JSONEq(t, `{"setup_required":false,"signup_enabled":false,"email_enabled":false,"sso_enabled":false}`, b.do(http.MethodGet, "/console/auth/status", "").Body.String())
}

// TestConsoleBootstrapNeedsTheKeyInInsecureMode: with server.secure off nobody else
// checks it.
func TestConsoleBootstrapNeedsTheKeyInInsecureMode(t *testing.T) {
	const path, body = "/console/auth/bootstrap", `{"email":"ana@empresa.com","password":"` + consolePassword + `"}`
	w := newIsolationWorld(t, nil, false, func(c *config.Configuration) { c.Server.Secure = false })
	b := &browser{w: w}
	assertErrorCode(t, b.do(http.MethodPost, path, body), http.StatusForbidden, apierror.ErrAuthMasterKeyRequired)
	assertErrorCode(t, b.request(http.MethodPost, path, body, map[string]string{middleware.KeyHeader: "wrong"}),
		http.StatusForbidden, apierror.ErrAuthMasterKeyRequired)
	assert.Equal(t, http.StatusUnauthorized, b.do(http.MethodGet, "/console/users", "").Code)
	assert.Equal(t, http.StatusCreated, b.request(http.MethodPost, path, body, master()).Code)

	// No key configured is not a key that matches an empty one.
	w = newIsolationWorld(t, nil, false, func(c *config.Configuration) { c.Server.Secure, c.Server.SecretKey = false, "" })
	assertErrorCode(t, (&browser{w: w}).do(http.MethodPost, path, body), http.StatusForbidden, apierror.ErrAuthMasterKeyRequired)
}

func TestConsoleLoginCookie(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	b := &browser{w: w}
	good := credentials("ANA@empresa.com", consolePassword)

	plain := sessionCookie(t, b.do(http.MethodPost, "/console/auth/login", good))
	assert.True(t, plain.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, plain.SameSite)
	assert.False(t, plain.Secure, "a Secure cookie over plain HTTP is never sent back")
	assert.Equal(t, "/", plain.Path)
	assert.InDelta(t, consoleauth.SessionIdle.Seconds(), plain.MaxAge, 5)
	tls := b.request(http.MethodPost, "/console/auth/login", good, map[string]string{"X-Forwarded-Proto": "https"})
	assertSecureCookie(t, tls)

	wrong := b.do(http.MethodPost, "/console/auth/login", credentials("ana@empresa.com", "senha errada de teste"))
	unknown := b.do(http.MethodPost, "/console/auth/login", credentials("ninguem@empresa.com", consolePassword))
	assertErrorCode(t, wrong, http.StatusUnauthorized, apierror.ErrAuthInvalidCredentials)
	assert.Equal(t, wrong.Body.String(), unknown.Body.String())
	assert.Empty(t, wrong.Result().Cookies())

	// A cross-site form cannot send JSON, so it cannot sign a victim in as somebody else.
	for _, contentType := range []string{"text/plain", "application/x-www-form-urlencoded", ""} {
		rec := b.request(http.MethodPost, "/console/auth/login", good, map[string]string{"Content-Type": contentType})
		assert.Equal(t, http.StatusBadRequest, rec.Code, contentType)
	}

	// Signing in again replaces the session the browser had.
	b.adopt(t, b.do(http.MethodPost, "/console/auth/login", good))
	old := *b
	b.adopt(t, b.do(http.MethodPost, "/console/auth/login", good))
	assert.Equal(t, http.StatusUnauthorized, old.do(http.MethodGet, "/console/auth/me", "").Code)
	assert.Equal(t, http.StatusOK, b.do(http.MethodGet, "/console/auth/me", "").Code)
}

func TestSecureCookies(t *testing.T) {
	const login = "/console/auth/login"
	good := credentials("ana@empresa.com", consolePassword)
	w := newIsolationWorld(t, nil, false)
	w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	proto := func(v string) map[string]string { return map[string]string{"X-Forwarded-Proto": v} }
	b := &browser{w: w}

	// Each proxy on the way adds what it saw. The browser's own connection comes first.
	assertSecureCookie(t, b.request(http.MethodPost, login, good, proto("https, http")))
	assertSecureCookie(t, b.request(http.MethodPost, login, good, proto(" HTTPS ,http")))
	assert.False(t, sessionCookie(t, b.request(http.MethodPost, login, good, proto("http, https"))).Secure)

	// Over HTTPS only the __Host- cookie counts: a neighbouring subdomain can set the other.
	get := func(cookie, value string, header map[string]string) int {
		req := httptest.NewRequest(http.MethodGet, "/console/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: cookie, Value: value})
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		w.router.ServeHTTP(rec, req)
		return rec.Code
	}
	token := b.request(http.MethodPost, login, good, proto("https")).Result().Cookies()[0].Value
	assert.Equal(t, http.StatusOK, get("__Host-tract_session", token, proto("https")))
	assert.Equal(t, http.StatusUnauthorized, get("tract_session", token, proto("https")))

	// Signing out takes that same cookie away.
	b.adoptSecure(t, b.request(http.MethodPost, login, good, proto("https")))
	rec := b.request(http.MethodPost, "/console/auth/logout", "", map[string]string{
		"X-Forwarded-Proto": "https", "Cookie": "__Host-tract_session=" + b.cookie})
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assertSecureCookie(t, rec)
	assert.Negative(t, rec.Result().Cookies()[0].MaxAge)
	assert.Equal(t, http.StatusUnauthorized, get("__Host-tract_session", b.cookie, proto("https")))

	// A proxy that says nothing about HTTPS: the deployment does.
	w = newIsolationWorld(t, nil, false, func(c *config.Configuration) { c.Server.SecureCookies = true })
	_, err := w.console.CreateUser(t.Context(), reconciliation.DefaultOwner, consoleauth.NewUser{
		Email: "ana@empresa.com", Role: consoleauth.RoleOwner, Password: consolePassword})
	require.NoError(t, err)
	rec = (&browser{w: w}).do(http.MethodPost, login, good)
	assertSecureCookie(t, rec)
	assert.Equal(t, http.StatusOK, get("__Host-tract_session", rec.Result().Cookies()[0].Value, nil))
}

// TestSessionSkipsTheRoleCheckOnlyOnConsoleRoutes: what the console adds later is refused
// until somebody lists it, and so is a path that only looks like the console's.
func TestSessionSkipsTheRoleCheckOnlyOnConsoleRoutes(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	reached := func(c *gin.Context) { c.Status(http.StatusTeapot) }
	w.router.GET("/console/new", reached)
	w.router.POST("/console/users/:id/new", reached)
	w.router.POST("/app/new", reached)
	w.router.GET("/app/file.js", reached)
	w.router.POST("/console/auth/status", reached)

	for _, r := range [][2]string{
		{http.MethodGet, "/console/new"}, {http.MethodPost, "/console/users/usr_1/new"},
		{http.MethodPost, "/app/new"}, {http.MethodPost, "/console/auth/status"},
	} {
		assert.Equal(t, http.StatusForbidden, b.do(r[0], r[1], `{}`).Code, "%v signed in", r)
		assert.Equal(t, http.StatusUnauthorized, (&browser{w: w}).do(r[0], r[1], `{}`).Code, "%v signed out", r)
	}
	assert.Equal(t, http.StatusTeapot, (&browser{w: w}).do(http.MethodGet, "/app/file.js", "").Code)
	assert.Equal(t, http.StatusOK, b.do(http.MethodGet, "/console/users", "").Code)
	assert.Equal(t, http.StatusOK, b.do(http.MethodPut, "/console/users/"+b.userID(t), `{"name":"Ana"}`).Code)
}

// TestEveryConsoleRouteIsListed: one that is missing from the list refuses everybody.
func TestEveryConsoleRouteIsListed(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	seen := 0
	for _, r := range w.router.Routes() {
		if !strings.HasPrefix(r.Path, "/console/") {
			continue
		}
		seen++
		b := w.signIn(t, reconciliation.DefaultOwner, fmt.Sprintf("u%d@empresa.com", seen), consoleauth.RoleOwner)
		body := b.do(r.Method, strings.ReplaceAll(r.Path, ":", "x"), `{}`).Body.String()
		assert.NotContains(t, body, string(apierror.ErrAuthInsufficientPermissions), "%s %s", r.Method, r.Path)
	}
	assert.Positive(t, seen)
}

func TestConsoleMe(t *testing.T) {
	w := newIsolationWorld(t, nil, true, func(c *config.Configuration) { c.Reconciliation.CandidateSource = " ERP " })
	b := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleFinance)
	rec := b.do(http.MethodGet, "/console/auth/me", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var me struct {
		User struct {
			Email string `json:"email"`
			Owner string `json:"owner_id"`
		} `json:"user"`
		Scopes     []string `json:"scopes"`
		CSRF       string   `json:"csrf_token"`
		Deployment struct {
			CandidateSource string `json:"candidate_source"`
			Billing         bool   `json:"billing_enabled"`
			AuthDisabled    bool   `json:"auth_disabled"`
		} `json:"deployment"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &me))
	assert.Equal(t, "bia@empresa.com", me.User.Email)
	assert.Equal(t, reconciliation.DefaultOwner, me.User.Owner)
	assert.Equal(t, consoleauth.RoleFinance.Scopes(), me.Scopes)
	assert.Equal(t, b.csrf, me.CSRF)
	assert.Equal(t, "erp", me.Deployment.CandidateSource)
	assert.True(t, me.Deployment.Billing)
	assert.False(t, me.Deployment.AuthDisabled)
	assert.NotContains(t, rec.Body.String(), "password")
	assert.NotContains(t, rec.Body.String(), b.cookie)

	assert.Equal(t, http.StatusUnauthorized, (&browser{w: w}).do(http.MethodGet, "/console/auth/me", "").Code)
	assertErrorCode(t, (&browser{w: w, cookie: "forjado"}).do(http.MethodGet, "/console/auth/me", ""),
		http.StatusUnauthorized, apierror.ErrAuthSessionExpired)
}

func TestConsoleCSRF(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	other := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleOwner)
	src := w.createSource(t, isolationMasterKey, "banco")

	for name, csrf := range map[string]string{"missing": "", "wrong": "x", "of another session": other.csrf} {
		forged := &browser{w: w, cookie: b.cookie, csrf: csrf}
		for _, r := range [][3]string{
			{http.MethodPost, "/reconciliation/sources", sourceBody("x")},
			{http.MethodPut, "/reconciliation/sources/" + src, sourceBody("x")},
			{http.MethodDelete, "/api-keys/key_1", ""},
			{http.MethodPost, "/console/users", `{}`},
			{http.MethodPost, "/console/auth/logout", ""},
			{http.MethodPost, "/console/auth/password", `{}`},
		} {
			assertErrorCode(t, forged.do(r[0], r[1], r[2]), http.StatusForbidden, apierror.ErrAuthCSRFInvalid)
		}
		assert.Equal(t, http.StatusOK, forged.do(http.MethodGet, "/reconciliation/sources", "").Code, name)
	}
	assert.Equal(t, http.StatusCreated, b.do(http.MethodPost, "/reconciliation/sources", sourceBody("x")).Code)
}

// TestConsoleRoles asks the router for every route and checks what each role reaches.
func TestConsoleRoles(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	reach := map[consoleauth.Role]map[string]bool{
		consoleauth.RoleOwner: {
			"reconciliation GET": true, "reconciliation POST": true, "reconciliation PUT": true,
			"billing GET": true, "billing POST": true, "billing PUT": true,
			"api-keys GET": true, "api-keys POST": true, "api-keys DELETE": true,
			"ledgers GET": true, "ledgers POST": true, "ledgers PUT": true,
			"balances GET": true, "balances POST": true, "balances PUT": true,
			"identities GET": true, "identities POST": true, "identities PUT": true, "identities DELETE": true,
			"transactions GET": true, "transactions POST": true, "transactions PUT": true, "refund-transaction POST": true,
			"webhooks GET": true, "webhooks POST": true, "webhooks PUT": true, "webhooks DELETE": true},
		consoleauth.RoleFinance: {
			"reconciliation GET": true, "reconciliation POST": true, "reconciliation PUT": true,
			"billing GET": true},
		consoleauth.RoleViewer: {"reconciliation GET": true},
	}
	open := map[string]bool{"/": true, "/signup": true, "/billing/plans": true, "/reconciliation/ui": true}
	for role, allowed := range reach {
		b := w.signIn(t, reconciliation.DefaultOwner, string(role)+"@empresa.com", role)
		for _, r := range w.router.Routes() {
			if open[r.Path] || publicRoutes[r.Method+" "+r.Path] || strings.Contains(r.Path, "/webhooks/") || strings.HasPrefix(r.Path, "/console/") {
				continue
			}
			family := strings.Split(r.Path, "/")[1] + " " + r.Method
			if allowed[family] {
				// Reaching the handler is another test's subject: here it may touch the
				// ledger, which this world does not have.
				_, _, ok := middleware.Permits(role.Scopes(), r.Method, r.Path)
				assert.True(t, ok, "%s %s %s", role, r.Method, r.Path)
				continue
			}
			rec := b.do(r.Method, strings.ReplaceAll(r.Path, ":", "x"), `{}`)
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s %s", role, r.Method, r.Path)
		}
	}
}

// TestCookieIsIgnoredNextToAKey: the key alone decides, however bad it is.
func TestCookieIsIgnoredNextToAKey(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	src := w.createSource(t, isolationMasterKey, "banco")
	account := w.issueKey(t, "acct_a")
	with := func(key string) map[string]string { return map[string]string{middleware.KeyHeader: key} }

	assert.Equal(t, http.StatusOK, b.do(http.MethodGet, "/reconciliation/sources/"+src, "").Code)
	assert.Equal(t, http.StatusNotFound, b.request(http.MethodGet, "/reconciliation/sources/"+src, "", with(account)).Code)
	assertErrorCode(t, b.request(http.MethodGet, "/reconciliation/sources/"+src, "", with("wrong")),
		http.StatusUnauthorized, apierror.ErrAuthInvalidAPIKey)
	assert.Equal(t, http.StatusForbidden, b.request(http.MethodGet, "/console/auth/me", "", with(account)).Code)

	// An empty header is a client that meant to send a key.
	req := httptest.NewRequest(http.MethodGet, "/reconciliation/sources", nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: b.cookie})
	req.Header[http.CanonicalHeaderKey(middleware.KeyHeader)] = []string{""}
	rec := httptest.NewRecorder()
	w.router.ServeHTTP(rec, req)
	assertErrorCode(t, rec, http.StatusUnauthorized, apierror.ErrAuthMissingAPIKey)

	// A write with a key needs no CSRF token, as before.
	assert.Equal(t, http.StatusCreated, b.request(http.MethodPost, "/reconciliation/sources", sourceBody("x"),
		map[string]string{middleware.KeyHeader: isolationMasterKey, middleware.CSRFHeader: ""}).Code)
}

// TestConsoleNamesWhoDecided: a session proves who is there, so a name in the body
// does not replace it.
func TestConsoleNamesWhoDecided(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	op := w.operator(t, "9449")
	b := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleFinance)

	impostor := w.signInAs(t, "impostor@empresa.com", "maria")
	// A rule names the people of the console by their email, which nobody else can have.
	rule := strings.Replace(tenantRuleBody("tarifas", op.source), `"maria"`, `"Bia@empresa.com"`, 1)
	rec := w.do(http.MethodPost, "/reconciliation/adjustment-rules", isolationMasterKey, rule, "", nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	rec = b.do(http.MethodPost, "/reconciliation/exceptions/"+op.exceptionTwo+"/adjustment",
		`{"rule_id":"`+stringField(t, rec.Body.Bytes(), "rule_id")+`"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	path := "/reconciliation/adjustments/" + stringField(t, rec.Body.Bytes(), "adjustment_id") + "/approve"
	assertErrorCode(t, impostor.do(http.MethodPost, path, `{"approver":"bia@empresa.com"}`), http.StatusForbidden, apierror.ErrReconNotAuthorized)
	rec = b.do(http.MethodPost, path, `{}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "bia@empresa.com", stringField(t, rec.Body.Bytes(), "approved_by"))

	rec = b.do(http.MethodPost, "/reconciliation/exceptions/"+op.exceptionTwo+"/resolve",
		`{"status":"resolved","resolution":"tarifa lançada","reviewer":"maria"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "Nome de bia@empresa.com", stringField(t, rec.Body.Bytes(), "resolved_by"))
	assert.Equal(t, "console:bia@empresa.com", stringField(t, rec.Body.Bytes(), "resolved_by_key"))

	// maria may approve; bia signed in may not do it in her name, nor by being called maria.
	rec = impostor.do(http.MethodPost, "/reconciliation/adjustments/"+op.draft+"/approve", `{"approver":"maria"}`)
	assertErrorCode(t, rec, http.StatusForbidden, apierror.ErrReconNotAuthorized)
	rec = b.do(http.MethodPost, "/reconciliation/adjustments/"+op.draft+"/approve", `{"approver":"maria"}`)
	assertErrorCode(t, rec, http.StatusForbidden, apierror.ErrReconNotAuthorized)
	rec = b.do(http.MethodPost, "/reconciliation/adjustments/"+op.draft+"/reject", `{"reviewer":"maria","reason":"x"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), `"maria"`)

	rec = b.do(http.MethodPost, "/reconciliation/exceptions/"+op.exception+"/resolve", `{"status":"ignored","resolution":"x"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = b.do(http.MethodPost, "/reconciliation/runs/"+op.run+"/close", `{"note":"conferido","closed_by":"maria"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "Nome de bia@empresa.com", stringField(t, rec.Body.Bytes(), "closed_by"))
	assert.Equal(t, "console:bia@empresa.com", stringField(t, rec.Body.Bytes(), "closed_by_key"))
}

// TestConsoleKeysLastAtMostAYear: the session's own 12 hours would make every key
// created from the console useless, and no limit would make a stolen session eternal.
func TestConsoleKeysLastAtMostAYear(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	create := func(scope string, ttl time.Duration) *httptest.ResponseRecorder {
		return b.do(http.MethodPost, "/api-keys", fmt.Sprintf(`{"name":"erp","owner":"default","scopes":[%q],"expires_at":%q}`,
			scope, time.Now().Add(ttl).UTC().Format(time.RFC3339)))
	}
	rec := create("reconciliation:read", 300*24*time.Hour)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	key := stringField(t, rec.Body.Bytes(), "key")
	assert.Equal(t, http.StatusOK, w.do(http.MethodGet, "/reconciliation/sources", key, "", "", nil).Code)
	assertErrorCode(t, create("reconciliation:read", 400*24*time.Hour), http.StatusForbidden, apierror.ErrAuthScopeEscalation)
	assertErrorCode(t, create("workflows:read", time.Hour), http.StatusForbidden, apierror.ErrAuthScopeEscalation)
}

func TestConsoleUnavailable(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.router = NewAPI(w.core).Router()
	b := &browser{w: w, cookie: "x"}
	assertErrorCode(t, b.do(http.MethodGet, "/console/auth/status", ""), http.StatusServiceUnavailable, apierror.ErrConUnavailable)
	assertErrorCode(t, b.do(http.MethodPost, "/console/auth/login", `{}`), http.StatusServiceUnavailable, apierror.ErrConUnavailable)
	assertErrorCode(t, b.do(http.MethodGet, "/reconciliation/sources", ""), http.StatusUnauthorized, apierror.ErrAuthMissingAPIKey)
}

// TestInsecureModeStillReadsTheSession: the API is open there, but the console's user
// keeps their name and role.
func TestInsecureModeStillReadsTheSession(t *testing.T) {
	w := newIsolationWorld(t, nil, false, func(c *config.Configuration) { c.Server.Secure = false })
	b := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleViewer)
	assert.Contains(t, b.do(http.MethodGet, "/console/auth/me", "").Body.String(), `"auth_disabled":true`)
	assert.Equal(t, http.StatusForbidden, b.do(http.MethodPost, "/reconciliation/sources", sourceBody("x")).Code)
	stale := &browser{w: w, cookie: "vencido"}
	assert.Equal(t, http.StatusOK, stale.do(http.MethodGet, "/reconciliation/sources", "").Code, "as without a cookie")
}
