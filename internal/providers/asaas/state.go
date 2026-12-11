package asaas

import "github.com/miguellzzz72-source/tract/internal/providers"

// mapPaymentState translates an Asaas payment status into the normalized state.
//
// Only statuses whose meaning is unambiguous are listed. Anything else returns
// UnknownStateError, and the caller records the event as unrecognized instead
// of inventing a state — a wrong state is worse than an unknown one, because it
// silently moves a balance.
//
// REFUND_REQUESTED and REFUND_IN_PROGRESS map to Refunded on purpose: from the
// moment Asaas accepts a refund the money is committed to leave, and reporting
// the payment as still settled would overstate the balance between request and
// completion.
func mapPaymentState(status string) (providers.PaymentState, error) {
	switch status {
	case "PENDING", "AWAITING_PAYMENT", "AWAITING_RISK_ANALYSIS", "PROCESSING", "SCHEDULED", "OVERDUE":
		return providers.PaymentStatePending, nil
	case "CONFIRMED", "RECEIVED", "RECEIVED_IN_CASH":
		return providers.PaymentStateSettled, nil
	case "REFUNDED", "REFUND_REQUESTED", "REFUND_IN_PROGRESS":
		return providers.PaymentStateRefunded, nil
	case "CANCELLED", "DELETED":
		return providers.PaymentStateCancelled, nil
	case "EXPIRED":
		return providers.PaymentStateExpired, nil
	case "DISPUTED", "CHARGEBACK_REQUESTED", "CHARGEBACK_DISPUTE", "AWAITING_CHARGEBACK_REVERSAL":
		return providers.PaymentStateDisputed, nil
	default:
		return "", &providers.UnknownStateError{State: status}
	}
}
