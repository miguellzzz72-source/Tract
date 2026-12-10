package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"time"
)

type ExternalID string

type Money struct {
	MinorUnits *big.Int
	Currency   string
	Precision  uint32
}

var ErrInvalidMoney = errors.New("invalid money")

// Validate checks that money has a non-negative minor-unit amount and a
// positive power-of-ten precision. Zero is valid for results such as
// no_payment_due; operation requests must additionally require a positive amount.
func (m Money) Validate() error {
	if m.MinorUnits == nil {
		return fmt.Errorf("%w: minor units are nil", ErrInvalidMoney)
	}
	if m.MinorUnits.Sign() < 0 {
		return fmt.Errorf("%w: minor units are negative", ErrInvalidMoney)
	}
	if m.Precision == 0 {
		return fmt.Errorf("%w: precision must be a positive power of ten", ErrInvalidMoney)
	}

	precision := m.Precision
	for precision%10 == 0 {
		precision /= 10
	}
	if precision != 1 {
		return fmt.Errorf("%w: precision must be a positive power of ten", ErrInvalidMoney)
	}
	return nil
}

// ValidatePositive checks money intended as an operation amount. Results may
// contain zero, but requests to initiate monetary operations must be positive.
func (m Money) ValidatePositive() error {
	if err := m.Validate(); err != nil {
		return err
	}
	if m.MinorUnits.Sign() == 0 {
		return fmt.Errorf("%w: operation amount must be positive", ErrInvalidMoney)
	}
	return nil
}

type PaymentState string

const (
	PaymentStateAuthorized      PaymentState = "authorized"
	PaymentStateRequiresCapture PaymentState = "requires_capture"
	PaymentStatePending         PaymentState = "pending"
	PaymentStateSettled         PaymentState = "settled"
	PaymentStateFailed          PaymentState = "failed"
	PaymentStateDisputed        PaymentState = "disputed"
	PaymentStateRefunded        PaymentState = "refunded"
	PaymentStateCancelled       PaymentState = "cancelled"
	PaymentStateExpired         PaymentState = "expired"
	PaymentStateNoPaymentDue    PaymentState = "no_payment_due"
)

type ErrorClass string

const (
	ErrorClassRetryable ErrorClass = "retryable"
	ErrorClassTerminal  ErrorClass = "terminal"
	ErrorClassUnknown   ErrorClass = "unknown"
)

// UnsupportedOperationError indicates that a provider does not support an operation.
type UnsupportedOperationError struct {
	Operation string
}

func (e *UnsupportedOperationError) Error() string {
	if e == nil {
		return "unsupported provider operation"
	}
	return fmt.Sprintf("provider operation %q is unsupported", e.Operation)
}

// AmbiguousResultError reports an operation whose outcome could not be
// determined. Retrying may repeat the side effect; reporting success may claim
// money moved when it did not. The caller must reconcile manually.
type AmbiguousResultError struct {
	Operation string
	Reason    string
}

func (e *AmbiguousResultError) Error() string {
	if e == nil {
		return "provider operation outcome is ambiguous"
	}
	if e.Operation == "" {
		if e.Reason == "" {
			return "provider operation outcome is ambiguous"
		}
		return fmt.Sprintf("provider operation outcome is ambiguous: %s", e.Reason)
	}
	if e.Reason == "" {
		return fmt.Sprintf("provider operation %q has ambiguous outcome", e.Operation)
	}
	return fmt.Sprintf("provider operation %q has ambiguous outcome: %s", e.Operation, e.Reason)
}

// InvalidRequestError indicates that a request is structurally invalid before
// the provider performs an operation. Provider.Classify assigns its retry semantics.
type InvalidRequestError struct {
	Field  string
	Reason string
}

func (e *InvalidRequestError) Error() string {
	if e == nil {
		return "invalid provider request"
	}
	if e.Field == "" {
		return fmt.Sprintf("invalid provider request: %s", e.Reason)
	}
	if e.Reason == "" {
		return fmt.Sprintf("invalid provider request field %q", e.Field)
	}
	return fmt.Sprintf("invalid provider request field %q: %s", e.Field, e.Reason)
}

// UnknownStateError indicates that a provider returned an unrecognized payment state.
type UnknownStateError struct {
	State string
}

func (e *UnknownStateError) Error() string {
	if e == nil {
		return "unknown payment state"
	}
	return fmt.Sprintf("unknown payment state %q", e.State)
}

type PaymentMethod struct {
	Type                string
	InstrumentReference string
}

type InitiatePaymentRequest struct {
	Amount         Money
	IdempotencyKey string
	Method         PaymentMethod
	Description    string
	ExpiresIn      time.Duration
}

type AuthorizeRequest struct {
	Amount         Money
	IdempotencyKey string
	Method         PaymentMethod
	Description    string
	ExpiresIn      time.Duration
}

func (r InitiatePaymentRequest) Validate() error {
	return r.Amount.ValidatePositive()
}

func (r AuthorizeRequest) Validate() error {
	return r.Amount.ValidatePositive()
}

type PaymentResult struct {
	PaymentID ExternalID
	Amount    Money
	State     PaymentState
	Action    PaymentAction
}

type PaymentAction struct {
	RedirectURL  string
	PixCopyPaste string
	QRCodeBase64 string
	ExpiresAt    time.Time
}

type AuthResult struct {
	AuthorizationID ExternalID
	Amount          Money
	State           PaymentState
}

type CaptureResult struct {
	CaptureID ExternalID
	Amount    Money
	State     PaymentState
}

type RefundResult struct {
	// RefundID may be empty when a provider confirms a completed refund but does
	// not expose the historic refund identifier on lookup.
	RefundID  ExternalID
	PaymentID ExternalID
	Amount    Money
	State     PaymentState
}

type Destination struct {
	Network string
	Type    string
	Value   string
}

type PayoutRequest struct {
	Amount         Money
	IdempotencyKey string
	Destination    Destination
	Description    string
}

type TransferRequest struct {
	Amount         Money
	IdempotencyKey string
	Destination    Destination
	Description    string
}

func (r PayoutRequest) Validate() error {
	return r.Amount.ValidatePositive()
}

func (r TransferRequest) Validate() error {
	return r.Amount.ValidatePositive()
}

type PayoutResult struct {
	PayoutID ExternalID
	Amount   Money
	State    PaymentState
}

type TransferResult struct {
	TransferID ExternalID
	Amount     Money
	State      PaymentState
}

type WebhookRequest struct {
	Body    []byte
	Headers http.Header
	Query   url.Values
}

type Event struct {
	ID          string
	Type        string
	ResourceIDs []ExternalID
	State       PaymentState
	RawData     json.RawMessage
	Recognized  bool
}

type Provider interface {
	InitiatePayment(ctx context.Context, req InitiatePaymentRequest) (PaymentResult, error)
	Authorize(ctx context.Context, req AuthorizeRequest) (AuthResult, error)
	Capture(ctx context.Context, authorizationID ExternalID, amount Money) (CaptureResult, error)
	Refund(ctx context.Context, paymentID ExternalID, amount Money) (RefundResult, error)
	Payout(ctx context.Context, req PayoutRequest) (PayoutResult, error)
	Transfer(ctx context.Context, req TransferRequest) (TransferResult, error)
	ParseWebhook(req WebhookRequest) (Event, error)
	Classify(err error) ErrorClass
}
