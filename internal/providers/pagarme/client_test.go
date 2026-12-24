package pagarme

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

type testTransport struct {
	handler func(*http.Request) (*http.Response, error)
}

func (t testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return t.handler(req) }

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newTestClient(t *testing.T, handler func(*http.Request) (*http.Response, error)) *Client {
	t.Helper()
	client, err := New(Config{
		SecretKey:     "sk_test_123",
		CustomerID:    "cus_abc",
		BaseURL:       "https://api.pagar.me/core/v5",
		WebhookSecret: "whsec_test",
		Timeout:       5 * time.Second,
		Transport:     testTransport{handler: handler},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}

func brl(t *testing.T, cents int64) providers.Money {
	t.Helper()
	money := providers.Money{MinorUnits: bigFromCents(cents), Currency: "BRL", Precision: 100}
	if err := money.Validate(); err != nil {
		t.Fatalf("invalid test money: %v", err)
	}
	return money
}

func TestInitiatePaymentCreatesClosedOrder(t *testing.T) {
	var captured *http.Request
	var body map[string]any

	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		raw, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(raw, &body)
		return jsonResponse(200, `{"id":"or_1","status":"paid","amount":123012,"invoice_url":"https://pay/1",
			"charges":[{"id":"ch_1","status":"paid","amount":123012,"payment_method":"pix",
			"last_transaction":{"qr_code":"00020126...","qr_code_url":"https://qr/1"}}]}`), nil
	})

	result, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         brl(t, 123012),
		IdempotencyKey: "ref_001",
		Method:         providers.PaymentMethod{Type: "PIX"},
		Description:    "Wallet funding",
	})
	if err != nil {
		t.Fatalf("InitiatePayment: %v", err)
	}

	if captured.Method != http.MethodPost || captured.URL.Path != "/core/v5/orders" {
		t.Errorf("request = %s %s", captured.Method, captured.URL.Path)
	}
	// Basic auth with the secret key as username and an empty password.
	want := "Basic " + base64Of("sk_test_123:")
	if got := captured.Header.Get("Authorization"); got != want {
		t.Errorf("Authorization = %q, want %q", got, want)
	}
	if got := captured.Header.Get("Idempotency-Key"); got != "ref_001" {
		t.Errorf("Idempotency-Key = %q", got)
	}
	if body["customer_id"] != "cus_abc" {
		t.Errorf("customer_id = %v", body["customer_id"])
	}
	if body["closed"] != true {
		t.Errorf("closed = %v, want true", body["closed"])
	}

	// Amount must reach the API as integer cents.
	payments := body["payments"].([]any)
	payment := payments[0].(map[string]any)
	if got, ok := payment["amount"].(float64); !ok || int64(got) != 123012 {
		t.Errorf("payment amount = %v, want 123012 cents", payment["amount"])
	}
	if payment["payment_method"] != "pix" {
		t.Errorf("payment_method = %v", payment["payment_method"])
	}

	if result.PaymentID != "ch_1" {
		t.Errorf("PaymentID = %q, want the charge id", result.PaymentID)
	}
	if result.State != providers.PaymentStateSettled {
		t.Errorf("State = %q", result.State)
	}
	if result.Amount.MinorUnits.Int64() != 123012 {
		t.Errorf("Amount = %v", result.Amount.MinorUnits)
	}
	if result.Action.PixCopyPaste != "00020126..." {
		t.Errorf("PixCopyPaste = %q", result.Action.PixCopyPaste)
	}
}

func TestRefundSendsPartialAmountInCents(t *testing.T) {
	var body map[string]any
	var captured *http.Request
	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		raw, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(raw, &body)
		return jsonResponse(200, `{"id":"ch_1","status":"refunded","amount":10000,"canceled_amount":5000}`), nil
	})

	result, err := client.Refund(context.Background(), "ch_1", brl(t, 5000))
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if captured.Method != http.MethodDelete || captured.URL.Path != "/core/v5/charges/ch_1" {
		t.Errorf("request = %s %s", captured.Method, captured.URL.Path)
	}
	if got, ok := body["amount"].(float64); !ok || int64(got) != 5000 {
		t.Errorf("amount = %v, want 5000 cents", body["amount"])
	}
	if got := captured.Header.Get("Idempotency-Key"); got != "refund:ch_1:5000" {
		t.Errorf("Idempotency-Key = %q, want refund:ch_1:5000", got)
	}
	if result.State != providers.PaymentStateRefunded {
		t.Errorf("State = %q", result.State)
	}
}

func TestRefundFullOmitsAmount(t *testing.T) {
	var body map[string]any
	var captured *http.Request
	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		raw, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(raw, &body)
		return jsonResponse(200, `{"id":"ch_1","status":"refunded","amount":10000,"canceled_amount":10000}`), nil
	})
	if _, err := client.Refund(context.Background(), "ch_1", providers.Money{}); err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if _, present := body["amount"]; present {
		t.Error("full refund must not send an amount")
	}
	if got := captured.Header.Get("Idempotency-Key"); got != "refund:ch_1:full" {
		t.Errorf("Idempotency-Key = %q, want refund:ch_1:full", got)
	}
}

func TestCapturePostsToCapturePath(t *testing.T) {
	var captured *http.Request
	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		return jsonResponse(200, `{"id":"ch_9","status":"paid","paid_amount":2000}`), nil
	})
	result, err := client.Capture(context.Background(), "ch_9", brl(t, 2000))
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	if captured.Method != http.MethodPost || captured.URL.Path != "/core/v5/charges/ch_9/capture" {
		t.Errorf("request = %s %s", captured.Method, captured.URL.Path)
	}
	if got := captured.Header.Get("Idempotency-Key"); got != "capture:ch_9:2000" {
		t.Errorf("Idempotency-Key = %q, want capture:ch_9:2000", got)
	}
	if result.State != providers.PaymentStateSettled {
		t.Errorf("State = %q", result.State)
	}
}

func TestWebhookVerifiesSignature(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	body := []byte(`{"type":"charge.paid","data":{"id":"ch_1","status":"paid"}}`)

	mac := hmac.New(sha256.New, []byte("whsec_test"))
	mac.Write(body)
	good := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	headers := http.Header{}
	headers.Set(defaultWebhookHeader, good)
	event, err := client.ParseWebhook(providers.WebhookRequest{Body: body, Headers: headers})
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if !event.Recognized || event.State != providers.PaymentStateSettled {
		t.Errorf("Recognized=%v State=%q", event.Recognized, event.State)
	}

	for _, bad := range []string{"", "sha256=deadbeef", "md5=" + hex.EncodeToString(mac.Sum(nil))} {
		h := http.Header{}
		if bad != "" {
			h.Set(defaultWebhookHeader, bad)
		}
		if _, err := client.ParseWebhook(providers.WebhookRequest{Body: body, Headers: h}); err == nil {
			t.Errorf("signature %q must be rejected", bad)
		}
	}
}

func TestWebhookUnknownStatusIsNotRefused(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	body := []byte(`{"type":"charge.something","data":{"id":"ch_1","status":"brand_new"}}`)

	mac := hmac.New(sha256.New, []byte("whsec_test"))
	mac.Write(body)
	headers := http.Header{}
	headers.Set(defaultWebhookHeader, "sha256="+hex.EncodeToString(mac.Sum(nil)))

	event, err := client.ParseWebhook(providers.WebhookRequest{Body: body, Headers: headers})
	if err != nil {
		t.Fatalf("unknown status must not error: %v", err)
	}
	if event.Recognized {
		t.Error("unknown status must be unrecognized")
	}
}

func TestAmountInCentsRefusesNonCentsPrecision(t *testing.T) {
	money := providers.Money{MinorUnits: bigFromCents(100), Currency: "BRL", Precision: 1000}
	if _, err := amountInCents(money); err == nil {
		t.Error("precision 1000 must be refused")
	}
}

func TestSupports(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	if err := client.Supports(providers.OperationInitiate, "PIX", "BRL"); err != nil {
		t.Errorf("PIX should be supported: %v", err)
	}
	if err := client.Supports(providers.OperationInitiate, "PIX", "USD"); err == nil {
		t.Error("USD must be refused")
	}
	if err := client.Supports(providers.OperationCapture, "", "BRL"); err != nil {
		t.Errorf("capture is implemented, got %v", err)
	}
	if err := client.Supports(providers.OperationPayout, "", "BRL"); err == nil {
		t.Error("payout must be refused")
	}
}

func base64Of(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func TestClassify(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	cases := []struct {
		name string
		err  error
		want providers.ErrorClass
	}{
		{"nil", nil, ""},
		{"400", &apiError{StatusCode: 400, Message: "bad"}, providers.ErrorClassTerminal},
		{"401", &apiError{StatusCode: 401}, providers.ErrorClassTerminal},
		{"404", &apiError{StatusCode: 404}, providers.ErrorClassTerminal},
		{"429", &apiError{StatusCode: 429}, providers.ErrorClassRetryable},
		{"500", &apiError{StatusCode: 500}, providers.ErrorClassRetryable},
		{"503", &apiError{StatusCode: 503}, providers.ErrorClassRetryable},
		{"timeout", &net.DNSError{IsTimeout: true}, providers.ErrorClassUnknown},
		{"deadline", context.DeadlineExceeded, providers.ErrorClassUnknown},
		{"invalid request", &providers.InvalidRequestError{Field: "currency"}, providers.ErrorClassTerminal},
		{"unsupported", &providers.UnsupportedOperationError{Operation: "payout"}, providers.ErrorClassTerminal},
		{"invalid money", providers.ErrInvalidMoney, providers.ErrorClassTerminal},
		{"unclassified", errors.New("boom"), providers.ErrorClassUnknown},
	}
	for _, tc := range cases {
		if got := client.Classify(tc.err); got != tc.want {
			t.Errorf("%s: Classify = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestInitiatePaymentHonoursExpiresInAndMapsPixExpiry(t *testing.T) {
	var body map[string]any
	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(raw, &body)
		return jsonResponse(200, `{"id":"or_1","status":"waiting_payment","amount":1000,
			"charges":[{"id":"ch_1","status":"waiting_payment","amount":1000,"payment_method":"pix",
			"last_transaction":{"qr_code":"pix","expires_at":"2026-12-24T15:00:00Z"}}]}`), nil
	})
	result, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         brl(t, 1000),
		IdempotencyKey: "ref_e",
		Method:         providers.PaymentMethod{Type: "PIX"},
		ExpiresIn:      15 * time.Minute,
	})
	if err != nil {
		t.Fatalf("InitiatePayment: %v", err)
	}
	payment := body["payments"].([]any)[0].(map[string]any)
	pix, ok := payment["pix"].(map[string]any)
	if !ok {
		t.Fatalf("payment is missing the pix object: %v", payment)
	}
	if got, ok := pix["expires_in"].(float64); !ok || int64(got) != 900 {
		t.Errorf("pix.expires_in = %v, want 900 seconds", pix["expires_in"])
	}
	want := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	if !result.Action.ExpiresAt.Equal(want) {
		t.Errorf("Action.ExpiresAt = %s, want %s", result.Action.ExpiresAt, want)
	}
}

func TestChargeStateMapsCanceledToCancelled(t *testing.T) {
	got, err := mapChargeState("canceled")
	if err != nil || got != providers.PaymentStateCancelled {
		t.Fatalf("mapChargeState(canceled) = (%q, %v), want cancelled", got, err)
	}
	got, err = mapChargeState("refunded")
	if err != nil || got != providers.PaymentStateRefunded {
		t.Fatalf("mapChargeState(refunded) = (%q, %v), want refunded", got, err)
	}
}

func TestCaptureFallsBackToRequestedAmountWhenPaidAmountIsMissing(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) {
		return jsonResponse(200, `{"id":"ch_9","status":"paid"}`), nil
	})
	result, err := client.Capture(context.Background(), "ch_9", brl(t, 2000))
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	if result.Amount.MinorUnits.Int64() != 2000 {
		t.Errorf("captured amount = %s, want 2000", result.Amount.MinorUnits)
	}
}

func TestNewRejectsUnknownWebhookMode(t *testing.T) {
	if _, err := New(Config{BaseURL: "https://api.pagar.me/core/v5", WebhookMode: "hmac"}); err == nil {
		t.Fatal("an unknown WebhookMode must be rejected at construction")
	}
}

func TestWebhookEventIDDistinguishesDistinctDeliveriesAndDeduplicatesRetries(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	sign := func(body []byte) providers.WebhookRequest {
		mac := hmac.New(sha256.New, []byte("whsec_test"))
		mac.Write(body)
		headers := http.Header{}
		headers.Set(defaultWebhookHeader, "sha256="+hex.EncodeToString(mac.Sum(nil)))
		return providers.WebhookRequest{Body: body, Headers: headers}
	}
	first := []byte(`{"type":"charge.refunded","data":{"id":"ch_1","status":"refunded","canceled_amount":1000}}`)
	second := []byte(`{"type":"charge.refunded","data":{"id":"ch_1","status":"refunded","canceled_amount":2000}}`)

	a, err := client.ParseWebhook(sign(first))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	retry, err := client.ParseWebhook(sign(first))
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	b, err := client.ParseWebhook(sign(second))
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if a.ID != retry.ID {
		t.Errorf("retry got a different event id: %q vs %q", a.ID, retry.ID)
	}
	if a.ID == b.ID {
		t.Errorf("two distinct refund deliveries collapsed to the same event id %q", a.ID)
	}
}
