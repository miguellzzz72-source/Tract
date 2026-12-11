package asaas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// testTransport answers requests in-process, so the real API host stays in the
// URL while nothing leaves the machine.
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
		APIKey:        "test-key",
		CustomerID:    "cus_000123",
		BaseURL:       "https://api.asaas.com/v3",
		WebhookSecret: "whsec_test",
		Timeout:       5 * time.Second,
		Transport:     testTransport{handler: handler},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}

func brl(t *testing.T, minor int64) providers.Money {
	t.Helper()
	money := providers.Money{MinorUnits: bigFromInt(minor), Currency: "BRL", Precision: 100}
	if err := money.Validate(); err != nil {
		t.Fatalf("invalid test money: %v", err)
	}
	return money
}

func TestDecimalString(t *testing.T) {
	cases := []struct {
		minor    int64
		expected string
	}{
		{123012, "1230.12"},
		{1200, "12.00"},
		{5, "0.05"},
		{0, "0.00"},
		{100, "1.00"},
	}
	for _, c := range cases {
		got, err := decimalString(brl(t, c.minor))
		if err != nil {
			t.Fatalf("decimalString(%d): %v", c.minor, err)
		}
		if got != c.expected {
			t.Errorf("decimalString(%d) = %q, want %q", c.minor, got, c.expected)
		}
	}
}

func TestParseDecimal(t *testing.T) {
	cases := []struct {
		text     string
		expected int64
	}{
		{"1230.12", 123012},
		{"12", 1200},
		{"0.05", 5},
		{"100.5", 10050},
	}
	for _, c := range cases {
		got, err := parseDecimal(json.Number(c.text), 100)
		if err != nil {
			t.Fatalf("parseDecimal(%q): %v", c.text, err)
		}
		if got.Int64() != c.expected {
			t.Errorf("parseDecimal(%q) = %d, want %d", c.text, got.Int64(), c.expected)
		}
	}
	if _, err := parseDecimal(json.Number("1.005"), 100); err == nil {
		t.Error("expected refusal of more decimal places than the currency has")
	}
}

func TestInitiatePaymentSendsDocumentedRequest(t *testing.T) {
	var captured *http.Request
	var body map[string]any

	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		captured = req
		raw, _ := io.ReadAll(req.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("body is not JSON: %v", err)
		}
		return jsonResponse(200, `{"id":"pay_123","status":"PENDING","value":1230.12,"invoiceUrl":"https://asaas/i/1"}`), nil
	})

	result, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         brl(t, 123012),
		IdempotencyKey: "ref_001",
		Method:         providers.PaymentMethod{Type: "BOLETO"},
		Description:    "Wallet funding",
	})
	if err != nil {
		t.Fatalf("InitiatePayment: %v", err)
	}

	if captured.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", captured.Method)
	}
	if captured.URL.Path != "/v3/payments" {
		t.Errorf("path = %s, want /v3/payments", captured.URL.Path)
	}
	if got := captured.Header.Get("access_token"); got != "test-key" {
		t.Errorf("access_token = %q, want test-key", got)
	}
	if body["customer"] != "cus_000123" {
		t.Errorf("customer = %v", body["customer"])
	}
	if body["billingType"] != "BOLETO" {
		t.Errorf("billingType = %v", body["billingType"])
	}
	if body["externalReference"] != "ref_001" {
		t.Errorf("externalReference = %v", body["externalReference"])
	}
	// The amount must reach the API as the exact decimal, not 1230.1199999.
	if got, ok := body["value"].(float64); !ok || got != 1230.12 {
		t.Errorf("value = %v (%T), want 1230.12", body["value"], body["value"])
	}
	if _, ok := body["dueDate"].(string); !ok {
		t.Errorf("dueDate missing, got %v", body["dueDate"])
	}

	if result.PaymentID != "pay_123" {
		t.Errorf("PaymentID = %q", result.PaymentID)
	}
	if result.State != providers.PaymentStatePending {
		t.Errorf("State = %q, want pending", result.State)
	}
	if result.Amount.MinorUnits.Int64() != 123012 {
		t.Errorf("Amount = %v", result.Amount.MinorUnits)
	}
}

func TestInitiatePaymentPixFetchesQrCode(t *testing.T) {
	calls := 0
	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if strings.HasSuffix(req.URL.Path, "/pixQrCode") {
			return jsonResponse(200, `{"payload":"00020126...","encodedImage":"iVBORw0KGgo=","expirationDate":"2026-12-15 12:00:00"}`), nil
		}
		return jsonResponse(200, `{"id":"pay_pix","status":"PENDING","value":50}`), nil
	})

	result, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount: brl(t, 5000),
		Method: providers.PaymentMethod{Type: "PIX"},
	})
	if err != nil {
		t.Fatalf("InitiatePayment: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected create + pixQrCode, got %d calls", calls)
	}
	if result.Action.PixCopyPaste != "00020126..." {
		t.Errorf("PixCopyPaste = %q", result.Action.PixCopyPaste)
	}
	if result.Action.QRCodeBase64 == "" {
		t.Error("QRCodeBase64 is empty")
	}
	if result.Action.ExpiresAt.IsZero() {
		t.Error("ExpiresAt was not parsed")
	}
}

func TestRefundOmitsValueWhenFull(t *testing.T) {
	var body map[string]any
	client := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(raw, &body)
		return jsonResponse(200, `{"id":"pay_1","status":"REFUNDED","value":100}`), nil
	})

	result, err := client.Refund(context.Background(), "pay_1", providers.Money{})
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if _, present := body["value"]; present {
		t.Error("full refund must not send a value")
	}
	if result.State != providers.PaymentStateRefunded {
		t.Errorf("State = %q", result.State)
	}
}

func TestClassify(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })

	cases := []struct {
		err      error
		expected providers.ErrorClass
	}{
		{&apiError{StatusCode: 400, Code: "invalid_value"}, providers.ErrorClassTerminal},
		{&apiError{StatusCode: 401}, providers.ErrorClassTerminal},
		{&apiError{StatusCode: 429}, providers.ErrorClassRetryable},
		{&apiError{StatusCode: 503}, providers.ErrorClassRetryable},
	}
	for _, c := range cases {
		if got := client.Classify(c.err); got != c.expected {
			t.Errorf("Classify(%v) = %q, want %q", c.err, got, c.expected)
		}
	}
}

func TestWebhookRejectsWrongToken(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	body := []byte(`{"event":"PAYMENT_RECEIVED","payment":{"id":"pay_1","status":"RECEIVED"}}`)

	cases := []struct {
		name   string
		header string
	}{
		{"missing", ""},
		{"wrong", "whsec_other"},
	}
	for _, c := range cases {
		headers := http.Header{}
		if c.header != "" {
			headers.Set(asaasWebhookHeader, c.header)
		}
		_, err := client.ParseWebhook(providers.WebhookRequest{Body: body, Headers: headers})
		if err == nil {
			t.Fatalf("%s: expected rejection", c.name)
		}
		if !strings.Contains(err.Error(), "authentication failed") {
			t.Errorf("%s: error = %v", c.name, err)
		}
	}
}

func TestWebhookMapsStateAndBuildsDeterministicID(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	headers := http.Header{}
	headers.Set(asaasWebhookHeader, "whsec_test")

	body := []byte(`{"event":"PAYMENT_RECEIVED","payment":{"id":"pay_9","status":"RECEIVED"}}`)
	first, err := client.ParseWebhook(providers.WebhookRequest{Body: body, Headers: headers})
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if !first.Recognized || first.State != providers.PaymentStateSettled {
		t.Errorf("Recognized=%v State=%q", first.Recognized, first.State)
	}
	if len(first.ResourceIDs) != 1 || first.ResourceIDs[0] != "pay_9" {
		t.Errorf("ResourceIDs = %v", first.ResourceIDs)
	}

	// The same delivery must produce the same ID, so a retry deduplicates.
	second, _ := client.ParseWebhook(providers.WebhookRequest{Body: body, Headers: headers})
	if first.ID != second.ID {
		t.Errorf("event ID is not deterministic: %q vs %q", first.ID, second.ID)
	}
}

func TestWebhookUnknownStatusIsRecordedNotRefused(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	headers := http.Header{}
	headers.Set(asaasWebhookHeader, "whsec_test")

	event, err := client.ParseWebhook(providers.WebhookRequest{
		Body:    []byte(`{"event":"PAYMENT_SOMETHING_NEW","payment":{"id":"pay_1","status":"BRAND_NEW_STATUS"}}`),
		Headers: headers,
	})
	if err != nil {
		t.Fatalf("unknown status must not be an error, got %v", err)
	}
	if event.Recognized {
		t.Error("unknown status must be recorded as unrecognized")
	}
	if event.State != "" {
		t.Errorf("State = %q, want empty", event.State)
	}
}

func TestSupports(t *testing.T) {
	client := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })

	if err := client.Supports(providers.OperationInitiate, "PIX", "BRL"); err != nil {
		t.Errorf("PIX in BRL should be supported: %v", err)
	}
	if err := client.Supports(providers.OperationInitiate, "PIX", "USD"); err == nil {
		t.Error("USD must be refused")
	}
	if err := client.Supports(providers.OperationAuthorize, "", "BRL"); err == nil {
		t.Error("authorize must be refused")
	}
	if err := client.Supports(providers.OperationTransfer, "", "BRL"); err == nil {
		t.Error("transfer must be refused until implemented")
	}

	noCustomer := newTestClient(t, func(*http.Request) (*http.Response, error) { return jsonResponse(200, `{}`), nil })
	noCustomer.customerID = ""
	if err := noCustomer.Supports(providers.OperationInitiate, "PIX", "BRL"); err == nil {
		t.Error("initiate without a customer must be refused")
	}
}
