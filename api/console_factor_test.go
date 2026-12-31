package api

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// phoneCode is what an authenticator app would show, computed apart from the server's code.
func phoneCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	require.NoError(t, err)
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	at4 := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at4:])&0x7fffffff)%1000000)
}

func loginBody(email, password, code string) string {
	return fmt.Sprintf(`{"email":%q,"password":%q,"code":%q}`, email, password, code)
}

// enableFactor turns the factor on through the API, with the code of the previous step so
// that the current one is still good for signing in.
func (b *browser) enableFactor(t *testing.T) (secret string, recovery []string) {
	t.Helper()
	rec := b.do(http.MethodPost, "/console/auth/second-factor", fmt.Sprintf(`{"password":%q}`, consolePassword))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	secret = stringField(t, rec.Body.Bytes(), "secret")
	var drawn struct {
		QR struct {
			Size int    `json:"size"`
			Path string `json:"path"`
		} `json:"qr"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &drawn))
	assert.Greater(t, drawn.QR.Size, 20)
	assert.True(t, strings.HasPrefix(drawn.QR.Path, "M0 0h7v1h-7z"), "a QR code starts with the edge of a finder: %.40s", drawn.QR.Path)

	rec = b.do(http.MethodPost, "/console/auth/second-factor/enable",
		fmt.Sprintf(`{"code":%q}`, phoneCode(t, secret, time.Now().Add(-30*time.Second))))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var out struct {
		Codes []string `json:"recovery_codes"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	require.Len(t, out.Codes, 10)
	return secret, out.Codes
}

func TestConsoleSecondFactor(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	b := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner)
	secret, recovery := b.enableFactor(t)
	assert.Contains(t, b.do(http.MethodGet, "/console/auth/me", "").Body.String(), `"second_factor_at"`)

	const login = "/console/auth/login"
	other := &browser{w: w, address: "10.9.0.1"}
	assertErrorCode(t, other.do(http.MethodPost, login, credentials("ana@empresa.com", consolePassword)), http.StatusForbidden, apierror.ErrConCodeRequired)
	assertErrorCode(t, other.do(http.MethodPost, login, credentials("ana@empresa.com", "errada errada")), http.StatusUnauthorized, apierror.ErrAuthInvalidCredentials)
	assertErrorCode(t, other.do(http.MethodPost, login, loginBody("ana@empresa.com", consolePassword, "000000")), http.StatusForbidden, apierror.ErrConCodeInvalid)
	assert.Equal(t, http.StatusOK, other.do(http.MethodPost, login, loginBody("ana@empresa.com", consolePassword, phoneCode(t, secret, time.Now()))).Code)
	rec := other.do(http.MethodPost, login, loginBody("ana@empresa.com", consolePassword, recovery[0]))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	other.adopt(t, rec)

	off := func(password, code string) string { return fmt.Sprintf(`{"password":%q,"code":%q}`, password, code) }
	const disable = "/console/auth/second-factor/disable"
	assertErrorCode(t, other.do(http.MethodPost, disable, off("errada errada", recovery[1])), http.StatusForbidden, apierror.ErrConWrongPassword)
	assertErrorCode(t, other.do(http.MethodPost, disable, off(consolePassword, recovery[0])), http.StatusForbidden, apierror.ErrConCodeInvalid)
	assert.Equal(t, http.StatusNoContent, other.do(http.MethodPost, disable, off(consolePassword, recovery[1])).Code)
	assert.Equal(t, http.StatusOK, other.do(http.MethodPost, login, credentials("ana@empresa.com", consolePassword)).Code)
}

// Somebody with the password may guess from as many addresses as they like.
func TestWrongCodesAreLimitedAcrossAddresses(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner).enableFactor(t)
	for i := range codeLimitEmail {
		b := &browser{w: w, address: fmt.Sprintf("10.9.1.%d", i+1)}
		assertErrorCode(t, b.do(http.MethodPost, "/console/auth/login", loginBody("ana@empresa.com", consolePassword, "000000")),
			http.StatusForbidden, apierror.ErrConCodeInvalid)
	}
	b := &browser{w: w, address: "10.9.1.200"}
	assertErrorCode(t, b.do(http.MethodPost, "/console/auth/login", loginBody("Ana@empresa.com", consolePassword, "000000")),
		http.StatusTooManyRequests, apierror.ErrGenRateLimited)
}

// Without the password there is nothing to spend, so nobody can lock a person out.
func TestWrongPasswordsDoNotSpendTheCodes(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	secret, _ := w.signIn(t, reconciliation.DefaultOwner, "ana@empresa.com", consoleauth.RoleOwner).enableFactor(t)
	for i := range codeLimitEmail + 5 {
		b := &browser{w: w, address: fmt.Sprintf("10.9.2.%d", i+1)}
		require.Equal(t, http.StatusUnauthorized, b.do(http.MethodPost, "/console/auth/login", loginBody("ana@empresa.com", "errada errada", "000000")).Code)
	}
	b := &browser{w: w, address: "10.9.2.200"}
	assert.Equal(t, http.StatusOK, b.do(http.MethodPost, "/console/auth/login", loginBody("ana@empresa.com", consolePassword, phoneCode(t, secret, time.Now()))).Code)
}

func TestOwnerResetsTheFactorOfAColleague(t *testing.T) {
	w := newIsolationWorld(t, nil, false)
	ana := w.signIn(t, "acct_1", "ana@loja.com", consoleauth.RoleOwner)
	bia := w.signIn(t, "acct_1", "bia@loja.com", consoleauth.RoleFinance)
	stranger := w.signIn(t, "acct_2", "zoe@outra.com", consoleauth.RoleOwner)
	bia.enableFactor(t)
	path := "/console/users/" + bia.userID(t)
	const reset = `{"second_factor":false}`

	assertErrorCode(t, stranger.do(http.MethodPut, path, reset), http.StatusNotFound, apierror.ErrConUserNotFound)
	assert.Equal(t, http.StatusForbidden, bia.do(http.MethodPut, path, reset).Code)
	assertErrorCode(t, ana.do(http.MethodPut, path, `{"second_factor":true}`), http.StatusBadRequest, apierror.ErrGenValidation)
	assertErrorCode(t, ana.do(http.MethodPut, path, `{"second_factor":false,"role":"owner"}`), http.StatusBadRequest, apierror.ErrGenValidation)
	assertErrorCode(t, ana.do(http.MethodPut, "/console/users/"+ana.userID(t), reset), http.StatusBadRequest, apierror.ErrGenValidation)
	require.Equal(t, http.StatusNoContent, ana.do(http.MethodPut, path, reset).Code)
	b := &browser{w: w, address: "10.9.3.1"}
	assert.Equal(t, http.StatusOK, b.do(http.MethodPost, "/console/auth/login", credentials("bia@loja.com", consolePassword)).Code)
}
