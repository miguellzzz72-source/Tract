package providers

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// stubProvider is a Provider whose only behavior is identity: tests compare the
// pointer returned by Resolve against the one they registered.
type stubProvider struct{ id string }

func (s *stubProvider) InitiatePayment(context.Context, InitiatePaymentRequest) (PaymentResult, error) {
	return PaymentResult{}, nil
}

func (s *stubProvider) Authorize(context.Context, AuthorizeRequest) (AuthResult, error) {
	return AuthResult{}, nil
}

func (s *stubProvider) Capture(context.Context, ExternalID, Money) (CaptureResult, error) {
	return CaptureResult{}, nil
}

func (s *stubProvider) Refund(context.Context, ExternalID, Money) (RefundResult, error) {
	return RefundResult{}, nil
}

func (s *stubProvider) Payout(context.Context, PayoutRequest) (PayoutResult, error) {
	return PayoutResult{}, nil
}

func (s *stubProvider) Transfer(context.Context, TransferRequest) (TransferResult, error) {
	return TransferResult{}, nil
}

func (s *stubProvider) ParseWebhook(WebhookRequest) (Event, error) {
	return Event{}, nil
}

func (s *stubProvider) Classify(error) ErrorClass {
	return ErrorClassTerminal
}

func TestRegistryResolvesDefaultAndNormalizesNames(t *testing.T) {
	abacate := &stubProvider{id: "abacatepay"}
	reg := NewRegistry("AbacatePay")
	if err := reg.Register("abacatepay", abacate); err != nil {
		t.Fatalf("Register: %v", err)
	}

	for _, name := range []string{"", "abacatepay", "ABACATEPAY", "  AbacatePay  "} {
		got, err := reg.Resolve(name)
		if err != nil {
			t.Fatalf("Resolve(%q): %v", name, err)
		}
		if got != abacate {
			t.Fatalf("Resolve(%q) returned %p, want %p", name, got, abacate)
		}
	}

	def, err := reg.Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	if def != abacate {
		t.Fatalf("Default returned %p, want %p", def, abacate)
	}
}

func TestRegistryResolvesExplicitProvider(t *testing.T) {
	abacate := &stubProvider{id: "abacatepay"}
	stripe := &stubProvider{id: "stripe"}
	reg := NewRegistry("abacatepay")
	if err := reg.Register("abacatepay", abacate); err != nil {
		t.Fatalf("Register(abacatepay): %v", err)
	}
	if err := reg.Register("stripe", stripe); err != nil {
		t.Fatalf("Register(stripe): %v", err)
	}

	got, err := reg.Resolve("stripe")
	if err != nil {
		t.Fatalf("Resolve(stripe): %v", err)
	}
	if got != stripe {
		t.Fatalf("Resolve(stripe) returned %p, want %p", got, stripe)
	}
}

func TestRegistryUnknownProvider(t *testing.T) {
	reg := NewRegistry("abacatepay")
	if err := reg.Register("abacatepay", &stubProvider{id: "abacatepay"}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	_, err := reg.Resolve("stripe")
	if !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("Resolve(stripe) error = %v, want ErrUnknownProvider", err)
	}
	if errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("Resolve(stripe) must not report ErrProviderNotConfigured: %v", err)
	}
	if !strings.Contains(err.Error(), "abacatepay") {
		t.Fatalf("Resolve(stripe) error should list registered names, got %q", err.Error())
	}
}

func TestRegistryEmptyRegistryReportsNoNames(t *testing.T) {
	reg := NewRegistry("")
	_, err := reg.Resolve("stripe")
	if !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("Resolve on empty registry error = %v, want ErrUnknownProvider", err)
	}
	if !strings.Contains(err.Error(), "no providers registered") {
		t.Fatalf("error should say no providers are registered, got %q", err.Error())
	}
}

func TestRegistryDefaultName(t *testing.T) {
	reg := NewRegistry("  AbacatePay  ")
	if got, want := reg.DefaultName(), "abacatepay"; got != want {
		t.Fatalf("DefaultName = %q, want %q", got, want)
	}

	var nilReg *Registry
	if got := nilReg.DefaultName(); got != "" {
		t.Fatalf("DefaultName on nil registry = %q, want empty", got)
	}
}

func TestRegistryWithoutDefault(t *testing.T) {
	reg := NewRegistry("")
	if err := reg.Register("abacatepay", &stubProvider{id: "abacatepay"}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if _, err := reg.Resolve(""); !errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("Resolve(\"\") error = %v, want ErrProviderNotConfigured", err)
	}
	if _, err := reg.Default(); !errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("Default error = %v, want ErrProviderNotConfigured", err)
	}
	if _, err := reg.Resolve("abacatepay"); err != nil {
		t.Fatalf("explicit Resolve should still work without a default: %v", err)
	}
}

func TestRegistryDefaultMustBeRegistered(t *testing.T) {
	reg := NewRegistry("stripe")
	if err := reg.Register("abacatepay", &stubProvider{id: "abacatepay"}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	_, err := reg.Resolve("")
	if !errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("Resolve(\"\") error = %v, want ErrProviderNotConfigured", err)
	}
	if errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("an unregistered default is a configuration gap, not an unknown name: %v", err)
	}
}

func TestRegistryRegisterValidation(t *testing.T) {
	reg := NewRegistry("abacatepay")
	first := &stubProvider{id: "first"}
	if err := reg.Register("abacatepay", first); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// A duplicate must fail and must not overwrite the original provider.
	if err := reg.Register("AbacatePay", &stubProvider{id: "second"}); err == nil {
		t.Fatal("Register duplicate: expected an error")
	}
	got, err := reg.Resolve("abacatepay")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got != first {
		t.Fatalf("duplicate registration overwrote the provider: got %p, want %p", got, first)
	}

	if err := reg.Register("", first); err == nil {
		t.Fatal("Register with empty name: expected an error")
	}
	if err := reg.Register("   ", first); err == nil {
		t.Fatal("Register with whitespace-only name: expected an error")
	}
	if err := reg.Register("stripe", nil); err == nil {
		t.Fatal("Register nil provider: expected an error")
	}
}

func TestRegistryNilReceiverIsSafe(t *testing.T) {
	var reg *Registry
	if err := reg.Register("abacatepay", &stubProvider{id: "abacatepay"}); err == nil {
		t.Fatal("Register on nil registry: expected an error")
	}
	if _, err := reg.Resolve("abacatepay"); !errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("Resolve on nil registry = %v, want ErrProviderNotConfigured", err)
	}
	if names := reg.Names(); names != nil {
		t.Fatalf("Names on nil registry = %v, want nil", names)
	}
}

func TestRegistryNamesSortedCopy(t *testing.T) {
	reg := NewRegistry("b")
	for _, name := range []string{"c", "a", "b"} {
		if err := reg.Register(name, &stubProvider{id: name}); err != nil {
			t.Fatalf("Register(%s): %v", name, err)
		}
	}

	want := []string{"a", "b", "c"}
	got := reg.Names()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Names = %v, want %v", got, want)
	}

	got[0] = "mutated"
	if again := reg.Names(); !reflect.DeepEqual(again, want) {
		t.Fatalf("Names returned an aliased slice: %v", again)
	}
}

func TestRegistryConcurrentAccess(t *testing.T) {
	reg := NewRegistry("base")
	if err := reg.Register("base", &stubProvider{id: "base"}); err != nil {
		t.Fatalf("Register(base): %v", err)
	}

	const workers = 50
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(2)

		go func(i int) {
			defer wg.Done()
			if err := reg.Register(fmt.Sprintf("p%02d", i), &stubProvider{id: "p"}); err != nil {
				t.Errorf("concurrent Register: %v", err)
			}
		}(i)

		go func() {
			defer wg.Done()
			if _, err := reg.Resolve("base"); err != nil {
				t.Errorf("concurrent Resolve: %v", err)
			}
			_ = reg.Names()
		}()
	}
	wg.Wait()

	if got, want := len(reg.Names()), workers+1; got != want {
		t.Fatalf("registered providers = %d, want %d", got, want)
	}
}
