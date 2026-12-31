package tract

import (
	"context"

	"github.com/miguellzzz72-source/tract/model"
)

// OwnerOf says which account a ledger, a balance or an identity belongs to.
func (l *Tract) OwnerOf(ctx context.Context, kind model.Owned, id string) (string, error) {
	return l.datasource.OwnerOf(ctx, kind, id)
}

// CountOwned says how many ledgers, balances or identities an account has.
func (l *Tract) CountOwned(ctx context.Context, kind model.Owned, owner string) (int64, error) {
	return l.datasource.CountOwned(ctx, kind, owner)
}
