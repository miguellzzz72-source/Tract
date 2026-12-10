package stripe

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

func opsClient(t *testing.T, transport http.RoundTripper) *Client {
	t.Helper()
	client, err := New(Config{
		APIKey:     "sk_test_123",
		BaseURL:    "https://api.stripe.com",
		SuccessURL: "https://example.test/success",
		CancelURL:  "https://example.test/cancel",
		Transport:  transport,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}

func readForm(t *testing.T, req *http.Request) url.Values {
	t.Helper()
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("read form: %v", err)
	}
	values, err := url.ParseQuery(string(raw))
	if err != nil {
		t.Fatalf("parse form: %v", err)
	}
	return values
}

func TestInitiatePaymentCreatesCheckoutSession(t *testing.T) {
	var got *http.Request
	var form url.Values
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		got = req
		form = readForm(t, req)
		return testResponse(http.StatusOK,
			`{"id":"cs_1","url":"https://checkout.stripe.test/cs_1","expires_at":1765000000}`), nil
	}))

	result, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         money(1234, "BRL", 100),
		IdempotencyKey: "idem_1",
		Method:         providers.PaymentMethod{Type: "PIX"},
		Description:    "Order 42",
		ExpiresIn:      2 * time.Hour,
	})
	if err != nil {
		t.Fatalf("InitiatePayment: %v", err)
	}

	if got.Method != http.MethodPost || got.URL.Path != "/v1/checkout/sessions" {
		t.Fatalf("request = %s %s", got.Method, got.URL.Path)
	}
	want := map[string]string{
		"mode":                                          "payment",
		"payment_method_types[0]":                       "pix",
		"line_items[0][quantity]":                       "1",
		"line_items[0][price_data][currency]":           "brl",
		"line_items[0][price_data][unit_amount]":        "1234",
		"success_url":                                   "https://example.test/success",
		"cancel_url":                                    "https://example.test/cancel",
		"client_reference_id":                           "idem_1",
		"metadata[tract_reference]":                     "idem_1",
		"line_items[0][price_data][product_data][name]": "Order 42",
	}
	for key, value := range want {
		if form.Get(key) != value {
			t.Errorf("form[%s] = %q, want %q", key, form.Get(key), value)
		}
	}
	expiresAt, err := strconv.ParseInt(form.Get("expires_at"), 10, 64)
	if err != nil {
		t.Fatalf("expires_at = %q", form.Get("expires_at"))
	}
	window := time.Unix(expiresAt, 0)
	if window.Before(time.Now().Add(90*time.Minute)) || window.After(time.Now().Add(150*time.Minute)) {
		t.Fatalf("expires_at %s is outside the clamped window", window)
	}

	if result.PaymentID != "cs_1" || result.State != providers.PaymentStatePending {
		t.Fatalf("result = %+v", result)
	}
	if result.Action.RedirectURL != "https://checkout.stripe.test/cs_1" {
		t.Errorf("redirect URL = %q", result.Action.RedirectURL)
	}
	if !result.Action.ExpiresAt.Equal(time.Unix(1765000000, 0).UTC()) {
		t.Errorf("expires = %s", result.Action.ExpiresAt)
	}
}

func TestInitiatePaymentRejectsUnknownMethod(t *testing.T) {
	client := opsClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("unknown method must not reach the network")
		return nil, nil
	}))
	_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         money(1234, "BRL", 100),
		IdempotencyKey: "idem_m",
		Method:         providers.PaymentMethod{Type: "BOLETO"},
	})
	var invalid *providers.InvalidRequestError
	if !errors.As(err, &invalid) || invalid.Field != "method.type" {
		t.Fatalf("error = %v, want InvalidRequestError for method.type", err)
	}
}

func TestInitiatePaymentRequiresReturnURLs(t *testing.T) {
	client, err := New(Config{APIKey: "sk_test_123", BaseURL: "https://api.stripe.com",
		Transport: testRoundTripper(func(*http.Request) (*http.Response, error) {
			t.Fatal("missing URLs must not reach the network")
			return nil, nil
		})})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, err = client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         money(1234, "BRL", 100),
		IdempotencyKey: "idem_1",
		Method:         providers.PaymentMethod{Type: "PIX"},
	})
	var invalid *providers.InvalidRequestError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want InvalidRequestError", err)
	}
}

func TestAuthorizeRefusesPix(t *testing.T) {
	client := opsClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("PIX authorize must not reach the network")
		return nil, nil
	}))
	_, err := client.Authorize(context.Background(), providers.AuthorizeRequest{
		Amount:         money(1234, "BRL", 100),
		IdempotencyKey: "idem_1",
		Method:         providers.PaymentMethod{Type: "PIX"},
	})
	var unsupported *providers.UnsupportedOperationError
	if !errors.As(err, &unsupported) {
		t.Fatalf("error = %v, want UnsupportedOperationError", err)
	}
}

func TestAuthorizeRequiresPaymentMethod(t *testing.T) {
	client := opsClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("missing payment method must not reach the network")
		return nil, nil
	}))
	_, err := client.Authorize(context.Background(), providers.AuthorizeRequest{
		Amount:         money(1234, "BRL", 100),
		IdempotencyKey: "idem_1",
		Method:         providers.PaymentMethod{Type: "CARD"},
	})
	var invalid *providers.InvalidRequestError
	if !errors.As(err, &invalid) || invalid.Field != "method.instrument_reference" {
		t.Fatalf("error = %v, want InvalidRequestError for instrument", err)
	}
}

func TestAuthorizeCreatesManualCaptureIntent(t *testing.T) {
	var form url.Values
	var got *http.Request
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		got = req
		form = readForm(t, req)
		return testResponse(http.StatusOK, `{"id":"pi_1","status":"requires_capture"}`), nil
	}))

	result, err := client.Authorize(context.Background(), providers.AuthorizeRequest{
		Amount:         money(1234, "BRL", 100),
		IdempotencyKey: "idem_a",
		Method:         providers.PaymentMethod{Type: "CARD", InstrumentReference: "pm_1"},
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if got.URL.Path != "/v1/payment_intents" {
		t.Fatalf("path = %s", got.URL.Path)
	}
	want := map[string]string{
		"amount":                    "1234",
		"currency":                  "brl",
		"capture_method":            "manual",
		"payment_method":            "pm_1",
		"confirm":                   "true",
		"metadata[tract_reference]": "idem_a",
	}
	for key, value := range want {
		if form.Get(key) != value {
			t.Errorf("form[%s] = %q, want %q", key, form.Get(key), value)
		}
	}
	if got.Header.Get("Idempotency-Key") != "idem_a" {
		t.Errorf("Idempotency-Key = %q", got.Header.Get("Idempotency-Key"))
	}
	if result.AuthorizationID != "pi_1" || result.State != providers.PaymentStateRequiresCapture {
		t.Fatalf("result = %+v", result)
	}
}

func TestCaptureFromCheckoutSession(t *testing.T) {
	calls := 0
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			if req.URL.Path != "/v1/checkout/sessions/cs_1" {
				t.Fatalf("first path = %s", req.URL.Path)
			}
			if req.URL.Query().Get("expand[]") != "payment_intent" {
				t.Fatalf("expand = %q", req.URL.Query().Get("expand[]"))
			}
			return testResponse(http.StatusOK,
				`{"id":"cs_1","payment_intent":{"id":"pi_1","status":"requires_capture","amount_capturable":1234}}`), nil
		default:
			if req.URL.Path != "/v1/payment_intents/pi_1/capture" {
				t.Fatalf("second path = %s", req.URL.Path)
			}
			if req.Header.Get("Idempotency-Key") != "capture:cs_1:1234" {
				t.Fatalf("idempotency key = %q", req.Header.Get("Idempotency-Key"))
			}
			form := readForm(t, req)
			if form.Get("amount_to_capture") != "1234" {
				t.Fatalf("amount_to_capture = %q", form.Get("amount_to_capture"))
			}
			return testResponse(http.StatusOK, `{"id":"pi_1","status":"succeeded","amount_received":1234}`), nil
		}
	}))

	result, err := client.Capture(context.Background(), "cs_1", money(1234, "BRL", 100))
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if result.CaptureID != "pi_1" || result.State != providers.PaymentStateSettled {
		t.Fatalf("result = %+v", result)
	}
}

func TestCaptureRetryAfterSuccessIsIdempotent(t *testing.T) {
	calls := 0
	client := opsClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		calls++
		return testResponse(http.StatusOK, `{"id":"pi_1","status":"succeeded","amount_received":1234}`), nil
	}))

	result, err := client.Capture(context.Background(), "pi_1", money(1234, "BRL", 100))
	if err != nil {
		t.Fatalf("Capture after a lost response: %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (no second capture request)", calls)
	}
	if result.CaptureID != "pi_1" || result.State != providers.PaymentStateSettled {
		t.Fatalf("result = %+v", result)
	}
}

func TestMoneyOperationsRequireIdempotencyKey(t *testing.T) {
	client := opsClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("a request without an idempotency key must not reach the network")
		return nil, nil
	}))

	cases := map[string]error{}
	if _, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount: money(1234, "BRL", 100),
		Method: providers.PaymentMethod{Type: "PIX"},
	}); err != nil {
		cases["initiate"] = err
	}
	if _, err := client.Authorize(context.Background(), providers.AuthorizeRequest{
		Amount: money(1234, "BRL", 100),
		Method: providers.PaymentMethod{Type: "CARD", InstrumentReference: "pm_1"},
	}); err != nil {
		cases["authorize"] = err
	}
	if _, err := client.Transfer(context.Background(), providers.TransferRequest{
		Amount:      money(1000, "BRL", 100),
		Destination: providers.Destination{Network: "STRIPE", Type: "ACCOUNT", Value: "acct_1"},
	}); err != nil {
		cases["transfer"] = err
	}

	if len(cases) != 3 {
		t.Fatalf("operations accepted an empty idempotency key: %v", cases)
	}
	for name, err := range cases {
		var requestErr *RequestError
		if !errors.As(err, &requestErr) {
			t.Errorf("%s error = %v, want RequestError", name, err)
		}
		if client.Classify(err) != providers.ErrorClassTerminal {
			t.Errorf("%s error classified %q, want terminal", name, client.Classify(err))
		}
	}
}

func TestAuthorizeRequiresActionIsTerminal(t *testing.T) {
	client := opsClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		return testResponse(http.StatusOK, `{"id":"pi_1","status":"requires_action"}`), nil
	}))
	_, err := client.Authorize(context.Background(), providers.AuthorizeRequest{
		Amount:         money(1234, "BRL", 100),
		IdempotencyKey: "idem_a",
		Method:         providers.PaymentMethod{Type: "CARD", InstrumentReference: "pm_1"},
	})
	var invalid *providers.InvalidRequestError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want InvalidRequestError for SCA/3DS", err)
	}
}

func TestRefundKeyUsesResolvedIntentForCheckoutSessions(t *testing.T) {
	calls := 0
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			return testResponse(http.StatusOK,
				`{"id":"cs_1","payment_intent":{"id":"pi_1","status":"succeeded"}}`), nil
		default:
			if req.Header.Get("Idempotency-Key") != "refund:pi_1:500" {
				t.Fatalf("idempotency key = %q, want the resolved intent key", req.Header.Get("Idempotency-Key"))
			}
			return testResponse(http.StatusOK, `{"id":"re_1","status":"succeeded","amount":500}`), nil
		}
	}))

	result, err := client.Refund(context.Background(), "cs_1", money(500, "BRL", 100))
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if result.PaymentID != "pi_1" {
		t.Fatalf("payment ID = %s, want the resolved intent", result.PaymentID)
	}
}

func TestCaptureRefusesIntentThatWasNotAuthorized(t *testing.T) {
	calls := 0
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		return testResponse(http.StatusOK, `{"id":"pi_1","status":"succeeded"}`), nil
	}))
	_, err := client.Capture(context.Background(), "pi_1", money(1234, "BRL", 100))
	var invalid *providers.InvalidRequestError
	if !errors.As(err, &invalid) || invalid.Field != "authorization_id" {
		t.Fatalf("error = %v, want InvalidRequestError", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (no capture request)", calls)
	}
}

func TestRefundCapturedPayment(t *testing.T) {
	calls := 0
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			if req.URL.Path != "/v1/payment_intents/pi_1" {
				t.Fatalf("first path = %s", req.URL.Path)
			}
			return testResponse(http.StatusOK, `{"id":"pi_1","status":"succeeded"}`), nil
		default:
			if req.URL.Path != "/v1/refunds" {
				t.Fatalf("second path = %s", req.URL.Path)
			}
			if req.Header.Get("Idempotency-Key") != "refund:pi_1:500" {
				t.Fatalf("idempotency key = %q", req.Header.Get("Idempotency-Key"))
			}
			form := readForm(t, req)
			if form.Get("payment_intent") != "pi_1" || form.Get("amount") != "500" {
				t.Fatalf("refund form = %v", form)
			}
			return testResponse(http.StatusOK, `{"id":"re_1","status":"succeeded","amount":500}`), nil
		}
	}))

	result, err := client.Refund(context.Background(), "pi_1", money(500, "BRL", 100))
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if result.RefundID != "re_1" || result.PaymentID != "pi_1" || result.State != providers.PaymentStateRefunded {
		t.Fatalf("result = %+v", result)
	}
}

func TestRefundCancelsUncapturedAuthorization(t *testing.T) {
	calls := 0
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			return testResponse(http.StatusOK, `{"id":"pi_1","status":"requires_capture"}`), nil
		default:
			if req.URL.Path != "/v1/payment_intents/pi_1/cancel" {
				t.Fatalf("path = %s", req.URL.Path)
			}
			return testResponse(http.StatusOK, `{"id":"pi_1","status":"canceled"}`), nil
		}
	}))

	result, err := client.Refund(context.Background(), "pi_1", money(500, "BRL", 100))
	if err != nil {
		t.Fatalf("Refund: %v", err)
	}
	if result.State != providers.PaymentStateCancelled || result.PaymentID != "pi_1" {
		t.Fatalf("result = %+v", result)
	}
}

func TestRefundFailureIsTerminal(t *testing.T) {
	calls := 0
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return testResponse(http.StatusOK, `{"id":"pi_1","status":"succeeded"}`), nil
		}
		return testResponse(http.StatusOK, `{"id":"re_1","status":"failed","amount":500}`), nil
	}))
	_, err := client.Refund(context.Background(), "pi_1", money(500, "BRL", 100))
	if err == nil {
		t.Fatal("Refund succeeded on a failed refund")
	}
	if client.Classify(err) != providers.ErrorClassTerminal {
		t.Fatalf("Classify(%v) = %q, want terminal", err, client.Classify(err))
	}
}

func TestTransferToConnectedAccount(t *testing.T) {
	var form url.Values
	client := opsClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		form = readForm(t, req)
		if req.URL.Path != "/v1/transfers" {
			t.Fatalf("path = %s", req.URL.Path)
		}
		return testResponse(http.StatusOK, `{"id":"tr_1","reversed":false}`), nil
	}))

	result, err := client.Transfer(context.Background(), providers.TransferRequest{
		Amount:         money(1000, "BRL", 100),
		IdempotencyKey: "idem_t",
		Destination:    providers.Destination{Network: "STRIPE", Type: "ACCOUNT", Value: "acct_1"},
	})
	if err != nil {
		t.Fatalf("Transfer: %v", err)
	}
	if form.Get("destination") != "acct_1" || form.Get("amount") != "1000" || form.Get("currency") != "brl" {
		t.Fatalf("form = %v", form)
	}
	if result.TransferID != "tr_1" || result.State != providers.PaymentStateSettled {
		t.Fatalf("result = %+v", result)
	}
}

func TestTransferRequiresConnectedAccount(t *testing.T) {
	client := opsClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid destination must not reach the network")
		return nil, nil
	}))
	_, err := client.Transfer(context.Background(), providers.TransferRequest{
		Amount:         money(1000, "BRL", 100),
		IdempotencyKey: "idem_1",
		Destination:    providers.Destination{Network: "PIX", Type: "EMAIL", Value: "recipient@example.test"},
	})
	var invalid *providers.InvalidRequestError
	if !errors.As(err, &invalid) || invalid.Field != "destination.value" {
		t.Fatalf("error = %v, want InvalidRequestError", err)
	}
}

func TestPayoutIsUnsupported(t *testing.T) {
	client := opsClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("payout must not reach the network")
		return nil, nil
	}))
	_, err := client.Payout(context.Background(), providers.PayoutRequest{
		Amount: money(1000, "BRL", 100),
	})
	var unsupported *providers.UnsupportedOperationError
	if !errors.As(err, &unsupported) {
		t.Fatalf("error = %v, want UnsupportedOperationError", err)
	}
}

func TestUnknownIntentStatusIsUnknown(t *testing.T) {
	_, err := mapIntentStatus("a_status_from_the_future")
	var unknown *providers.UnknownStateError
	if !errors.As(err, &unknown) {
		t.Fatalf("error = %v, want UnknownStateError", err)
	}
}
