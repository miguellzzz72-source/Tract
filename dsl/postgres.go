package dsl

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// PostgresLedger reads account facts from one consistent PostgreSQL snapshot.
// It neither creates balances nor locks funds for later execution.
type PostgresLedger struct {
	tx *sql.Tx
}

// NewPostgresLedger opens a read-only snapshot. Close releases it; the caller
// owns db and should supply a context that bounds the duration of the check.
func NewPostgresLedger(ctx context.Context, db *sql.DB) (*PostgresLedger, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	return &PostgresLedger{tx: tx}, nil
}

// Close ends the snapshot without committing anything.
func (p *PostgresLedger) Close() error { return p.tx.Rollback() }

var errAccountPrecision = errors.New("account precision is uncertain")

const selectBalanceFacts = `
	SELECT balance_id, currency, (balance - inflight_debit_balance)::text,
	       (balance = 0 AND debit_balance = 0 AND credit_balance = 0 AND inflight_balance = 0
	        AND inflight_debit_balance = 0 AND inflight_credit_balance = 0)
	FROM tract.balances`

// Account finds only the operator's balances, because workflows are the operator's.
// It resolves references the same way as ledger.transfer: a bln_ ID is
// literal, any other reference is an indicator scoped by the workflow currency.
func (p *PostgresLedger) Account(ctx context.Context, reference, currency string) (AccountFacts, bool, error) {
	var row *sql.Row
	if strings.HasPrefix(reference, "bln_") {
		row = p.tx.QueryRowContext(ctx, selectBalanceFacts+` WHERE owner_id = 'default' AND balance_id = $1`, reference)
	} else {
		row = p.tx.QueryRowContext(ctx, selectBalanceFacts+` WHERE owner_id = 'default' AND indicator = $1 AND currency = $2`, reference, currency)
	}
	var facts AccountFacts
	var available string
	var empty bool
	if err := row.Scan(&facts.ID, &facts.Currency, &available, &empty); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AccountFacts{}, false, nil
		}
		return AccountFacts{}, false, fmt.Errorf("read balance: %w", err)
	}
	if facts.Currency != currency {
		// The compiler can reject this reference without interpreting its funds.
		return facts, true, nil
	}
	var ok bool
	if facts.AvailableMinor, ok = new(big.Int).SetString(available, 10); !ok {
		return AccountFacts{}, false, errors.New("available balance is not an integer number of minor units")
	}
	precision, err := p.precision(ctx, facts.ID, facts.Currency, empty)
	if err != nil {
		return AccountFacts{}, false, err
	}
	facts.Precision = precision
	// Tract has no account-level overdraft flag; the transfer declares it.
	return facts, true, nil
}

func (p *PostgresLedger) precision(ctx context.Context, id, currency string, empty bool) (int, error) {
	// Pending and rejected entries have not moved or reserved funds. Include
	// reversals and holds: both can carry a scale that matters to this balance.
	var count, invalid, min, max int64
	err := p.tx.QueryRowContext(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE currency IS DISTINCT FROM $2 OR precision IS NULL OR precise_amount IS NULL),
		       COALESCE(MIN(precision), 0), COALESCE(MAX(precision), 0)
		FROM tract.transactions
		WHERE (source = $1 OR destination = $1) AND status IN ('APPLIED', 'INFLIGHT', 'VOID')
	`, id, currency).Scan(&count, &invalid, &min, &max)
	if err != nil {
		return 0, fmt.Errorf("read posting history: %w", err)
	}
	if count == 0 {
		if empty {
			return 0, nil
		}
		return 0, fmt.Errorf("%w: balance has no posting history", errAccountPrecision)
	}
	if invalid != 0 || min <= 0 || min != max || min > maxRuntimeMinor || int64(int(min)) != min {
		return 0, fmt.Errorf("%w: postings do not establish a single valid precision in %s", errAccountPrecision, currency)
	}
	return int(min), nil
}
