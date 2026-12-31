package model

import (
	"regexp"
	"strings"
)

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

// OwnedTransaction belongs to whoever owns its balances.
const OwnedTransaction Owned = "transaction"

// What an account names is stored under its own name, so that two accounts may both have an
// order 1001 and a balance @caixa, and the engine, which knows nothing of accounts, never
// takes one for the other. The API puts the name on and takes it off:
//
//	1001    is stored as  acct_a:1001
//	@caixa  is stored as  @acct_a:caixa
//
// A ledger of an account says whose it is in its own id, and so does every balance in it.
var (
	ownedReference = regexp.MustCompile(`^(acct_[^:]+):`)
	ownedIndicator = regexp.MustCompile(`^@(acct_[^:]+):`)
	ownedLedger    = regexp.MustCompile(`^ldg_(acct_[^_]+)_`)
)

func ownerIn(pattern *regexp.Regexp, value string) string {
	if m := pattern.FindStringSubmatch(value); m != nil {
		return m[1]
	}
	return ""
}

// ReferenceOwner is the account a stored reference belongs to, or empty.
func ReferenceOwner(reference string) string { return ownerIn(ownedReference, reference) }

// IndicatorOwner is the account a stored indicator belongs to, or empty.
func IndicatorOwner(indicator string) string { return ownerIn(ownedIndicator, indicator) }

// LedgerOwner is the account a ledger belongs to, or empty.
func LedgerOwner(ledgerID string) string { return ownerIn(ownedLedger, ledgerID) }

// OwnReference stores a reference under an account's name.
func OwnReference(owner, reference string) string {
	if reference == "" || !IsAccountOwner(owner) {
		return reference
	}
	return owner + ":" + reference
}

// OwnIndicator stores an indicator under an account's name. Anything else, as a balance id,
// is left alone.
func OwnIndicator(owner, indicator string) string {
	name, ok := strings.CutPrefix(indicator, "@")
	if !ok || !IsAccountOwner(owner) {
		return indicator
	}
	return "@" + owner + ":" + name
}

// NewLedgerID makes the id of a new ledger.
func NewLedgerID(owner string) string {
	if IsAccountOwner(owner) {
		return GenerateUUIDWithSuffix("ldg_" + owner)
	}
	return GenerateUUIDWithSuffix("ldg")
}

// GeneralLedgerOf is the ledger where an account's indicators live.
func GeneralLedgerOf(owner string) string { return "ldg_" + owner + "_general" }

// IsGeneratedReference says whether the server made a reference up, for a commit, a void or a
// refund. Those are unique by themselves and carry no account's name.
func IsGeneratedReference(reference string) bool {
	return strings.HasPrefix(reference, "ref_") || strings.HasPrefix(reference, "txn_") && strings.Contains(reference, RefundReferenceSuffix)
}
