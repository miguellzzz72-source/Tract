package tract

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/webhooks"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/sirupsen/logrus"
)

// Announcer tells the systems of an account what happened in it; see internal/webhooks.
type Announcer interface {
	// Wanted says whether anybody in the account asked to hear about an event.
	Wanted(ctx context.Context, owner, event string) bool
	Announce(ctx context.Context, owner, event string, data any)
}

// AnnounceTo makes the ledger tell each account about its own transactions. Without it nobody
// but the operator hears anything.
func (l *Tract) AnnounceTo(a Announcer) { l.announcer = a }

// transactionNews is what a system needs to know which transaction it was. The rest is at
// GET /transactions/{id}.
type transactionNews struct {
	ID        string `json:"transaction_id"`
	Parent    string `json:"parent_transaction,omitempty"`
	Reference string `json:"reference"`
	Amount    string `json:"amount"`
	Currency  string `json:"currency"`
	// The ids of the balances, and the names the account gave them, if any.
	Source          string         `json:"source"`
	SourceName      string         `json:"source_name,omitempty"`
	Destination     string         `json:"destination"`
	DestinationName string         `json:"destination_name,omitempty"`
	Status          string         `json:"status"`
	Description     string         `json:"description,omitempty"`
	Reason          string         `json:"reason,omitempty"`
	MetaData        map[string]any `json:"meta_data,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
}

var transactionEvents = map[string]string{
	StatusApplied: webhooks.TransactionApplied, StatusInflight: webhooks.TransactionInflight,
	StatusVoid: webhooks.TransactionVoid, StatusRejected: webhooks.TransactionRejected,
}

// accountOf says whose a transaction is, from what is at hand when that is enough.
func (l *Tract) accountOf(ctx context.Context, txn *model.Transaction, balances ...*model.Balance) (string, error) {
	for _, owner := range []string{model.ReferenceOwner(txn.Reference), model.IndicatorOwner(txn.Source), model.IndicatorOwner(txn.Destination)} {
		if owner != "" {
			return owner, nil
		}
	}
	for _, b := range balances {
		if b != nil {
			if owner := model.LedgerOwner(b.LedgerID); owner != "" {
				return owner, nil
			}
			return model.DefaultOwner, nil
		}
	}
	if id := balanceNamed(txn); id != "" {
		return l.datasource.OwnerOf(ctx, model.OwnedBalance, id)
	}
	return model.DefaultOwner, nil
}

// announceTransaction tells whoever owns a transaction what became of it.
func (l *Tract) announceTransaction(ctx context.Context, txn *model.Transaction, balances ...*model.Balance) {
	event, known := transactionEvents[txn.Status]
	if l.announcer == nil || !known {
		return
	}
	owner, err := l.accountOf(ctx, txn, balances...)
	if err != nil {
		logrus.WithError(err).WithField("transaction_id", txn.TransactionID).Error("could not tell whose a transaction is; its account was not told")
		return
	}
	if !l.announcer.Wanted(ctx, owner, event) {
		return
	}
	news := transactionNews{ID: txn.TransactionID, Parent: txn.ParentTransaction, Reference: txn.Reference, Amount: txn.AmountString,
		Currency: txn.Currency, Source: txn.Source, Destination: txn.Destination, Status: txn.Status, Description: txn.Description,
		CreatedAt: txn.CreatedAt, MetaData: map[string]any{}}
	for _, b := range balances {
		switch {
		case b == nil:
		case b.BalanceID == txn.Source:
			news.SourceName = b.Indicator
		case b.BalanceID == txn.Destination:
			news.DestinationName = b.Indicator
		}
	}
	for name, value := range txn.MetaData {
		switch name {
		case "QUEUED_PARENT_TRANSACTION", "sequence":
		case "tract_rejection_reason":
			reason, _ := value.(string)
			news.Reason = apierror.PublicMessage(reason)
		default:
			news.MetaData[name] = value
		}
	}
	l.announcer.Announce(ctx, owner, event, news)
}

// batchOwner is whose a batch is. The API puts the account's name on every reference in it, and
// takes no batch that mixes accounts.
func batchOwner(transactions []*model.Transaction) string {
	for _, txn := range transactions {
		if owner := model.ReferenceOwner(txn.Reference); owner != "" {
			return owner
		}
	}
	return model.DefaultOwner
}

// reportBatch says that a batch ended: the operator's to the operator's webhook, and an
// account's to the account.
func (l *Tract) reportBatch(ctx context.Context, owner, batchID, status, errorMsg string, count int) error {
	if !model.IsAccountOwner(owner) {
		if err := l.SendWebhook(bulkTransactionWebhook(batchID, status, errorMsg, count)); err != nil {
			return err
		}
	}
	if l.announcer == nil {
		return nil
	}
	event, data := webhooks.BatchCompleted, map[string]any{"batch_id": batchID, "status": status, "transaction_count": count}
	if status == "failed" {
		event, data = webhooks.BatchFailed, map[string]any{"batch_id": batchID, "status": status, "reason": apierror.PublicMessage(errorMsg)}
	}
	l.announcer.Announce(ctx, owner, event, data)
	return nil
}

// ErrAccountBatchRunning is the answer to an account that starts a batch in the background
// while another of its own is still going. The places are few, and everybody's.
var ErrAccountBatchRunning = errors.New("another batch of this account is still being processed in the background; wait for it to end")

// accountBatches are the accounts with a batch in the background of this process.
var accountBatches sync.Map

// startAccountBatch takes the account's one place, and returns what gives it back.
func startAccountBatch(owner string) (release func(), err error) {
	if !model.IsAccountOwner(owner) {
		return func() {}, nil
	}
	if _, running := accountBatches.LoadOrStore(owner, true); running {
		return nil, ErrAccountBatchRunning
	}
	return func() { accountBatches.Delete(owner) }, nil
}
