package database

import (
	"context"
	"time"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
)

// MovementsOfBalance lists what entered and left a balance in a period: only what is done, so
// neither a reservation nor a transaction that is waiting, was refused or was given up. The
// date is the one the money moved on, which may be earlier than when it was recorded. Each
// comes with the reference of the transaction it settles or refunds, when there is one, in
// meta_data["parent_reference"].
func (d Datasource) MovementsOfBalance(ctx context.Context, owner, balanceID, currency string, from, to time.Time, limit int) ([]*model.Transaction, error) {
	if owner == "" {
		owner = model.DefaultOwner
	}
	rows, err := d.Conn.QueryContext(ctx, `
		SELECT t.transaction_id, t.source, t.destination, COALESCE(t.reference, ''), COALESCE(t.description, ''), t.currency,
		       COALESCE(t.precise_amount::text, '0'), t.precision, COALESCE(t.effective_date, t.created_at) AS moved_at, COALESCE(p.reference, '')
		FROM tract.transactions t
		LEFT JOIN tract.transactions p ON p.transaction_id = t.parent_transaction AND p.owner_id = t.owner_id
		WHERE t.owner_id = $1 AND (t.source = $2 OR t.destination = $2) AND t.source <> t.destination
		  AND t.status = 'APPLIED' AND t.currency = $3
		  AND COALESCE(t.effective_date, t.created_at) BETWEEN $4 AND $5
		ORDER BY moved_at, t.transaction_id
		LIMIT $6`, owner, balanceID, currency, from.UTC(), to.UTC(), limit)
	if err != nil {
		return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to retrieve the movements of a balance", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*model.Transaction
	for rows.Next() {
		var (
			t              model.Transaction
			precise, first string
			movedAt        time.Time
		)
		if err := rows.Scan(&t.TransactionID, &t.Source, &t.Destination, &t.Reference, &t.Description, &t.Currency, &precise, &t.Precision, &movedAt, &first); err != nil {
			return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to scan a movement", err)
		}
		if t.PreciseAmount, err = parseBigInt(precise); err != nil {
			return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to read the amount of a movement", err)
		}
		t.EffectiveDate = &movedAt
		if first != "" {
			t.MetaData = map[string]interface{}{"parent_reference": first}
		}
		out = append(out, &t)
	}
	if err := rows.Err(); err != nil {
		return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to retrieve the movements of a balance", err)
	}
	return out, nil
}
