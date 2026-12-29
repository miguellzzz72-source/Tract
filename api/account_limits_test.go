package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const connectOKStatement = `{"data":[{"id":"tran_a","currency":"BRL","createdAt":"2026-09-29T14:32:10Z",
	"checkoutId":"bill_ref","movements":[{"amount":10000,"balanceEffect":"credit"}]}],"success":true,
	"pagination":{"hasMore":false,"next":null}}`

// connectOKProvider answers one statement line to the token tok_ok.
func connectOKProvider(t *testing.T) *reconciliation.HTTPProvider {
	t.Helper()
	srv := connectStub(t, map[string]string{"tok_ok": connectOKStatement}, nil)
	return &reconciliation.HTTPProvider{Client: &http.Client{Transport: stubTransport{srv.URL}}}
}

func TestAccountSourceLimits(t *testing.T) {
	a := Api{reconStores: reconciliation.NewMemoryStores(), reconLedger: &spyLedger{}, reconHTTP: connectOKProvider(t)}
	account, operator := callerRouter(a, "acct_x"), callerRouter(a, "")
	slow := []byte(strings.Replace(sourceBody("lento"), `{`, `{"config":{"timeout_sec":3600},`, 1))
	const sources, connect = "/reconciliation/sources", "/reconciliation/connect/abacatepay"

	rec := reconDo(t, account, http.MethodPost, sources, slow, "application/json")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, string(apierror.ErrGenValidation), reconErrorCodeOf(t, rec))

	for range 20 {
		createReconSource(t, account, fileSourceBody)
	}
	for path, body := range map[string]string{sources: fileSourceBody, connect: `{"token":"tok_ok"}`} {
		rec = reconDo(t, account, http.MethodPost, path, []byte(body), "application/json")
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s: %s", path, rec.Body.String())
		assert.Equal(t, string(apierror.ErrReconAccountLimit), reconErrorCodeOf(t, rec))
	}

	// The operator has neither limit.
	rec = reconDo(t, operator, http.MethodPost, sources, slow, "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	for range 25 {
		createReconSource(t, operator, fileSourceBody)
	}
}

func TestConnectIsBilledToTheAccount(t *testing.T) {
	asked := 0
	hooks := func(*http.Request) { asked++ }
	svc := billing.NewService(billing.NewMemoryStore(), billing.Config{DefaultOwner: "empresa"})
	provider := connectOKProvider(t)
	provider.Client.Transport = watchedTransport{provider.Client.Transport, hooks}
	a := Api{reconStores: reconciliation.NewMemoryStores(), reconLedger: &spyLedger{}, reconHTTP: provider,
		billing: svc, billingOwner: svc.DefaultOwner()}
	used := func(owner string) int64 {
		t.Helper()
		usage, _, err := svc.Usage(t.Context(), owner, 1)
		require.NoError(t, err)
		return usage.Lines
	}
	connect := func(owner, provider string) *httptest.ResponseRecorder {
		return reconDo(t, callerRouter(a, owner), http.MethodPost, "/reconciliation/connect/"+provider,
			[]byte(`{"token":"tok_ok"}`), "application/json")
	}

	for _, owner := range []string{"acct_x", ""} {
		rec := connect(owner, "abacatepay")
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		assert.Equal(t, "1", rec.Header().Get("X-Tract-Usage-Lines"))
	}
	assert.Equal(t, int64(1), used("acct_x"))
	assert.Equal(t, int64(1), used("empresa"))

	_, err := svc.RecordUsage(t.Context(), "acct_x", 1000)
	require.NoError(t, err)

	// Too many lines to match in one pass is an error, and the lines are stored.
	provider.Client.Transport = answering(`{"data":[{"id":"tran_big","currency":"BRL","createdAt":"2026-09-29T14:32:10Z",
		"movements":[` + strings.Repeat(`{"amount":1,"balanceEffect":"credit"},`, 20000) + `{"amount":1,"balanceEffect":"credit"}]}],
		"success":true,"pagination":{"hasMore":false}}`)
	rec := connect("acct_big", "abacatepay")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Equal(t, int64(20001), used("acct_big"))

	provider.Client.Transport = watchedTransport{answering(""), hooks}
	asked = 0
	for _, name := range []string{"abacatepay", "stripe", "mercadopago", "pagarme", "asaas"} {
		rec := connect("acct_x", name)
		require.Equal(t, http.StatusPaymentRequired, rec.Code, "%s: %s", name, rec.Body.String())
		assert.Equal(t, string(apierror.ErrBillQuotaExceeded), reconErrorCodeOf(t, rec))
	}
	assert.Zero(t, asked, "an account over its quota must not reach the provider")
	sources, err := a.reconStores.For("acct_x").Sources(t.Context(), false, 0, 0)
	require.NoError(t, err)
	assert.Len(t, sources, 1)
}

type answering string

func (body answering) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(body))), Request: r}, nil
}

type watchedTransport struct {
	next http.RoundTripper
	seen func(*http.Request)
}

func (w watchedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w.seen(r)
	return w.next.RoundTrip(r)
}
