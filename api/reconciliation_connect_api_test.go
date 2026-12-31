package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// connectStub answers the provider's statement endpoint per token.
func connectStub(t *testing.T, answers map[string]string, reject map[string]int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if code, ok := reject[token]; ok {
			w.WriteHeader(code)
			_, _ = fmt.Fprint(w, `{"error":"Token de autenticação inválido ou ausente."}`)
			return
		}
		body, ok := answers[token]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"error":"token desconhecido"}`)
			return
		}
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// reconMatchRouterWithProvider builds the reconciliation router with a connector
// pointed at a stub server.
func reconMatchRouterWithProvider(store reconciliation.Store, srv *httptest.Server) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{
		reconStores: oneAccount(store),
		reconLedger: stubCandidates{},
		reconHTTP: &reconciliation.HTTPProvider{
			Client: &http.Client{
				// The connector builds its own documented URL; the transport only
				// swaps the host, so the URL building under test is untouched.
				Transport: stubTransport{srv.URL},
			},
		},
	}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationMatchRoutes(router)
	apiInstance.registerReconciliationConnectRoutes(router)
	return router
}

// stubTransport sends every request to the stub, keeping path and query.
type stubTransport struct{ base string }

func (s stubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base, err := url.Parse(s.base)
	if err != nil {
		return nil, err
	}
	target := *req
	u := *req.URL
	u.Scheme = base.Scheme
	u.Host = base.Host
	target.URL = &u
	target.Host = base.Host
	return http.DefaultTransport.RoundTrip(&target)
}

// TestConnectAbacatePayRouteOnboardsWithOneField is the whole point of the route:
// a token, and nothing else to get wrong.
func TestConnectAbacatePayRouteOnboardsWithOneField(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	srv := connectStub(t, map[string]string{
		"tok_bom": `{"data":[{"id":"tran_a","currency":"BRL",
			"createdAt":"2026-09-29T14:32:10Z","checkoutId":"bill_ref","movements":[
			{"amount":10000,"balanceEffect":"credit"}]}],"success":true,
			"pagination":{"hasMore":false,"next":null}}`,
	}, nil)
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/abacatepay",
		[]byte(`{"token":"tok_bom"}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out struct {
		Source struct {
			SourceID  string `json:"source_id"`
			Name      string `json:"name"`
			Kind      string `json:"kind"`
			Currency  string `json:"currency"`
			Precision int    `json:"precision"`
			Active    bool   `json:"active"`
			Config    struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			} `json:"config"`
		} `json:"source"`
		FirstPull struct {
			Records    int    `json:"records"`
			RunID      string `json:"run_id"`
			Matched    int    `json:"matched"`
			Unmatched  int    `json:"unmatched"`
			SourceName string `json:"source_name"`
		} `json:"first_pull"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())

	assert.NotEmpty(t, out.Source.SourceID)
	assert.Equal(t, "abacatepay", out.Source.Kind)
	assert.Equal(t, "BRL", out.Source.Currency)
	assert.Equal(t, 100, out.Source.Precision)
	assert.True(t, out.Source.Active)
	// The fields the connector owns must not appear as client configuration.
	assert.Empty(t, out.Source.Config.URL)

	// The credential is never returned, not even here.
	assert.NotContains(t, rec.Body.String(), "tok_bom")
	assert.Equal(t, reconciliation.SecretMask, out.Source.Config.Headers["Authorization"])

	// The first pull already ran, so the client sees the result now.
	assert.Equal(t, 1, out.FirstPull.Records)
	assert.NotEmpty(t, out.FirstPull.RunID, "the client needs the run to go and look")
}

// TestConnectAbacatePayRouteRejectsABadTokenWithoutCreatingAnything is the
// property that makes onboarding trustworthy: a wrong token answers now, and leaves
// no source behind to fail every morning.
func TestConnectAbacatePayRouteRejectsABadTokenWithoutCreatingAnything(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	srv := connectStub(t, nil, map[string]int{"tok_ruim": http.StatusUnauthorized})
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/abacatepay",
		[]byte(`{"token":"tok_ruim"}`), "application/json")

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_PROVIDER_REJECTED")

	list := reconDo(t, router, http.MethodGet, "/reconciliation/sources", nil, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	assert.NotContains(t, list.Body.String(), "source_id",
		"a failed connection must not leave a source behind")
}

// TestConnectAbacatePayRouteSeparatesProviderDownFromBadToken keeps the client from
// regenerating a key that was fine.
func TestConnectAbacatePayRouteSeparatesProviderDownFromBadToken(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	srv := connectStub(t, nil, map[string]int{"tok_bom": http.StatusInternalServerError})
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/abacatepay",
		[]byte(`{"token":"tok_bom"}`), "application/json")

	assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_PROVIDER_UNREACHABLE")
	assert.NotContains(t, rec.Body.String(), "RECON_PROVIDER_REJECTED")
}

// TestConnectAbacatePayRouteRejectsAnEmptyToken checks the validation happens before
// any network call.
func TestConnectAbacatePayRouteRejectsAnEmptyToken(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	srv := connectStub(t, nil, nil)
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/abacatepay",
		[]byte(`{"token":""}`), "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	rec = reconDo(t, router, http.MethodPost, "/reconciliation/connect/abacatepay",
		[]byte(`{}`), "application/json")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

// TestConnectMercadoPagoRouteOnboardsAndMasksToken covers the connector whose
// payload is payments, not raw balance movements: one access token is enough and
// the first pull already reports what arrived.
func TestConnectMercadoPagoRouteOnboardsAndMasksToken(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	srv := connectStub(t, map[string]string{
		"tok_mp": `{"paging":{"total":1},"results":[{
			"id":123,"status":"approved","transaction_amount":100.50,
			"currency_id":"BRL","date_created":"2026-10-01T10:00:00Z"}]}`,
	}, nil)
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/mercadopago",
		[]byte(`{"token":"tok_mp","name":"Loja MP"}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out struct {
		Source struct {
			SourceID  string `json:"source_id"`
			Name      string `json:"name"`
			Kind      string `json:"kind"`
			Currency  string `json:"currency"`
			Precision int    `json:"precision"`
			Active    bool   `json:"active"`
			Config    struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			} `json:"config"`
		} `json:"source"`
		FirstPull struct {
			Records int `json:"records"`
		} `json:"first_pull"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())

	assert.NotEmpty(t, out.Source.SourceID)
	assert.Equal(t, "mercadopago", out.Source.Kind)
	assert.Equal(t, "Loja MP", out.Source.Name)
	assert.Equal(t, "BRL", out.Source.Currency)
	assert.Equal(t, 100, out.Source.Precision)
	assert.True(t, out.Source.Active)
	assert.Empty(t, out.Source.Config.URL)
	assert.NotContains(t, rec.Body.String(), "tok_mp")
	assert.Equal(t, reconciliation.SecretMask, out.Source.Config.Headers["Authorization"])
	assert.Equal(t, 1, out.FirstPull.Records)
}

func TestConnectMercadoPagoRouteRejectsBadTokenWithoutSource(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	srv := connectStub(t, nil, map[string]int{"tok_ruim": http.StatusUnauthorized})
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/mercadopago",
		[]byte(`{"token":"tok_ruim"}`), "application/json")
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_PROVIDER_REJECTED")

	list := reconDo(t, router, http.MethodGet, "/reconciliation/sources", nil, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	assert.NotContains(t, list.Body.String(), "source_id")
}

// TestConnectAsaasRouteOnboardsWithAccessToken pins the access_token header on
// the wire, never a Bearer Authorization, and keeps the API key out of the
// response.
func TestConnectAsaasRouteOnboardsWithAccessToken(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("access_token"); got != "asaas_bom" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"errors":[{"code":"invalid_access_token","description":"chave inválida"}]}`)
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Errorf("Asaas request carried Authorization: %q", r.Header.Get("Authorization"))
		}
		if r.URL.Path == "/v3/payments" { // What is still open, after the statement.
			_, _ = fmt.Fprint(w, `{"hasMore":false,"data":[]}`)
			return
		}
		if r.URL.Path != "/v3/financialTransactions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = fmt.Fprint(w, `{"object":"list","hasMore":false,"totalCount":1,"limit":100,"offset":0,"data":[
			{"object":"financialTransaction","id":"ftn_1","value":100.00,"type":"PAYMENT_RECEIVED",
			 "date":"2026-12-15","description":"Cobrança recebida","paymentId":"pay_1"}]}`)
	}))
	defer srv.Close()
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/asaas",
		[]byte(`{"token":"asaas_bom"}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out struct {
		Source struct {
			SourceID  string `json:"source_id"`
			Name      string `json:"name"`
			Kind      string `json:"kind"`
			Currency  string `json:"currency"`
			Precision int    `json:"precision"`
			Active    bool   `json:"active"`
			Config    struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			} `json:"config"`
		} `json:"source"`
		FirstPull struct {
			Records int `json:"records"`
		} `json:"first_pull"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())

	assert.NotEmpty(t, out.Source.SourceID)
	assert.Equal(t, "asaas", out.Source.Kind)
	assert.Equal(t, "Asaas", out.Source.Name)
	assert.Equal(t, "BRL", out.Source.Currency)
	assert.Equal(t, 100, out.Source.Precision)
	assert.True(t, out.Source.Active)
	assert.Empty(t, out.Source.Config.URL)
	assert.NotContains(t, rec.Body.String(), "asaas_bom")
	assert.Equal(t, reconciliation.SecretMask, out.Source.Config.Headers["access_token"])
	assert.Equal(t, 1, out.FirstPull.Records)
}

func TestConnectAsaasRouteRejectsBadKeyWithoutSource(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, `{"errors":[{"code":"invalid_access_token","description":"chave inválida"}]}`)
	}))
	defer srv.Close()
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/asaas",
		[]byte(`{"token":"asaas_bad"}`), "application/json")
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_PROVIDER_REJECTED")

	list := reconDo(t, router, http.MethodGet, "/reconciliation/sources", nil, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	assert.NotContains(t, list.Body.String(), "source_id")
}

// TestConnectPagarMeRouteOnboardsWithBasicAuth pins the Basic credential on the
// wire and keeps the secret out of the response.
func TestConnectPagarMeRouteOnboardsWithBasicAuth(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("sk_test_123:"))
	expectedAuth := "Basic " + encoded
	store := reconciliation.NewMemoryStore()
	now := time.Now().UTC().Format(time.RFC3339)
	srv := connectStub(t, map[string]string{
		expectedAuth: fmt.Sprintf(`{"data":[{"id":"1","status":"paid","type":"credit",
			"amount":1000,"fee":0,"charge_id":"ch_1","payment_date":%q}],"paging":{}}`, now),
	}, nil)
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/pagarme",
		[]byte(`{"token":"sk_test_123"}`), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var out struct {
		Source struct {
			SourceID  string `json:"source_id"`
			Name      string `json:"name"`
			Kind      string `json:"kind"`
			Currency  string `json:"currency"`
			Precision int    `json:"precision"`
			Active    bool   `json:"active"`
			Config    struct {
				URL     string            `json:"url"`
				Headers map[string]string `json:"headers"`
			} `json:"config"`
		} `json:"source"`
		FirstPull struct {
			Records int `json:"records"`
		} `json:"first_pull"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())

	assert.NotEmpty(t, out.Source.SourceID)
	assert.Equal(t, "pagarme", out.Source.Kind)
	assert.Equal(t, "Pagar.me", out.Source.Name)
	assert.Equal(t, "BRL", out.Source.Currency)
	assert.Equal(t, 100, out.Source.Precision)
	assert.True(t, out.Source.Active)
	assert.Empty(t, out.Source.Config.URL)
	assert.NotContains(t, rec.Body.String(), "sk_test_123")
	assert.NotContains(t, rec.Body.String(), encoded)
	assert.Equal(t, reconciliation.SecretMask, out.Source.Config.Headers["Authorization"])
	assert.Equal(t, 1, out.FirstPull.Records)
}

func TestConnectPagarMeRouteRejectsBadKeyWithoutSource(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	encoded := base64.StdEncoding.EncodeToString([]byte("sk_bad:"))
	srv := connectStub(t, nil, map[string]int{"Basic " + encoded: http.StatusUnauthorized})
	router := reconMatchRouterWithProvider(store, srv)

	rec := reconDo(t, router, http.MethodPost, "/reconciliation/connect/pagarme",
		[]byte(`{"token":"sk_bad"}`), "application/json")
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_PROVIDER_REJECTED")

	list := reconDo(t, router, http.MethodGet, "/reconciliation/sources", nil, "")
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	assert.NotContains(t, list.Body.String(), "source_id")
}
