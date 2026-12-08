/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract/reconciliation"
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
		recon:       store,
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
