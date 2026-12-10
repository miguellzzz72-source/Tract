package workflowactivities

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/workflow"
)

type paymentProviderStub struct {
	class         providers.ErrorClass
	failure       error
	classifyCalls int
	calls         map[string]int

	initiateRequest     providers.InitiatePaymentRequest
	authorizeRequest    providers.AuthorizeRequest
	captureID           providers.ExternalID
	captureAmount       providers.Money
	refundID            providers.ExternalID
	refundAmount        providers.Money
	refundIDUnavailable bool
	payoutRequest       providers.PayoutRequest
	transferRequest     providers.TransferRequest
}

func newPaymentProviderStub() *paymentProviderStub {
	return &paymentProviderStub{class: providers.ErrorClassUnknown, calls: map[string]int{}}
}

func (p *paymentProviderStub) operation(ctx context.Context, name string) error {
	p.calls[name]++
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.failure
}

func (p *paymentProviderStub) InitiatePayment(ctx context.Context, req providers.InitiatePaymentRequest) (providers.PaymentResult, error) {
	p.initiateRequest = req
	if err := p.operation(ctx, "initiate"); err != nil {
		return providers.PaymentResult{}, err
	}
	return providers.PaymentResult{PaymentID: "pay_1", Amount: testPaymentMoney(1234), State: providers.PaymentStatePending, Action: providers.PaymentAction{PixCopyPaste: "pix-code", QRCodeBase64: "cXI="}}, nil
}

func (p *paymentProviderStub) Authorize(ctx context.Context, req providers.AuthorizeRequest) (providers.AuthResult, error) {
	p.authorizeRequest = req
	if err := p.operation(ctx, "authorize"); err != nil {
		return providers.AuthResult{}, err
	}
	return providers.AuthResult{AuthorizationID: "auth_1", Amount: testPaymentMoney(1234), State: providers.PaymentStateAuthorized}, nil
}

func (p *paymentProviderStub) Capture(ctx context.Context, id providers.ExternalID, amount providers.Money) (providers.CaptureResult, error) {
	p.captureID, p.captureAmount = id, amount
	if err := p.operation(ctx, "capture"); err != nil {
		return providers.CaptureResult{}, err
	}
	return providers.CaptureResult{CaptureID: "cap_1", Amount: testPaymentMoney(1234), State: providers.PaymentStateSettled}, nil
}

func (p *paymentProviderStub) Refund(ctx context.Context, id providers.ExternalID, amount providers.Money) (providers.RefundResult, error) {
	p.refundID, p.refundAmount = id, amount
	if err := p.operation(ctx, "refund"); err != nil {
		return providers.RefundResult{}, err
	}
	refundID := providers.ExternalID("ref_1")
	if p.refundIDUnavailable {
		refundID = ""
	}
	return providers.RefundResult{RefundID: refundID, PaymentID: id, Amount: testPaymentMoney(1234), State: providers.PaymentStateRefunded}, nil
}

func (p *paymentProviderStub) Payout(ctx context.Context, req providers.PayoutRequest) (providers.PayoutResult, error) {
	p.payoutRequest = req
	if err := p.operation(ctx, "payout"); err != nil {
		return providers.PayoutResult{}, err
	}
	return providers.PayoutResult{PayoutID: "payout_1", Amount: testPaymentMoney(1234), State: providers.PaymentStateSettled}, nil
}

func (p *paymentProviderStub) Transfer(ctx context.Context, req providers.TransferRequest) (providers.TransferResult, error) {
	p.transferRequest = req
	if err := p.operation(ctx, "transfer"); err != nil {
		return providers.TransferResult{}, err
	}
	return providers.TransferResult{TransferID: "transfer_1", Amount: testPaymentMoney(1234), State: providers.PaymentStateSettled}, nil
}

func (p *paymentProviderStub) ParseWebhook(providers.WebhookRequest) (providers.Event, error) {
	return providers.Event{}, nil
}

func (p *paymentProviderStub) Classify(error) providers.ErrorClass {
	p.classifyCalls++
	return p.class
}

func testPaymentMoney(minor int64) providers.Money {
	return providers.Money{MinorUnits: big.NewInt(minor), Currency: "BRL", Precision: 100}
}

func paymentConfig(t *testing.T, values map[string]any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatalf("marshal activity config: %v", err)
	}
	return data
}

func validPaymentConfig(t *testing.T) json.RawMessage {
	return paymentConfig(t, map[string]any{
		"amount_minor":       "1234",
		"currency":           "BRL",
		"precision":          100,
		"method":             "PIX",
		"description":        "order 42",
		"expires_in_seconds": 300,
	})
}

// testActivities wires the activity registry around a single provider
// registered as the default, which preserves the pre-multi-provider behavior
// every existing payment test relies on.
func testActivities(t *testing.T, provider providers.Provider) map[string]workflow.Activity {
	t.Helper()
	registry := providers.NewRegistry("abacatepay")
	if err := registry.Register("abacatepay", provider); err != nil {
		t.Fatalf("register test provider: %v", err)
	}
	return New(nil, registry)
}

func TestPaymentActivitiesAreRegisteredAndValidated(t *testing.T) {
	provider := newPaymentProviderStub()
	activities := testActivities(t, provider)
	names := Names()
	wantPaymentNames := []string{
		"payment.initiate", "payment.authorize", "payment.capture",
		"payment.refund", "payment.payout", "payment.transfer",
	}
	for _, want := range wantPaymentNames {
		found := false
		for _, name := range names {
			if name == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Names() does not include %q", want)
		}
	}
	keys := make([]string, 0, len(activities))
	for name := range activities {
		keys = append(keys, name)
	}
	gotNames := append([]string(nil), names...)
	sort.Strings(keys)
	sort.Strings(gotNames)
	if !reflect.DeepEqual(keys, gotNames) {
		t.Fatalf("registry keys %v do not match Names() %v", keys, gotNames)
	}

	before := Names()
	before[0] = "mutated"
	for _, name := range Names() {
		if name == "mutated" {
			t.Fatal("Names() returned mutable shared storage")
		}
	}

	nodes := []workflow.Node{{ID: "start", Type: workflow.NodeTrigger}}
	edges := make([]workflow.Edge, 0, len(wantPaymentNames))
	previous := "start"
	for i, name := range wantPaymentNames {
		id := fmt.Sprintf("payment-%d", i)
		nodes = append(nodes, workflow.Node{ID: id, Type: workflow.NodeAction, Activity: name})
		edges = append(edges, workflow.Edge{From: previous, To: id})
		previous = id
	}
	definition := &workflow.Definition{Name: "payment activities", Version: 1, Nodes: nodes, Edges: edges}
	if err := workflow.ValidateWithActivities(definition, Names()); err != nil {
		t.Fatalf("ValidateWithActivities rejected registered payment activities: %v", err)
	}
}

func TestPaymentActivitiesDispatchAndReturnExactResults(t *testing.T) {
	provider := newPaymentProviderStub()
	activities := testActivities(t, provider)
	tests := []struct {
		name, method, idKey, id string
		fields                  map[string]any
	}{
		{name: "payment.initiate", method: "initiate", idKey: "payment_id", id: "pay_1", fields: map[string]any{"method": "PIX", "description": "order 42", "expires_in_seconds": 300}},
		{name: "payment.authorize", method: "authorize", idKey: "authorization_id", id: "auth_1", fields: map[string]any{"method": "CARD", "description": "order 42"}},
		{name: "payment.capture", method: "capture", idKey: "capture_id", id: "cap_1", fields: map[string]any{"authorization_id": "auth_original"}},
		{name: "payment.refund", method: "refund", idKey: "refund_id", id: "ref_1", fields: map[string]any{"payment_id": "payment_original"}},
		{name: "payment.payout", method: "payout", idKey: "payout_id", id: "payout_1", fields: map[string]any{"destination": map[string]any{"network": "PIX", "type": "CPF", "value": "12345678901"}}},
		{name: "payment.transfer", method: "transfer", idKey: "transfer_id", id: "transfer_1", fields: map[string]any{"destination": map[string]any{"network": "PIX", "type": "EMAIL", "value": "recipient@example.test"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]any{"amount_minor": "1234", "currency": "BRL", "precision": 100, "description": "base description"}
			for key, value := range tt.fields {
				values[key] = value
			}
			output, err := activities[tt.name](context.Background(), workflow.ActivityInput{
				IdempotencyKey: "run-1:node-1",
				Config:         paymentConfig(t, values),
			})
			if err != nil {
				t.Fatalf("activity returned error: %v", err)
			}
			if got := output[tt.idKey]; got != tt.id {
				t.Errorf("output[%q] = %v, want %q", tt.idKey, got, tt.id)
			}
			if output["amount_minor"] != "1234" || output["currency"] != "BRL" || output["precision"] != uint32(100) {
				t.Errorf("money output is not exact: %#v", output)
			}
			if output["status"] == "" {
				t.Errorf("activity output omitted status: %#v", output)
			}
			if tt.name == "payment.initiate" && output["pix_copy_paste"] != "pix-code" {
				t.Errorf("initiation output omitted Pix instructions: %#v", output)
			}
			if provider.calls[tt.method] != 1 {
				t.Errorf("provider %s calls = %d, want 1", tt.method, provider.calls[tt.method])
			}
		})
	}
	if got := provider.initiateRequest.IdempotencyKey; got != "run-1:node-1" {
		t.Errorf("initiate idempotency key = %q, want unchanged input", got)
	}
	if provider.initiateRequest.Amount.MinorUnits.String() != "1234" {
		t.Errorf("initiate amount = %v, want exact 1234 minor units", provider.initiateRequest.Amount.MinorUnits)
	}
	if provider.initiateRequest.ExpiresIn != 300*time.Second {
		t.Errorf("initiate expiry = %s, want 300s", provider.initiateRequest.ExpiresIn)
	}
	if provider.authorizeRequest.IdempotencyKey != "run-1:node-1" {
		t.Errorf("authorize idempotency key = %q, want unchanged input", provider.authorizeRequest.IdempotencyKey)
	}
	if provider.captureID != "auth_original" || provider.captureAmount.MinorUnits.String() != "1234" {
		t.Errorf("capture args = (%q, %v), want auth_original and 1234", provider.captureID, provider.captureAmount.MinorUnits)
	}
	if provider.refundID != "payment_original" || provider.refundAmount.MinorUnits.String() != "1234" {
		t.Errorf("refund args = (%q, %v), want payment_original and 1234", provider.refundID, provider.refundAmount.MinorUnits)
	}
	if provider.payoutRequest.IdempotencyKey != "run-1:node-1" || provider.payoutRequest.Destination.Value != "12345678901" {
		t.Errorf("payout request = %+v", provider.payoutRequest)
	}
	if provider.transferRequest.IdempotencyKey != "run-1:node-1" || provider.transferRequest.Destination.Value != "recipient@example.test" {
		t.Errorf("transfer request = %+v", provider.transferRequest)
	}
}

func TestPaymentActivityUsesContextFallbackAndConfigPrecedence(t *testing.T) {
	t.Run("context fallback", func(t *testing.T) {
		provider := newPaymentProviderStub()
		activities := testActivities(t, provider)
		_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
			IdempotencyKey: "stable",
			Context:        map[string]any{"amount_minor": "500", "currency": "BRL", "precision": float64(100), "method": "PIX"},
		})
		if err != nil {
			t.Fatalf("activity returned error: %v", err)
		}
		if provider.initiateRequest.Amount.MinorUnits.String() != "500" {
			t.Errorf("context amount = %v, want 500", provider.initiateRequest.Amount.MinorUnits)
		}
	})

	t.Run("config overrides context", func(t *testing.T) {
		provider := newPaymentProviderStub()
		activities := testActivities(t, provider)
		_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
			IdempotencyKey: "stable",
			Config:         paymentConfig(t, map[string]any{"amount_minor": "700", "currency": "BRL", "precision": 100, "method": "PIX"}),
			Context:        map[string]any{"amount_minor": "500", "currency": "USD", "precision": float64(10), "method": "CARD"},
		})
		if err != nil {
			t.Fatalf("activity returned error: %v", err)
		}
		if provider.initiateRequest.Amount.MinorUnits.String() != "700" || provider.initiateRequest.Amount.Currency != "BRL" || provider.initiateRequest.Amount.Precision != 100 || provider.initiateRequest.Method.Type != "PIX" {
			t.Errorf("config did not override context: %+v", provider.initiateRequest)
		}
	})
}

func TestMalformedPaymentActivityInputsAreTerminalBeforeProviderCalls(t *testing.T) {
	tests := []struct {
		name     string
		activity string
		config   map[string]any
	}{
		{name: "missing amount", activity: "payment.initiate", config: map[string]any{"currency": "BRL", "precision": 100, "method": "PIX"}},
		{name: "numeric amount is not accepted", activity: "payment.initiate", config: map[string]any{"amount_minor": 1234, "currency": "BRL", "precision": 100, "method": "PIX"}},
		{name: "negative amount", activity: "payment.initiate", config: map[string]any{"amount_minor": "-1", "currency": "BRL", "precision": 100, "method": "PIX"}},
		{name: "zero amount", activity: "payment.initiate", config: map[string]any{"amount_minor": "0", "currency": "BRL", "precision": 100, "method": "PIX"}},
		{name: "invalid precision", activity: "payment.initiate", config: map[string]any{"amount_minor": "1", "currency": "BRL", "precision": 3, "method": "PIX"}},
		{name: "empty currency", activity: "payment.initiate", config: map[string]any{"amount_minor": "1", "currency": "", "precision": 100, "method": "PIX"}},
		{name: "missing authorization ID", activity: "payment.capture", config: map[string]any{"amount_minor": "1", "currency": "BRL", "precision": 100}},
		{name: "missing refund ID", activity: "payment.refund", config: map[string]any{"amount_minor": "1", "currency": "BRL", "precision": 100}},
		{name: "incomplete destination", activity: "payment.transfer", config: map[string]any{"amount_minor": "1", "currency": "BRL", "precision": 100, "destination": map[string]any{"network": "PIX", "type": "EMAIL"}}},
		{name: "invalid expiry", activity: "payment.initiate", config: map[string]any{"amount_minor": "1", "currency": "BRL", "precision": 100, "method": "PIX", "expires_in_seconds": "forever"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := newPaymentProviderStub()
			provider.class = providers.ErrorClassTerminal
			activities := testActivities(t, provider)
			_, err := activities[tt.activity](context.Background(), workflow.ActivityInput{Config: paymentConfig(t, tt.config)})
			if err == nil || !workflow.IsPermanent(err) {
				t.Fatalf("activity error = %v, want permanent terminal error", err)
			}
			if provider.classifyCalls != 1 {
				t.Errorf("Provider.Classify calls = %d, want 1", provider.classifyCalls)
			}
			if len(provider.calls) != 0 {
				t.Errorf("invalid input invoked provider operation: %v", provider.calls)
			}
		})
	}
}

func TestMalformedPaymentActivityJSONIsTerminal(t *testing.T) {
	provider := newPaymentProviderStub()
	provider.class = providers.ErrorClassTerminal
	activities := testActivities(t, provider)
	_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
		IdempotencyKey: "stable",
		Config:         json.RawMessage(`{"amount_minor":`),
	})
	if err == nil || !workflow.IsPermanent(err) {
		t.Fatalf("activity error = %v, want permanent invalid-input error", err)
	}
	var invalid *providers.InvalidRequestError
	if !errors.As(err, &invalid) || invalid.Field != "config" {
		t.Fatalf("activity error = %v, want InvalidRequestError for config", err)
	}
	if provider.classifyCalls != 1 || len(provider.calls) != 0 {
		t.Fatalf("provider classify calls = %d, operation calls = %v", provider.classifyCalls, provider.calls)
	}
}

func TestPaymentActivitiesUseClassifyAndPreserveRetrySemantics(t *testing.T) {
	for _, class := range []providers.ErrorClass{providers.ErrorClassTerminal, providers.ErrorClassRetryable, providers.ErrorClassUnknown} {
		t.Run(string(class), func(t *testing.T) {
			provider := newPaymentProviderStub()
			provider.class = class
			provider.failure = errors.New("provider failure")
			activities := testActivities(t, provider)
			_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
				IdempotencyKey: "stable",
				Config:         validPaymentConfig(t),
			})
			if err == nil || workflow.IsPermanent(err) != (class == providers.ErrorClassTerminal) {
				t.Fatalf("activity error = %v, permanent = %v, class = %q", err, workflow.IsPermanent(err), class)
			}
			if provider.classifyCalls != 1 {
				t.Errorf("Provider.Classify calls = %d, want 1", provider.classifyCalls)
			}
		})
	}
}

func TestRefundActivityOmitsUnavailableRecoveredRefundID(t *testing.T) {
	provider := newPaymentProviderStub()
	provider.refundIDUnavailable = true
	activities := testActivities(t, provider)
	output, err := activities["payment.refund"](context.Background(), workflow.ActivityInput{
		Config: paymentConfig(t, map[string]any{
			"amount_minor": "1234", "currency": "BRL", "precision": 100, "payment_id": "payment_original",
		}),
	})
	if err != nil {
		t.Fatalf("refund activity returned error: %v", err)
	}
	if _, ok := output["refund_id"]; ok {
		t.Errorf("recovered refund output fabricated a refund ID: %#v", output)
	}
	if output["payment_id"] != "payment_original" || output["status"] != string(providers.PaymentStateRefunded) || output["amount_minor"] != "1234" {
		t.Fatalf("recovered refund output = %#v, want original ID, refunded state, and exact amount", output)
	}
}

func TestUnsupportedAuthorizeAndCaptureArePermanent(t *testing.T) {
	for _, tt := range []struct {
		activity string
		config   map[string]any
	}{
		{activity: "payment.authorize", config: map[string]any{"method": "PIX"}},
		{activity: "payment.capture", config: map[string]any{"authorization_id": "auth_1"}},
	} {
		t.Run(tt.activity, func(t *testing.T) {
			provider := newPaymentProviderStub()
			provider.class = providers.ErrorClassTerminal
			provider.failure = &providers.UnsupportedOperationError{Operation: tt.activity}
			activities := testActivities(t, provider)
			values := map[string]any{"amount_minor": "1234", "currency": "BRL", "precision": 100}
			for key, value := range tt.config {
				values[key] = value
			}
			_, err := activities[tt.activity](context.Background(), workflow.ActivityInput{IdempotencyKey: "stable", Config: paymentConfig(t, values)})
			if !workflow.IsPermanent(err) {
				t.Fatalf("error = %v, want terminal permanent error", err)
			}
			if provider.classifyCalls != 1 {
				t.Errorf("Provider.Classify calls = %d, want 1", provider.classifyCalls)
			}
		})
	}
}

func TestPaymentActivityPreservesContextCancellation(t *testing.T) {
	provider := newPaymentProviderStub()
	activities := testActivities(t, provider)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := activities["payment.initiate"](ctx, workflow.ActivityInput{IdempotencyKey: "stable", Config: validPaymentConfig(t)})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("activity error = %v, want context.Canceled", err)
	}
	if workflow.IsPermanent(err) {
		t.Fatalf("context cancellation was marked permanent: %v", err)
	}
}
