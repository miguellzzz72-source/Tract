package api

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/internal/push"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newNoticeWorld is a deployment that sends notices to a phone company of its own.
func newNoticeWorld(t *testing.T) (w *isolationWorld, company *httptest.Server, arrived *[]string, answer *int) {
	t.Helper()
	arrived, answer = &[]string{}, new(int)
	*answer = http.StatusCreated
	company = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		*arrived = append(*arrived, r.URL.Path)
		rw.WriteHeader(*answer)
	}))
	t.Cleanup(company.Close)
	w = newIsolationWorld(t, nil, false)
	w.router = NewAPI(w.core).WithReconciliation(w.stores).WithReconciliationLedger(w.ledger).WithConsole(w.console).WithWebhooks(w.webhooks).
		WithBilling(billing.NewService(billing.NewMemoryStore(), billing.Config{DefaultOwner: "operator_" + w.tag, SignupEnabled: true})).
		WithNotices(push.NewService(push.NewMemoryStore(), push.Config{Host: strings.TrimPrefix(company.URL, "http://"), Client: company.Client()})).Router()
	return w, company, arrived, answer
}

func subscription(t *testing.T, endpoint string) string {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	text := base64.RawURLEncoding.EncodeToString
	return fmt.Sprintf(`{"endpoint":%q,"keys":{"p256dh":%q,"auth":%q}}`, endpoint, text(key.PublicKey().Bytes()), text(make([]byte, 16)))
}

func TestNoticeOfTheDayOnAPhone(t *testing.T) {
	w, company, arrived, answer := newNoticeWorld(t)
	mine, other := w.signUp(t, "a", "7331"), w.signUp(t, "b", "2112")
	ana := w.signIn(t, mine.owner, "ana@cliente.com", consoleauth.RoleViewer)
	leo := w.signIn(t, mine.owner, "leo@cliente.com", consoleauth.RoleOwner)
	stranger := w.signIn(t, other.owner, "dono@outro.com", consoleauth.RoleOwner)

	rec := ana.do(http.MethodPost, "/console/devices", `{"name":"Celular","show_money":true,"subscription":`+subscription(t, company.URL+"/ana")+`}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "/ana", "the address of the phone stays in the server")
	var device struct {
		ID string `json:"device_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &device))

	path := "/console/devices/" + device.ID
	require.Equal(t, http.StatusNoContent, ana.do(http.MethodPost, path+"/test", "").Code)
	assert.Equal(t, []string{"/ana"}, *arrived)

	// Nobody else touches it: not a stranger, and not the owner of the account either.
	for _, who := range []*browser{leo, stranger} {
		assert.NotContains(t, who.do(http.MethodGet, "/console/devices", "").Body.String(), device.ID)
		assertErrorCode(t, who.do(http.MethodPost, path+"/test", ""), http.StatusNotFound, apierror.ErrConDeviceNotFound)
		assertErrorCode(t, who.do(http.MethodPut, path, `{"show_money":false}`), http.StatusNotFound, apierror.ErrConDeviceNotFound)
		assertErrorCode(t, who.do(http.MethodDelete, path, ""), http.StatusNotFound, apierror.ErrConDeviceNotFound)
	}
	assert.Len(t, *arrived, 1)
	assertErrorCode(t, w.do(http.MethodGet, "/console/devices", mine.key, "", "", nil), http.StatusForbidden, apierror.ErrAuthUnknownResource)
	assertErrorCode(t, w.do(http.MethodGet, "/console/today", mine.key, "", "", nil), http.StatusForbidden, apierror.ErrAuthUnknownResource)
	assert.Equal(t, http.StatusUnauthorized, (&browser{w: w}).do(http.MethodGet, "/console/today", "").Code)

	assert.Equal(t, http.StatusNoContent, ana.do(http.MethodPut, path, `{"show_money":false}`).Code)
	assertErrorCode(t, ana.do(http.MethodPut, path, `{}`), http.StatusBadRequest, apierror.ErrGenMalformedRequest)
	list := ana.do(http.MethodGet, "/console/devices", "").Body.String()
	assert.Contains(t, list, `"show_money":false`)
	assert.Contains(t, list, `"public_key":"B`)

	*answer = http.StatusInternalServerError
	assertErrorCode(t, ana.do(http.MethodPost, path+"/test", ""), http.StatusBadGateway, apierror.ErrConNoticeRefused)
	*answer = http.StatusGone
	assertErrorCode(t, ana.do(http.MethodPost, path+"/test", ""), http.StatusGone, apierror.ErrConDeviceGone)
	assertErrorCode(t, ana.do(http.MethodDelete, path, ""), http.StatusNotFound, apierror.ErrConDeviceNotFound)

	bad := ana.do(http.MethodPost, "/console/devices", `{"subscription":`+subscription(t, "http://169.254.169.254/latest")+`}`)
	assertErrorCode(t, bad, http.StatusBadRequest, apierror.ErrGenValidation)
}

func TestTodayIsOfTheAccount(t *testing.T) {
	w, _, _, _ := newNoticeWorld(t)
	ana, stranger := w.signIn(t, "acct_a"+w.tag, "ana@cliente.com", consoleauth.RoleOwner), w.signIn(t, "acct_b"+w.tag, "dono@outro.com", consoleauth.RoleOwner)
	read := func(b *browser) (out struct {
		Today struct {
			Lines int
			Found struct {
				Cases int
				Money []struct{ Amount string }
			}
		}
		Notice *push.Message
	}) {
		rec := b.do(http.MethodGet, "/console/today", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out
	}
	assert.Nil(t, read(ana).Notice)

	rec := ana.do(http.MethodPost, "/reconciliation/sources", `{"name":"Banco","kind":"push","currency":"BRL","precision":100}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var src struct {
		ID string `json:"source_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &src))
	rec = ana.do(http.MethodPost, "/reconciliation/sources/"+src.ID+"/records", `[{"external_id":"1","amount":"310.00","date":"2026-12-05","description":"Pix"}]`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	rec = ana.do(http.MethodPost, "/reconciliation/sources/"+src.ID+"/match", `{}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	got := read(ana)
	assert.Equal(t, 1, got.Today.Lines)
	assert.Equal(t, 1, got.Today.Found.Cases)
	require.Len(t, got.Today.Found.Money, 1)
	assert.Equal(t, "310.00", got.Today.Found.Money[0].Amount)
	require.NotNil(t, got.Notice)
	assert.Equal(t, push.Message{Title: "1 caso novo para ver", Body: "R$ 310,00 fora do lugar. 0 de 1 linha com par.", URL: "#/achados"}, *got.Notice)

	theirs := read(stranger)
	assert.Zero(t, theirs.Today.Lines+theirs.Today.Found.Cases)
	assert.Nil(t, theirs.Notice)
}
