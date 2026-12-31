package database

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ownedBalances creates a ledger of an account and two balances with money in the first.
func ownedBalances(t *testing.T, ds Datasource, owner string) (a, b *model.Balance) {
	t.Helper()
	ledger, err := ds.CreateLedger(model.Ledger{Name: "owners", OwnerID: owner})
	require.NoError(t, err)
	create := func() *model.Balance {
		created, err := ds.CreateBalance(model.Balance{Currency: "BRL", LedgerID: ledger.LedgerID})
		require.NoError(t, err)
		loaded, err := ds.GetBalanceByIDLite(created.BalanceID)
		require.NoError(t, err)
		return loaded
	}
	return create(), create()
}

// refusedByOwner makes sure it was the ownership check that refused, and not a mistake in the
// test: a write that fails for any other reason proves nothing.
func refusedByOwner(t *testing.T, err error, about ...any) {
	t.Helper()
	require.Error(t, err, about...)
	if api, ok := err.(apierror.APIError); ok {
		cause, ok := api.Details.(error)
		require.True(t, ok, about...)
		err = cause
	}
	var pqErr *pq.Error
	require.ErrorAs(t, err, &pqErr, about...)
	assert.Equal(t, "one_owner", pqErr.Constraint, about...)
}

func transfer(from, to *model.Balance) *model.Transaction {
	id := model.GenerateUUIDWithSuffix("txn")
	return &model.Transaction{TransactionID: id, Reference: "owners-" + id, Source: from.BalanceID, Destination: to.BalanceID,
		Amount: 10, AmountString: "10.00", PreciseAmount: big.NewInt(1000), Precision: 100, Currency: "BRL", Status: "APPLIED", CreatedAt: time.Now()}
}

// TestPostgresMoneyStaysInItsAccount tries every way a transaction is written. The check is
// in the database, so this is what stands when the code above it is wrong.
func TestPostgresMoneyStaysInItsAccount(t *testing.T) {
	ds := openRealTestDB(t)
	ctx := context.Background()
	owner, other := model.GenerateUUIDWithSuffix("acct"), model.GenerateUUIDWithSuffix("acct")
	a1, a2 := ownedBalances(t, ds, owner)
	b1, _ := ownedBalances(t, ds, other)
	operator, _ := ownedBalances(t, ds, "")

	ownerOf := func(table, column, id string) (got string) {
		t.Helper()
		require.NoError(t, ds.Conn.QueryRow(`SELECT owner_id FROM tract.`+table+` WHERE `+column+` = $1`, id).Scan(&got))
		return got
	}
	assert.Equal(t, owner, ownerOf("balances", "balance_id", a1.BalanceID))
	assert.Equal(t, "default", ownerOf("balances", "balance_id", operator.BalanceID))

	writes := map[string]func(txn *model.Transaction, from, to *model.Balance) error{
		"alone": func(txn *model.Transaction, _, _ *model.Balance) error {
			_, err := ds.RecordTransaction(ctx, txn)
			return err
		},
		"with its balances": func(txn *model.Transaction, from, to *model.Balance) error {
			_, err := ds.RecordTransactionWithBalances(ctx, txn, from, to)
			return err
		},
		"with an outbox": func(txn *model.Transaction, from, to *model.Balance) error {
			_, err := ds.RecordTransactionWithBalancesAndOutbox(ctx, txn, from, to, nil)
			return err
		},
		"copied in bulk": func(txn *model.Transaction, from, to *model.Balance) error {
			// The good one beside it must not go through either.
			good := transfer(a1, a2)
			_, err := ds.RecordTransactionsWithBalanceSetAndOutboxes(ctx, []*model.Transaction{good, txn}, []*model.Balance{from, to}, nil)
			var stored bool
			require.NoError(t, ds.Conn.QueryRow(`SELECT EXISTS (SELECT 1 FROM tract.transactions WHERE transaction_id = $1)`, good.TransactionID).Scan(&stored))
			assert.Equal(t, err == nil, stored)
			return err
		},
	}
	for name, write := range writes {
		for victim, target := range map[string]*model.Balance{"another account": b1, "the operator": operator} {
			for _, pair := range [][2]*model.Balance{{a1, target}, {target, a1}} {
				from, err := ds.GetBalanceByIDLite(pair[0].BalanceID)
				require.NoError(t, err)
				to, err := ds.GetBalanceByIDLite(pair[1].BalanceID)
				require.NoError(t, err)
				before := from.Version + to.Version
				from.Balance, to.Balance = big.NewInt(-1000), big.NewInt(1000)
				txn := transfer(from, to)
				refusedByOwner(t, write(txn, from, to), "%s, with %s", name, victim)

				var stored bool
				require.NoError(t, ds.Conn.QueryRow(`SELECT EXISTS (SELECT 1 FROM tract.transactions WHERE transaction_id = $1)`, txn.TransactionID).Scan(&stored))
				assert.False(t, stored, name)
				from, err = ds.GetBalanceByIDLite(pair[0].BalanceID)
				require.NoError(t, err)
				to, err = ds.GetBalanceByIDLite(pair[1].BalanceID)
				require.NoError(t, err)
				assert.Equal(t, before, from.Version+to.Version, "%s: a balance moved", name)
				assert.Zero(t, from.Balance.Sign()+to.Balance.Sign(), name)
			}
		}
		from, err := ds.GetBalanceByIDLite(a1.BalanceID)
		require.NoError(t, err)
		to, err := ds.GetBalanceByIDLite(a2.BalanceID)
		require.NoError(t, err)
		txn := transfer(from, to)
		require.NoError(t, write(txn, from, to), "%s, inside the account", name)
		assert.Equal(t, owner, ownerOf("transactions", "transaction_id", txn.TransactionID), name)
	}
}

func TestPostgresNothingChangesOwner(t *testing.T) {
	ds := openRealTestDB(t)
	owner, other := model.GenerateUUIDWithSuffix("acct"), model.GenerateUUIDWithSuffix("acct")
	mine, _ := ownedBalances(t, ds, owner)
	theirs, _ := ownedBalances(t, ds, other)
	person := func(owner string) string {
		created, err := ds.CreateIdentity(model.Identity{OwnerID: owner, FirstName: "Ana", LastName: "Lima", IdentityType: "individual"})
		require.NoError(t, err)
		return created.IdentityID
	}
	ana, bia := person(owner), person(other)

	require.NoError(t, ds.UpdateBalanceIdentity(mine.BalanceID, ana))
	refusedByOwner(t, ds.UpdateBalanceIdentity(mine.BalanceID, bia), "a balance of one account was given to a person of another")
	_, err := ds.CreateBalance(model.Balance{Currency: "BRL", LedgerID: mine.LedgerID, IdentityID: bia})
	refusedByOwner(t, err)

	for name, change := range map[string]struct {
		query string
		args  []any
	}{
		"a ledger":             {`UPDATE tract.ledgers SET owner_id = $2 WHERE ledger_id = $1`, []any{mine.LedgerID, other}},
		"a balance":            {`UPDATE tract.balances SET owner_id = $2 WHERE balance_id = $1`, []any{mine.BalanceID, other}},
		"a balance, by ledger": {`UPDATE tract.balances SET ledger_id = $2 WHERE balance_id = $1`, []any{mine.BalanceID, theirs.LedgerID}},
		"a person":             {`UPDATE tract.identity SET owner_id = $2 WHERE identity_id = $1`, []any{ana, other}},
	} {
		_, err := ds.Conn.Exec(change.query, change.args...)
		refusedByOwner(t, err, name)
	}
	_, err = ds.CreateLedger(model.Ledger{Name: "x", OwnerID: "ana@finance"})
	assert.Error(t, err, "an owner that is not an account")

	account := model.Account{Name: "x", Number: model.GenerateUUIDWithSuffix("n"), BankName: "b", Currency: "BRL",
		LedgerID: mine.LedgerID, BalanceID: theirs.BalanceID, IdentityID: ana}
	_, err = ds.CreateAccount(account)
	refusedByOwner(t, err)
	account.BalanceID, account.Number = mine.BalanceID, model.GenerateUUIDWithSuffix("n")
	_, err = ds.CreateAccount(account)
	assert.NoError(t, err)
}
