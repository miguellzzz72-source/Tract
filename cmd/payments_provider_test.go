package main

import (
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/config"
)

func TestPaymentProvidersFromConfigDefaultsToAbacatePay(t *testing.T) {
	registry, err := paymentProvidersFromConfig(&config.Configuration{})
	if err != nil {
		t.Fatalf("paymentProvidersFromConfig: %v", err)
	}
	if _, err := registry.Resolve(""); err != nil {
		t.Fatalf("default provider did not resolve: %v", err)
	}
	if names := registry.Names(); len(names) != 1 || names[0] != "abacatepay" {
		t.Fatalf("registered names = %v, want [abacatepay]", names)
	}
}

func TestPaymentProvidersFromConfigRegistersStripeWithKey(t *testing.T) {
	cfg := &config.Configuration{}
	cfg.Payments.StripeAPIKey = "sk_test_123"

	registry, err := paymentProvidersFromConfig(cfg)
	if err != nil {
		t.Fatalf("paymentProvidersFromConfig: %v", err)
	}
	names := registry.Names()
	want := []string{"abacatepay", "stripe"}
	if len(names) != len(want) || names[0] != want[0] || names[1] != want[1] {
		t.Fatalf("registered names = %v, want %v", names, want)
	}
	if _, err := registry.Resolve("stripe"); err != nil {
		t.Fatalf("stripe did not resolve: %v", err)
	}
}

func TestPaymentProvidersFromConfigOmitsStripeWithoutKey(t *testing.T) {
	registry, err := paymentProvidersFromConfig(&config.Configuration{})
	if err != nil {
		t.Fatalf("paymentProvidersFromConfig: %v", err)
	}
	for _, name := range registry.Names() {
		if name == "stripe" {
			t.Fatal("stripe was registered without an API key")
		}
	}
}

func TestPaymentProvidersFromConfigRejectsUnregisteredDefault(t *testing.T) {
	cfg := &config.Configuration{}
	cfg.Payments.DefaultProvider = "stripe"

	_, err := paymentProvidersFromConfig(cfg)
	if err == nil {
		t.Fatal("expected an error for an unregistered default provider")
	}
	if !strings.Contains(err.Error(), "not registered") && !strings.Contains(err.Error(), "registered:") {
		t.Fatalf("error = %v, want it to say the default is not registered", err)
	}
}
