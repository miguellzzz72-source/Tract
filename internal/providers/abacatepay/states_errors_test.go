package abacatepay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

func TestInitiatePaymentConvertsPrecisionTenToExactCentavos(t *testing.T) {
	calls := 0
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		var payload struct {
			Data struct {
				Amount json.Number `json:"amount"`
			} `json:"data"`
		}
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			t.Errorf("decode request body: %v", err)
		} else if payload.Data.Amount.String() != "100" {
			t.Errorf("converted amount = %s centavos, want exactly 100", payload.Data.Amount)
		}
		return testHTTPResponse(req, http.StatusOK, `{"data":{"id":"pix_char_100","status":"PENDING","amount":100,"brCode":"000201...","brCodeBase64":"cGl4","expiresAt":"2030-01-02T03:04:05Z"},"success":true,"error":null}`), nil
	}))
	_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         providers.Money{MinorUnits: big.NewInt(10), Currency: "BRL", Precision: 10},
		IdempotencyKey: "precision-ten-order",
		Method:         providers.PaymentMethod{Type: "PIX"},
	})
	if err != nil {
		t.Fatalf("InitiatePayment() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("HTTP calls = %d, want 1", calls)
	}
}

func TestMapPaymentStateSupportedStatusesAndResourceRules(t *testing.T) {
	tests := []struct {
		status   string
		resource string
		want     providers.PaymentState
	}{
		{status: "PENDING", resource: "transparent", want: providers.PaymentStatePending},
		{status: "PAID", resource: "transparent", want: providers.PaymentStateSettled},
		{status: "APPROVED", resource: "card", want: providers.PaymentStateSettled},
		{status: "COMPLETE", resource: "payout", want: providers.PaymentStateSettled},
		{status: "COMPLETE", resource: "transfer", want: providers.PaymentStateSettled},
		{status: "FAILED", resource: "operation", want: providers.PaymentStateFailed},
		{status: "UNDER_DISPUTE", resource: "transparent", want: providers.PaymentStateDisputed},
		{status: "REFUNDED", resource: "transparent", want: providers.PaymentStateRefunded},
		{status: "EXPIRED", resource: "transparent", want: providers.PaymentStateExpired},
		{status: "CANCELLED", resource: "transparent", want: providers.PaymentStateCancelled},
		{status: "REDEEMED", resource: "checkout", want: providers.PaymentStateNoPaymentDue},
	}
	for _, tt := range tests {
		t.Run(tt.status+"/"+tt.resource, func(t *testing.T) {
			got, err := mapPaymentState(tt.status, tt.resource)
			if err != nil {
				t.Fatalf("mapPaymentState(%q, %q) error = %v", tt.status, tt.resource, err)
			}
			if got != tt.want {
				t.Errorf("mapPaymentState(%q, %q) = %q, want %q", tt.status, tt.resource, got, tt.want)
			}
		})
	}
}

func TestMapPaymentStateRejectsUnknownAndMismatchedStatuses(t *testing.T) {
	tests := []struct {
		status   string
		resource string
	}{
		{status: "PROCESSING_LATER", resource: "transparent"},
		{status: "APPROVED", resource: "transparent"},
		{status: "COMPLETE", resource: "transparent"},
		{status: "PAID", resource: "payout"},
		{status: "FAILED", resource: "transparent"},
		{status: "FAILED", resource: "card"},
		{status: "FAILED", resource: "checkout"},
		{status: "REDEEMED", resource: "transparent"},
		{status: "REDEEMED", resource: "coupon"},
		{status: "REDEEMED", resource: "transfer"},
	}
	for _, tt := range tests {
		t.Run(tt.status+"/"+tt.resource, func(t *testing.T) {
			_, err := mapPaymentState(tt.status, tt.resource)
			if err == nil {
				t.Fatalf("mapPaymentState(%q, %q) succeeded, want typed mapping error", tt.status, tt.resource)
			}
			var unknown *providers.UnknownStateError
			if !errors.As(err, &unknown) {
				t.Fatalf("mapping error = %T (%v), want *providers.UnknownStateError", err, err)
			}
			if unknown.State != tt.status {
				t.Errorf("unknown state = %q, want %q", unknown.State, tt.status)
			}
		})
	}
}

func TestClassifyHTTPErrorClasses(t *testing.T) {
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		return testHTTPResponse(req, http.StatusOK, `{}`), nil
	}))
	tests := []struct {
		name string
		err  error
		want providers.ErrorClass
	}{
		{name: "unauthorized is terminal", err: &APIError{StatusCode: http.StatusUnauthorized}, want: providers.ErrorClassTerminal},
		{name: "unprocessable entity is terminal", err: &APIError{StatusCode: http.StatusUnprocessableEntity}, want: providers.ErrorClassTerminal},
		{name: "request timeout is retryable", err: &APIError{StatusCode: http.StatusRequestTimeout}, want: providers.ErrorClassRetryable},
		{name: "rate limit is retryable", err: &APIError{StatusCode: http.StatusTooManyRequests}, want: providers.ErrorClassRetryable},
		{name: "server error is retryable", err: &APIError{StatusCode: http.StatusBadGateway}, want: providers.ErrorClassRetryable},
		{name: "unqualified client error is unknown", err: &APIError{StatusCode: http.StatusBadRequest}, want: providers.ErrorClassUnknown},
		{name: "unrelated error is unknown", err: errors.New("unstructured error"), want: providers.ErrorClassUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := client.Classify(tt.err); got != tt.want {
				t.Errorf("Classify(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}

func TestClassifyLocalProviderErrors(t *testing.T) {
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		return testHTTPResponse(req, http.StatusOK, `{}`), nil
	}))
	tests := []struct {
		name string
		err  error
		want providers.ErrorClass
	}{
		{name: "unsupported operation is terminal", err: &providers.UnsupportedOperationError{Operation: "Capture"}, want: providers.ErrorClassTerminal},
		{name: "invalid money is terminal", err: providers.ErrInvalidMoney, want: providers.ErrorClassTerminal},
		{name: "invalid workflow request is terminal", err: &providers.InvalidRequestError{Field: "payment_id", Reason: "required"}, want: providers.ErrorClassTerminal},
		{name: "ambiguous operation result is terminal", err: &providers.AmbiguousResultError{Operation: "refund", Reason: "manual verification required"}, want: providers.ErrorClassTerminal},
		{name: "unknown state remains unknown", err: &providers.UnknownStateError{State: "FUTURE"}, want: providers.ErrorClassUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := client.Classify(tt.err); got != tt.want {
				t.Errorf("Classify(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}
}

func TestPixDestinationSyntaxRejectsMalformedValuesBeforeHTTP(t *testing.T) {
	tests := []struct {
		name   string
		typ    string
		value  string
		payout bool
	}{
		{name: "CPF wrong length", typ: "CPF", value: "1234567890"},
		{name: "CPF nondigit", typ: "CPF", value: "1234567890a"},
		{name: "CNPJ wrong length", typ: "CNPJ", value: "1234567800019"},
		{name: "CNPJ nondigit", typ: "CNPJ", value: "1234567800019a"},
		{name: "malformed email", typ: "EMAIL", value: "recipient@"},
		{name: "uppercase email", typ: "EMAIL", value: "Recipient@example.test"},
		{name: "email longer than 77 characters", typ: "EMAIL", value: strings.Repeat("a", 73) + "@x.co"},
		{name: "10 digit mobile lacks ninth subscriber digit", typ: "PHONE", value: "1198765432"},
		{name: "phone area code starts with zero", typ: "PHONE", value: "01987654321"},
		{name: "phone contains letters", typ: "PHONE", value: "+551198765432a"},
		{name: "random key is not UUID-like", typ: "RANDOM", value: "not-a-uuid"},
		{name: "BR code lacks documented prefix", typ: "BR_CODE", value: "pix-code"},
		{name: "unsupported type", typ: "URL", value: "https://recipient.example.test"},
		{name: "owner payout malformed email", typ: "EMAIL", value: "not-an-email", payout: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				return testHTTPResponse(req, http.StatusOK, `{}`), nil
			}))
			destination := providers.Destination{Network: "PIX", Type: tt.typ, Value: tt.value}
			var err error
			if tt.payout {
				_, err = client.Payout(context.Background(), providers.PayoutRequest{Amount: exactMoney(500), IdempotencyKey: tt.name, Destination: destination})
			} else {
				_, err = client.Transfer(context.Background(), providers.TransferRequest{Amount: exactMoney(500), IdempotencyKey: tt.name, Destination: destination})
			}
			if err == nil {
				t.Fatal("operation accepted malformed Pix key syntax")
			}
			if got := client.Classify(err); got != providers.ErrorClassTerminal {
				t.Errorf("Classify(invalid Pix key) = %q, want terminal", got)
			}
			if calls != 0 {
				t.Fatalf("invalid Pix key caused %d HTTP calls, want 0", calls)
			}
		})
	}
}

func TestPixDestinationSyntaxAcceptsDocumentedFormsForProviderValidation(t *testing.T) {
	valid := []struct {
		typ   string
		value string
	}{
		{typ: "CPF", value: "12345678901"},
		{typ: "CNPJ", value: "12345678000199"},
		{typ: "EMAIL", value: "recipient@example.test"},
		{typ: "PHONE", value: "11987654321"},
		{typ: "PHONE", value: "+5511987654321"},
		{typ: "PHONE", value: "+5511999999999"},
		{typ: "RANDOM", value: "550e8400-e29b-41d4-a716-446655440000"},
		{typ: "BR_CODE", value: "00020126360014BR.GOV.BCB.PIX..."},
	}
	calls := 0
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		return testHTTPResponse(req, http.StatusOK, `{"data":{"id":"transfer_1","status":"COMPLETE","amount":500},"success":true,"error":null}`), nil
	}))
	for _, tt := range valid {
		t.Run(tt.typ, func(t *testing.T) {
			_, err := client.Transfer(context.Background(), providers.TransferRequest{
				Amount: exactMoney(500), IdempotencyKey: "syntax-" + tt.typ,
				Destination: providers.Destination{Network: "PIX", Type: tt.typ, Value: tt.value},
			})
			if err != nil {
				t.Errorf("syntactically valid %s key rejected before provider validation: %v", tt.typ, err)
			}
		})
	}
	if calls != len(valid) {
		t.Fatalf("provider calls = %d, want %d so provider remains authority on key existence/ownership", calls, len(valid))
	}
}

func TestPaymentOperationsRejectMismatchedSuccessAmounts(t *testing.T) {
	tests := []struct {
		name, operation, id, status string
		responseAmount              int64
	}{
		{name: "initiate one cent low", operation: "initiate", id: "pix_char_1", status: "PENDING", responseAmount: 499},
		{name: "initiate one cent high", operation: "initiate", id: "pix_char_1", status: "PENDING", responseAmount: 501},
		{name: "payout one cent low", operation: "payout", id: "wdw_1", status: "COMPLETE", responseAmount: 499},
		{name: "payout one cent high", operation: "payout", id: "wdw_1", status: "COMPLETE", responseAmount: 501},
		{name: "transfer one cent low", operation: "transfer", id: "pix_1", status: "COMPLETE", responseAmount: 499},
		{name: "transfer one cent high", operation: "transfer", id: "pix_1", status: "COMPLETE", responseAmount: 501},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			body := fmt.Sprintf(`{"data":{"id":%q,"status":%q,"amount":%d,"currency":"BRL"},"success":true,"error":null}`, tt.id, tt.status, tt.responseAmount)
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				return testHTTPResponse(req, http.StatusOK, body), nil
			}))
			var err error
			var state providers.PaymentState
			switch tt.operation {
			case "initiate":
				var result providers.PaymentResult
				result, err = client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{Amount: exactMoney(500), IdempotencyKey: "amount-check", Method: providers.PaymentMethod{Type: "PIX"}})
				state = result.State
			case "payout":
				var result providers.PayoutResult
				result, err = client.Payout(context.Background(), providers.PayoutRequest{Amount: exactMoney(500), IdempotencyKey: "amount-check", Destination: providers.Destination{Network: "PIX", Type: "CPF", Value: "12345678901"}})
				state = result.State
			case "transfer":
				var result providers.TransferResult
				result, err = client.Transfer(context.Background(), providers.TransferRequest{Amount: exactMoney(500), IdempotencyKey: "amount-check", Destination: providers.Destination{Network: "PIX", Type: "EMAIL", Value: "recipient@example.test"}})
				state = result.State
			}
			if err == nil || client.Classify(err) != providers.ErrorClassUnknown {
				t.Fatalf("%s with mismatched response amount error = %v, want unknown", tt.operation, err)
			}
			if state != "" {
				t.Errorf("mismatched amount returned state %q", state)
			}
			if calls != 1 {
				t.Fatalf("HTTP calls = %d, want 1", calls)
			}
		})
	}
}

func TestClassifyHTTPResponsesFromProviderCalls(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   providers.ErrorClass
	}{
		{name: "401 terminal", status: http.StatusUnauthorized, body: `{"success":false,"error":"unauthorized"}`, want: providers.ErrorClassTerminal},
		{name: "422 terminal", status: http.StatusUnprocessableEntity, body: `{"success":false,"error":"invalid request"}`, want: providers.ErrorClassTerminal},
		{name: "408 retryable", status: http.StatusRequestTimeout, body: `{"success":false,"error":"timeout"}`, want: providers.ErrorClassRetryable},
		{name: "429 retryable", status: http.StatusTooManyRequests, body: `{"success":false,"error":"rate limited"}`, want: providers.ErrorClassRetryable},
		{name: "5xx retryable", status: http.StatusServiceUnavailable, body: `{"success":false,"error":"unavailable"}`, want: providers.ErrorClassRetryable},
		{name: "unknown 400 body stays unknown", status: http.StatusBadRequest, body: `provider rejected request`, want: providers.ErrorClassUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				return testHTTPResponse(req, tt.status, tt.body), nil
			}))
			_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
				Amount:         exactMoney(100),
				IdempotencyKey: "classification-order",
				Method:         providers.PaymentMethod{Type: "PIX"},
			})
			if err == nil {
				t.Fatal("InitiatePayment() error = nil, want provider HTTP error")
			}
			if calls != 1 {
				t.Fatalf("HTTP calls = %d, want 1", calls)
			}
			if got := client.Classify(err); got != tt.want {
				t.Errorf("Classify(error from HTTP %d) = %q, want %q; error: %v", tt.status, got, tt.want, err)
			}
		})
	}
}

type timeoutTestError struct{}

func (timeoutTestError) Error() string   { return "request timed out" }
func (timeoutTestError) Timeout() bool   { return true }
func (timeoutTestError) Temporary() bool { return true }

var _ net.Error = timeoutTestError{}

func TestClassifyNetworkTimeoutAsRetryable(t *testing.T) {
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		return nil, timeoutTestError{}
	}))
	_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         exactMoney(100),
		IdempotencyKey: "timeout-order",
		Method:         providers.PaymentMethod{Type: "PIX"},
	})
	if err == nil {
		t.Fatal("InitiatePayment() error = nil, want timeout")
	}
	if got := client.Classify(err); got != providers.ErrorClassRetryable {
		t.Errorf("Classify(timeout) = %q, want retryable", got)
	}
}

func TestClassifyGenericConnectionErrorsAsRetryable(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "net.OpError refused connection", err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}},
		{name: "url.Error refused connection", err: &url.Error{Op: "dial", URL: "https://api.abacatepay.com", Err: errors.New("connection refused")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
				return nil, tt.err
			}))
			_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
				Amount:         exactMoney(100),
				IdempotencyKey: "connection-error-order",
				Method:         providers.PaymentMethod{Type: "PIX"},
			})
			if err == nil {
				t.Fatal("InitiatePayment() error = nil, want connection error")
			}
			if got := client.Classify(err); got != providers.ErrorClassRetryable {
				t.Errorf("Classify(connection error) = %q, want retryable; error: %v", got, err)
			}
		})
	}
}

func TestRefundLookupParseErrorsStayUnknownAndDoNotRefund(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		lookupPath string
		body       string
	}{
		{
			name:       "transparent missing status",
			id:         "pix_char_missing_status",
			lookupPath: "/v2/transparents/list",
			body:       `{"data":[{"id":"pix_char_missing_status","amount":12345}],"success":true,"error":null,"pagination":{"hasMore":false,"next":null,"before":null}}`,
		},
		{
			name:       "transparent missing amount",
			id:         "pix_char_missing_amount",
			lookupPath: "/v2/transparents/list",
			body:       `{"data":[{"id":"pix_char_missing_amount","status":"PAID"}],"success":true,"error":null,"pagination":{"hasMore":false,"next":null,"before":null}}`,
		},
		{
			name:       "checkout missing status",
			id:         "bill_missing_status",
			lookupPath: "/v2/checkouts/get",
			body:       `{"data":{"id":"bill_missing_status","paidAmount":12345},"success":true,"error":null}`,
		},
		{
			name:       "checkout malformed amount",
			id:         "bill_malformed_amount",
			lookupPath: "/v2/checkouts/get",
			body:       `{"data":{"id":"bill_malformed_amount","status":"PAID","paidAmount":"not-an-integer"},"success":true,"error":null}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != http.MethodGet || req.URL.Path != tt.lookupPath || req.URL.Query().Get("id") != tt.id {
					t.Errorf("lookup = %s %s?%s, want GET %s?id=%s", req.Method, req.URL.Path, req.URL.RawQuery, tt.lookupPath, tt.id)
				}
				if req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/refund") {
					t.Errorf("malformed original data triggered refund POST %s", req.URL.Path)
				}
				return testHTTPResponse(req, http.StatusOK, tt.body), nil
			}))
			_, err := client.Refund(context.Background(), providers.ExternalID(tt.id), exactMoney(12345))
			if err == nil {
				t.Fatal("Refund() succeeded with malformed/incomplete lookup response")
			}
			if got := client.Classify(err); got != providers.ErrorClassUnknown {
				t.Errorf("Classify(lookup parse error) = %q, want unknown: %v", got, err)
			}
			if calls != 1 {
				t.Fatalf("HTTP calls = %d, want one lookup and no refund POST", calls)
			}
		})
	}
}

func TestAPIErrorRetainsProviderCodeAndRedactsCredentials(t *testing.T) {
	const credential = "test-api-key"
	client := testClient(t, testRoundTripper(func(req *http.Request) (*http.Response, error) {
		return testHTTPResponse(req, http.StatusBadRequest,
			fmt.Sprintf(`{"error":{"code":"LIMIT_EXCEEDED","message":"credential %s rejected"}}`, credential)), nil
	}))
	_, err := client.InitiatePayment(context.Background(), providers.InitiatePaymentRequest{
		Amount:         exactMoney(100),
		IdempotencyKey: "error-order",
		Method:         providers.PaymentMethod{Type: "PIX"},
	})
	if err == nil {
		t.Fatal("InitiatePayment() error = nil, want provider HTTP error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T (%v), want *APIError", err, err)
	}
	if apiErr.StatusCode != http.StatusBadRequest || apiErr.Code != "LIMIT_EXCEEDED" {
		t.Errorf("APIError = %+v, want status 400 and preserved provider code", apiErr)
	}
	if apiErr.Message == "" || contains(apiErr.Message, credential) {
		t.Errorf("APIError.Message = %q, want nonempty message with credentials redacted", apiErr.Message)
	}
	if got := client.Classify(err); got != providers.ErrorClassTerminal {
		t.Errorf("Classify(structured LIMIT_EXCEEDED 400) = %q, want terminal", got)
	}
}

func contains(value, part string) bool {
	return len(part) == 0 || len(value) >= len(part) && func() bool {
		for i := 0; i+len(part) <= len(value); i++ {
			if value[i:i+len(part)] == part {
				return true
			}
		}
		return false
	}()
}
