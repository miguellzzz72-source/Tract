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
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

const testWebhookSecret = "f72179170ec5a0c845c0fcd18457e241006d09363b2d2a7d296d7bffbcd027c4"

// webhookRouter builds a router whose receiver uses a known secret and records the
// pulls it triggers instead of performing them.
func webhookRouter(t *testing.T, store *reconciliation.MemoryStore, sourceID string) (*gin.Engine, *[]string) {
	t.Helper()

	pulled := &[]string{}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{
		recon:       store,
		reconLedger: stubCandidates{},
		reconWebhookSecret: func() string {
			return testWebhookSecret
		},
		reconWebhookPull: func(src *reconciliation.Source) {
			*pulled = append(*pulled, src.ID)
		},
	}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationWebhookRoutes(router)

	// The source the webhook points at.
	src := &reconciliation.Source{
		ID: sourceID, Name: "AbacatePay", Kind: reconciliation.KindAbacatePay,
		Currency: "BRL", Precision: 100, Active: true,
		Config: reconciliation.SourceConfig{
			Headers: map[string]string{"Authorization": "Bearer tok"},
		},
	}
	require.NoError(t, store.SaveSource(t.Context(), src))

	return router, pulled
}

// signBody computes the signature the provider sends: HMAC-SHA256 over the raw
// body with the published key, base64.
func signBody(body []byte) string {
	mac := hmac.New(sha256.New, []byte(reconciliation.AbacatePayPublicKey))
	mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// webhookDo posts a delivery as the provider sends it: secret in the header and a
// signature over the body. Both are required now, so a test that omitted the
// signature would be testing the refusal path instead of the happy one.
func webhookDo(t *testing.T, router *gin.Engine, path string, body []byte, secret string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-Signature", signBody(body))
	if secret != "" {
		req.Header.Set("X-Webhook-Secret", secret)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// webhookEvent is a delivery envelope.
func webhookEvent(id string) []byte {
	return []byte(`{"id":"` + id + `","event":"checkout.completed","apiVersion":2,
		"devMode":false,"data":{"checkout":{"id":"bill_1"},"amount":10000}}`)
}

// TestWebhookAcceptsAndSchedulesAPull is the happy path: the provider gets its 2xx
// immediately and the pull happens after the answer.
func TestWebhookAcceptsAndSchedulesAPull(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router, pulled := webhookRouter(t, store, "src_abacate")

	rec := webhookDo(t, router, "/reconciliation/webhooks/abacatepay/src_abacate",
		webhookEvent("log_1"), testWebhookSecret)
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())

	var out struct {
		EventID   string `json:"event_id"`
		Event     string `json:"event"`
		Duplicate bool   `json:"duplicate"`
		Pull      string `json:"pull"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())

	assert.Equal(t, "log_1", out.EventID)
	assert.Equal(t, "checkout.completed", out.Event)
	assert.False(t, out.Duplicate)
	assert.Equal(t, "scheduled", out.Pull)
	assert.Equal(t, []string{"src_abacate"}, *pulled)
}

// TestWebhookAnswersDuplicateWithSuccess is the rule that keeps a webhook alive: the
// provider retries on failure, so answering "error" to something already handled
// means it retries forever and eventually gets disabled.
func TestWebhookAnswersDuplicateWithSuccess(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router, pulled := webhookRouter(t, store, "src_abacate")

	first := webhookDo(t, router, "/reconciliation/webhooks/abacatepay/src_abacate",
		webhookEvent("log_1"), testWebhookSecret)
	require.Equal(t, http.StatusAccepted, first.Code, first.Body.String())

	second := webhookDo(t, router, "/reconciliation/webhooks/abacatepay/src_abacate",
		webhookEvent("log_1"), testWebhookSecret)
	require.Equal(t, http.StatusAccepted, second.Code, second.Body.String())
	assert.Contains(t, second.Body.String(), `"duplicate":true`)
	assert.Contains(t, second.Body.String(), "skipped")

	// Only the first delivery triggered a pull.
	assert.Equal(t, []string{"src_abacate"}, *pulled)
}

// TestWebhookRejectsAWrongSecretWith401 checks both halves: the status the provider
// acts on (4xx = do not retry) and that nothing was triggered.
func TestWebhookRejectsAWrongSecretWith401(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router, pulled := webhookRouter(t, store, "src_abacate")

	rec := webhookDo(t, router, "/reconciliation/webhooks/abacatepay/src_abacate",
		webhookEvent("log_1"), "outro-segredo")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_WEBHOOK_UNAUTHORIZED")
	assert.Empty(t, *pulled)
}

// TestWebhookAcceptsTheSecretInTheQuery covers the provider's second way of sending
// it.
func TestWebhookAcceptsTheSecretInTheQuery(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router, pulled := webhookRouter(t, store, "src_abacate")

	// The secret in the query and none in the header: the provider sends both, but a
	// proxy may drop one, and refusing over that would be a lost event.
	rec := webhookDo(t, router,
		"/reconciliation/webhooks/abacatepay/src_abacate?webhookSecret="+testWebhookSecret,
		webhookEvent("log_1"), "")
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	assert.Equal(t, []string{"src_abacate"}, *pulled)
}

// TestWebhookAnswers503WhenNoSecretIsConfigured asks for a retry, because the
// problem is ours: once the secret is set, the same delivery succeeds. A 4xx here
// would drop a real payment permanently.
func TestWebhookAnswers503WhenNoSecretIsConfigured(t *testing.T) {
	store := reconciliation.NewMemoryStore()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{
		recon:              store,
		reconLedger:        stubCandidates{},
		reconWebhookSecret: func() string { return "" },
		reconWebhookPull:   func(*reconciliation.Source) {},
	}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationWebhookRoutes(router)

	src := &reconciliation.Source{
		ID: "src_abacate", Name: "AbacatePay", Kind: reconciliation.KindAbacatePay,
		Currency: "BRL", Precision: 100, Active: true,
	}
	require.NoError(t, store.SaveSource(t.Context(), src))

	rec := reconDo(t, router, http.MethodPost,
		"/reconciliation/webhooks/abacatepay/src_abacate", webhookEvent("log_1"), "application/json")
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "RECON_WEBHOOK_UNAVAILABLE")
}

// TestWebhookAnswers404ForAnUnknownSource keeps the provider from retrying for
// eighteen hours against a URL that will never work.
func TestWebhookAnswers404ForAnUnknownSource(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router, pulled := webhookRouter(t, store, "src_abacate")

	rec := reconDo(t, router, http.MethodPost,
		"/reconciliation/webhooks/abacatepay/src_inexistente", webhookEvent("log_1"), "application/json")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Empty(t, *pulled)
}

// TestWebhookRejectsAMalformedEnvelope keeps a 400 for what it is: a payload that
// cannot be acted on, which the provider will not retry.
func TestWebhookRejectsAMalformedEnvelope(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router, pulled := webhookRouter(t, store, "src_abacate")

	rec := webhookDo(t, router, "/reconciliation/webhooks/abacatepay/src_abacate",
		[]byte(`{"event":"checkout.completed"}`), testWebhookSecret)
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Empty(t, *pulled)
}

// TestWebhookRouteIsRegistered pins the path, because the client pastes it into
// AbacatePay's dashboard and a typo there is invisible until a payment does not
// arrive.
func TestWebhookRouteIsRegistered(t *testing.T) {
	store := reconciliation.NewMemoryStore()
	router, _ := webhookRouter(t, store, "src_abacate")

	got := map[string]bool{}
	for _, r := range router.Routes() {
		got[r.Method+" "+r.Path] = true
	}
	assert.True(t, got["POST /reconciliation/webhooks/abacatepay/:source_id"],
		"the webhook route is not registered")
}

// TestWebhookEnqueuesInsteadOfPullingInProcess is the property that makes a burst
// safe: with a queue configured, the receiver asks for a pull and does not open one
// itself. A hundred payments in a second must not become a hundred concurrent
// fetches against the provider.
func TestWebhookEnqueuesInsteadOfPullingInProcess(t *testing.T) {
	store := reconciliation.NewMemoryStore()

	var (
		enqueued  []string
		fallbacks int
	)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{
		recon:              store,
		reconLedger:        stubCandidates{},
		reconWebhookSecret: func() string { return testWebhookSecret },
		reconPullQueue: func(_ context.Context, sourceID string) error {
			enqueued = append(enqueued, sourceID)
			return nil
		},
		reconWebhookPull: func(*reconciliation.Source) { fallbacks++ },
	}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationWebhookRoutes(router)

	src := &reconciliation.Source{
		ID: "src_abacate", Name: "AbacatePay", Kind: reconciliation.KindAbacatePay,
		Currency: "BRL", Precision: 100, Active: true,
	}
	require.NoError(t, store.SaveSource(t.Context(), src))

	rec := webhookDo(t, router, "/reconciliation/webhooks/abacatepay/src_abacate",
		webhookEvent("log_q1"), testWebhookSecret)
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())

	assert.Equal(t, []string{"src_abacate"}, enqueued)
	assert.Zero(t, fallbacks, "a queue was configured, so nothing should pull in-process")
}

// TestWebhookSurvivesAFailedEnqueue checks that a queue outage delays the pull
// instead of losing the event: the delivery is already recorded and the daily
// schedule covers what the queue dropped.
func TestWebhookSurvivesAFailedEnqueue(t *testing.T) {
	store := reconciliation.NewMemoryStore()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiInstance := Api{
		recon:              store,
		reconLedger:        stubCandidates{},
		reconWebhookSecret: func() string { return testWebhookSecret },
		reconPullQueue: func(context.Context, string) error {
			return errors.New("redis is down")
		},
	}
	apiInstance.registerReconciliationV2Routes(router)
	apiInstance.registerReconciliationWebhookRoutes(router)

	src := &reconciliation.Source{
		ID: "src_abacate", Name: "AbacatePay", Kind: reconciliation.KindAbacatePay,
		Currency: "BRL", Precision: 100, Active: true,
	}
	require.NoError(t, store.SaveSource(t.Context(), src))

	rec := webhookDo(t, router, "/reconciliation/webhooks/abacatepay/src_abacate",
		webhookEvent("log_q2"), testWebhookSecret)
	// Still 202: the provider must not retry an event we have already recorded.
	assert.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
}
