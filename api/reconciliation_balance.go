package api

// A source may be compared with one balance of the caller's own ledger. Whoever records their
// sales in Tract then has nothing else to send.

import (
	"context"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// BalanceCandidates reads the balances of one account, and of no other: the owner goes in
// every query, whatever balance a source names.
type BalanceCandidates struct {
	Ledger *tract.Tract
	Owner  string
}

// CandidatesForBalance implements reconciliation.BalanceCandidateSource.
func (b BalanceCandidates) CandidatesForBalance(ctx context.Context, balanceID, currency string, precision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	return b.Ledger.ReconciliationMovements(ctx, b.Owner, balanceID, currency, precision, from, to)
}

// LedgerEntries implements reconciliation.LedgerEntrySource.
func (b BalanceCandidates) LedgerEntries(ctx context.Context, ids []string) ([]*reconciliation.LedgerEntry, error) {
	entries, err := b.Ledger.ReconciliationLedgerEntries(ctx, b.Owner, ids)
	for _, e := range entries {
		e.OccurredAt = reconciliation.DayAtTheBank(e.OccurredAt)
	}
	return entries, err
}

// ownBalance finds the balance that a source is compared with, by its id or by its name, and
// answers with its id. It has answered the request when ok is false. Empty is no balance.
func (a Api) ownBalance(c *gin.Context, named, currency string) (id string, ok bool) {
	named = strings.TrimSpace(named)
	if named == "" {
		return "", true
	}
	if a.tract == nil {
		respondCode(c, apierror.ErrReconUnavailable, "this server has no ledger to compare with", nil)
		return "", false
	}
	ctx, owner := c.Request.Context(), a.accountOwner(c)
	var balance *model.Balance
	var err error
	if strings.HasPrefix(named, "@") {
		if model.IndicatorOwner(named) == "" {
			balance, err = a.tract.GetBalanceByIndicator(ctx, model.OwnIndicator(owner, named), currency)
		}
	} else if a.mustOwn(c, model.OwnedBalance, named) {
		balance, err = a.tract.GetBalanceByID(ctx, named, nil, false)
	} else {
		return "", false
	}
	if err != nil || balance == nil {
		respondCode(c, apierror.ErrBalNotFound, "Balance not found", nil)
		return "", false
	}
	if !strings.EqualFold(balance.Currency, currency) {
		respondCode(c, apierror.ErrGenValidation, "config.balance_id is in "+balance.Currency+" and the source is in "+currency, nil)
		return "", false
	}
	return balance.BalanceID, true
}
