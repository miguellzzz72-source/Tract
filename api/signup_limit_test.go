package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// signupFrom signs a new e-mail up from an address.
func signupFrom(w *isolationWorld, email, remote, forwarded string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(fmt.Sprintf(`{"email":%q}`, email+"-"+w.tag+"@cliente.com")))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remote
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	rec := httptest.NewRecorder()
	w.router.ServeHTTP(rec, req)
	return rec
}

func TestSignupIsLimitedPerAddress(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	for i := range 5 {
		// A header the caller writes must not make it somebody else.
		rec := signupFrom(w, fmt.Sprint("a", i), "203.0.113.7:4000", fmt.Sprint("198.51.100.", i))
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}
	rec := signupFrom(w, "a5", "203.0.113.7:4001", "198.51.100.99")
	require.Equal(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrGenRateLimited), reconErrorCodeOf(t, rec))
	assert.Equal(t, http.StatusCreated, signupFrom(w, "b", "203.0.113.8:4000", "").Code, "another address is not limited")

	// An IPv6 customer has a whole /64 to pick addresses from.
	for i := range 5 {
		require.Equal(t, http.StatusCreated, signupFrom(w, fmt.Sprint("c", i), fmt.Sprintf("[2001:db8:1:2::%d]:4000", i+1), "").Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, signupFrom(w, "c5", "[2001:db8:1:2:ffff::1]:4000", "").Code)
	assert.Equal(t, http.StatusCreated, signupFrom(w, "c6", "[2001:db8:1:3::1]:4000", "").Code)

	// The page itself is not limited.
	req := httptest.NewRequest(http.MethodGet, "/signup", nil)
	req.RemoteAddr = "203.0.113.7:4000"
	page := httptest.NewRecorder()
	w.router.ServeHTTP(page, req)
	assert.Equal(t, http.StatusOK, page.Code)
}

func TestSignupLimitBehindATrustedProxy(t *testing.T) {
	w := newIsolationWorld(t, nil, true, func(conf *config.Configuration) {
		conf.Server.TrustedProxies = "10.0.0.0/8, 192.0.2.1"
	})
	const proxy = "10.1.2.3:4000"
	for i := range 5 {
		// The proxy appends the address it saw; what comes before is the caller's word.
		require.Equal(t, http.StatusCreated, signupFrom(w, fmt.Sprint("a", i), proxy, fmt.Sprintf("1.1.1.%d, 203.0.113.7", i)).Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, signupFrom(w, "a5", proxy, "203.0.113.7").Code)
	assert.Equal(t, http.StatusCreated, signupFrom(w, "b", proxy, "203.0.113.8").Code, "customers behind one proxy are not one address")
	assert.Equal(t, http.StatusTooManyRequests, signupFrom(w, "c", "203.0.113.7:4000", "198.51.100.1").Code, "only the proxy may say who called")
}

// A platform like Render has no fixed proxy address, but its edge writes a header that
// the visitor cannot.
func TestSignupLimitByThePlatformsHeader(t *testing.T) {
	w := newIsolationWorld(t, nil, true, func(conf *config.Configuration) {
		conf.Server.ClientIPHeader = "CF-Connecting-IP"
	})
	from := func(email, visitor, forwarded string) int {
		req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(fmt.Sprintf(`{"email":%q}`, email+"-"+w.tag+"@cliente.com")))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", forwarded)
		if visitor != "" {
			req.Header.Set("CF-Connecting-IP", visitor)
		}
		req.RemoteAddr = "10.1.2.3:4000"
		rec := httptest.NewRecorder()
		w.router.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := range 5 {
		require.Equal(t, http.StatusCreated, from(fmt.Sprint("a", i), "203.0.113.7", fmt.Sprint("1.1.1.", i)))
	}
	assert.Equal(t, http.StatusTooManyRequests, from("a5", "203.0.113.7", "1.1.1.9"))
	assert.Equal(t, http.StatusCreated, from("b", "203.0.113.8", "1.1.1.1"), "another visitor is not limited")

	// Without a readable header it is the connection that counts, never X-Forwarded-For.
	for i, visitor := range []string{"", "x", "", "x", ""} {
		require.Equal(t, http.StatusCreated, from(fmt.Sprint("c", i), visitor, fmt.Sprint("2.2.2.", i)))
	}
	assert.Equal(t, http.StatusTooManyRequests, from("c5", "", "2.2.2.9"))
}

func TestSignupKeyCanRevokeALeakedKey(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	a := w.signUp(t, "a", "7331")
	expires := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	rec := w.do(http.MethodPost, "/api-keys", a.key,
		`{"name":"erp","owner":"`+a.owner+`","scopes":["api-keys:delete"],"expires_at":"`+expires+`"}`, "", nil)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	spare := stringField(t, rec.Body.Bytes(), "key")

	require.Equal(t, http.StatusNoContent, w.do(http.MethodDelete, "/api-keys/"+a.keyID, spare, "", "", nil).Code)
	assert.Equal(t, http.StatusUnauthorized, w.do(http.MethodGet, "/reconciliation/sources", a.key, "", "", nil).Code)
}

func TestChildKeyDoesNotOutliveItsParent(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	parent := w.issueKey(t, "acct_a") // expires at the start of 2099
	create := func(key, expires string) *httptest.ResponseRecorder {
		return w.do(http.MethodPost, "/api-keys", key,
			`{"name":"k","owner":"acct_a","scopes":["reconciliation:read"],"expires_at":"`+expires+`"}`, "", nil)
	}
	assert.Equal(t, http.StatusCreated, create(parent, "2098-12-31T23:59:59Z").Code)
	assert.Equal(t, http.StatusCreated, create(parent, "2099-01-01T00:00:00Z").Code)
	rec := create(parent, "2099-01-01T00:00:01Z")
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusCreated, create(isolationMasterKey, "2199-01-01T00:00:00Z").Code, "the master key has no expiry to compare with")
}
