package database

import (
	"context"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/filter"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresListsAreOfOneOwner asks for the lists every way there is. A list that names no
// owner is the operator's: forgetting to say whose must not show a customer's.
func TestPostgresListsAreOfOneOwner(t *testing.T) {
	ds := openRealTestDB(t)
	ctx := context.Background()
	owner, other := model.GenerateUUIDWithSuffix("acct"), model.GenerateUUIDWithSuffix("acct")

	type records struct{ ledger, balance, identity string }
	create := func(owner string) (r records) {
		ledger, err := ds.CreateLedger(model.Ledger{Name: "lists", OwnerID: owner})
		require.NoError(t, err)
		identity, err := ds.CreateIdentity(model.Identity{FirstName: "Ana", OwnerID: owner})
		require.NoError(t, err)
		balance, err := ds.CreateBalance(model.Balance{Currency: "BRL", LedgerID: ledger.LedgerID, IdentityID: identity.IdentityID})
		require.NoError(t, err)
		return records{ledger.LedgerID, balance.BalanceID, identity.IdentityID}
	}
	mine, theirs, operators := create(owner), create(other), create("")

	// Each list with the same filter: this record, or any record at all.
	list := func(owner, wanted string, get func(*filter.QueryFilterSet, *filter.QueryOptions) ([]string, *int64), field string) ([]string, int64) {
		ids, count := get(&filter.QueryFilterSet{LogicalOperator: filter.LogicalOr, Filters: []filter.QueryFilter{
			{Field: field, Operator: filter.OpEqual, Value: wanted},
			{Field: field, Operator: filter.OpIsNotNull},
		}}, &filter.QueryOptions{Owner: owner, IncludeCount: true})
		require.NotNil(t, count)
		return ids, *count
	}
	kinds := map[model.Owned]struct {
		field string
		id    func(records) string
		get   func(*filter.QueryFilterSet, *filter.QueryOptions) ([]string, *int64)
		plain func() []string
	}{
		model.OwnedLedger: {"ledger_id", func(r records) string { return r.ledger },
			func(f *filter.QueryFilterSet, o *filter.QueryOptions) (ids []string, _ *int64) {
				rows, n, err := ds.GetAllLedgersWithFilterAndOptions(ctx, f, o, 100, 0)
				require.NoError(t, err)
				for _, r := range rows {
					ids = append(ids, r.LedgerID)
				}
				return ids, n
			}, func() (ids []string) {
				rows, err := ds.GetAllLedgers(100, 0)
				require.NoError(t, err)
				for _, r := range rows {
					ids = append(ids, r.LedgerID)
				}
				return ids
			}},
		model.OwnedBalance: {"balance_id", func(r records) string { return r.balance },
			func(f *filter.QueryFilterSet, o *filter.QueryOptions) (ids []string, _ *int64) {
				rows, n, err := ds.GetAllBalancesWithFilterAndOptions(ctx, f, o, 100, 0)
				require.NoError(t, err)
				for _, r := range rows {
					ids = append(ids, r.BalanceID)
				}
				return ids, n
			}, func() (ids []string) {
				rows, err := ds.GetAllBalances(100, 0)
				require.NoError(t, err)
				for _, r := range rows {
					ids = append(ids, r.BalanceID)
				}
				return ids
			}},
		model.OwnedIdentity: {"identity_id", func(r records) string { return r.identity },
			func(f *filter.QueryFilterSet, o *filter.QueryOptions) (ids []string, _ *int64) {
				rows, n, err := ds.GetAllIdentitiesWithFilterAndOptions(ctx, f, o, 100, 0)
				require.NoError(t, err)
				for _, r := range rows {
					ids = append(ids, r.IdentityID)
				}
				return ids, n
			}, func() (ids []string) {
				rows, err := ds.GetAllIdentitiesPaginated(100, 0)
				require.NoError(t, err)
				for _, r := range rows {
					ids = append(ids, r.IdentityID)
				}
				return ids
			}},
	}
	for kind, k := range kinds {
		ids, count := list(owner, k.id(theirs), k.get, k.field)
		assert.Equal(t, []string{k.id(mine)}, ids, kind)
		assert.EqualValues(t, 1, count, "%s: a count tells how many others there are", kind)

		blank, _ := list("", k.id(theirs), k.get, k.field)
		for name, ids := range map[string][]string{"no owner": blank, "plain list": k.plain()} {
			assert.Contains(t, ids, k.id(operators), "%s, %s", kind, name)
			assert.NotContains(t, ids, k.id(mine), "%s, %s", kind, name)
			assert.NotContains(t, ids, k.id(theirs), "%s, %s", kind, name)
		}

		got, err := ds.OwnerOf(ctx, kind, k.id(mine))
		require.NoError(t, err)
		assert.Equal(t, owner, got)
		got, err = ds.OwnerOf(ctx, kind, k.id(operators))
		require.NoError(t, err)
		assert.Equal(t, model.DefaultOwner, got)
		_, err = ds.OwnerOf(ctx, kind, "missing")
		var refused apierror.APIError
		require.ErrorAs(t, err, &refused)
		assert.Equal(t, apierror.ErrNotFound, refused.Code)

		n, err := ds.CountOwned(ctx, kind, owner)
		require.NoError(t, err)
		assert.EqualValues(t, 1, n)
	}
	_, err := ds.OwnerOf(ctx, "transaction", "x")
	assert.Error(t, err)
}
