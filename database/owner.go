package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/filter"
	"github.com/miguellzzz72-source/tract/model"
)

var ownerQueries = map[model.Owned]struct{ of, count string }{
	model.OwnedLedger: {
		of:    `SELECT owner_id FROM tract.ledgers WHERE ledger_id = $1`,
		count: `SELECT count(*) FROM tract.ledgers WHERE owner_id = $1`,
	},
	model.OwnedBalance: {
		of:    `SELECT owner_id FROM tract.balances WHERE balance_id = $1`,
		count: `SELECT count(*) FROM tract.balances WHERE owner_id = $1`,
	},
	model.OwnedIdentity: {
		of:    `SELECT owner_id FROM tract.identity WHERE identity_id = $1`,
		count: `SELECT count(*) FROM tract.identity WHERE owner_id = $1`,
	},
	model.OwnedTransaction: {
		of:    `SELECT owner_id FROM tract.transactions WHERE transaction_id = $1`,
		count: `SELECT count(*) FROM tract.transactions WHERE owner_id = $1`,
	},
}

// OwnerOf says which account a record belongs to. The answer stays true, because an owner
// never changes, so it may be checked before the work it allows.
func (d Datasource) OwnerOf(ctx context.Context, kind model.Owned, id string) (string, error) {
	query, ok := ownerQueries[kind]
	if !ok {
		return "", apierror.NewAPIError(apierror.ErrInternalServer, fmt.Sprintf("unknown kind %q", kind), nil)
	}
	var owner string
	err := d.Conn.QueryRowContext(ctx, query.of, id).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", apierror.NewAPIError(apierror.ErrNotFound, fmt.Sprintf("%s not found", kind), err)
	}
	if err != nil {
		return "", apierror.NewAPIError(apierror.ErrInternalServer, "Failed to read the owner", err)
	}
	return owner, nil
}

// OwnersOfBalances says which account each balance belongs to. Ids that do not exist are left
// out.
func (d Datasource) OwnersOfBalances(ctx context.Context, ids []string) (map[string]string, error) {
	rows, err := d.Conn.QueryContext(ctx, `SELECT balance_id, owner_id FROM tract.balances WHERE balance_id = ANY($1)`, pq.Array(ids))
	if err != nil {
		return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to read the owners", err)
	}
	defer func() { _ = rows.Close() }()
	owners := make(map[string]string, len(ids))
	for rows.Next() {
		var id, owner string
		if err := rows.Scan(&id, &owner); err != nil {
			return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to read the owners", err)
		}
		owners[id] = owner
	}
	if err := rows.Err(); err != nil {
		return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to read the owners", err)
	}
	return owners, nil
}

// EnsureGeneralLedger makes sure that an account has the ledger where its indicators live.
func (d Datasource) EnsureGeneralLedger(ctx context.Context, owner string) error {
	_, err := d.Conn.ExecContext(ctx, `
		INSERT INTO tract.ledgers (ledger_id, name, owner_id, meta_data) VALUES ($1, 'General Ledger', $2, '{}')
		ON CONFLICT (ledger_id) DO NOTHING
	`, model.GeneralLedgerOf(owner), owner)
	if err != nil {
		return apierror.NewAPIError(apierror.ErrInternalServer, "Failed to create the general ledger", err)
	}
	return nil
}

// CountOwned says how many records of a kind an account has.
func (d Datasource) CountOwned(ctx context.Context, kind model.Owned, owner string) (int64, error) {
	query, ok := ownerQueries[kind]
	if !ok {
		return 0, apierror.NewAPIError(apierror.ErrInternalServer, fmt.Sprintf("unknown kind %q", kind), nil)
	}
	var n int64
	if err := d.Conn.QueryRowContext(ctx, query.count, owner).Scan(&n); err != nil {
		return 0, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to count", err)
	}
	return n, nil
}

// whereOwned is the condition of every filtered list: one account's records, and among them
// the ones the filters ask for. The filters go in parentheses, because an "or" between them
// would otherwise reach past the owner. No owner is the operator, never everybody.
func whereOwned(result *filter.BuildResult, filters *filter.QueryFilterSet, owner string) (where string, args []any, next int) {
	if owner == "" {
		owner = model.DefaultOwner
	}
	args = append(append(args, result.Args...), owner)
	where = fmt.Sprintf(" WHERE owner_id = $%d", result.NextArgPos)
	if len(result.Conditions) > 0 {
		operator := filter.LogicalAnd
		if filters != nil {
			operator = filters.LogicalOperator
		}
		where += " AND (" + filter.BuildConditionExpression(result.Conditions, operator) + ")"
	}
	return where, args, result.NextArgPos + 1
}
