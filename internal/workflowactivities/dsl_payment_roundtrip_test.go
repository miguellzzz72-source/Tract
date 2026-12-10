package workflowactivities

import (
	"context"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/dsl"
	"github.com/miguellzzz72-source/tract/workflow"
)

// The DSL compiler and the payment activities agree on key names only by
// convention; these tests feed a compiled config straight into the activity
// parsers so a rename on either side fails here instead of at run time.

func TestDSLPaymentInitiateConfigParsesWithActivities(t *testing.T) {
	source := []byte(`id: wfd_rt
name: roundtrip
nodes:
  - id: start
    type: trigger
  - id: pay
    type: action
    activity: payment.initiate
    config:
      amount: 12.34
      currency: BRL
      precision: 100
      method: PIX
      expires_in: 10m
edges:
  - from: start
    to: pay
`)
	def, diagnostics := dsl.Compile(context.Background(), source, nil)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	node, ok := def.Node("pay")
	if !ok {
		t.Fatal("compiled definition has no pay node")
	}

	args, err := resolvePaymentInput(workflow.ActivityInput{Config: node.Config, IdempotencyKey: "run_1:pay"})
	if err != nil {
		t.Fatalf("activity rejected the compiled config: %v", err)
	}
	if args.amount.MinorUnits.String() != "1234" || args.amount.Currency != "BRL" || args.amount.Precision != 100 {
		t.Fatalf("amount = %+v", args.amount)
	}
	if args.method.Type != "PIX" {
		t.Fatalf("method = %+v", args.method)
	}
	if args.expiresIn != 10*time.Minute {
		t.Fatalf("expires = %s", args.expiresIn)
	}
}

func TestDSLPaymentTransferDestinationParsesWithActivities(t *testing.T) {
	source := []byte(`id: wfd_rt_dest
name: roundtrip destination
nodes:
  - id: start
    type: trigger
  - id: pay
    type: action
    activity: payment.transfer
    config:
      amount: 1.00
      currency: BRL
      precision: 100
      destination:
        network: STRIPE
        type: ACCOUNT
        value: acct_1
edges:
  - from: start
    to: pay
`)
	def, diagnostics := dsl.Compile(context.Background(), source, nil)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	node, ok := def.Node("pay")
	if !ok {
		t.Fatal("compiled definition has no pay node")
	}

	destination, err := resolvePaymentDestination(workflow.ActivityInput{Config: node.Config})
	if err != nil {
		t.Fatalf("activity rejected the compiled destination: %v", err)
	}
	if destination.Network != "STRIPE" || destination.Type != "ACCOUNT" || destination.Value != "acct_1" {
		t.Fatalf("destination = %+v", destination)
	}
}
