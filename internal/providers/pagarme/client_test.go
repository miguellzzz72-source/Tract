package pagarme

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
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
	if result.State != providers.PaymentStateRefunded {
		t.Errorf("State = %q", result.State)
	}
}

func TestRefundFullOmitsAmount(t *testing.T) {
	var body map[string]any
	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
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
