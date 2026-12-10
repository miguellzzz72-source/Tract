package abacatepay

import (
	"fmt"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// Supports declares what the AbacatePay adapter can actually do, so a workflow
// naming a rail it does not have fails before the request instead of at the
// provider. AbacatePay is Pix in BRL: no card, no foreign currency, no separate
// authorization or capture.
func (c *Client) Supports(operation providers.Operation, method, currency string) error {
	if cur := strings.ToUpper(strings.TrimSpace(currency)); cur != "" && cur != "BRL" {
		return &providers.InvalidRequestError{Field: "currency", Reason: "AbacatePay supports BRL only"}
	}

	switch operation {
	case providers.OperationInitiate:
		if !strings.EqualFold(strings.TrimSpace(method), "PIX") {
			return &providers.UnsupportedOperationError{
				Operation: fmt.Sprintf("initiate %s", strings.TrimSpace(method)),
			}
		}
		return nil
	case providers.OperationAuthorize, providers.OperationCapture:
		return &providers.UnsupportedOperationError{Operation: string(operation)}
	case providers.OperationRefund, providers.OperationPayout, providers.OperationTransfer:
		return nil
	default:
		return nil
	}
}
