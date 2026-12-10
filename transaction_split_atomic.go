package tract

import (
	"context"
	"fmt"
	"math/big"
	"slices"

	"github.com/miguellzzz72-source/tract/model"
)

// RecordAtomicWorkflowSplit applies every leg of an immediate outgoing split
// in one database transaction. Unlike QueueTransaction's synchronous split
// path, it returns the actual posted legs, which the workflow can compensate.
func (l *Tract) RecordAtomicWorkflowSplit(ctx context.Context, transaction *model.Transaction) (legs []*model.Transaction, replayed bool, err error) {
	if transaction == nil || transaction.Source == "" || transaction.Reference == "" ||
		len(transaction.Destinations) == 0 || transaction.Destination != "" || len(transaction.Sources) != 0 ||
		!transaction.SkipQueue || transaction.Inflight || !transaction.ScheduledFor.IsZero() {
		return nil, false, fmt.Errorf("workflow split needs an immediate source, reference and destination list")
	}
	parent := cloneTransaction(transaction)
	parent.Destinations = slices.Clone(transaction.Destinations)
	setTransactionMetadata(parent)
	if err := parent.ValidateAmount(); err != nil {
		return nil, false, err
	}
	parent.Status = StatusApplied
	legs, err = parent.SplitTransactionPrecise(ctx)
	if err != nil {
		return nil, false, err
	}

	// Indicators can resolve to the same balance even though their source
	// names differ. Refuse a collapsed leg rather than redistributing funds.
	if len(legs) != len(parent.Destinations) {
		return nil, false, fmt.Errorf("workflow split destinations must resolve to distinct balances")
	}
	total := new(big.Int)
	for i, leg := range legs {
		if leg.Source == leg.Destination || leg.PreciseAmount.Sign() <= 0 {
			return nil, false, fmt.Errorf("workflow split legs need positive amounts and distinct source and destination balances")
		}
		total.Add(total, leg.PreciseAmount)
		// User-defined DSL node IDs cannot contain colons. A leg must not
		// share a reference with another node, even one named <split>-1.
		leg.Reference = fmt.Sprintf("%s:split:%d", parent.Reference, i+1)
		leg.Hash = leg.HashTxn()
	}
	if total.Cmp(parent.PreciseAmount) != 0 {
		return nil, false, fmt.Errorf("workflow split legs do not add up to the original amount")
	}

	// Reuse the ledger's atomic balance-set write, including its locks,
	// uniqueness constraints, hooks and outbox handling.
	if err := l.persistQueuedTransactionBatch(ctx, legs); err != nil {
		if !IsDuplicateReferenceError(err) {
			return nil, false, err
		}
		posted, err := l.replayWorkflowSplit(ctx, legs)
		return posted, err == nil, err
	}
	return legs, false, nil
}

func (l *Tract) replayWorkflowSplit(ctx context.Context, expected []*model.Transaction) ([]*model.Transaction, error) {
	posted := make([]*model.Transaction, 0, len(expected))
	for _, leg := range expected {
		found, err := l.GetTransactionByRef(ctx, leg.Reference)
		if err != nil {
			return nil, fmt.Errorf("look up applied workflow split leg %q: %w", leg.Reference, err)
		}
		if found.Status != StatusApplied || found.ParentTransaction == "" ||
			(len(posted) > 0 && found.ParentTransaction != posted[0].ParentTransaction) ||
			found.Source != leg.Source || found.Destination != leg.Destination || found.Currency != leg.Currency ||
			found.PreciseAmount == nil || found.PreciseAmount.Cmp(leg.PreciseAmount) != 0 {
			return nil, fmt.Errorf("existing transaction does not match workflow split leg %q", leg.Reference)
		}
		posted = append(posted, &found)
	}
	return posted, nil
}
