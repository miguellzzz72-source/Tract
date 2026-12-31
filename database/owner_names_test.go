package database

import (
	"context"
	"testing"

	"github.com/miguellzzz72-source/tract/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresNamesSayWhoseItIs: the server reads whose a balance is from the id of its ledger,
// so the database does not take an id that says otherwise.
func TestPostgresNamesSayWhoseItIs(t *testing.T) {
	ds := openRealTestDB(t)
	ctx := context.Background()
	owner, other := model.GenerateUUIDWithSuffix("acct"), model.GenerateUUIDWithSuffix("acct")
	mine, _ := ownedBalances(t, ds, owner)
	operators, _ := ownedBalances(t, ds, "")
	assert.Equal(t, owner, model.LedgerOwner(mine.LedgerID))
	assert.Empty(t, model.LedgerOwner(operators.LedgerID))

	for id, holder := range map[string]string{"ldg_" + other + "_x": owner, "ldg_" + owner + "_x": "default", "ldg_sem_dono": owner} {
		_, err := ds.Conn.Exec(`INSERT INTO tract.ledgers (ledger_id, name, owner_id, meta_data) VALUES ($1, 'x', $2, '{}')`, id, holder)
		assert.ErrorContains(t, err, "ledgers_id_names_owner", id)
	}
	require.NoError(t, ds.EnsureGeneralLedger(ctx, owner))
	require.NoError(t, ds.EnsureGeneralLedger(ctx, owner), "it is there already")
	holder, err := ds.OwnerOf(ctx, model.OwnedLedger, model.GeneralLedgerOf(owner))
	require.NoError(t, err)
	assert.Equal(t, owner, holder)

	owners, err := ds.OwnersOfBalances(ctx, []string{mine.BalanceID, operators.BalanceID, "bln_x"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{mine.BalanceID: owner, operators.BalanceID: model.DefaultOwner}, owners)
}
