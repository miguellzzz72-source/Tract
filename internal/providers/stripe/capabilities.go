package stripe

import (
	"fmt"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// Supports declares what the Stripe adapter can do before any request is made.
// Stripe takes many currencies, so the check is on the ISO shape rather than a
// list; the methods are the ones the adapter actually maps.
func (c *Client) Supports(operation providers.Operation, method, currency string) error {
	code := strings.ToLower(strings.TrimSpace(currency))
	if len(code) != 3 || !asciiLowerLetters(code) {
		return &providers.InvalidRequestError{Field: "currency", Reason: "must be a three-letter ISO code"}
	}

	switch operation {
	case providers.OperationInitiate:
		switch strings.ToUpper(strings.TrimSpace(method)) {
		case "PIX", "CARD":
			return nil
		default:
			return &providers.UnsupportedOperationError{
				Operation: fmt.Sprintf("initiate %s", strings.TrimSpace(method)),
			}
		}
	case providers.OperationAuthorize:
		if !strings.EqualFold(strings.TrimSpace(method), "CARD") {
			return &providers.UnsupportedOperationError{Operation: "authorize non-card"}
		}
		return nil
	case providers.OperationCapture, providers.OperationRefund, providers.OperationTransfer:
		return nil
	case providers.OperationPayout:
		return &providers.UnsupportedOperationError{Operation: string(operation)}
	default:
		return nil
	}
}
