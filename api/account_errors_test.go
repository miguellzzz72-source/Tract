package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// internalDetail is what an answer to an account must not contain.
var internalDetail = []string{"127.0.0.1", "::1", "10.0.0.9", "10.0.0.2", "lookup", "dial", "public", "no such host", "refused"}

// TestPullErrorsDoNotDescribeTheNetwork: an account chooses the host of an http source.
// If the answer said why it cannot be reached, asking for one name after another would
// map the internal network.
func TestPullErrorsDoNotDescribeTheNetwork(t *testing.T) {
	a := Api{reconStores: reconciliation.NewMemoryStores(), reconLedger: &spyLedger{}}
	// pull returns the answer and what is stored about the ingest.
	pull := func(owner, host string) (string, string) {
		t.Helper()
		router := callerRouter(a, owner)
		id := createReconSource(t, router, fmt.Sprintf(`{"name":"erp","kind":"http","currency":"BRL","precision":100,
			"config":{"url":"http://%s:1/x","allowed_hosts":[%q]}}`, host, host))
		rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/pull", nil, "application/json")
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		ingests, err := a.reconStores.For(owner).Ingests(t.Context(), id, "", 0, 0)
		require.NoError(t, err)
		require.Len(t, ingests, 1)
		return rec.Body.String(), ingests[0].Error
	}

	internal, storedInternal := pull("acct_x", "localhost") // a name that resolves to this machine
	missing, storedMissing := pull("acct_x", "nao-existe.invalid")
	for _, text := range []string{internal, missing} {
		for _, detail := range internalDetail {
			assert.NotContains(t, text, detail)
		}
	}
	assert.NotEmpty(t, storedInternal)
	assert.Equal(t, storedMissing, storedInternal, "the difference would tell which internal names exist")

	// The operator is the one who can use the detail.
	_, stored := pull("", "localhost")
	assert.Contains(t, stored, "address is not public")
}

func TestConnectErrorsDoNotDescribeTheNetwork(t *testing.T) {
	unreachable := unreachableTransport{&net.OpError{Op: "dial", Net: "tcp",
		Addr: &net.TCPAddr{IP: net.IPv4(10, 0, 0, 9), Port: 443},
		Err:  errors.New("lookup api.abacatepay.com on 10.0.0.2:53: connection refused")}}
	a := Api{reconStores: reconciliation.NewMemoryStores(), reconLedger: &spyLedger{},
		reconHTTP: &reconciliation.HTTPProvider{Client: &http.Client{Transport: unreachable}}}
	for _, provider := range []string{"abacatepay", "stripe", "mercadopago", "pagarme", "asaas"} {
		rec := reconDo(t, callerRouter(a, "acct_x"), http.MethodPost, "/reconciliation/connect/"+provider,
			[]byte(`{"token":"tok"}`), "application/json")
		require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
		assert.Equal(t, string(apierror.ErrReconProviderUnreachable), reconErrorCodeOf(t, rec))
		for _, detail := range internalDetail {
			assert.NotContains(t, rec.Body.String(), detail, provider)
		}
	}
	rec := reconDo(t, callerRouter(a, ""), http.MethodPost, "/reconciliation/connect/abacatepay", []byte(`{"token":"tok"}`), "application/json")
	assert.Contains(t, rec.Body.String(), "10.0.0.9", "the operator still sees the cause")
}

type unreachableTransport struct{ err error }

func (u unreachableTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, u.err }

// unwritable is a database that went away between the pull and the write.
type unwritable struct{ reconciliation.Stores }

type unwritableStore struct{ reconciliation.Store }

func (u unwritable) For(owner string) reconciliation.Store {
	return unwritableStore{u.Stores.For(owner)}
}

func (unwritableStore) AppendRecords(context.Context, []*reconciliation.Record) (int, int, error) {
	return 0, 0, errors.New("append records: dial tcp 10.0.0.9:5432: connection refused")
}

func TestStorageErrorsDoNotDescribeTheNetwork(t *testing.T) {
	a := Api{reconStores: unwritable{reconciliation.NewMemoryStores()}, reconLedger: &spyLedger{}}
	router := callerRouter(a, "acct_x")
	id := createReconSource(t, router, fileSourceBody)
	body, contentType := form("x.csv", "id,valor,data\nTX-1,\"1,00\",2026-01-05\n", nil)
	rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", []byte(body), contentType)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "could not be stored")
	for _, detail := range internalDetail {
		assert.NotContains(t, rec.Body.String(), detail)
	}
}
