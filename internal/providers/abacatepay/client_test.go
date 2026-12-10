package abacatepay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func testHTTPResponse(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

func testClient(t *testing.T, transport http.RoundTripper) *Client {
	t.Helper()
	client, err := New(Config{
		APIKey:        "test-api-key",
		BaseURL:       "https://api.abacatepay.com",
		WebhookSecret: "test-webhook-secret",
		Transport:     transport,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return client
}

func exactMoney(minorUnits int64) providers.Money {
	return providers.Money{MinorUnits: big.NewInt(minorUnits), Currency: "BRL", Precision: 100}
}

func TestNewRejectsHTTPBaseURL(t *testing.T) {
	client, err := New(Config{APIKey: "test-api-key", BaseURL: "http://api.abacatepay.com"})
	if err == nil {
		t.Fatal("New() accepted an HTTP payment API base URL")
	}
	if client != nil {
		t.Fatalf("New() client = %+v, want nil for an insecure base URL", client)
	}
}

func TestOversizedResponsesPreserveHTTPStatus(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		wantClass providers.ErrorClass
		wantAPI   bool
	}{
		{name: "large 503 keeps retryable status", status: http.StatusServiceUnavailable, wantClass: providers.ErrorClassRetryable, wantAPI: true},
		{name: "large 200 remains rejected", status: http.StatusOK, wantClass: providers.ErrorClassUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				return testHTTPResponse(req, tt.status, strings.Repeat("x", maxResponseBytes+1)), nil
			}))
			_, err := client.do(context.Background(), http.MethodGet, "/v2/test", nil, nil)
			if err == nil {
				t.Fatal("oversized response was accepted")
			}
			var apiErr *APIError
			if errors.As(err, &apiErr) != tt.wantAPI {
				t.Fatalf("APIError present = %v, want %v; error = %v", apiErr != nil, tt.wantAPI, err)
			}
			if apiErr != nil && apiErr.StatusCode != tt.status {
				t.Errorf("APIError status = %d, want %d", apiErr.StatusCode, tt.status)
			}
			if got := client.Classify(err); got != tt.wantClass {
				t.Errorf("Classify(oversized response) = %q, want %q", got, tt.wantClass)
			}
		})
	}
}

func TestRedirectRefusalIsTerminalButTimeoutIsRetryable(t *testing.T) {
	redirectCalls := 0
	redirectClient := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		redirectCalls++
		response := testHTTPResponse(req, http.StatusFound, "")
		response.Header.Set("Location", "https://redirect.example.test/next")
		return response, nil
	}))
	_, redirectErr := redirectClient.do(context.Background(), http.MethodGet, "/v2/test", nil, nil)
	if redirectErr == nil {
		t.Fatal("redirect response was followed or accepted")
	}
	var refused *redirectRefusedError
	if !errors.As(redirectErr, &refused) {
		t.Fatalf("redirect error = %T %v, want redirectRefusedError", redirectErr, redirectErr)
	}
	if got := redirectClient.Classify(redirectErr); got != providers.ErrorClassTerminal {
		t.Errorf("Classify(redirect refusal) = %q, want terminal", got)
	}
	if redirectCalls != 1 {
		t.Errorf("RoundTripper calls after refused redirect = %d, want 1", redirectCalls)
	}

	timeoutClient := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: context.DeadlineExceeded}
	}))
	_, timeoutErr := timeoutClient.do(context.Background(), http.MethodGet, "/v2/test", nil, nil)
	if timeoutErr == nil || timeoutClient.Classify(timeoutErr) != providers.ErrorClassRetryable {
		t.Fatalf("Classify(timeout) = %q, error = %v; want retryable", timeoutClient.Classify(timeoutErr), timeoutErr)
	}
}

func TestInitiatePaymentUsesPixPathHeadersExactCentavosAndStableExternalID(t *testing.T) {
	calls := 0
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != http.MethodPost {
			t.Errorf("request method = %s, want POST", req.Method)
		}
		if req.URL.Path != "/v2/transparents/create" {
			t.Errorf("request path = %s, want /v2/transparents/create", req.URL.Path)
		}
		if req.Header.Get("Authorization") != "Bearer test-api-key" {
			t.Errorf("Authorization = %q, want Bearer test-api-key", req.Header.Get("Authorization"))
		}
		if got := req.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		var payload struct {
			Method string `json:"method"`
			Data   struct {
				Amount      json.Number `json:"amount"`
				ExternalID  string      `json:"externalId"`
				Description string      `json:"description"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Errorf("decode request body %s: %v", body, err)
		} else {
			if payload.Method != "PIX" || payload.Data.Amount.String() != "12345" || payload.Data.ExternalID != "workflow-order-17" || payload.Data.Description != "order payment" {
				t.Errorf("decoded request = %+v, want method PIX and nested exact data fields", payload)
			}
		}
		responseBody := `{"data":{"id":"pix_char_abc123","status":"PENDING","amount":12345,"brCode":"000201010212...","brCodeBase64":"cGl4LWJyY29kZQ==","expiresAt":"2030-01-02T03:04:05Z"},"success":true,"error":null}`
		if calls == 2 {
			responseBody = `{"data":{"id":"pix_char_abc123","status":"PENDING","amount":12345,"brCode":"000201010212...","brCodeBase64":"cGl4LWJyY29kZQ==","expiresAt":"2030-01-02T03:04:05Z"},"success":{"message":"created"},"error":null}`
		}
		return testHTTPResponse(req, http.StatusOK, responseBody), nil
	}))

	req := providers.InitiatePaymentRequest{
		Amount:         exactMoney(12345),
		IdempotencyKey: "workflow-order-17",
		Method:         providers.PaymentMethod{Type: "PIX"},
		Description:    "order payment",
	}
	for i := 0; i < 2; i++ {
		result, err := client.InitiatePayment(context.Background(), req)
		if err != nil {
			t.Fatalf("InitiatePayment() call %d error = %v", i+1, err)
		}
		if result.PaymentID != "pix_char_abc123" || result.State != providers.PaymentStatePending {
			t.Errorf("InitiatePayment() result = %+v, want payment pix_char_abc123 pending", result)
		}
		if result.Amount.MinorUnits == nil || result.Amount.MinorUnits.Cmp(big.NewInt(12345)) != 0 {
			t.Errorf("returned amount = %+v, want exactly 12345 minor units", result.Amount)
		}
	}
	if calls != 2 {
		t.Fatalf("request count = %d, want 2 with stable externalId", calls)
	}
}

func TestInitiatePaymentRejectsInvalidSuccessSignals(t *testing.T) {
	responses := []struct{ name, body string }{
		{name: "missing success", body: `{"data":{"id":"pix_char_1","status":"PENDING","amount":100},"error":null}`},
		{name: "null success", body: `{"data":{"id":"pix_char_1","status":"PENDING","amount":100},"success":null,"error":null}`},
		{name: "false success", body: `{"data":{"id":"pix_char_1","status":"PENDING","amount":100},"success":false,"error":null}`},
		{name: "malformed success", body: `{"data":{"id":"pix_char_1","status":"PENDING","amount":100},"success":"true","error":null}`},
	}
	responses = append(responses, struct{ name, body string }{name: "positive success conflicts with provider error", body: `{"data":{"id":"pix_char_1","status":"PENDING","amount":100},"success":true,"error":{"code":"INVALID_REQUEST","message":"conflict"}}`})
	for _, tt := range responses {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				return testHTTPResponse(req, http.StatusOK, tt.body), nil
			}))
			_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{Amount: exactMoney(100), IdempotencyKey: "success-signal-test", Method: providers.PaymentMethod{Type: "PIX"}})
			if err == nil || client.Classify(err) != providers.ErrorClassUnknown {
				t.Fatalf("InitiatePayment() error = %v, want unknown response error", err)
			}
			if calls != 1 {
				t.Fatalf("HTTP calls = %d, want 1", calls)
			}
		})
	}
}

func TestInitiatePaymentRejectsInvalidAmountBeforeHTTP(t *testing.T) {
	invalid := []struct {
		name   string
		amount providers.Money
	}{
		{name: "negative", amount: providers.Money{MinorUnits: big.NewInt(-1), Currency: "BRL", Precision: 100}},
		{name: "nil minor units", amount: providers.Money{Currency: "BRL", Precision: 100}},
		{name: "invalid precision", amount: providers.Money{MinorUnits: big.NewInt(1), Currency: "BRL", Precision: 3}},
		{name: "non-cent precision", amount: providers.Money{MinorUnits: big.NewInt(1), Currency: "BRL", Precision: 1000}},
		{name: "empty currency", amount: providers.Money{MinorUnits: big.NewInt(1), Precision: 100}},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				return testHTTPResponse(req, http.StatusOK, `{}`), nil
			}))
			_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
				Amount:         tt.amount,
				IdempotencyKey: "invalid-amount",
				Method:         providers.PaymentMethod{Type: "PIX"},
			})
			if err == nil {
				t.Fatal("InitiatePayment() succeeded with invalid amount, want validation error")
			}
			if calls != 0 {
				t.Fatalf("invalid amount caused %d HTTP calls, want 0", calls)
			}
			if got := client.Classify(err); got != providers.ErrorClassTerminal {
				t.Errorf("Classify(invalid money) = %q, want terminal", got)
			}
		})
	}
}

func TestInitiatePaymentSerializesMaxSafeJSONIntegerExactly(t *testing.T) {
	const amount int64 = 9007199254740991
	calls := 0
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if !strings.Contains(string(body), `"amount":9007199254740991`) {
			t.Errorf("request body = %s, want exact max safe integer centavos", body)
		}
		return testHTTPResponse(req, http.StatusOK, `{"data":{"id":"pix_char_large","status":"PENDING","amount":9007199254740991,"brCode":"000201...","brCodeBase64":"cGl4","expiresAt":"2030-01-02T03:04:05Z"},"success":true,"error":null}`), nil
	}))
	_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         providers.Money{MinorUnits: big.NewInt(amount), Currency: "BRL", Precision: 100},
		IdempotencyKey: "large-amount-order",
		Method:         providers.PaymentMethod{Type: "PIX"},
	})
	if err != nil {
		t.Fatalf("InitiatePayment() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("HTTP calls = %d, want 1", calls)
	}
}

func TestInitiatePaymentRejectsIntegerAboveSafeJSONCeilingBeforeHTTP(t *testing.T) {
	calls := 0
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		return testHTTPResponse(req, http.StatusOK, `{}`), nil
	}))
	_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         providers.Money{MinorUnits: big.NewInt(9007199254740992), Currency: "BRL", Precision: 100},
		IdempotencyKey: "above-safe-integer-order",
		Method:         providers.PaymentMethod{Type: "PIX"},
	})
	if err == nil {
		t.Fatal("InitiatePayment() accepted amount above max safe JSON integer")
	}
	if calls != 0 {
		t.Fatalf("above-ceiling amount caused %d HTTP calls, want 0", calls)
	}
}

func TestNewAllowsMissingAPIKeyButPaymentFailsClosed(t *testing.T) {
	calls := 0
	client, err := New(Config{
		BaseURL: "https://api.abacatepay.com",
		Transport: testRoundTripper(func(req *http.Request) (*http.Response, error) {
			calls++
			return testHTTPResponse(req, http.StatusOK, `{}`), nil
		}),
	})
	if err != nil {
		t.Fatalf("New() with empty API key error = %v, want ledger-only construction to succeed", err)
	}
	_, err = client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         exactMoney(100),
		IdempotencyKey: "missing-api-key-order",
		Method:         providers.PaymentMethod{Type: "PIX"},
	})
	if err == nil {
		t.Fatal("InitiatePayment() with empty API key succeeded, want terminal configuration error")
	}
	if got := client.Classify(err); got != providers.ErrorClassTerminal {
		t.Errorf("Classify(missing API key) = %q, want terminal", got)
	}
	if calls != 0 {
		t.Fatalf("request count = %d, want 0", calls)
	}
}

func TestAuthorizeAndCaptureAreUnsupportedWithoutHTTPCalls(t *testing.T) {
	calls := 0
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		return testHTTPResponse(req, http.StatusOK, `{}`), nil
	}))

	_, err := client.Authorize(context.Background(), providers.AuthorizeRequest{Amount: exactMoney(100)})
	assertUnsupportedOperation(t, err, "Authorize")
	if got := client.Classify(err); got != providers.ErrorClassTerminal {
		t.Errorf("Classify(unsupported Authorize) = %q, want terminal", got)
	}
	_, err = client.Capture(context.Background(), "authorization-1", exactMoney(100))
	assertUnsupportedOperation(t, err, "Capture")
	if calls != 0 {
		t.Fatalf("unsupported operations made %d HTTP calls, want 0", calls)
	}
}

func assertUnsupportedOperation(t *testing.T, err error, operation string) {
	t.Helper()
	var unsupported *providers.UnsupportedOperationError
	if !errors.As(err, &unsupported) {
		t.Fatalf("error = %v, want UnsupportedOperationError", err)
	}
	if unsupported.Operation != operation {
		t.Errorf("unsupported operation = %q, want %q", unsupported.Operation, operation)
	}
}

func TestFullRefundReadsOriginalAndPostsExactResourceID(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		lookupPath string
		lookupBody string
		refundPath string
	}{
		{
			name:       "transparent",
			id:         "pix_char_abc123",
			lookupPath: "/v2/transparents/list",
			lookupBody: `{"data":[{"id":"pix_char_abc123","status":"PAID","amount":12345,"currency":"BRL","method":"PIX"}],"success":true,"error":null,"pagination":{"hasMore":false,"next":null,"before":null}}`,
			refundPath: "/v2/transparents/refund",
		},
		{
			name:       "checkout",
			id:         "bill_abc123",
			lookupPath: "/v2/checkouts/get",
			lookupBody: `{"data":{"id":"bill_abc123","status":"PAID","paidAmount":12345,"currency":"BRL"},"success":true,"error":null}`,
			refundPath: "/v2/checkouts/refund",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Header.Get("Authorization") != "Bearer test-api-key" {
					t.Errorf("Authorization = %q, want Bearer test-api-key", req.Header.Get("Authorization"))
				}
				switch calls {
				case 1:
					if req.Method != http.MethodGet || req.URL.Path != tt.lookupPath || req.URL.Query().Get("id") != tt.id {
						t.Errorf("lookup = %s %s?%s, want GET %s?id=%s", req.Method, req.URL.Path, req.URL.RawQuery, tt.lookupPath, tt.id)
					}
					return testHTTPResponse(req, http.StatusOK, tt.lookupBody), nil
				case 2:
					if req.Method != http.MethodPost || req.URL.Path != tt.refundPath {
						t.Errorf("refund = %s %s, want POST %s", req.Method, req.URL.Path, tt.refundPath)
					}
					var payload struct {
						ID string `json:"id"`
					}
					if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
						t.Errorf("decode refund request: %v", err)
					}
					if payload.ID != tt.id {
						t.Errorf("refund request id = %q, want exact original ID %q", payload.ID, tt.id)
					}
					return testHTTPResponse(req, http.StatusOK, fmt.Sprintf(`{"data":{"id":"refund_123","originalId":%q,"amount":12345,"status":"COMPLETE"},"success":true,"error":null}`, tt.id)), nil
				default:
					t.Errorf("unexpected HTTP request %d: %s %s", calls, req.Method, req.URL.Path)
					return testHTTPResponse(req, http.StatusInternalServerError, `{}`), nil
				}
			}))
			result, err := client.Refund(context.Background(), providers.ExternalID(tt.id), exactMoney(12345))
			if err != nil {
				t.Fatalf("full Refund() error = %v", err)
			}
			if result.PaymentID != providers.ExternalID(tt.id) || result.Amount.MinorUnits == nil || result.Amount.MinorUnits.Cmp(big.NewInt(12345)) != 0 || result.State != providers.PaymentStateRefunded {
				t.Errorf("full refund result = %+v, want original payment ID and full amount", result)
			}
			if calls != 2 {
				t.Fatalf("HTTP calls = %d, want original lookup followed by refund", calls)
			}
		})
	}
}

func TestRefundLostResponseIsTerminalUntilConfirmed(t *testing.T) {
	const paymentID = "pix_char_abc123"
	lookupReads := 0
	postCalls := 0
	refundApplied := false
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		switch req.Method {
		case http.MethodGet:
			lookupReads++
			status := "PAID"
			if refundApplied && lookupReads >= 3 {
				status = "REFUNDED"
			}
			body := fmt.Sprintf(`{"data":[{"id":%q,"status":%q,"amount":12345}],"success":true,"error":null,"pagination":{"hasMore":false,"next":null,"before":null}}`, paymentID, status)
			return testHTTPResponse(req, http.StatusOK, body), nil
		case http.MethodPost:
			postCalls++
			refundApplied = true
			return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: context.DeadlineExceeded}
		default:
			return nil, fmt.Errorf("unexpected refund request %s %s", req.Method, req.URL.Path)
		}
	}))

	// The POST left no answer and the lookup still says PAID. Whether money moved
	// is unknown, and the provider documents no idempotency key, so the client
	// refuses to retry on its own: it reports ambiguity and stops.
	_, firstErr := client.Refund(context.Background(), providers.ExternalID(paymentID), exactMoney(12345))
	if firstErr == nil || client.Classify(firstErr) != providers.ErrorClassTerminal {
		t.Fatalf("first Refund() error = %v, want terminal ambiguous error", firstErr)
	}
	var ambiguous *providers.AmbiguousResultError
	if !errors.As(firstErr, &ambiguous) {
		t.Fatalf("first Refund() error = %v, want *AmbiguousResultError", firstErr)
	}

	// Once the status actually reflects the refund, an explicit new call recovers
	// it — no retry loop, but the information is not lost.
	result, err := client.Refund(context.Background(), providers.ExternalID(paymentID), exactMoney(12345))
	if err != nil {
		t.Fatalf("retry Refund() error = %v, want recovered refunded result", err)
	}
	if result.State != providers.PaymentStateRefunded || result.PaymentID != providers.ExternalID(paymentID) || result.Amount.MinorUnits == nil || result.Amount.MinorUnits.Cmp(big.NewInt(12345)) != 0 {
		t.Fatalf("recovered Refund() result = %+v, want refunded original payment and full amount", result)
	}
	if result.RefundID != "" {
		t.Fatalf("recovered RefundID = %q, want empty because lookup exposes no refund history", result.RefundID)
	}
	if postCalls != 1 {
		t.Fatalf("refund POST calls = %d, want exactly one after recovery", postCalls)
	}
	if lookupReads != 3 {
		t.Fatalf("refund lookup calls = %d, want original, ambiguous-outcome check, and retry recovery", lookupReads)
	}
}

func TestCheckoutRefundRecoveryDistinguishesUpsellOutcomes(t *testing.T) {
	const paymentID = "bill_abc123"
	tests := []struct {
		name            string
		upsellProductID string
		recoveryStatus  string
		postStatus      int
		wantClass       providers.ErrorClass
		wantRecovered   bool
		wantAmbiguous   bool
		wantReason      []string
	}{
		{name: "upsell keeps checkout paid", upsellProductID: "upsell_1", recoveryStatus: "PAID", wantClass: providers.ErrorClassTerminal, wantAmbiguous: true, wantReason: []string{"upsell", "PAID"}},
		{name: "upsell checkout reports refunded", upsellProductID: "upsell_1", recoveryStatus: "REFUNDED", wantRecovered: true},
		{name: "no upsell remains paid", recoveryStatus: "PAID", wantClass: providers.ErrorClassTerminal, wantAmbiguous: true, wantReason: []string{"definitive refusal"}},
		{name: "no upsell reports refunded", recoveryStatus: "REFUNDED", wantRecovered: true},
		{name: "no upsell refused with 422", recoveryStatus: "PAID", postStatus: http.StatusUnprocessableEntity, wantClass: providers.ErrorClassTerminal},
		{name: "no upsell fails with 503", recoveryStatus: "PAID", postStatus: http.StatusServiceUnavailable, wantClass: providers.ErrorClassTerminal, wantAmbiguous: true, wantReason: []string{"definitive refusal"}},
		{name: "no upsell times out at 408", recoveryStatus: "PAID", postStatus: http.StatusRequestTimeout, wantClass: providers.ErrorClassTerminal, wantAmbiguous: true, wantReason: []string{"definitive refusal"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookupReads, refundPosts := 0, 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				switch req.Method {
				case http.MethodGet:
					lookupReads++
					status := "PAID"
					if lookupReads > 1 {
						status = tt.recoveryStatus
					}
					body := fmt.Sprintf(`{"data":{"id":%q,"status":%q,"paidAmount":12345,"upSellProductId":%q},"success":true,"error":null}`, paymentID, status, tt.upsellProductID)
					return testHTTPResponse(req, http.StatusOK, body), nil
				case http.MethodPost:
					refundPosts++
					if req.URL.Path != "/v2/checkouts/refund" {
						t.Errorf("refund path = %q, want /v2/checkouts/refund", req.URL.Path)
					}
					if tt.postStatus != 0 {
						return testHTTPResponse(req, tt.postStatus, `{"error":{"code":"REFUSED","message":"refused"},"success":false}`), nil
					}
					return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: context.DeadlineExceeded}
				default:
					return nil, fmt.Errorf("unexpected checkout refund request %s %s", req.Method, req.URL.Path)
				}
			}))

			result, err := client.Refund(context.Background(), providers.ExternalID(paymentID), exactMoney(12345))
			if tt.wantRecovered {
				if err != nil {
					t.Fatalf("Refund() error = %v, want status-confirmed recovery", err)
				}
				if result.State != providers.PaymentStateRefunded || result.PaymentID != providers.ExternalID(paymentID) || result.RefundID != "" || result.Amount.MinorUnits == nil || result.Amount.MinorUnits.Cmp(big.NewInt(12345)) != 0 {
					t.Fatalf("Refund() result = %+v, want refunded payment and full amount without historic refund ID", result)
				}
			} else {
				if err == nil || client.Classify(err) != tt.wantClass {
					t.Fatalf("Refund() error = %v, class = %q, want %q", err, client.Classify(err), tt.wantClass)
				}
				var ambiguous *providers.AmbiguousResultError
				gotAmbiguous := errors.As(err, &ambiguous)
				if gotAmbiguous != tt.wantAmbiguous {
					t.Fatalf("AmbiguousResultError present = %v, want %v: %v", gotAmbiguous, tt.wantAmbiguous, err)
				}
				for _, want := range tt.wantReason {
					if !strings.Contains(ambiguous.Reason, want) {
						t.Errorf("ambiguous reason = %q, want it to contain %q", ambiguous.Reason, want)
					}
				}
			}
			if lookupReads != 2 || refundPosts != 1 {
				t.Errorf("lookup reads = %d, refund POSTs = %d; want two reads and one POST", lookupReads, refundPosts)
			}
		})
	}
}

func TestLookupRefundAmountMarksUpsellOnlyForCheckout(t *testing.T) {
	const paymentID = "pix_char_abc123"
	transparent, err := lookupRefundAmount([]byte(`{"data":[{"id":"pix_char_abc123","status":"PAID","amount":12345,"upSellProductId":"upsell_1"}]}`), paymentID, "transparent")
	if err != nil {
		t.Fatalf("transparent lookup error = %v", err)
	}
	if transparent.hasUpsell {
		t.Fatal("transparent resource must not be treated as a checkout with upsell")
	}

	checkout, err := lookupRefundAmount([]byte(`{"data":{"id":"bill_abc123","status":"PAID","paidAmount":12345,"upSellProductId":"upsell_1"}}`), "bill_abc123", "checkout")
	if err != nil {
		t.Fatalf("checkout lookup error = %v", err)
	}
	if !checkout.hasUpsell {
		t.Fatal("checkout lookup omitted its documented upsell marker")
	}
}

func TestRefundRecoversMismatchedResponseWhenOriginalShowsRefunded(t *testing.T) {
	const paymentID = "pix_char_abc123"
	lookupReads := 0
	calls := 0
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method == http.MethodGet {
			lookupReads++
			status := "PAID"
			if lookupReads == 2 {
				status = "REFUNDED"
			}
			body := fmt.Sprintf(`{"data":[{"id":%q,"status":%q,"amount":12345}],"success":true,"error":null,"pagination":{"hasMore":false,"next":null,"before":null}}`, paymentID, status)
			return testHTTPResponse(req, http.StatusOK, body), nil
		}
		return testHTTPResponse(req, http.StatusOK, `{"data":{"id":"refund_123","originalId":"pix_char_abc123","amount":12344,"status":"COMPLETE"},"success":true,"error":null}`), nil
	}))
	result, err := client.Refund(context.Background(), providers.ExternalID(paymentID), exactMoney(12345))
	if err != nil {
		t.Fatalf("Refund() error = %v, want status-confirmed recovery", err)
	}
	if result.State != providers.PaymentStateRefunded || result.PaymentID != providers.ExternalID(paymentID) || result.RefundID != "" || result.Amount.MinorUnits == nil || result.Amount.MinorUnits.Cmp(big.NewInt(12345)) != 0 {
		t.Fatalf("Refund() result = %+v, want recovered full refund without historic refund ID", result)
	}
	if calls != 3 || lookupReads != 2 {
		t.Fatalf("HTTP calls = %d, lookup calls = %d; want lookup, refund POST, and status recovery", calls, lookupReads)
	}
}

func TestRefundRequiresFinalResponseMatchingOriginalPayment(t *testing.T) {
	const paymentID = "pix_char_abc123"
	tests := []struct {
		name string
		body string
	}{
		{name: "missing status", body: `{"data":{"id":"refund_123","originalId":"pix_char_abc123","amount":12345},"success":true,"error":null}`},
		{name: "pending status", body: `{"data":{"id":"refund_123","originalId":"pix_char_abc123","amount":12345,"status":"PENDING"},"success":true,"error":null}`},
		{name: "mismatched original ID", body: `{"data":{"id":"refund_123","originalId":"pix_char_other","amount":12345,"status":"COMPLETE"},"success":true,"error":null}`},
		{name: "mismatched amount", body: `{"data":{"id":"refund_123","originalId":"pix_char_abc123","amount":12344,"status":"COMPLETE"},"success":true,"error":null}`},
		{name: "omitted success", body: `{"data":{"id":"refund_123","originalId":"pix_char_abc123","amount":12345,"status":"COMPLETE"},"error":null}`},
		{name: "null success", body: `{"data":{"id":"refund_123","originalId":"pix_char_abc123","amount":12345,"status":"COMPLETE"},"success":null,"error":null}`},
		{name: "blank refund ID", body: `{"data":{"id":"  ","originalId":"pix_char_abc123","amount":12345,"status":"COMPLETE"},"success":true,"error":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method == http.MethodGet {
					if req.URL.Path != "/v2/transparents/list" || req.URL.Query().Get("id") != paymentID {
						t.Errorf("lookup = %s %s?%s, want transparent lookup for %s", req.Method, req.URL.Path, req.URL.RawQuery, paymentID)
					}
					return testHTTPResponse(req, http.StatusOK, `{"data":[{"id":"pix_char_abc123","status":"PAID","amount":12345}],"success":true,"error":null,"pagination":{"hasMore":false,"next":null,"before":null}}`), nil
				}
				if req.Method != http.MethodPost || req.URL.Path != "/v2/transparents/refund" {
					t.Errorf("refund response request = %s %s, want one refund POST", req.Method, req.URL.Path)
				}
				return testHTTPResponse(req, http.StatusOK, tt.body), nil
			}))
			result, err := client.Refund(context.Background(), providers.ExternalID(paymentID), exactMoney(12345))
			if err == nil {
				t.Fatal("Refund() accepted incomplete or inconsistent success response")
			}
			// The POST returned 2xx with a body we could not trust, and the lookup
			// still says PAID. Whether money moved is unknown, and the provider has
			// no idempotency key — retrying can refund twice, so this is terminal.
			if got := client.Classify(err); got != providers.ErrorClassTerminal {
				t.Errorf("Classify(refund response parse error) = %q, want terminal: %v", got, err)
			}
			if result.State == providers.PaymentStateRefunded {
				t.Errorf("Refund() reported refunded for invalid response: %+v", result)
			}
			if calls != 3 {
				t.Fatalf("HTTP calls = %d, want lookup, refund, and reconciliation lookup", calls)
			}
		})
	}
}

func TestRefundRequiresFullOriginalAmountAndUsesDocumentedLookups(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		lookupPath string
		lookupBody string
	}{
		{
			name:       "transparent",
			id:         "pix_char_abc123",
			lookupPath: "/v2/transparents/list",
			lookupBody: `{"data":[{"id":"pix_char_abc123","status":"PAID","amount":12345,"currency":"BRL","method":"PIX"}],"success":true,"error":null,"pagination":{"hasMore":false,"next":null,"before":null}}`,
		},
		{
			name:       "checkout",
			id:         "bill_abc123",
			lookupPath: "/v2/checkouts/get",
			lookupBody: `{"data":{"id":"bill_abc123","status":"PAID","paidAmount":12345,"currency":"BRL"},"success":true,"error":null}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != http.MethodGet || req.URL.Path != tt.lookupPath || req.URL.Query().Get("id") != tt.id {
					t.Errorf("lookup request = %s %s?%s, want GET %s?id=%s", req.Method, req.URL.Path, req.URL.RawQuery, tt.lookupPath, tt.id)
				}
				if req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/refund") {
					t.Errorf("partial refund issued request %s %s", req.Method, req.URL.Path)
				}
				return testHTTPResponse(req, http.StatusOK, tt.lookupBody), nil
			}))
			_, err := client.Refund(context.Background(), providers.ExternalID(tt.id), exactMoney(12344))
			if err == nil {
				t.Fatal("partial refund succeeded, want full-only validation error")
			}
			if got := client.Classify(err); got != providers.ErrorClassTerminal {
				t.Errorf("Classify(partial refund) = %q, want terminal", got)
			}
			if calls != 1 {
				t.Fatalf("HTTP calls = %d, want exactly one documented lookup and no refund request", calls)
			}
		})
	}
}

func TestPayoutAndTransferUseDistinctOwnerAndBeneficiaryEndpoints(t *testing.T) {
	calls := 0
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(req.Body)
		var got struct {
			Amount     json.Number `json:"amount"`
			ExternalID string      `json:"externalId"`
			Pix        struct {
				Key  string `json:"key"`
				Type string `json:"type"`
			} `json:"pix"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		path, id, key, typ := "/v2/payouts/create", "owner-withdrawal-9", "11122233344", "CPF"
		if calls == 2 {
			path, id, key, typ = "/v2/pix/send", "beneficiary-transfer-9", "recipient@example.test", "EMAIL"
		}
		if req.Method != http.MethodPost || req.URL.Path != path || req.Header.Get("Authorization") != "Bearer test-api-key" {
			t.Errorf("request = %s %s, want POST %s with bearer auth", req.Method, req.URL.Path, path)
		}
		if got.Amount.String() != "500" || got.ExternalID != id || got.Pix.Key != key || got.Pix.Type != typ {
			t.Errorf("request body = %+v, want amount/externalId and nested pix key/type", got)
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(body, &fields)
		if _, ok := fields["pixKey"]; ok {
			t.Error("request used flat pixKey")
		}
		if _, ok := fields["pixKeyType"]; ok {
			t.Error("request used flat pixKeyType")
		}
		return testHTTPResponse(req, http.StatusOK, `{"data":{"id":"operation-1","status":"COMPLETE","amount":500,"currency":"BRL"},"success":true,"error":null}`), nil
	}))
	if _, err := client.Payout(context.Background(), providers.PayoutRequest{Amount: exactMoney(500), IdempotencyKey: "owner-withdrawal-9", Destination: providers.Destination{Network: "PIX", Type: "CPF", Value: "11122233344"}}); err != nil {
		t.Fatalf("Payout() error = %v", err)
	}
	if _, err := client.Transfer(context.Background(), providers.TransferRequest{Amount: exactMoney(500), IdempotencyKey: "beneficiary-transfer-9", Destination: providers.Destination{Network: "PIX", Type: "EMAIL", Value: "recipient@example.test"}}); err != nil {
		t.Fatalf("Transfer() error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("HTTP calls = %d, want payout and transfer", calls)
	}
}
