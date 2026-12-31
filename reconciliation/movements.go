package reconciliation

// What each line of a provider's statement is, in one vocabulary for all of them.
//
// The names on the left are the providers' own, from their published documentation. A
// name that is not here is MovementOther: it still counts in the payment, and nobody is
// told it was a fee or a refund on a guess.

import "strings"

// Movement kinds.
const (
	// MovementPayment is money a customer paid.
	MovementPayment = "payment"
	// MovementFee is what the provider kept, or gave back of it.
	MovementFee = "fee"
	// MovementRefund is money returned to a customer, or a refund that was undone.
	MovementRefund = "refund"
	// MovementDispute is money taken back by a chargeback, or returned by winning it.
	MovementDispute = "dispute"
	// MovementPayout is money leaving the provider for a bank or for somebody else.
	MovementPayout = "payout"
	// MovementOther is everything else, like an anticipation.
	MovementOther = "other"
)

var movementKinds = map[string]bool{
	MovementPayment: true, MovementFee: true, MovementRefund: true,
	MovementDispute: true, MovementPayout: true, MovementOther: true,
}

// Payment methods. A method no provider here documents is kept as it came.
const (
	MethodPix        = "pix"
	MethodBoleto     = "boleto"
	MethodCreditCard = "credit_card"
	MethodDebitCard  = "debit_card"
	MethodCard       = "card"
	MethodBalance    = "balance"
)

var methodNames = map[string]string{
	"pix": MethodPix, "boleto": MethodBoleto, "ticket": MethodBoleto, "bolbradesco": MethodBoleto,
	"credit_card": MethodCreditCard, "debit_card": MethodDebitCard, "card": MethodCard,
	"account_money": MethodBalance,
}

// PaymentMethod is the first of the names that says how a payment was made.
func PaymentMethod(names ...string) string {
	first := ""
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if known, ok := methodNames[name]; ok {
			return known
		}
		if first == "" {
			first = name
		}
	}
	return first
}

var asaasMovements = map[string]string{
	"PAYMENT_RECEIVED": MovementPayment, "PARTIAL_PAYMENT": MovementPayment,
	"CARD_SALE_RECEIVED": MovementPayment, "PIX_TRANSACTION_CREDIT": MovementPayment,

	"REVERSAL": MovementRefund, "PAYMENT_REVERSAL": MovementRefund, "PAYMENT_REFUND_CANCELLED": MovementRefund,
	"REFUND_REQUEST_CANCELLED": MovementRefund, "CARD_SALE_REVERSAL": MovementRefund,
	"CARD_SALE_REVERSAL_CANCELLED": MovementRefund, "PIX_TRANSACTION_CREDIT_REFUND": MovementRefund,
	"PIX_TRANSACTION_CREDIT_REFUND_CANCELLATION": MovementRefund,

	"CHARGEBACK": MovementDispute, "CHARGEBACK_REVERSAL": MovementDispute,

	"CHARGED_FEE_REFUND": MovementFee, "PROMOTIONAL_CODE_CREDIT": MovementFee,
	"PROMOTIONAL_CODE_DEBIT": MovementFee, "FREE_PAYMENT_USE": MovementFee,

	"TRANSFER": MovementPayout, "TRANSFER_REVERSAL": MovementPayout, "INTERNAL_TRANSFER_DEBIT": MovementPayout,
	"INTERNAL_TRANSFER_CREDIT": MovementPayout, "INTERNAL_TRANSFER_REVERSAL": MovementPayout,
}

// asaasMovement reads the type of a financial transaction. Asaas names all of its fees,
// and what it gives back of them, with FEE.
func asaasMovement(kind string) string {
	kind = strings.ToUpper(strings.TrimSpace(kind))
	if known, ok := asaasMovements[kind]; ok {
		return known
	}
	if strings.HasSuffix(kind, "_FEE") || strings.HasSuffix(kind, "_FEE_REVERSAL") || strings.HasSuffix(kind, "_FEE_EXEMPTION") {
		return MovementFee
	}
	return MovementOther
}

// pagarMeMovement reads a payable. Only a credit that names no other origin is a sale:
// adjustments and assignments arrive as credits too.
func pagarMeMovement(kind, origin string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "refund", "refund_reversal":
		return MovementRefund
	case "chargeback", "chargeback_refund":
		return MovementDispute
	case "credit", "":
		if origin = strings.ToLower(strings.TrimSpace(origin)); origin == "" || origin == "transaction" {
			return MovementPayment
		}
	}
	return MovementOther
}

// stripeMovement reads a balance transaction. A dispute is an adjustment whose source is
// a dispute; source is the type of that object, when Stripe sent it.
func stripeMovement(kind, source string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "charge", "payment":
		return MovementPayment
	case "refund", "payment_refund", "payment_failure_refund", "payment_reversal", "refund_failure":
		return MovementRefund
	case "adjustment":
		if source == "dispute" {
			return MovementDispute
		}
	case "stripe_fee", "stripe_fx_fee", "tax_fee", "application_fee", "application_fee_refund":
		return MovementFee
	case "payout", "payout_cancel", "payout_failure", "transfer", "transfer_cancel", "transfer_failure", "transfer_refund":
		return MovementPayout
	}
	return MovementOther
}

// abacatePayMovement reads the category of a movement, and its kind when an older answer
// has no category.
func abacatePayMovement(category, kind string) string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "transaction":
		return MovementPayment
	case "fee":
		return MovementFee
	case "refund":
		return MovementRefund
	case "withdrawal":
		return MovementPayout
	case "":
		switch strings.ToUpper(strings.TrimSpace(kind)) {
		case "DEPOSIT":
			return MovementPayment
		case "FEE":
			return MovementFee
		}
	}
	return MovementOther
}
