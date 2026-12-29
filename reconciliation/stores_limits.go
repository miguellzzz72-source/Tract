package reconciliation

// What one account may keep.
//
// Anyone can sign up, so an account must not be able to fill the database or to hold
// a worker for as long as it likes. The operator's own account has no limits: it is
// its own database. The store enforces them, like it does the owner, so no handler
// can forget to.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
)

// ErrAccountLimit reports that an account already has all it may keep.
var ErrAccountLimit = errors.New("reconciliation: account limit reached")

// accountLimits bounds one account. The zero value bounds nothing.
type accountLimits struct {
	// sources counts inactive ones too. They cannot be deleted, but one that is no
	// longer wanted can be edited into another.
	sources int
	// ledgerEntries is the size of the imported book.
	ledgerEntries int
	// timeoutSec is the most a source may ask for in config.timeout_sec.
	timeoutSec int
}

var defaultAccountLimits = accountLimits{sources: 20, ledgerEntries: 500_000, timeoutSec: 30}

// checkSource refuses a configuration that asks for more than the account may have.
func (l accountLimits) checkSource(s *Source) error {
	if l.timeoutSec > 0 && s.Config.TimeoutSec > l.timeoutSec {
		return fmt.Errorf("%w: timeout_sec cannot exceed %d", ErrInvalidSource, l.timeoutSec)
	}
	return nil
}

// checkSourceCount refuses one more source when the account already has others.
func (l accountLimits) checkSourceCount(others int) error {
	if l.sources > 0 && others >= l.sources {
		return fmt.Errorf("%w: %d sources; edit one that is no longer used", ErrAccountLimit, l.sources)
	}
	return nil
}

// checkEntryCount refuses an import that would leave the account with total entries.
func (l accountLimits) checkEntryCount(total int) error {
	if l.ledgerEntries > 0 && total > l.ledgerEntries {
		return fmt.Errorf("%w: %d imported ledger entries", ErrAccountLimit, l.ledgerEntries)
	}
	return nil
}

// accountTurns holds one slot per account in this process.
type accountTurns struct {
	mu      sync.Mutex
	byOwner map[string]chan struct{}
}

func (t *accountTurns) of(owner string) chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	turn, ok := t.byOwner[owner]
	if !ok {
		turn = make(chan struct{}, 1)
		if t.byOwner == nil {
			t.byOwner = make(map[string]chan struct{})
		}
		t.byOwner[owner] = turn
	}
	return turn
}

// beginCounted starts a transaction that may count an account's rows and then add
// one. For an account they run one at a time: otherwise two requests at the same
// moment would both find room for the last row. Call done when finished; it rolls
// back what was not committed.
//
// The database lock covers other processes. The turn is taken first so that an
// account sending many requests keeps them waiting here, not on the connections
// everybody shares.
func (s *PostgresStore) beginCounted(ctx context.Context) (tx *sql.Tx, done func(), err error) {
	release := func() {}
	if s.turn != nil {
		select {
		case s.turn <- struct{}{}:
			release = func() { <-s.turn }
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	tx, err = s.db.BeginTx(ctx, nil)
	if err != nil {
		release()
		return nil, nil, err
	}
	done = func() {
		_ = tx.Rollback()
		release()
	}
	if s.turn != nil {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, s.owner); err != nil {
			done()
			return nil, nil, fmt.Errorf("lock account: %w", err)
		}
	}
	return tx, done, nil
}

// limitsFor returns the limits of an owner.
func (l accountLimits) limitsFor(owner string) accountLimits {
	if owner == DefaultOwner {
		return accountLimits{}
	}
	return l
}
