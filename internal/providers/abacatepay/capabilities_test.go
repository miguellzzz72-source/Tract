package abacatepay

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
		{name: "card is not supported", operation: providers.OperationInitiate, method: "CARD", currency: "BRL", wantUnsup: true},
		{name: "foreign currency is refused", operation: providers.OperationInitiate, method: "PIX", currency: "USD", wantInv: true},
		{name: "authorize is unsupported", operation: providers.OperationAuthorize, method: "CARD", currency: "BRL", wantUnsup: true},
		{name: "capture is unsupported", operation: providers.OperationCapture, currency: "BRL", wantUnsup: true},
		{name: "refund in BRL", operation: providers.OperationRefund, currency: "BRL"},
		{name: "transfer in BRL", operation: providers.OperationTransfer, currency: "BRL"},
		{name: "payout in BRL", operation: providers.OperationPayout, currency: "BRL"},
		{name: "refund in USD is refused", operation: providers.OperationRefund, currency: "USD", wantInv: true},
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
