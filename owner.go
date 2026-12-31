package tract

import (
	"context"
	"strings"

	tracthooks "github.com/miguellzzz72-source/tract/internal/hooks"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/sirupsen/logrus"
)

// OwnerOf says which account a ledger, a balance or an identity belongs to.
func (l *Tract) OwnerOf(ctx context.Context, kind model.Owned, id string) (string, error) {
	return l.datasource.OwnerOf(ctx, kind, id)
}

// CountOwned says how many ledgers, balances or identities an account has.
func (l *Tract) CountOwned(ctx context.Context, kind model.Owned, owner string) (int64, error) {
	return l.datasource.CountOwned(ctx, kind, owner)
}

// OwnersOfBalances says which account each balance belongs to. Ids that do not exist are left
// out.
func (l *Tract) OwnersOfBalances(ctx context.Context, ids []string) (map[string]string, error) {
	return l.datasource.OwnersOfBalances(ctx, ids)
}

// EnsureGeneralLedger makes sure that an account has the ledger where its indicators live.
func (l *Tract) EnsureGeneralLedger(ctx context.Context, owner string) error {
	return l.datasource.EnsureGeneralLedger(ctx, owner)
}

// BelongsToAccount says whether a transaction is a customer's, and not the operator's.
func (l *Tract) BelongsToAccount(ctx context.Context, txn *model.Transaction) bool {
	return l.belongsToAccount(ctx, txn, nil, nil)
}

// namesAccount reads whose a transaction is from what is at hand: the names an account's
// records carry, and the ledgers of the balances. sure is false when all there is to go by is
// the id of a balance, which says nothing.
func namesAccount(txn *model.Transaction, balances ...*model.Balance) (account, sure bool) {
	if model.ReferenceOwner(txn.Reference) != "" || model.IndicatorOwner(txn.Source) != "" || model.IndicatorOwner(txn.Destination) != "" {
		return true, true
	}
	for _, b := range balances {
		if b != nil {
			return model.LedgerOwner(b.LedgerID) != "", true
		}
	}
	return false, balanceNamed(txn) == ""
}

// balanceNamed is the id of a balance of the transaction, or empty when it names none.
func balanceNamed(txn *model.Transaction) string {
	for _, id := range []string{txn.Source, txn.Destination} {
		if strings.HasPrefix(id, "bln_") {
			return id
		}
	}
	return ""
}

// belongsToAccount asks the database only when the transaction does not say. When that fails
// it is taken for a customer's: a notice the operator misses is better than a customer's
// money told to somebody else.
func (l *Tract) belongsToAccount(ctx context.Context, txn *model.Transaction, balances ...*model.Balance) bool {
	if txn == nil {
		return false
	}
	account, sure := namesAccount(txn, balances...)
	if sure {
		return account
	}
	owner, err := l.datasource.OwnerOf(ctx, model.OwnedBalance, balanceNamed(txn))
	if err != nil {
		logrus.WithError(err).WithField("transaction_id", txn.TransactionID).Error("could not tell whose a transaction is; no notice was sent")
		return true
	}
	return model.IsAccountOwner(owner)
}

// hookable says whether the operator's hooks may see a transaction. A customer's is none of
// their business. Without hooks there is nothing to protect, and nothing is looked up.
func (l *Tract) hookable(ctx context.Context, hookType tracthooks.HookType, txn *model.Transaction, balances ...*model.Balance) bool {
	if l.Hooks == nil {
		return false
	}
	if account, sure := namesAccount(txn, balances...); sure {
		return !account
	}
	if hooks, err := l.Hooks.ListHooks(ctx, hookType); err == nil && len(hooks) == 0 {
		return true
	}
	return !l.belongsToAccount(ctx, txn, balances...)
}
