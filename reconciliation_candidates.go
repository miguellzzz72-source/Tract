package tract

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// candidatePageSize is the read size while draining the ledger side.
const candidatePageSize = 1000

// ReconciliationCandidates returns the ledger transactions a reconciliation pass
// may pair with, with every amount expressed in minor units at targetPrecision.
//
// precise_amount is minor units at the transaction's own precision, which may not be the
// source's: a transaction kept in thousandths is not in the unit of a statement in cents.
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
			// One that is waiting has another row once it is done, and one that was refused
			// moved nothing. The bank knows of neither.
			if txn.Status != StatusApplied {
				continue
			}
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
func (s *Tract) ReconciliationLedgerEntries(ctx context.Context, owner string, ids []string) ([]*reconciliation.LedgerEntry, error) {
	txns, err := s.datasource.GetTransactionLabels(ctx, owner, ids)
	if err != nil {
		return nil, fmt.Errorf("load ledger transactions: %w", err)
	}
	out := make([]*reconciliation.LedgerEntry, 0, len(txns))
	for _, txn := range txns {
		out = append(out, &reconciliation.LedgerEntry{ID: txn.TransactionID, Reference: plainReference(owner, txn.Reference, ""),
			Description: txn.Description, OccurredAt: txn.CreatedAt})
	}
	return out, nil
}

// maxMovements is one more than a reconciliation pass takes, so that a pass that has too many
// says so and does not compare a part.
const maxMovements = 200_001

// ReconciliationMovements returns what entered (positive) and left (negative) one balance of
// an account, as the statement of that balance would have it.
func (s *Tract) ReconciliationMovements(ctx context.Context, owner, balanceID, currency string, targetPrecision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	txns, err := s.datasource.MovementsOfBalance(ctx, owner, balanceID, currency, from, to, maxMovements)
	if err != nil {
		return nil, fmt.Errorf("load the movements of a balance: %w", err)
	}
	out := make([]*reconciliation.Candidate, 0, len(txns))
	for _, txn := range txns {
		minor, ok := transactionMinor(txn.PreciseAmount, txn.Precision, targetPrecision)
		if !ok {
			continue
		}
		if txn.Source == balanceID {
			minor.Neg(minor)
		}
		first, _ := txn.MetaData["parent_reference"].(string)
		out = append(out, &reconciliation.Candidate{ID: txn.TransactionID, Amount: minor, Currency: txn.Currency,
			OccurredAt: txn.GetEffectiveDate(), Reference: plainReference(owner, txn.Reference, first), Description: txn.Description})
	}
	return out, nil
}

// plainReference is the reference somebody gave, without the account's name. What the server
// made to settle or refund another transaction goes by the reference of that one, which is
// what a statement may have.
func plainReference(owner, reference, parent string) string {
	if parent != "" && (model.IsGeneratedReference(reference) || strings.HasSuffix(reference, "_q")) {
		reference = strings.TrimSuffix(parent, "_q")
	}
	return strings.TrimPrefix(reference, owner+":")
}

// transactionMinor converts a stored amount, which is minor units at the transaction's own
// precision, into minor units at targetPrecision. It refuses to round.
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
	return reconciliation.NormalizeMinor(precise, int(own), targetPrecision)
}
