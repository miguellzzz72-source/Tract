package model

// DefaultOwner is the operator's account. Whatever has no owner is the operator's.
const DefaultOwner = "default"

// IsAccountOwner says whether an owner is a customer's account, and not the operator.
func IsAccountOwner(owner string) bool { return owner != "" && owner != DefaultOwner }

// Owned is a kind of ledger record that belongs to an account. Its owner never changes: the
// database refuses it.
type Owned string

const (
	OwnedLedger   Owned = "ledger"
	OwnedBalance  Owned = "balance"
	OwnedIdentity Owned = "identity"
)
