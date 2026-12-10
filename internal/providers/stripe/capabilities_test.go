package stripe

import (
	"errors"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

func TestSupports(t *testing.T) {
	client := &Client{}
	tests := []struct {
		name      string
		operation providers.Operation
		method    string
		currency  string
		wantUnsup bool
		wantInv   bool
	}{
		{name: "pix in BRL", operation: providers.OperationInitiate, method: "PIX", currency: "BRL"},
		{name: "card in USD", operation: providers.OperationInitiate, method: "CARD", currency: "USD"},
		{name: "unknown method", operation: providers.OperationInitiate, method: "BOLETO", currency: "BRL", wantUnsup: true},
		{name: "bad currency shape", operation: providers.OperationInitiate, method: "PIX", currency: "BR", wantInv: true},
		{name: "authorize card", operation: providers.OperationAuthorize, method: "CARD", currency: "BRL"},
		{name: "authorize pix", operation: providers.OperationAuthorize, method: "PIX", currency: "BRL", wantUnsup: true},
		{name: "capture", operation: providers.OperationCapture, currency: "BRL"},
		{name: "refund", operation: providers.OperationRefund, currency: "BRL"},
		{name: "transfer", operation: providers.OperationTransfer, currency: "USD"},
		{name: "payout is unsupported", operation: providers.OperationPayout, currency: "BRL", wantUnsup: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := client.Supports(tt.operation, tt.method, tt.currency)
			var unsupported *providers.UnsupportedOperationError
			var invalid *providers.InvalidRequestError
			if tt.wantUnsup {
				if !errors.As(err, &unsupported) {
					t.Fatalf("error = %v, want UnsupportedOperationError", err)
				}
				return
			}
			if tt.wantInv {
				if !errors.As(err, &invalid) {
					t.Fatalf("error = %v, want InvalidRequestError", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Supports = %v, want nil", err)
			}
		})
	}
}
