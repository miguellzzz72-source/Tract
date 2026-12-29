package tract

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// candidatePageSize is the read size while draining the ledger side.
const candidatePageSize = 1000

// ReconciliationCandidates returns the ledger transactions a reconciliation pass
// may pair with, with every amount expressed in minor units at targetPrecision.
//
// The conversion is the reason this function exists. Tract stores
// precise_amount as amount × precision, while an external record's amount is
// minor units at the source's precision. The two are not the same scale, and
// comparing them directly is a silent factor-of-a-hundred error: a 100.00
// statement line would never match its own 100.00 ledger entry, and would
// happily match a 1.00 one instead.
//
// A transaction whose amount cannot be represented exactly at the target
// precision is skipped rather than rounded: the matcher's job is to compare
// money, and inventing a digit would defeat it.
func (s *Tract) ReconciliationCandidates(ctx context.Context, currency string, targetPrecision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	return s.ReconciliationCandidatesForLedger(ctx, reconciliation.DefaultLedgerID, currency, targetPrecision, from, to)
}

// ReconciliationCandidatesForLedger returns only transactions whose source or
// destination balance belongs to ledgerID. A transaction touches two balances;
// either side is enough because a transfer inside a ledger has both there, and
// an outbound one has the source there. A row whose balances cannot be resolved
// is skipped rather than stamped with a guessed ledger.
func (s *Tract) ReconciliationCandidatesForLedger(ctx context.Context, ledgerID, currency string, targetPrecision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	var (
		out []*reconciliation.Candidate
		cur *string
	)
	if currency != "" {
		cur = &currency
	}
	wanted := strings.ToUpper(strings.TrimSpace(ledgerID))
	if wanted == "" {
		wanted = reconciliation.DefaultLedgerID
	}

	for offset := int64(0); ; offset += candidatePageSize {
		txns, err := s.datasource.GetTransactionsByCriteria(ctx, nil, nil, cur, &from, &to, candidatePageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("load ledger transactions: %w", err)
		}

		// One batch lookup per page, not one per transaction: a page is at most
		// candidatePageSize rows, and the same balances recur across pages.
		ids := make([]string, 0, len(txns)*2)
		for _, txn := range txns {
			if txn.Source != "" {
				ids = append(ids, txn.Source)
			}
			if txn.Destination != "" {
				ids = append(ids, txn.Destination)
			}
		}
		balances, err := s.datasource.GetBalancesByIDsLite(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("load candidate ledgers: %w", err)
		}
		ledgerOf := func(balanceID string) string {
			if b := balances[balanceID]; b != nil {
				return strings.ToUpper(strings.TrimSpace(b.LedgerID))
			}
			return ""
		}

		for _, txn := range txns {
			minor, ok := transactionMinor(txn.PreciseAmount, txn.Precision, targetPrecision)
			if !ok {
				continue
			}
			txnLedger := ledgerOf(txn.Source)
			if txnLedger == "" {
				txnLedger = ledgerOf(txn.Destination)
			}
			if txnLedger != wanted {
				continue
			}
			out = append(out, &reconciliation.Candidate{
				ID:          txn.TransactionID,
				Amount:      minor,
				Currency:    txn.Currency,
				LedgerID:    txnLedger,
				OccurredAt:  txn.CreatedAt,
				Reference:   txn.Reference,
				Description: txn.Description,
			})
		}

		if len(txns) < candidatePageSize {
			break
		}
	}

	return out, nil
}

// ReconciliationLedgerEntries names the ledger transactions a pair or a finding points at.
func (s *Tract) ReconciliationLedgerEntries(ctx context.Context, ids []string) ([]*reconciliation.LedgerEntry, error) {
	txns, err := s.datasource.GetTransactionLabels(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("load ledger transactions: %w", err)
	}
	out := make([]*reconciliation.LedgerEntry, 0, len(txns))
	for _, txn := range txns {
		out = append(out, &reconciliation.LedgerEntry{ID: txn.TransactionID, Reference: txn.Reference,
			Description: txn.Description, OccurredAt: txn.CreatedAt})
	}
	return out, nil
}

// transactionMinor converts a stored transaction amount into minor units at
// targetPrecision.
//
// Two steps, because Tract's representation carries the precision twice:
// precise_amount is the amount scaled by its own precision, so dividing by that
// precision gives the amount in minor units, which is then rescaled to the
// target.
func transactionMinor(precise *big.Int, precision float64, targetPrecision int) (*big.Int, bool) {
	if precise == nil {
		return nil, false
	}
	if targetPrecision <= 0 {
		targetPrecision = 100
	}

	own := int64(math.Round(precision))
	if own <= 0 {
		own = 1
	}
	if own > math.MaxInt32 {
		return nil, false
	}

	// amount (minor units at `own`) = precise_amount / own
	minor, remainder := new(big.Int).QuoRem(precise, big.NewInt(own), new(big.Int))
	if remainder.Sign() != 0 {
		// The stored amount is finer than its own declared precision. Refusing
		// it is better than truncating a digit the ledger actually holds.
		return nil, false
	}

	return reconciliation.NormalizeMinor(minor, int(own), targetPrecision)
}
