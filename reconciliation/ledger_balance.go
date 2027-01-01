package reconciliation

import (
	"context"
	"fmt"
	"time"
)

// brazilBehindUTC is where the days of a Brazilian statement are. The country has had no
// daylight saving time since 2019.
const brazilBehindUTC = 3 * time.Hour

// DayAtTheBank puts an instant on the day it has in a statement, whose days are kept at
// midnight UTC. A sale at 22:00 is of that day, and not of the next one. An instant that is
// exactly midnight UTC is a day already: it is how somebody writes one.
func DayAtTheBank(t time.Time) time.Time {
	t = t.UTC()
	if isDay(t) {
		return t
	}
	return t.Add(-brazilBehindUTC).Truncate(24 * time.Hour)
}

func isDay(t time.Time) bool { return t.Equal(t.Truncate(24 * time.Hour)) }

// onlyDays says whether a statement has days and no times.
func onlyDays(records []*Record) bool {
	for _, r := range records {
		if !isDay(r.OccurredAt.UTC()) {
			return false
		}
	}
	return true
}

// BalanceCandidateSource gives the movements of one balance of the ledger, positive when money
// enters it and negative when it leaves, as a bank statement of that balance would.
type BalanceCandidateSource interface {
	CandidatesForBalance(ctx context.Context, balanceID, currency string, precision int, from, to time.Time) ([]*Candidate, error)
}

// ledgerPool reads the ledger side of a source. A source that names a balance is compared with
// that balance, whatever the deployment compares the others with. Otherwise it is the ledger
// of the source, when the provider can tell one from another.
func (s *Service) ledgerPool(ctx context.Context, src *Source, cands CandidateSource, records []*Record, precision int, from, to time.Time) ([]*Candidate, error) {
	ledgerID := src.ScopedLedgerID()
	var pool []*Candidate
	var err error
	if src.Config.BalanceID != "" {
		if s.Balances == nil {
			// Comparing with something else would look like a run and mean nothing.
			return nil, fmt.Errorf("%w: this source is compared with the balance %s, and there is no ledger here", ErrInvalidSource, src.Config.BalanceID)
		}
		days := src.Kind == KindFile || onlyDays(records)
		if days {
			to = to.Add(brazilBehindUTC) // The last evening is already tomorrow in UTC.
		}
		pool, err = s.Balances.CandidatesForBalance(ctx, src.Config.BalanceID, src.Currency, precision, from, to)
		for _, c := range pool {
			if days && c != nil {
				c.OccurredAt = DayAtTheBank(c.OccurredAt)
			}
		}
	} else if scoped, ok := cands.(LedgerCandidateSource); ok {
		// A provider that can scope by ledger is preferred. Without this, the pool would
		// contain transactions from every ledger in the database with the same currency, and
		// the matcher's ledger key would silently discard them as unstamped.
		return scoped.CandidatesForLedger(ctx, ledgerID, src.Currency, precision, from, to)
	} else {
		pool, err = cands.Candidates(ctx, src.Currency, precision, from, to)
	}
	for _, c := range pool {
		if c != nil && c.LedgerID == "" {
			c.LedgerID = ledgerID
		}
	}
	return pool, err
}
