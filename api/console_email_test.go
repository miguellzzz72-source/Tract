package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testConsoleURL = "https://app.tract.test/app/"
	newerPassword  = "outra senha bem longa"
)

type sentMail struct{ to, subject, text string }

// mailbox keeps what would have been sent.
type mailbox struct {
	mu   sync.Mutex
	sent []sentMail
	api  *Api
}

func (m *mailbox) Send(_ context.Context, to, subject, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, sentMail{to, subject, text})
	return nil
}

// all waits for the background and returns everything sent so far.
func (m *mailbox) all() []sentMail {
	m.api.consoleMail.pending.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]sentMail(nil), m.sent...)
}

// link takes the token out of the last message, for one screen of the console.
func (m *mailbox) link(t *testing.T, to, screen string) string {
	t.Helper()
	sent := m.all()
	require.NotEmpty(t, sent)
	last := sent[len(sent)-1]
	require.Equal(t, to, last.to)
	found := regexp.MustCompile(regexp.QuoteMeta(testConsoleURL+"#/"+screen+"/") + `([\w-]+)`).FindStringSubmatch(last.text)
	require.Len(t, found, 2, last.text)
	return found[1]
}

func mailWorld(t *testing.T) (*isolationWorld, *mailbox) {
	t.Helper()
	w := signupWorld(t)
	box := &mailbox{}
	box.api = NewAPI(w.core).WithReconciliation(w.stores).WithConsole(w.console).WithBilling(
		billing.NewService(billing.NewMemoryStore(), billing.Config{SignupEnabled: true})).WithConsoleMail(box, testConsoleURL)
	w.router = box.api.Router()
	return w, box
}

func tokenBody(token string) string { return fmt.Sprintf(`{"token":%q}`, token) }

func resetBody(token, password string) string {
	return fmt.Sprintf(`{"token":%q,"password":%q}`, token, password)
}

func TestForgottenPasswordIsRecoveredByEmail(t *testing.T) {
	w, box := mailWorld(t)
	before := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	b := &browser{w: w, address: "10.8.0.1"}
	assert.Contains(t, b.do(http.MethodGet, "/console/auth/status", "").Body.String(), `"email_enabled":true`)

	require.Equal(t, http.StatusAccepted, b.do(http.MethodPost, "/console/auth/forgot", `{"email":"Ana@Empresa.com"}`).Code)
	token := box.link(t, "ana@empresa.com", "nova-senha")
	assertErrorCode(t, b.do(http.MethodPost, "/console/auth/reset", resetBody(token, "curta")), http.StatusBadRequest, apierror.ErrConPasswordInvalid)
	rec := b.do(http.MethodPost, "/console/auth/reset", resetBody(token, newerPassword))
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Empty(t, rec.Result().Cookies(), "a link signs nobody in")
	assertErrorCode(t, b.do(http.MethodPost, "/console/auth/reset", resetBody(token, newerPassword)), http.StatusBadRequest, apierror.ErrConLinkInvalid)

	assertErrorCode(t, before.do(http.MethodGet, "/console/auth/me", ""), http.StatusUnauthorized, apierror.ErrAuthSessionExpired)
	assert.Equal(t, http.StatusUnauthorized, b.do(http.MethodPost, "/console/auth/login", credentials("ana@empresa.com", consolePassword)).Code)
	assert.Equal(t, http.StatusOK, b.do(http.MethodPost, "/console/auth/login", credentials("ana@empresa.com", newerPassword)).Code)
}

// Whoever asks must not learn who has an account.
func TestForgotAnswersTheSameToEverybody(t *testing.T) {
	w, box := mailWorld(t)
	w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	b := &browser{w: w, address: "10.8.1.1"}
	known := b.do(http.MethodPost, "/console/auth/forgot", `{"email":"ana@empresa.com"}`)
	unknown := b.do(http.MethodPost, "/console/auth/forgot", `{"email":"ninguem@empresa.com"}`)
	assert.Equal(t, known.Code, unknown.Code)
	assert.Equal(t, known.Body.String(), unknown.Body.String())
	for _, h := range []http.Header{known.Header(), unknown.Header()} {
		h.Del("Ratelimit-Remaining") // counts every request of the deployment
	}
	assert.Equal(t, known.Header(), unknown.Header())
	assert.Len(t, box.all(), 1)
}

func TestForgotCannotFloodAMailboxOrRunForever(t *testing.T) {
	w, box := mailWorld(t)
	w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	b := &browser{w: w, address: "10.8.2.1"}
	for range linkLimitAddress {
		require.Equal(t, http.StatusAccepted, b.do(http.MethodPost, "/console/auth/forgot", `{"email":"ana@empresa.com"}`).Code)
		box.all()
	}
	assert.Len(t, box.all(), linkLimitEmail)
	assertErrorCode(t, b.do(http.MethodPost, "/console/auth/forgot", `{"email":"ana@empresa.com"}`), http.StatusTooManyRequests, apierror.ErrGenRateLimited)
}

func TestSignupConfirmsTheEmail(t *testing.T) {
	w, box := mailWorld(t)
	b := &browser{w: w, address: "10.8.3.1"}
	rec := b.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", consolePassword))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	b.adopt(t, rec)
	first := box.link(t, "bia@loja.com", "confirmar")

	// Until then the account works, but lets nobody else in.
	colleague := `{"email":"caio@loja.com","role":"owner","password":"` + consolePassword + `"}`
	var session struct {
		User consoleauth.User `json:"user"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &session))
	key := `{"name":"erp","owner":"` + session.User.OwnerID + `","scopes":["reconciliation:read"],"expires_at":"2027-06-01T00:00:00Z"}`
	assert.Equal(t, http.StatusOK, b.do(http.MethodGet, "/reconciliation/sources", "").Code)
	assertErrorCode(t, b.do(http.MethodPost, "/console/users", colleague), http.StatusForbidden, apierror.ErrConEmailUnverified)
	assertErrorCode(t, b.do(http.MethodPost, "/api-keys", key), http.StatusForbidden, apierror.ErrConEmailUnverified)

	// A second link takes the place of the first.
	require.Equal(t, http.StatusAccepted, b.do(http.MethodPost, "/console/auth/verify/resend", `{}`).Code)
	second := box.link(t, "bia@loja.com", "confirmar")
	anybody := &browser{w: w, address: "10.8.3.2"}
	assertErrorCode(t, anybody.do(http.MethodPost, "/console/auth/verify", tokenBody(first)), http.StatusBadRequest, apierror.ErrConLinkInvalid)
	require.Equal(t, http.StatusNoContent, anybody.do(http.MethodPost, "/console/auth/verify", tokenBody(second)).Code)

	assert.Contains(t, b.do(http.MethodGet, "/console/auth/me", "").Body.String(), `"verified_at"`)
	assert.Equal(t, http.StatusCreated, b.do(http.MethodPost, "/console/users", colleague).Code)
	assert.Equal(t, http.StatusCreated, b.do(http.MethodPost, "/api-keys", key).Code)
	sent := len(box.all())
	assert.Equal(t, http.StatusAccepted, b.do(http.MethodPost, "/console/auth/verify/resend", `{}`).Code)
	assert.Len(t, box.all(), sent, "a confirmed address needs no link")
}

// The operator's people were vouched for by the master key, and predate this check.
func TestOperatorNeedsNoConfirmation(t *testing.T) {
	w, _ := mailWorld(t)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	assert.Equal(t, http.StatusCreated, b.do(http.MethodPost, "/console/users",
		`{"email":"caio@empresa.com","role":"viewer","password":"`+consolePassword+`"}`).Code)
}

func TestWithoutEmailNothingIsAskedOfAnybody(t *testing.T) {
	w := signupWorld(t)
	b := &browser{w: w, address: "10.8.4.1"}
	assertErrorCode(t, b.do(http.MethodPost, "/console/auth/forgot", `{"email":"ana@empresa.com"}`),
		http.StatusServiceUnavailable, apierror.ErrConEmailUnavailable)
	rec := b.do(http.MethodPost, consoleSignup, signupBody("bia@loja.com", consolePassword))
	b.adopt(t, rec)
	assert.Equal(t, http.StatusCreated, b.do(http.MethodPost, "/console/users",
		`{"email":"caio@loja.com","role":"viewer","password":"`+consolePassword+`"}`).Code)
}

func TestGuessingLinksIsLimited(t *testing.T) {
	w, _ := mailWorld(t)
	b := &browser{w: w, address: "10.8.5.1"}
	for i := range loginLimitAddress {
		require.Equal(t, http.StatusBadRequest, b.do(http.MethodPost, "/console/auth/verify", tokenBody(strings.Repeat("x", i%40+1))).Code)
	}
	assertErrorCode(t, b.do(http.MethodPost, "/console/auth/verify", tokenBody("x")), http.StatusTooManyRequests, apierror.ErrGenRateLimited)
}
