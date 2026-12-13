package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/paymentevents"
	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/internal/providers/stripe"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// webhookStubProvider is a Provider whose only meaningful behavior is
// ParseWebhook; the other methods exist so it satisfies the contract.
type webhookStubProvider struct {
	parse func(providers.WebhookRequest) (providers.Event, error)
}

func (p *webhookStubProvider) InitiatePayment(context.Context, providers.InitiatePaymentRequest) (providers.PaymentResult, error) {
	return providers.PaymentResult{}, nil
}

func (p *webhookStubProvider) Authorize(context.Context, providers.AuthorizeRequest) (providers.AuthResult, error) {
	return providers.AuthResult{}, nil
}

func (p *webhookStubProvider) Capture(context.Context, providers.ExternalID, providers.Money) (providers.CaptureResult, error) {
	return providers.CaptureResult{}, nil
}

func (p *webhookStubProvider) Refund(context.Context, providers.ExternalID, providers.Money) (providers.RefundResult, error) {
	return providers.RefundResult{}, nil
}

func (p *webhookStubProvider) Payout(context.Context, providers.PayoutRequest) (providers.PayoutResult, error) {
	return providers.PayoutResult{}, nil
}

func (p *webhookStubProvider) Transfer(context.Context, providers.TransferRequest) (providers.TransferResult, error) {
	return providers.TransferResult{}, nil
}

func (p *webhookStubProvider) ParseWebhook(req providers.WebhookRequest) (providers.Event, error) {
	return p.parse(req)
}

func (p *webhookStubProvider) Classify(error) providers.ErrorClass {
	return providers.ErrorClassTerminal
}

type failingPaymentEventStore struct{}

func (failingPaymentEventStore) Record(context.Context, paymentevents.Record) (bool, error) {
	return false, errors.New("database unavailable")
}

func (failingPaymentEventStore) Prune(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func (failingPaymentEventStore) PruneQuarantined(context.Context, time.Time, int) (int64, error) {
	return 0, nil
}

func (failingPaymentEventStore) TryLock(context.Context) (bool, error) {
	return true, nil
}

func (failingPaymentEventStore) Unlock(context.Context) error {
	return nil
}

func (failingPaymentEventStore) Pending(context.Context, int, int) ([]paymentevents.Record, error) {
	return nil, nil
}

func (failingPaymentEventStore) MarkProcessed(context.Context, string, string, time.Time) error {
	return nil
}

func (failingPaymentEventStore) RecordFailure(context.Context, string, string, string) error {
	return nil
}

func (failingPaymentEventStore) ApplyState(context.Context, paymentevents.StateRecord) error {
	return nil
}
func paymentWebhookTestRouter(t *testing.T, provider providers.Provider, store paymentevents.Store) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	registry := providers.NewRegistry("abacatepay")
	if provider != nil {
		require.NoError(t, registry.Register("abacatepay", provider))
	}
	instance := Api{paymentProviders: registry, paymentEvents: store}
	router := gin.New()
	instance.registerPaymentWebhookRoutes(router)
	return router
}

func postPaymentDelivery(router *gin.Engine, path string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func settledEvent() providers.Event {
	return providers.Event{
		ID:          "evt_1",
		Type:        "transparent.completed",
		State:       providers.PaymentStateSettled,
		Recognized:  true,
		ResourceIDs: []providers.ExternalID{"pix_char_456"},
		RawData:     json.RawMessage(`{"id":"pix_char_456"}`),
	}
}

func TestPaymentWebhookRecordsNewAndDuplicate(t *testing.T) {
	store := paymentevents.NewMemoryStore()
	provider := &webhookStubProvider{parse: func(providers.WebhookRequest) (providers.Event, error) {
		return settledEvent(), nil
	}}
	router := paymentWebhookTestRouter(t, provider, store)
	body := []byte(`{"id":"evt_1"}`)

	first := postPaymentDelivery(router, "/payments/webhooks/abacatepay", body)
	require.Equal(t, http.StatusAccepted, first.Code)
	assert.Contains(t, first.Body.String(), "accepted")
	assert.Contains(t, first.Body.String(), "evt_1")

	// A different case must deduplicate against the same key: the receiver
	// normalizes the provider name before recording.
	second := postPaymentDelivery(router, "/payments/webhooks/AbacatePay", body)
	require.Equal(t, http.StatusAccepted, second.Code)
	assert.Contains(t, second.Body.String(), "duplicate")
}

func TestPaymentWebhookUnknownProviderIsTerminal(t *testing.T) {
	provider := &webhookStubProvider{parse: func(providers.WebhookRequest) (providers.Event, error) {
		t.Fatal("an unknown provider must not be parsed")
		return providers.Event{}, nil
	}}
	router := paymentWebhookTestRouter(t, provider, paymentevents.NewMemoryStore())

	rec := postPaymentDelivery(router, "/payments/webhooks/stripe", []byte(`{}`))
	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "PAY_WEBHOOK_UNKNOWN_PROVIDER")
}

func TestPaymentWebhookUnavailableWhenNotConfigured(t *testing.T) {
	gin.SetMode(gin.TestMode)
	instance := Api{}
	router := gin.New()
	instance.registerPaymentWebhookRoutes(router)

	rec := postPaymentDelivery(router, "/payments/webhooks/abacatepay", []byte(`{}`))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), "PAY_WEBHOOK_UNAVAILABLE")
}

func TestPaymentWebhookMapsAdapterErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
		code string
	}{
		{name: "not configured asks for retry", err: fmt.Errorf("%w: no secret", providers.ErrWebhookNotConfigured), want: http.StatusServiceUnavailable, code: "PAY_WEBHOOK_UNAVAILABLE"},
		{name: "bad credentials stop retries", err: fmt.Errorf("%w: wrong secret", providers.ErrWebhookUnauthorized), want: http.StatusUnauthorized, code: "PAY_WEBHOOK_UNAUTHORIZED"},
		{name: "bad body stops retries", err: fmt.Errorf("%w: bad envelope", providers.ErrInvalidWebhook), want: http.StatusBadRequest, code: "PAY_WEBHOOK_INVALID"},
		{name: "unexpected failure asks for retry", err: errors.New("boom"), want: http.StatusInternalServerError, code: "GEN_INTERNAL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := &webhookStubProvider{parse: func(providers.WebhookRequest) (providers.Event, error) {
				return providers.Event{}, tt.err
			}}
			router := paymentWebhookTestRouter(t, provider, paymentevents.NewMemoryStore())

			rec := postPaymentDelivery(router, "/payments/webhooks/abacatepay", []byte(`{}`))
			require.Equal(t, tt.want, rec.Code)
			assert.Contains(t, rec.Body.String(), tt.code)
		})
	}
}

func TestPaymentWebhookRejectsEmptyEventID(t *testing.T) {
	provider := &webhookStubProvider{parse: func(providers.WebhookRequest) (providers.Event, error) {
		return providers.Event{ID: "  ", Type: "transparent.completed"}, nil
	}}
	router := paymentWebhookTestRouter(t, provider, paymentevents.NewMemoryStore())

	rec := postPaymentDelivery(router, "/payments/webhooks/abacatepay", []byte(`{}`))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "PAY_WEBHOOK_INVALID")
}

func TestPaymentWebhookAcceptsUnrecognizedEvent(t *testing.T) {
	provider := &webhookStubProvider{parse: func(providers.WebhookRequest) (providers.Event, error) {
		return providers.Event{ID: "evt_future", Type: "future.event", Recognized: false}, nil
	}}
	router := paymentWebhookTestRouter(t, provider, paymentevents.NewMemoryStore())

	rec := postPaymentDelivery(router, "/payments/webhooks/abacatepay", []byte(`{}`))
	require.Equal(t, http.StatusAccepted, rec.Code)
	assert.Contains(t, rec.Body.String(), "accepted")
}

func TestPaymentWebhookBodyLimit(t *testing.T) {
	t.Run("exactly at the limit is accepted", func(t *testing.T) {
		provider := &webhookStubProvider{parse: func(providers.WebhookRequest) (providers.Event, error) {
			return settledEvent(), nil
		}}
		router := paymentWebhookTestRouter(t, provider, paymentevents.NewMemoryStore())

		rec := postPaymentDelivery(router, "/payments/webhooks/abacatepay",
			bytes.Repeat([]byte("a"), paymentWebhookBodyLimit))
		require.Equal(t, http.StatusAccepted, rec.Code)
	})

	t.Run("one byte over the limit is refused", func(t *testing.T) {
		provider := &webhookStubProvider{parse: func(providers.WebhookRequest) (providers.Event, error) {
			t.Fatal("an oversized body must not be parsed")
			return providers.Event{}, nil
		}}
		router := paymentWebhookTestRouter(t, provider, paymentevents.NewMemoryStore())

		rec := postPaymentDelivery(router, "/payments/webhooks/abacatepay",
			bytes.Repeat([]byte("a"), paymentWebhookBodyLimit+1))
		require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
		assert.Contains(t, rec.Body.String(), "GEN_PAYLOAD_TOO_LARGE")
	})
}

func TestPaymentWebhookAcceptsSignedStripeDelivery(t *testing.T) {
	const secret = "whsec_api_test"
	provider, err := stripe.New(stripe.Config{
		APIKey:        "sk_test_123",
		BaseURL:       "https://api.stripe.com",
		WebhookSecret: secret,
	})
	require.NoError(t, err)

	registry := providers.NewRegistry("stripe")
	require.NoError(t, registry.Register("stripe", provider))
	instance := Api{paymentProviders: registry, paymentEvents: paymentevents.NewMemoryStore()}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	instance.registerPaymentWebhookRoutes(router)

	body := []byte(`{"id":"evt_int_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_int_1","status":"succeeded"}}}`)
	deliver := func() *httptest.ResponseRecorder {
		ts := time.Now()
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(strconv.FormatInt(ts.Unix(), 10)))
		_, _ = mac.Write([]byte("."))
		_, _ = mac.Write(body)
		req := httptest.NewRequest(http.MethodPost, "/payments/webhooks/stripe", bytes.NewReader(body))
		req.Header.Set("Stripe-Signature",
			"t="+strconv.FormatInt(ts.Unix(), 10)+",v1="+hex.EncodeToString(mac.Sum(nil)))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	first := deliver()
	require.Equal(t, http.StatusAccepted, first.Code)
	assert.Contains(t, first.Body.String(), "accepted")

	// A provider retry carries a fresh signature over the same event id.
	second := deliver()
	require.Equal(t, http.StatusAccepted, second.Code)
	assert.Contains(t, second.Body.String(), "duplicate")
}

func TestPaymentWebhookStoreFailureIsRetryable(t *testing.T) {
	provider := &webhookStubProvider{parse: func(providers.WebhookRequest) (providers.Event, error) {
		return settledEvent(), nil
	}}
	router := paymentWebhookTestRouter(t, provider, failingPaymentEventStore{})

	rec := postPaymentDelivery(router, "/payments/webhooks/abacatepay", []byte(`{}`))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "GEN_INTERNAL")
}
