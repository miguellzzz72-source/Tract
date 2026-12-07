

package model

// RefundReferenceSuffix is appended to the original transaction id to form
// the refund transaction's reference (see docs.miguellzzz72-source.com/reference/refund-transaction).
const RefundReferenceSuffix = "_refund"

// RefundReference returns the canonical reference for a refund of originalTransactionID.
func RefundReference(originalTransactionID string) string {
	return originalTransactionID + RefundReferenceSuffix
}
