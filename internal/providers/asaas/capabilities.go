package asaas

import (
	"fmt"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// Supports declares what the Asaas adapter can actually do, so a workflow naming
// a rail it does not have fails before the request instead of at the provider.
//
// Asaas is BRL only. It has no separate authorization/capture flow in this
// adapter, and transfers out are not implemented yet — declaring them supported
// would move the failure to runtime, which is exactly what this method exists to
// prevent.
func (c *Client) Supports(operation providers.Operation, method, currency string) error {
	if cur := strings.ToUpper(strings.TrimSpace(currency)); cur != "" && cur != "BRL" {
		return &providers.InvalidRequestError{Field: "currency", Reason: "Asaas supports BRL only"}
	}

	switch operation {
	case providers.OperationInitiate:
		if c == nil || strings.TrimSpace(c.customerID) == "" {
			return &providers.InvalidRequestError{
				Field:  "customer",
				Reason: "Asaas requires a customer for every charge; configure the deployment CustomerID",
			}
		}
		switch strings.ToUpper(strings.TrimSpace(method)) {
		case "PIX", "BOLETO", "CREDIT_CARD":
			return nil
		case "":
			return &providers.InvalidRequestError{Field: "method", Reason: "Asaas requires a billing type (PIX, BOLETO or CREDIT_CARD)"}
		default:
			return &providers.UnsupportedOperationError{Operation: fmt.Sprintf("initiate %s", strings.TrimSpace(method))}
		}
	case providers.OperationRefund:
		return nil
	case providers.OperationAuthorize, providers.OperationCapture, providers.OperationPayout, providers.OperationTransfer:
		return &providers.UnsupportedOperationError{Operation: string(operation)}
	default:
		return nil
	}
}
