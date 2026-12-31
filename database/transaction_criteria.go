package database

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/lib/pq"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// GetTransactionLabels reads what a person recognises several transactions by: the
// reference, the description and the date. Only those fields and the id are filled, and
// ids that do not exist are left out.
func (d Datasource) GetTransactionLabels(ctx context.Context, owner string, ids []string) ([]*model.Transaction, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := d.Conn.QueryContext(ctx, `
		SELECT transaction_id, COALESCE(reference, ''), COALESCE(description, ''), COALESCE(effective_date, created_at)
		FROM tract.transactions
		WHERE transaction_id = ANY($1) AND owner_id = $2
	`, pq.Array(ids), owner)
	if err != nil {
		return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to retrieve transactions", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*model.Transaction, 0, len(ids))
	for rows.Next() {
		txn := &model.Transaction{}
		if err := rows.Scan(&txn.TransactionID, &txn.Reference, &txn.Description, &txn.CreatedAt); err != nil {
			return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to scan transaction", err)
		}
		out = append(out, txn)
	}
	if err := rows.Err(); err != nil {
		return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to retrieve transactions", err)
	}
	return out, nil
}

func (d Datasource) GetTransactionsByCriteria(ctx context.Context, minAmount, maxAmount *float64, currency *string, minDate, maxDate *time.Time, limit int, offset int64) ([]*model.Transaction, error) {
	ctx, span := otel.Tracer("transaction.database").Start(ctx, "GetTransactionsByCriteria")
	defer span.End()

	query := `
		SELECT transaction_id, parent_transaction, source, reference, amount, precise_amount, precision, 
			   currency, destination, description, status, created_at, meta_data, scheduled_for, hash, effective_date
		FROM tract.transactions
		WHERE owner_id = 'default'
	`
	var args []interface{}
	argCount := 1

	if minAmount != nil && maxAmount != nil {
		query += fmt.Sprintf(" AND amount >= $%d AND amount <= $%d", argCount, argCount+1)
		args = append(args, *minAmount, *maxAmount)
		argCount += 2
	} else if minAmount != nil {
		query += fmt.Sprintf(" AND amount >= $%d", argCount)
		args = append(args, *minAmount)
		argCount++
	} else if maxAmount != nil {
		query += fmt.Sprintf(" AND amount <= $%d", argCount)
		args = append(args, *maxAmount)
		argCount++
	}

	if currency != nil && *currency != "" {
		query += fmt.Sprintf(" AND currency = $%d", argCount)
		args = append(args, *currency)
		argCount++
	}

	if minDate != nil {
		query += fmt.Sprintf(" AND created_at >= $%d", argCount)
		args = append(args, *minDate)
		argCount++
	}

	if maxDate != nil {
		query += fmt.Sprintf(" AND created_at <= $%d", argCount)
		args = append(args, *maxDate)
		argCount++
	}

	query += fmt.Sprintf(" ORDER BY created_at ASC LIMIT $%d OFFSET $%d", argCount, argCount+1)
	args = append(args, limit, offset)

	rows, err := d.Conn.QueryContext(ctx, query, args...)
	if err != nil {
		span.RecordError(err)
		return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to retrieve transactions by criteria", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logrus.Errorf("Error closing rows: %v", err)
		}
	}()

	transactions := []*model.Transaction{}
	for rows.Next() {
		transaction := &model.Transaction{}
		var metaDataJSON []byte
		var preciseAmountStr string
		err = rows.Scan(
			&transaction.TransactionID,
			&transaction.ParentTransaction,
			&transaction.Source,
			&transaction.Reference,
			&transaction.Amount,
			&preciseAmountStr,
			&transaction.Precision,
			&transaction.Currency,
			&transaction.Destination,
			&transaction.Description,
			&transaction.Status,
			&transaction.CreatedAt,
			&metaDataJSON,
			&transaction.ScheduledFor,
			&transaction.Hash,
			&transaction.EffectiveDate,
		)
		if err != nil {
			span.RecordError(err)
			return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to scan transaction data", err)
		}

		if err := json.Unmarshal(metaDataJSON, &transaction.MetaData); err != nil {
			span.RecordError(err)
			return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Failed to unmarshal metadata", err)
		}

		transaction.PreciseAmount, err = parseBigInt(preciseAmountStr)
		if err != nil {
			span.RecordError(err)
			return nil, fmt.Errorf("failed to parse precise_amount: %w", err)
		}
		transactions = append(transactions, transaction)
	}

	if err = rows.Err(); err != nil {
		span.RecordError(err)
		return nil, apierror.NewAPIError(apierror.ErrInternalServer, "Error occurred while iterating over transactions", err)
	}

	span.AddEvent("Transactions by criteria retrieved", trace.WithAttributes(
		attribute.Int("transaction.count", len(transactions)),
	))
	return transactions, nil
}
