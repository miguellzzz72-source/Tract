package pagarme

import (
	"fmt"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// Supports declares what this adapter can actually do, so a workflow naming a
// rail it does not have fails before the request instead of at Pagar.me.
func (c *Client) Supports(operation providers.Operation, method, currency string) error {
	if cur := strings.ToUpper(strings.TrimSpace(currency)); cur != "" && cur != currencyBRL {
		return &providers.InvalidRequestError{Field: "currency", Reason: "Pagar.me adapter supports BRL only"}
	}

	switch operation {
	case providers.OperationInitiate:
		if c == nil || strings.TrimSpace(c.customerID) == "" {
			return &providers.InvalidRequestError{
				Field:  "customer",
				Reason: "Pagar.me requires a customer; configure the deployment CustomerID",
			}
		}
		switch strings.ToUpper(strings.TrimSpace(method)) {
		case "PIX", "BOLETO", "CREDIT_CARD":
			return nil
		case "":
			return &providers.InvalidRequestError{Field: "method", Reason: "Pagar.me requires a payment method (PIX, BOLETO or CREDIT_CARD)"}
		default:
			return &providers.UnsupportedOperationError{Operation: fmt.Sprintf("initiate %s", strings.TrimSpace(method))}
		}
	case providers.OperationCapture, providers.OperationRefund:
		return nil
	case providers.OperationAuthorize, providers.OperationPayout, providers.OperationTransfer:
		return &providers.UnsupportedOperationError{Operation: string(operation)}
	default:
		return nil
	}
}
