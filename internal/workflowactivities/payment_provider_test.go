package workflowactivities

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/workflow"
)

// capabilityStubProvider adds the optional Supports contract on top of the
// regular payment stub so the activity pre-flight can be observed.
type capabilityStubProvider struct {
	*paymentProviderStub
	supportErr error
	checked    []providers.Operation
}

func (c *capabilityStubProvider) Supports(op providers.Operation, _, _ string) error {
	c.checked = append(c.checked, op)
	return c.supportErr
}

func TestPaymentActivityRefusesUnsupportedCapabilityBeforeProviderCalls(t *testing.T) {
	stub := newPaymentProviderStub()
	stub.class = providers.ErrorClassTerminal
	provider := &capabilityStubProvider{
		paymentProviderStub: stub,
		supportErr:          &providers.UnsupportedOperationError{Operation: "initiate CARD"},
	}
	activities := testActivities(t, provider)

	_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
		IdempotencyKey: "stable",
		Config: paymentConfig(t, map[string]any{
			"amount_minor": "1234", "currency": "BRL", "precision": 100, "method": "CARD",
		}),
	})
	if err == nil || !workflow.IsPermanent(err) {
		t.Fatalf("activity error = %v, want a permanent capability refusal", err)
	}
	var unsupported *providers.UnsupportedOperationError
	if !errors.As(err, &unsupported) {
		t.Fatalf("activity error = %v, want UnsupportedOperationError", err)
	}
	if len(provider.checked) != 1 || provider.checked[0] != providers.OperationInitiate {
		t.Fatalf("capability checks = %v, want [initiate]", provider.checked)
	}
	if len(provider.calls) != 0 {
		t.Fatalf("capability refusal reached the provider: %v", provider.calls)
	}
}

func TestPaymentActivityProceedsWhenCapabilityCheckPasses(t *testing.T) {
	provider := &capabilityStubProvider{paymentProviderStub: newPaymentProviderStub()}
	activities := testActivities(t, provider)

	if _, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
		IdempotencyKey: "stable",
		Config:         validPaymentConfig(t),
	}); err != nil {
		t.Fatalf("activity returned error: %v", err)
	}
	if len(provider.checked) != 1 {
		t.Fatalf("capability checks = %d, want 1", len(provider.checked))
	}
	if provider.calls["initiate"] != 1 {
		t.Fatalf("initiate calls = %d, want 1", provider.calls["initiate"])
	}
}

func TestPaymentDefaultProviderIsUsedAndReported(t *testing.T) {
	provider := newPaymentProviderStub()
	activities := testActivities(t, provider)

	output, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
		IdempotencyKey: "stable",
		Config:         validPaymentConfig(t),
	})
	if err != nil {
		t.Fatalf("activity returned error: %v", err)
	}
	if provider.calls["initiate"] != 1 {
		t.Fatalf("default provider initiate calls = %d, want 1", provider.calls["initiate"])
	}
	if got, want := output["provider"], "abacatepay"; got != want {
		t.Fatalf("output provider = %v, want %q", got, want)
	}
}

func TestPaymentDefaultProviderNameIsReported(t *testing.T) {
	provider := newPaymentProviderStub()
	registry := providers.NewRegistry("stripe")
	if err := registry.Register("stripe", provider); err != nil {
		t.Fatalf("register test provider: %v", err)
	}
	activities := New(nil, registry)

	output, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
		IdempotencyKey: "stable",
		Config:         validPaymentConfig(t),
	})
	if err != nil {
		t.Fatalf("activity returned error: %v", err)
	}
	if provider.calls["initiate"] != 1 {
		t.Fatalf("default provider initiate calls = %d, want 1", provider.calls["initiate"])
	}
	if got, want := output["provider"], "stripe"; got != want {
		t.Fatalf("output provider = %v, want %q", got, want)
	}
}

func TestPaymentActivitiesSelectProviderPerNode(t *testing.T) {
	tests := []struct {
		name, method string
		fields       map[string]any
	}{
		{name: "payment.initiate", method: "initiate", fields: map[string]any{"method": "PIX"}},
		{name: "payment.authorize", method: "authorize", fields: map[string]any{"method": "CARD"}},
		{name: "payment.capture", method: "capture", fields: map[string]any{"authorization_id": "auth_1"}},
		{name: "payment.refund", method: "refund", fields: map[string]any{"payment_id": "pay_1"}},
		{name: "payment.payout", method: "payout", fields: map[string]any{"destination": map[string]any{"network": "PIX", "type": "CPF", "value": "12345678901"}}},
		{name: "payment.transfer", method: "transfer", fields: map[string]any{"destination": map[string]any{"network": "PIX", "type": "EMAIL", "value": "recipient@example.test"}}},
	}

	defaultProvider := newPaymentProviderStub()
	namedProvider := newPaymentProviderStub()
	registry := providers.NewRegistry("abacatepay")
	if err := registry.Register("abacatepay", defaultProvider); err != nil {
		t.Fatalf("register default provider: %v", err)
	}
	if err := registry.Register("stripe", namedProvider); err != nil {
		t.Fatalf("register named provider: %v", err)
	}
	activities := New(nil, registry)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]any{"amount_minor": "1234", "currency": "BRL", "precision": 100, "provider": "stripe"}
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
			if namedProvider.calls[tt.method] != 1 {
				t.Errorf("named provider %s calls = %d, want 1", tt.method, namedProvider.calls[tt.method])
			}
			if got, want := output["provider"], "stripe"; got != want {
				t.Errorf("output provider = %v, want %q", got, want)
			}
		})
	}
	if len(defaultProvider.calls) != 0 {
		t.Fatalf("default provider was called for explicitly named nodes: %v", defaultProvider.calls)
	}
}

func TestPaymentProviderSelectionPrecedence(t *testing.T) {
	t.Run("context selects a provider", func(t *testing.T) {
		defaultProvider := newPaymentProviderStub()
		namedProvider := newPaymentProviderStub()
		registry := providers.NewRegistry("abacatepay")
		if err := registry.Register("abacatepay", defaultProvider); err != nil {
			t.Fatalf("register default provider: %v", err)
		}
		if err := registry.Register("stripe", namedProvider); err != nil {
			t.Fatalf("register named provider: %v", err)
		}
		activities := New(nil, registry)

		_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
			IdempotencyKey: "stable",
			Context: map[string]any{
				"amount_minor": "500", "currency": "BRL", "precision": float64(100),
				"method": "PIX", "provider": "stripe",
			},
		})
		if err != nil {
			t.Fatalf("activity returned error: %v", err)
		}
		if namedProvider.calls["initiate"] != 1 || len(defaultProvider.calls) != 0 {
			t.Fatalf("named calls = %v, default calls = %v", namedProvider.calls, defaultProvider.calls)
		}
	})

	t.Run("config overrides context", func(t *testing.T) {
		defaultProvider := newPaymentProviderStub()
		namedProvider := newPaymentProviderStub()
		registry := providers.NewRegistry("abacatepay")
		if err := registry.Register("abacatepay", defaultProvider); err != nil {
			t.Fatalf("register default provider: %v", err)
		}
		if err := registry.Register("stripe", namedProvider); err != nil {
			t.Fatalf("register named provider: %v", err)
		}
		activities := New(nil, registry)

		_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
			IdempotencyKey: "stable",
			Config: paymentConfig(t, map[string]any{
				"amount_minor": "700", "currency": "BRL", "precision": 100,
				"method": "PIX", "provider": "stripe",
			}),
			Context: map[string]any{"provider": "abacatepay"},
		})
		if err != nil {
			t.Fatalf("activity returned error: %v", err)
		}
		if namedProvider.calls["initiate"] != 1 || len(defaultProvider.calls) != 0 {
			t.Fatalf("named calls = %v, default calls = %v", namedProvider.calls, defaultProvider.calls)
		}
	})
}

func TestPaymentUnknownProviderIsPermanentWithoutProviderCalls(t *testing.T) {
	provider := newPaymentProviderStub()
	activities := testActivities(t, provider)

	_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
		IdempotencyKey: "stable",
		Config: paymentConfig(t, map[string]any{
			"amount_minor": "1234", "currency": "BRL", "precision": 100,
			"method": "PIX", "provider": "stripe",
		}),
	})
	if err == nil || !workflow.IsPermanent(err) {
		t.Fatalf("activity error = %v, want permanent error", err)
	}
	if !errors.Is(err, providers.ErrUnknownProvider) {
		t.Fatalf("activity error = %v, want ErrUnknownProvider", err)
	}
	if provider.classifyCalls != 0 || len(provider.calls) != 0 {
		t.Fatalf("unknown provider reached the provider: classify=%d calls=%v", provider.classifyCalls, provider.calls)
	}
}

func TestExecutorDoesNotRetryUnknownProvider(t *testing.T) {
	ctx := context.Background()
	provider := newPaymentProviderStub()
	registry := providers.NewRegistry("abacatepay")
	if err := registry.Register("abacatepay", provider); err != nil {
		t.Fatalf("register test provider: %v", err)
	}

	definition := &workflow.Definition{
		ID: "def_unknown_provider", Name: "unknown provider", Version: 1, Status: workflow.StatusActive,
		Nodes: []workflow.Node{
			{ID: "start", Type: workflow.NodeTrigger},
			{ID: "pay", Type: workflow.NodeAction, Activity: "payment.initiate", Config: paymentConfig(t, map[string]any{
				"amount_minor": "1234", "currency": "BRL", "precision": 100,
				"method": "PIX", "provider": "stripe",
			})},
		},
		Edges: []workflow.Edge{{From: "start", To: "pay"}},
	}
	if err := workflow.ValidateWithActivities(definition, Names()); err != nil {
		t.Fatalf("definition is invalid: %v", err)
	}

	store := workflow.NewMemoryStore()
	if err := store.SaveDefinition(ctx, definition); err != nil {
		t.Fatalf("save definition: %v", err)
	}
	run := &workflow.Run{ID: "run_unknown_provider", DefinitionID: definition.ID, DefinitionVersion: definition.Version, Status: workflow.RunPending}
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}

	executor := &workflow.Executor{
		Store:        store,
		Activities:   New(nil, registry),
		DefaultRetry: workflow.RetryPolicy{MaxAttempts: 3, Backoff: time.Millisecond},
	}
	final, err := executor.Execute(ctx, run.ID)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if final.Status != workflow.RunFailed {
		t.Fatalf("run status = %s, want %s", final.Status, workflow.RunFailed)
	}

	steps, err := store.Steps(ctx, run.ID)
	if err != nil {
		t.Fatalf("steps: %v", err)
	}
	payAttempts := 0
	for _, step := range steps {
		if step.NodeID != "pay" {
			continue
		}
		payAttempts++
		if step.Attempt != 1 || step.Status != workflow.StepFailed {
			t.Fatalf("pay step = attempt %d status %s, want attempt 1 failed", step.Attempt, step.Status)
		}
	}
	if payAttempts != 1 {
		t.Fatalf("pay node recorded %d attempts, want exactly 1", payAttempts)
	}
	if provider.classifyCalls != 0 || len(provider.calls) != 0 {
		t.Fatalf("unknown provider reached the provider: classify=%d calls=%v", provider.classifyCalls, provider.calls)
	}
}

func TestExecutorCompensationUsesOriginalNodeProvider(t *testing.T) {
	ctx := context.Background()
	defaultProvider := newPaymentProviderStub()
	namedProvider := newPaymentProviderStub()
	registry := providers.NewRegistry("abacatepay")
	if err := registry.Register("abacatepay", defaultProvider); err != nil {
		t.Fatalf("register default provider: %v", err)
	}
	if err := registry.Register("stripe", namedProvider); err != nil {
		t.Fatalf("register named provider: %v", err)
	}

	activities := New(nil, registry)
	activities["test.fail"] = func(context.Context, workflow.ActivityInput) (map[string]any, error) {
		return nil, workflow.Permanent(errors.New("boom"))
	}

	definition := &workflow.Definition{
		ID: "def_compensation_provider", Name: "compensation provider", Version: 1, Status: workflow.StatusActive,
		Nodes: []workflow.Node{
			{ID: "start", Type: workflow.NodeTrigger},
			{ID: "charge", Type: workflow.NodeAction, Activity: "payment.initiate", Compensate: "payment.refund", Config: paymentConfig(t, map[string]any{
				"provider": "stripe", "amount_minor": "1234", "currency": "BRL",
				"precision": 100, "method": "PIX",
			})},
			{ID: "fail", Type: workflow.NodeAction, Activity: "test.fail"},
		},
		Edges: []workflow.Edge{{From: "start", To: "charge"}, {From: "charge", To: "fail"}},
	}
	if err := workflow.ValidateWithActivities(definition, append(Names(), "test.fail")); err != nil {
		t.Fatalf("definition is invalid: %v", err)
	}

	store := workflow.NewMemoryStore()
	if err := store.SaveDefinition(ctx, definition); err != nil {
		t.Fatalf("save definition: %v", err)
	}
	run := &workflow.Run{ID: "run_compensation_provider", DefinitionID: definition.ID, DefinitionVersion: definition.Version, Status: workflow.RunPending}
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}

	executor := &workflow.Executor{
		Store:        store,
		Activities:   activities,
		DefaultRetry: workflow.RetryPolicy{MaxAttempts: 3, Backoff: time.Millisecond},
	}
	final, err := executor.Execute(ctx, run.ID)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if final.Status != workflow.RunCompensated {
		t.Fatalf("run status = %s, want %s", final.Status, workflow.RunCompensated)
	}
	if namedProvider.calls["initiate"] != 1 || namedProvider.calls["refund"] != 1 {
		t.Fatalf("named provider calls = %v, want initiate and refund once", namedProvider.calls)
	}
	if len(defaultProvider.calls) != 0 {
		t.Fatalf("default provider was used for a stripe-configured node: %v", defaultProvider.calls)
	}
}

func TestPaymentProviderInputIsValidated(t *testing.T) {
	for _, tt := range []struct {
		name     string
		provider any
	}{
		{name: "not a string", provider: 123},
		{name: "surrounding whitespace", provider: " stripe "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			provider := newPaymentProviderStub()
			activities := testActivities(t, provider)

			_, err := activities["payment.initiate"](context.Background(), workflow.ActivityInput{
				IdempotencyKey: "stable",
				Config: paymentConfig(t, map[string]any{
					"amount_minor": "1234", "currency": "BRL", "precision": 100,
					"method": "PIX", "provider": tt.provider,
				}),
			})
			if err == nil || !workflow.IsPermanent(err) {
				t.Fatalf("activity error = %v, want permanent error", err)
			}
			var invalid *providers.InvalidRequestError
			if !errors.As(err, &invalid) || invalid.Field != "provider" {
				t.Fatalf("activity error = %v, want InvalidRequestError for provider", err)
			}
			if provider.classifyCalls != 0 || len(provider.calls) != 0 {
				t.Fatalf("invalid provider input reached the provider: classify=%d calls=%v", provider.classifyCalls, provider.calls)
			}
		})
	}
}
