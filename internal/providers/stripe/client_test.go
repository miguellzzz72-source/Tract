package stripe

import (
	"context"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

type testRoundTripper func(*http.Request) (*http.Response, error)

func (f testRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func testClient(t *testing.T, transport http.RoundTripper) *Client {
	t.Helper()
	client, err := New(Config{
		APIKey:        "sk_test_123",
		BaseURL:       "https://api.stripe.com",
		WebhookSecret: "whsec_test",
		SuccessURL:    "https://example.test/success",
		CancelURL:     "https://example.test/cancel",
		Transport:     transport,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}

func testResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestNewRejectsNonHTTPS(t *testing.T) {
	if _, err := New(Config{BaseURL: "http://api.stripe.com"}); err == nil {
		t.Fatal("New accepted an HTTP base URL")
	}
}

func TestDoSetsHeadersAndForm(t *testing.T) {
	var got *http.Request
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		got = req
		return testResponse(http.StatusOK, `{"id":"cs_1"}`), nil
	}))

	form := url.Values{"line_items[0][quantity]": {"1"}, "mode": {"payment"}}
	body, err := client.do(context.Background(), http.MethodPost, "/v1/checkout/sessions", nil, form, "idem_1")
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	if string(body) != `{"id":"cs_1"}` {
		t.Fatalf("body = %q", body)
	}
	if got == nil {
		t.Fatal("transport received no request")
	}
	if got.URL.String() != "https://api.stripe.com/v1/checkout/sessions" {
		t.Errorf("URL = %s", got.URL)
	}
	if got.Header.Get("Authorization") != "Bearer sk_test_123" {
		t.Errorf("Authorization = %q", got.Header.Get("Authorization"))
	}
	if got.Header.Get("Stripe-Version") != defaultAPIVersion {
		t.Errorf("Stripe-Version = %q, want %q", got.Header.Get("Stripe-Version"), defaultAPIVersion)
	}
	if got.Header.Get("Idempotency-Key") != "idem_1" {
		t.Errorf("Idempotency-Key = %q", got.Header.Get("Idempotency-Key"))
	}
	if got.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q", got.Header.Get("Content-Type"))
	}
	raw, err := io.ReadAll(got.Body)
	if err != nil {
		t.Fatalf("read request body: %v", err)
	}
	if string(raw) != form.Encode() {
		t.Errorf("form body = %q, want %q", raw, form.Encode())
	}
}

func TestDoOmitsIdempotencyHeaderWhenEmpty(t *testing.T) {
	var got *http.Request
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		got = req
		return testResponse(http.StatusOK, `{}`), nil
	}))
	if _, err := client.do(context.Background(), http.MethodGet, "/v1/account", nil, nil, ""); err != nil {
		t.Fatalf("do: %v", err)
	}
	if got.Header.Get("Idempotency-Key") != "" {
		t.Errorf("Idempotency-Key = %q, want empty", got.Header.Get("Idempotency-Key"))
	}
	if got.Header.Get("Content-Type") != "" {
		t.Errorf("Content-Type = %q, want empty for a bodyless request", got.Header.Get("Content-Type"))
	}
}

func TestAPIErrorParsesAndRedacts(t *testing.T) {
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		return testResponse(http.StatusPaymentRequired,
			`{"error":{"type":"card_error","code":"card_declined","message":"declined for sk_test_123","decline_code":"generic_decline"}}`), nil
	}))

	_, err := client.do(context.Background(), http.MethodPost, "/v1/payment_intents", nil, url.Values{}, "idem_1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusPaymentRequired || apiErr.Type != "card_error" ||
		apiErr.Code != "card_declined" || apiErr.DeclineCode != "generic_decline" {
		t.Fatalf("APIError = %+v", apiErr)
	}
	if strings.Contains(apiErr.Message, "sk_test_123") || !strings.Contains(apiErr.Message, "[REDACTED]") {
		t.Fatalf("message not redacted: %q", apiErr.Message)
	}
}

func TestClassifyMatrix(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want providers.ErrorClass
	}{
		{name: "400 invalid request", err: &APIError{StatusCode: 400, Type: "invalid_request_error"}, want: providers.ErrorClassTerminal},
		{name: "401 unauthorized", err: &APIError{StatusCode: 401}, want: providers.ErrorClassTerminal},
		{name: "402 card decline", err: &APIError{StatusCode: 402, Type: "card_error"}, want: providers.ErrorClassTerminal},
		{name: "402 insufficient funds", err: &APIError{StatusCode: 402, Type: "card_error", Code: "insufficient_funds"}, want: providers.ErrorClassRetryable},
		{name: "403 forbidden", err: &APIError{StatusCode: 403}, want: providers.ErrorClassTerminal},
		{name: "404 not found", err: &APIError{StatusCode: 404}, want: providers.ErrorClassTerminal},
		{name: "408 timeout", err: &APIError{StatusCode: 408}, want: providers.ErrorClassRetryable},
		{name: "409 concurrent idempotency", err: &APIError{StatusCode: 409, Type: "idempotency_error"}, want: providers.ErrorClassRetryable},
		{name: "424 dependency", err: &APIError{StatusCode: 424}, want: providers.ErrorClassRetryable},
		{name: "429 rate limit", err: &APIError{StatusCode: 429}, want: providers.ErrorClassRetryable},
		{name: "500 api error", err: &APIError{StatusCode: 500}, want: providers.ErrorClassRetryable},
		{name: "api_error on 400", err: &APIError{StatusCode: 400, Type: "api_error"}, want: providers.ErrorClassRetryable},
		{name: "unclassified status", err: &APIError{StatusCode: 418}, want: providers.ErrorClassUnknown},
		{name: "network failure", err: &url.Error{Op: "Post", Err: errors.New("connection reset")}, want: providers.ErrorClassRetryable},
		{name: "invalid request", err: &providers.InvalidRequestError{Field: "amount"}, want: providers.ErrorClassTerminal},
		{name: "unsupported operation", err: &providers.UnsupportedOperationError{Operation: "payout"}, want: providers.ErrorClassTerminal},
		{name: "unknown state", err: &providers.UnknownStateError{State: "future"}, want: providers.ErrorClassUnknown},
		{name: "ambiguous result", err: &providers.AmbiguousResultError{Operation: "capture"}, want: providers.ErrorClassTerminal},
	}
	client := &Client{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := client.Classify(tt.err); got != tt.want {
				t.Fatalf("Classify(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}

func TestAmountMinor(t *testing.T) {
	huge := new(big.Int).Exp(big.NewInt(10), big.NewInt(19), nil)
	tests := []struct {
		name    string
		money   providers.Money
		want    int64
		wantErr bool
	}{
		{name: "BRL cents", money: money(1234, "BRL", 100), want: 1234},
		{name: "USD cents", money: money(99, "USD", 100), want: 99},
		{name: "lowercase currency", money: money(1234, "brl", 100), want: 1234},
		{name: "JPY whole yen", money: money(1200, "JPY", 100), want: 12},
		{name: "KWD three decimals", money: money(12345, "KWD", 1000), want: 12345},
		{name: "fractional minor unit is refused", money: money(12345, "BRL", 1000), wantErr: true},
		{name: "fractional yen is refused", money: money(1234, "JPY", 100), wantErr: true},
		{name: "bad currency", money: money(100, "BR", 100), wantErr: true},
		{name: "overflow", money: providers.Money{MinorUnits: huge, Currency: "BRL", Precision: 100}, wantErr: true},
		{name: "zero is refused", money: money(0, "BRL", 100), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := amountMinor(tt.money)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("amountMinor = %d, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("amountMinor: %v", err)
			}
			if got != tt.want {
				t.Fatalf("amountMinor = %d, want %d", got, tt.want)
			}
		})
	}
}

func money(minor int64, currency string, precision uint32) providers.Money {
	return providers.Money{MinorUnits: big.NewInt(minor), Currency: currency, Precision: precision}
}
