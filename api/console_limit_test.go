package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
	logrustest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const wrongPassword = "senha errada de teste"

// tryLogin is one attempt from one address, and its status.
func (w *isolationWorld) tryLogin(address, email, password string) int {
	return (&browser{w: w, address: address}).do(http.MethodPost, "/console/auth/login", credentials(email, password)).Code
}

func TestConsoleLoginLimitsCountFailuresOnly(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	for range 3 * loginBurst {
		require.Equal(t, http.StatusOK, w.tryLogin("10.0.0.1", "ana@empresa.com", consolePassword))
	}
	for range loginBurst {
		require.Equal(t, http.StatusUnauthorized, w.tryLogin("10.0.0.1", " ANA@empresa.com", wrongPassword))
	}
	assert.Equal(t, http.StatusTooManyRequests, w.tryLogin("10.0.0.1", "ana@empresa.com", consolePassword),
		"past the limit even the right password waits, or the limit would answer the guess")
	assert.Equal(t, http.StatusUnauthorized, w.tryLogin("10.0.0.1", "bia@empresa.com", wrongPassword), "it is one email's limit")
}

// TestOutsidersDoNotLockTheOwnerOut: whoever knows the owner's email can fail as often
// as they like, from as many addresses as the old limit per email needed.
func TestOutsidersDoNotLockTheOwnerOut(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	for i := range 5 {
		for range loginBurst + 1 {
			w.tryLogin(fmt.Sprintf("203.0.113.%d", i), "ana@empresa.com", wrongPassword)
		}
	}
	assert.Equal(t, http.StatusOK, w.tryLogin("10.0.0.2", "ana@empresa.com", consolePassword))
}

// TestConsoleWarnsAboutAnUntrustedProxy: without server.trusted_proxies everybody behind
// the proxy is one address, and an outsider's failures are the owner's again.
func TestConsoleWarnsAboutAnUntrustedProxy(t *testing.T) {
	hook := logrustest.NewGlobal()
	t.Cleanup(func() { logrus.StandardLogger().ReplaceHooks(logrus.LevelHooks{}) })
	warnings := func() (n int) {
		for _, e := range hook.AllEntries() {
			if e.Level == logrus.WarnLevel && strings.Contains(e.Message, "trusted_proxies") {
				n++
			}
		}
		return n
	}
	login := func(w *isolationWorld, header map[string]string) {
		(&browser{w: w, address: "10.0.0.1"}).request(http.MethodPost, "/console/auth/login", credentials("a@b.com", wrongPassword), header)
	}
	forwarded := map[string]string{"X-Forwarded-For": "203.0.113.7"}

	w := newIsolationWorld(t, nil, false)
	login(w, nil)
	assert.Zero(t, warnings())
	login(w, forwarded)
	login(w, forwarded)
	assert.Equal(t, 1, warnings(), "said once: the header is the caller's to repeat")

	hook.Reset()
	login(newIsolationWorld(t, nil, false, func(c *config.Configuration) { c.Server.TrustedProxies = "10.0.0.1" }), forwarded)
	assert.Zero(t, warnings())
}

func TestLoginLimitsPerAddressAndPerEmail(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	l := newLoginLimits()
	l.now = func() time.Time { return now }
	fail := func(address, email string) bool {
		_, ok := l.reserve(address, email)
		return ok
	}

	// One address guessing over many emails.
	for i := range loginLimitAddress {
		require.True(t, fail("10.0.0.1", fmt.Sprintf("u%d@empresa.com", i)))
	}
	assert.False(t, fail("10.0.0.1", "outro@empresa.com"))
	assert.True(t, fail("10.0.0.2", "outro@empresa.com"))

	// Many addresses guessing one email. Where Ana signs in from does not suffer.
	office, ok := l.reserve("10.0.0.3", "ana@empresa.com")
	require.True(t, ok)
	office.succeed()
	for i := range loginLimitEmail {
		require.True(t, fail(fmt.Sprintf("10.1.%d.%d", i/250, i%250), "ana@empresa.com"), i)
	}
	assert.False(t, fail("10.2.0.1", "ana@empresa.com"))
	assert.True(t, fail("10.0.0.3", "ana@empresa.com"))

	// Attempts come back with time, and what limits nobody is forgotten.
	now = now.Add(time.Hour / loginPerHour)
	assert.True(t, fail("10.2.0.1", "ana@empresa.com"))
	now = now.Add(2 * time.Hour)
	last, ok := l.reserve("10.3.0.1", "bia@empresa.com")
	require.True(t, ok)
	last.excuse()
	assert.Empty(t, l.pair.spent)
	assert.Empty(t, l.address.spent)
	assert.Empty(t, l.email.spent)
	assert.Len(t, l.known, 1)
}

// TestOnlyWrongPasswordsCount: a request that failed for another reason guessed nothing.
func TestOnlyWrongPasswordsCount(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	for range 2 * loginBurst {
		rec := b.do(http.MethodPost, "/console/auth/password", `{"current_password":"`+consolePassword+`","new_password":"curta"}`)
		require.Equal(t, http.StatusBadRequest, rec.Code, "the current password was right")
	}
}
