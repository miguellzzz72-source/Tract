package api

import (
	"net/http"
	"strings"
	"testing"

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
