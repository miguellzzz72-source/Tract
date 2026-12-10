package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"
)

func TestPaymentStateValues(t *testing.T) {
	tests := []struct {
		name  string
		state PaymentState
		want  string
	}{
		{name: "authorized", state: PaymentStateAuthorized, want: "authorized"},
		{name: "requires_capture", state: PaymentStateRequiresCapture, want: "requires_capture"},
		{name: "pending", state: PaymentStatePending, want: "pending"},
		{name: "settled", state: PaymentStateSettled, want: "settled"},
		{name: "failed", state: PaymentStateFailed, want: "failed"},
		{name: "disputed", state: PaymentStateDisputed, want: "disputed"},
		{name: "refunded", state: PaymentStateRefunded, want: "refunded"},
		{name: "cancelled", state: PaymentStateCancelled, want: "cancelled"},
		{name: "expired", state: PaymentStateExpired, want: "expired"},
		{name: "no_payment_due", state: PaymentStateNoPaymentDue, want: "no_payment_due"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.state); got != tt.want {
				t.Errorf("payment state = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestErrorClassValues(t *testing.T) {
	classes := []ErrorClass{
		ErrorClassRetryable,
		ErrorClassTerminal,
		ErrorClassUnknown,
	}
	want := []string{"retryable", "terminal", "unknown"}
	seen := make(map[ErrorClass]struct{}, len(classes))

	if len(classes) != 3 {
		t.Fatalf("got %d error classes, want exactly 3", len(classes))
	}
	for i, class := range classes {
		if got := string(class); got != want[i] {
			t.Errorf("error class %d = %q, want %q", i, got, want[i])
		}
		if _, exists := seen[class]; exists {
			t.Errorf("duplicate error class %q", class)
		}
		seen[class] = struct{}{}
	}
}

func TestMoneyHasNoFloatFields(t *testing.T) {
	moneyType := reflect.TypeOf(Money{})
	for i := 0; i < moneyType.NumField(); i++ {
		field := moneyType.Field(i)
		if field.Type.Kind() == reflect.Float32 || field.Type.Kind() == reflect.Float64 {
			t.Errorf("Money.%s has floating-point type %s", field.Name, field.Type)
		}
	}

	amount := Money{MinorUnits: big.NewInt(1234), Currency: "USD", Precision: 100}
	if amount.MinorUnits.Cmp(big.NewInt(1234)) != 0 || amount.Currency != "USD" || amount.Precision != 100 {
		t.Fatalf("Money fields do not retain exact values: %+v", amount)
	}
}

// providerContractFake ensures a test implementation can satisfy the complete
// public provider contract without depending on a concrete provider.
type providerContractFake struct{}

var _ Provider = (*providerContractFake)(nil)

func (*providerContractFake) InitiatePayment(context.Context, InitiatePaymentRequest) (PaymentResult, error) {
	return PaymentResult{}, nil
}

func (*providerContractFake) Authorize(context.Context, AuthorizeRequest) (AuthResult, error) {
	return AuthResult{}, nil
}

func (*providerContractFake) Capture(context.Context, ExternalID, Money) (CaptureResult, error) {
	return CaptureResult{}, nil
}

func (*providerContractFake) Refund(context.Context, ExternalID, Money) (RefundResult, error) {
	return RefundResult{}, nil
}

func (*providerContractFake) Payout(context.Context, PayoutRequest) (PayoutResult, error) {
	return PayoutResult{}, nil
}

func (*providerContractFake) Transfer(context.Context, TransferRequest) (TransferResult, error) {
	return TransferResult{}, nil
}

func (*providerContractFake) ParseWebhook(WebhookRequest) (Event, error) {
	return Event{}, nil
}

func (*providerContractFake) Classify(error) ErrorClass {
	return ErrorClassUnknown
}

func TestWebhookRequestRetainsBodyHeadersAndQuery(t *testing.T) {
	body := []byte{0x00, 0x7b, 0xff, 0x7d}
	req := WebhookRequest{
		Body:    body,
		Headers: http.Header{"X-Webhook-Secret": []string{"header-secret"}},
		Query:   url.Values{"webhookSecret": []string{"query-secret"}},
	}

	if !bytes.Equal(req.Body, body) {
		t.Fatalf("WebhookRequest body = %v, want original bytes %v", req.Body, body)
	}
	if got := req.Headers.Get("X-Webhook-Secret"); got != "header-secret" {
		t.Errorf("WebhookRequest secret header = %q, want %q", got, "header-secret")
	}
	if got := req.Query.Get("webhookSecret"); got != "query-secret" {
		t.Errorf("WebhookRequest webhookSecret query = %q, want %q", got, "query-secret")
	}
}

func TestMoneyPublicFields(t *testing.T) {
	amount := Money{MinorUnits: big.NewInt(250), Currency: "USD", Precision: 100}
	if amount.MinorUnits.Int64() != 250 || amount.Currency != "USD" || amount.Precision != 100 {
		t.Fatalf("unexpected Money public field values: %+v", amount)
	}
}

func TestMoneyValidate(t *testing.T) {
	tests := []struct {
		name    string
		amount  Money
		wantErr bool
	}{
		{name: "positive amount and precision one", amount: Money{MinorUnits: big.NewInt(5), Currency: "USD", Precision: 1}},
		{name: "zero amount is valid", amount: Money{MinorUnits: big.NewInt(0), Currency: "USD", Precision: 100}},
		{name: "precision is a power of ten", amount: Money{MinorUnits: big.NewInt(5), Currency: "USD", Precision: 1000}},
		{name: "nil minor units", amount: Money{Currency: "USD", Precision: 100}, wantErr: true},
		{name: "negative minor units", amount: Money{MinorUnits: big.NewInt(-1), Currency: "USD", Precision: 100}, wantErr: true},
		{name: "zero precision", amount: Money{MinorUnits: big.NewInt(1), Currency: "USD"}, wantErr: true},
		{name: "non-power-of-ten precision", amount: Money{MinorUnits: big.NewInt(1), Currency: "USD", Precision: 3}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.amount.Validate()
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidMoney) {
					t.Fatalf("Validate() error = %v, want ErrInvalidMoney", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() unexpected error: %v", err)
			}
		})
	}
}

func TestOperationRequestsRequirePositiveAmounts(t *testing.T) {
	zero := Money{MinorUnits: big.NewInt(0), Currency: "USD", Precision: 100}
	positive := Money{MinorUnits: big.NewInt(1), Currency: "USD", Precision: 100}
	tests := []struct {
		name     string
		validate func(Money) error
	}{
		{name: "initiate payment", validate: func(amount Money) error { return (InitiatePaymentRequest{Amount: amount}).Validate() }},
		{name: "authorize", validate: func(amount Money) error { return (AuthorizeRequest{Amount: amount}).Validate() }},
		{name: "payout", validate: func(amount Money) error { return (PayoutRequest{Amount: amount}).Validate() }},
		{name: "transfer", validate: func(amount Money) error { return (TransferRequest{Amount: amount}).Validate() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.validate(positive); err != nil {
				t.Fatalf("Validate() with positive amount returned error: %v", err)
			}
			if err := tt.validate(zero); !errors.Is(err, ErrInvalidMoney) {
				t.Fatalf("Validate() with zero amount error = %v, want ErrInvalidMoney", err)
			}
		})
	}

	if err := zero.ValidatePositive(); !errors.Is(err, ErrInvalidMoney) {
		t.Fatalf("ValidatePositive() with zero amount error = %v, want ErrInvalidMoney", err)
	}
}

func TestTypedProviderErrors(t *testing.T) {
	t.Run("unsupported operation is recognizable through wrapping", func(t *testing.T) {
		want := &UnsupportedOperationError{Operation: "Capture"}
		err := fmt.Errorf("provider failure: %w", want)
		var got *UnsupportedOperationError
		if !errors.As(err, &got) || got.Operation != want.Operation {
			t.Fatalf("errors.As(%v) = %v, want UnsupportedOperationError for %q", err, got, want.Operation)
		}
	})

	t.Run("unknown state is recognizable through wrapping", func(t *testing.T) {
		want := &UnknownStateError{State: "processing-later"}
		err := fmt.Errorf("provider response: %w", want)
		var got *UnknownStateError
		if !errors.As(err, &got) || got.State != want.State {
			t.Fatalf("errors.As(%v) = %v, want UnknownStateError for %q", err, got, want.State)
		}
	})

	t.Run("ambiguous result is recognizable through wrapping", func(t *testing.T) {
		want := &AmbiguousResultError{Operation: "refund", Reason: "verify the payment status manually"}
		err := fmt.Errorf("provider outcome: %w", want)
		var got *AmbiguousResultError
		if !errors.As(err, &got) || got.Operation != want.Operation || got.Reason != want.Reason {
			t.Fatalf("errors.As(%v) = %v, want AmbiguousResultError %+v", err, got, want)
		}
	})
}

func TestInvalidRequestErrorPreservesFieldAndReasonWhenWrapped(t *testing.T) {
	want := &InvalidRequestError{Field: "amount_minor", Reason: "must be a base-10 string"}
	err := fmt.Errorf("workflow input: %w", want)
	var got *InvalidRequestError
	if !errors.As(err, &got) {
		t.Fatalf("errors.As(%v) = %v, want InvalidRequestError", err, got)
	}
	if got.Field != want.Field || got.Reason != want.Reason {
		t.Fatalf("InvalidRequestError = %+v, want field %q and reason %q", got, want.Field, want.Reason)
	}
}

func TestPaymentActionAndEventPublicValues(t *testing.T) {
	expiresAt := time.Date(2030, time.January, 2, 3, 4, 5, 0, time.UTC)
	action := PaymentAction{
		RedirectURL:  "https://payments.example/redirect",
		PixCopyPaste: "pix-copy-paste",
		QRCodeBase64: "cXItY29kZQ==",
		ExpiresAt:    expiresAt,
	}
	if action.RedirectURL != "https://payments.example/redirect" || action.PixCopyPaste != "pix-copy-paste" || action.QRCodeBase64 != "cXItY29kZQ==" || !action.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("unexpected PaymentAction field values: %+v", action)
	}

	event := Event{
		ID:          "event-1",
		Type:        "payment.settled",
		ResourceIDs: []ExternalID{"payment-1", "authorization-1"},
		State:       PaymentStateSettled,
		RawData:     json.RawMessage(`{"id":"event-1"}`),
		Recognized:  true,
	}
	if event.ID != "event-1" || event.Type != "payment.settled" || len(event.ResourceIDs) != 2 || event.ResourceIDs[0] != "payment-1" || event.State != PaymentStateSettled || string(event.RawData) != `{"id":"event-1"}` || !event.Recognized {
		t.Fatalf("unexpected Event field values: %+v", event)
	}
}
