package dsl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/workflow"
)

func compilePaymentNode(t *testing.T, activity, config string) (*workflow.Definition, []Diagnostic) {
	t.Helper()
	source := "id: wfd_pay\nname: pay\nversion: 1\nnodes:\n" +
		"  - id: start\n    type: trigger\n" +
		"  - id: pay\n    type: action\n    activity: " + activity + "\n    config:\n" + config +
		"edges:\n  - from: start\n    to: pay\n"
	return Compile(context.Background(), []byte(source), nil)
}

func decodePaymentConfig(t *testing.T, def *workflow.Definition) paymentConfig {
	t.Helper()
	node, ok := def.Node("pay")
	if !ok {
		t.Fatal("compiled definition has no pay node")
	}
	var cfg paymentConfig
	if err := json.Unmarshal(node.Config, &cfg); err != nil {
		t.Fatalf("decode payment config: %v", err)
	}
	return cfg
}

func TestCompilePaymentActivities(t *testing.T) {
	tests := []struct {
		name     string
		activity string
		config   string
		check    func(*testing.T, paymentConfig)
	}{
		{
			name: "initiate with string method", activity: "payment.initiate",
			config: `      amount: 1000.00
      currency: BRL
      precision: 100
      method: PIX
      description: Order 42
      expires_in: 10m
      provider: abacatepay
`,
			check: func(t *testing.T, cfg paymentConfig) {
				if cfg.AmountMinor != "100000" || cfg.Currency != "BRL" || cfg.Precision != 100 {
					t.Fatalf("money = %+v", cfg)
				}
				if cfg.Method != "PIX" || cfg.Description != "Order 42" || cfg.Provider != "abacatepay" {
					t.Fatalf("fields = %+v", cfg)
				}
				if cfg.ExpiresInSeconds != int64(10*time.Minute/time.Second) {
					t.Fatalf("expires = %d", cfg.ExpiresInSeconds)
				}
			},
		},
		{
			name: "authorize with object method", activity: "payment.authorize",
			config: `      amount: 12.34
      currency: BRL
      precision: 100
      method:
        type: CARD
        instrument_reference: pm_1
`,
			check: func(t *testing.T, cfg paymentConfig) {
				method, ok := cfg.Method.(map[string]any)
				if !ok || method["type"] != "CARD" || method["instrument_reference"] != "pm_1" {
					t.Fatalf("method = %#v", cfg.Method)
				}
			},
		},
		{
			name: "capture", activity: "payment.capture",
			config: `      amount: 5.00
      currency: BRL
      precision: 100
      authorization_id: auth_1
`,
			check: func(t *testing.T, cfg paymentConfig) {
				if cfg.AuthorizationID != "auth_1" || cfg.AmountMinor != "500" {
					t.Fatalf("cfg = %+v", cfg)
				}
			},
		},
		{
			name: "refund", activity: "payment.refund",
			config: `      amount: 5.00
      currency: BRL
      precision: 100
      payment_id: pay_1
`,
			check: func(t *testing.T, cfg paymentConfig) {
				if cfg.PaymentID != "pay_1" {
					t.Fatalf("cfg = %+v", cfg)
				}
			},
		},
		{
			name: "payout with destination", activity: "payment.payout",
			config: `      amount: 3.50
      currency: BRL
      precision: 100
      destination:
        network: PIX
        type: CPF
        value: "12345678901"
`,
			check: func(t *testing.T, cfg paymentConfig) {
				if cfg.Destination == nil || cfg.Destination.Network != "PIX" ||
					cfg.Destination.Type != "CPF" || cfg.Destination.Value != "12345678901" {
					t.Fatalf("destination = %+v", cfg.Destination)
				}
			},
		},
		{
			name: "transfer with destination", activity: "payment.transfer",
			config: `      amount: 1.00
      currency: BRL
      precision: 100
      destination:
        network: STRIPE
        type: ACCOUNT
        value: acct_1
`,
			check: func(t *testing.T, cfg paymentConfig) {
				if cfg.Destination == nil || cfg.Destination.Value != "acct_1" {
					t.Fatalf("destination = %+v", cfg.Destination)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			def, diagnostics := compilePaymentNode(t, tt.activity, tt.config)
			if len(diagnostics) != 0 {
				t.Fatalf("diagnostics: %+v", diagnostics)
			}
			tt.check(t, decodePaymentConfig(t, def))
		})
	}
}

func TestCompilePaymentRejectsInvalidConfigs(t *testing.T) {
	tests := []struct {
		name     string
		activity string
		config   string
		wantCode string
	}{
		{name: "missing amount", activity: "payment.initiate", config: "      currency: BRL\n      precision: 100\n      method: PIX\n", wantCode: "REQUIRED_FIELD"},
		{name: "missing precision", activity: "payment.initiate", config: "      amount: 1.00\n      currency: BRL\n      method: PIX\n", wantCode: "REQUIRED_FIELD"},
		{name: "precision not power of ten", activity: "payment.initiate", config: "      amount: 1.00\n      currency: BRL\n      precision: 3\n      method: PIX\n", wantCode: "INVALID_PRECISION"},
		{name: "lowercase currency", activity: "payment.initiate", config: "      amount: 1.00\n      currency: brl\n      precision: 100\n      method: PIX\n", wantCode: "INVALID_CURRENCY"},
		{name: "missing method", activity: "payment.authorize", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n", wantCode: "REQUIRED_FIELD"},
		{name: "missing destination", activity: "payment.transfer", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n", wantCode: "REQUIRED_FIELD"},
		{name: "sub-second expiry", activity: "payment.initiate", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n      method: PIX\n      expires_in: 1500ms\n", wantCode: "INVALID_DURATION"},
		{name: "method on payout", activity: "payment.payout", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n      method: PIX\n      destination:\n        network: PIX\n        type: CPF\n        value: x\n", wantCode: "UNKNOWN_FIELD"},
		{name: "missing authorization id", activity: "payment.capture", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n", wantCode: "REQUIRED_FIELD"},
		{name: "missing payment id", activity: "payment.refund", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n", wantCode: "REQUIRED_FIELD"},
		{name: "provider whitespace", activity: "payment.initiate", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n      method: PIX\n      provider: \" abacatepay \"\n", wantCode: "INVALID_PROVIDER"},
		{name: "payment id whitespace", activity: "payment.refund", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n      payment_id: \" pay_1 \"\n", wantCode: "INVALID_VALUE"},
		{name: "method whitespace", activity: "payment.initiate", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n      method: \" PIX \"\n", wantCode: "INVALID_VALUE"},
		{name: "destination value whitespace", activity: "payment.transfer", config: "      amount: 1.00\n      currency: BRL\n      precision: 100\n      destination:\n        network: STRIPE\n        type: ACCOUNT\n        value: \" acct_1 \"\n", wantCode: "INVALID_VALUE"},
		{name: "fractional minor units", activity: "payment.initiate", config: "      amount: 10.005\n      currency: BRL\n      precision: 100\n      method: PIX\n", wantCode: "FRACTIONAL_MINOR_UNITS"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			def, diagnostics := compilePaymentNode(t, tt.activity, tt.config)
			if def != nil || len(diagnostics) == 0 {
				t.Fatalf("config compiled: def=%v diagnostics=%+v", def != nil, diagnostics)
			}
			found := false
			for _, d := range diagnostics {
				if d.Code == tt.wantCode {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics %+v do not include %s", diagnostics, tt.wantCode)
			}
		})
	}
}

func TestUnknownActivityAndPaymentCompensationStayRejected(t *testing.T) {
	unknown, diagnostics := compilePaymentNode(t, "payment.unknown", "      amount: 1.00\n      currency: BRL\n      precision: 100\n")
	if unknown != nil || len(diagnostics) == 0 || !hasDiagnostic(diagnostics, "MISSING_IDEMPOTENCY") {
		t.Fatalf("unknown activity compiled or wrong code: %+v", diagnostics)
	}

	source := []byte(`id: wfd_comp
name: comp
nodes:
  - id: start
    type: trigger
  - id: pay
    type: action
    activity: payment.initiate
    compensate: payment.refund
    config:
      amount: 1.00
      currency: BRL
      precision: 100
      method: PIX
edges:
  - from: start
    to: pay
`)
	def, diagnostics := Compile(context.Background(), source, nil)
	if def != nil || !hasDiagnostic(diagnostics, "MISSING_IDEMPOTENCY") {
		t.Fatalf("payment refund compensation was accepted: %+v", diagnostics)
	}
}

func hasDiagnostic(diagnostics []Diagnostic, code string) bool {
	for _, d := range diagnostics {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestCompiledPaymentDocumentPassesGraphValidation(t *testing.T) {
	def, diagnostics := compilePaymentNode(t, "payment.initiate", `      amount: 12.34
      currency: BRL
      precision: 100
      method: PIX
`)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	if len(workflow.ValidateIssues(def)) != 0 {
		t.Fatalf("graph validation issues: %+v", workflow.ValidateIssues(def))
	}
	if !strings.Contains(string(def.Nodes[1].Config), `"amount_minor":"1234"`) {
		t.Fatalf("config = %s", def.Nodes[1].Config)
	}
}
