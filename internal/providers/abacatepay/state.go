package abacatepay

import "github.com/miguellzzz72-source/tract/internal/providers"

func mapPaymentState(status, resource string) (providers.PaymentState, error) {
	var state providers.PaymentState
	switch status {
	case "PENDING":
		state = providers.PaymentStatePending
	case "PAID":
		if isPaymentResource(resource) {
			state = providers.PaymentStateSettled
		}
	case "APPROVED":
		if resource == "card" {
			state = providers.PaymentStateSettled
		}
	case "COMPLETE":
		if resource == "payout" || resource == "transfer" {
			state = providers.PaymentStateSettled
		}
	case "FAILED":
		if resource == "operation" || resource == "payout" || resource == "transfer" {
			state = providers.PaymentStateFailed
		}
	case "UNDER_DISPUTE":
		if isPaymentResource(resource) {
			state = providers.PaymentStateDisputed
		}
	case "REFUNDED":
		if isPaymentResource(resource) {
			state = providers.PaymentStateRefunded
		}
	case "EXPIRED":
		if isPaymentResource(resource) {
			state = providers.PaymentStateExpired
		}
	case "CANCELLED":
		if isPaymentResource(resource) {
			state = providers.PaymentStateCancelled
		}
	case "REDEEMED":
		if resource == "checkout" {
			state = providers.PaymentStateNoPaymentDue
		}
	}
	if state == "" {
		return "", &providers.UnknownStateError{State: status}
	}
	return state, nil
}

func isPaymentResource(resource string) bool {
	return resource == "transparent" || resource == "card" || resource == "checkout" || resource == "payment"
}
