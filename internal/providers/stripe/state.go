package stripe

import (
	"github.com/miguellzzz72-source/tract/internal/providers"
)

// mapIntentStatus normalizes a PaymentIntent status.
//
// requires_payment_method is reported as failed on purpose: it is where an
// attempt lands after the card was refused, and treating it as pending would
// have the workflow wait for a payment nobody is going to make.
func mapIntentStatus(status string) (providers.PaymentState, error) {
	switch status {
	case "succeeded":
		return providers.PaymentStateSettled, nil
	case "requires_capture":
		return providers.PaymentStateRequiresCapture, nil
	case "requires_confirmation", "requires_action", "processing":
		return providers.PaymentStatePending, nil
	case "requires_payment_method":
		return providers.PaymentStateFailed, nil
	case "canceled":
		return providers.PaymentStateCancelled, nil
	default:
		return "", &providers.UnknownStateError{State: status}
	}
}

// mapRefundStatus normalizes a Refund status.
func mapRefundStatus(status string) (providers.PaymentState, error) {
	switch status {
	case "succeeded":
		return providers.PaymentStateRefunded, nil
	case "pending", "requires_action":
		return providers.PaymentStatePending, nil
	case "failed":
		return providers.PaymentStateFailed, nil
	case "canceled":
		return providers.PaymentStateCancelled, nil
	default:
		return "", &providers.UnknownStateError{State: status}
	}
}
