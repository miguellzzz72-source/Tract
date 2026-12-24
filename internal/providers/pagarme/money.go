package pagarme

import (
	"fmt"
	"math/big"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// Pagar.me takes amounts as integer cents, so the conversion is a check rather
// than an arithmetic step: no division, no rounding, no float.

func amountInCents(money providers.Money) (int64, error) {
	if err := money.Validate(); err != nil {
		return 0, err
	}
	if money.Precision != brlPrecision {
		return 0, &providers.InvalidRequestError{
			Field:  "precision",
			Reason: fmt.Sprintf("Pagar.me expects cents (precision 100), got %d", money.Precision),
		}
	}
	if !money.MinorUnits.IsInt64() {
		return 0, &providers.InvalidRequestError{Field: "amount", Reason: "amount does not fit in 64 bits of cents"}
	}
	return money.MinorUnits.Int64(), nil
}

func bigFromCents(cents int64) *big.Int { return big.NewInt(cents) }

// mapChargeState translates a Pagar.me charge status into the normalized state.
// Only statuses with one unambiguous meaning are listed; anything else returns
// UnknownStateError so the caller records the event as unrecognized instead of
// moving a balance on a guess.
func mapChargeState(status string) (providers.PaymentState, error) {
	switch stringsLower(status) {
	case "pending", "waiting_payment", "processing":
		return providers.PaymentStatePending, nil
	case "authorized_pending_capture":
		return providers.PaymentStateRequiresCapture, nil
	case "paid", "overpaid":
		return providers.PaymentStateSettled, nil
	case "refunded", "partial_canceled":
		return providers.PaymentStateRefunded, nil
	case "canceled":
		// A charge cancelled before payment is not a refund: no money was ever
		// captured. Reporting "canceled" as "refunded" claimed a full refund
		// happened.
		return providers.PaymentStateCancelled, nil
	case "failed", "with_error", "underpaid":
		return providers.PaymentStateFailed, nil
	case "chargedback":
		return providers.PaymentStateDisputed, nil
	default:
		return "", &providers.UnknownStateError{State: status}
	}
}

func stringsLower(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		out = append(out, r)
	}
	return string(out)
}
