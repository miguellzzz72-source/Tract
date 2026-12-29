package reconciliation

// Account isolation.
//
// Nothing outside this package can reach reconciliation data without naming an
// account first: the only way to a Store is Stores.For(owner), and the Store it
// returns reads and writes that owner's rows alone. An identifier of another
// account behaves exactly like one that does not exist, so a caller cannot even
// learn that it is real.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/lib/pq"
)

// DefaultOwner is the operator's own account: the only one a self-hosted
// deployment has, and the owner of every row written before accounts existed.
const DefaultOwner = "default"

// Stores hands out one Store per account.
type Stores interface {
	// For returns the store of one account. An empty owner is DefaultOwner.
	For(owner string) Store
	// Owners lists the accounts that have sources, sorted. Scheduled work walks it.
	Owners(ctx context.Context) ([]string, error)
	// SourceOwner reports which account a source belongs to, or ErrNoSource. It is
	// for callers that arrive with a source and no credential, such as a queue.
	SourceOwner(ctx context.Context, sourceID string) (string, error)
}

func normalizeOwner(owner string) string {
	if owner = strings.TrimSpace(owner); owner == "" {
		return DefaultOwner
	}
	return owner
}

// --- PostgreSQL --------------------------------------------------------------

type postgresStores struct {
	db     *sql.DB
	limits accountLimits
	turns  accountTurns
}

// NewPostgresStores wraps an existing pool.
func NewPostgresStores(db *sql.DB) Stores {
	return &postgresStores{db: db, limits: defaultAccountLimits}
}

func (p *postgresStores) For(owner string) Store {
	owner = normalizeOwner(owner)
	s := &PostgresStore{db: p.db, owner: owner, limits: p.limits.limitsFor(owner)}
	if owner != DefaultOwner {
		s.turn = p.turns.of(owner)
	}
	return s
}

func (p *postgresStores) Owners(ctx context.Context) ([]string, error) {
	rows, err := p.db.QueryContext(ctx,
		`SELECT DISTINCT owner_id FROM tract.reconciliation_sources`)
	if err != nil {
		return nil, fmt.Errorf("list owners: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]string, 0, 8)
	for rows.Next() {
		var owner string
		if err := rows.Scan(&owner); err != nil {
			return nil, fmt.Errorf("list owners: %w", err)
		}
		out = append(out, owner)
	}
	// Sorted here and not in SQL, where the order depends on the collation.
	sort.Strings(out)
	return out, rows.Err()
}

func (p *postgresStores) SourceOwner(ctx context.Context, sourceID string) (string, error) {
	var owner string
	err := p.db.QueryRowContext(ctx,
		`SELECT owner_id FROM tract.reconciliation_sources WHERE id = $1`, sourceID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoSource
	}
	if err != nil {
		return "", fmt.Errorf("source owner: %w", err)
	}
	return owner, nil
}

// querier is the part of *sql.DB and *sql.Tx the ownership checks need.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// The parents a write can reference, each counted among the caller's own rows.
//
// Checking before the insert is not a race: a row never changes owner, and nothing
// in this package deletes one.
const (
	ownedSources    = `SELECT COUNT(*) FROM tract.reconciliation_sources WHERE owner_id = $1 AND id = ANY($2)`
	ownedIngests    = `SELECT COUNT(*) FROM tract.reconciliation_ingests WHERE owner_id = $1 AND id = ANY($2)`
	ownedRecords    = `SELECT COUNT(*) FROM tract.reconciliation_records WHERE owner_id = $1 AND id = ANY($2)`
	ownedRuns       = `SELECT COUNT(*) FROM tract.reconciliation_runs WHERE owner_id = $1 AND id = ANY($2)`
	ownedExceptions = `SELECT COUNT(*) FROM tract.reconciliation_exceptions WHERE owner_id = $1 AND id = ANY($2)`
	ownedRules      = `SELECT COUNT(*) FROM tract.reconciliation_adjustment_rules WHERE owner_id = $1 AND id = ANY($2)`
)

// requireOwned returns missing unless every id is a row of this account. query is
// one of the owned* constants. Empty ids are optional references left unset.
func (s *PostgresStore) requireOwned(ctx context.Context, q querier, query string, missing error, ids ...string) error {
	unique := distinct(ids)
	if len(unique) == 0 {
		return nil
	}
	var n int
	if err := q.QueryRowContext(ctx, query, s.owner, pq.Array(unique)).Scan(&n); err != nil {
		return fmt.Errorf("check owner: %w", err)
	}
	if n != len(unique) {
		return missing
	}
	return nil
}

// distinct drops repeated and empty ids.
func distinct(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// --- memory --------------------------------------------------------------------

// memoryStores keeps one MemoryStore per account. Separate maps rather than a
// filter: there is no shared collection to forget to filter.
type memoryStores struct {
	mu      sync.Mutex
	limits  accountLimits
	stores  map[string]*MemoryStore
	sources *idOwners
	rules   *idOwners
}

// NewMemoryStores returns an empty set of in-memory stores.
//
// Unlike a bare NewMemoryStore, these refuse a write whose parent is missing, as
// PostgreSQL does. Without that a test could pass here with a cross-account write
// that production has to refuse.
func NewMemoryStores() Stores {
	return &memoryStores{
		limits:  defaultAccountLimits,
		stores:  make(map[string]*MemoryStore),
		sources: &idOwners{byID: make(map[string]string)},
		rules:   &idOwners{byID: make(map[string]string)},
	}
}

func (m *memoryStores) For(owner string) Store {
	owner = normalizeOwner(owner)
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.stores[owner]
	if !ok {
		s = NewMemoryStore()
		s.owner, s.sourceOwners, s.ruleOwners = owner, m.sources, m.rules
		s.limits = m.limits.limitsFor(owner)
		m.stores[owner] = s
	}
	return s
}

func (m *memoryStores) Owners(context.Context) ([]string, error) {
	m.sources.mu.Lock()
	defer m.sources.mu.Unlock()
	list := make([]string, 0, len(m.sources.byID))
	for _, owner := range m.sources.byID {
		list = append(list, owner)
	}
	list = distinct(list)
	sort.Strings(list)
	return list, nil
}

func (m *memoryStores) SourceOwner(_ context.Context, sourceID string) (string, error) {
	m.sources.mu.Lock()
	defer m.sources.mu.Unlock()
	owner, ok := m.sources.byID[sourceID]
	if !ok {
		return "", ErrNoSource
	}
	return owner, nil
}

// idOwners is the one thing the in-memory accounts share: which of them holds an
// id. It plays the part of the primary key for the two tables written by upsert.
type idOwners struct {
	mu   sync.Mutex
	byID map[string]string
}

// claim records the owner of an id, and reports false when it has another. A nil
// registry, on a store that belongs to no account, accepts everything.
func (o *idOwners) claim(id, owner string) bool {
	if o == nil {
		return true
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if current, ok := o.byID[id]; ok {
		return current == owner
	}
	o.byID[id] = owner
	return true
}

// requireParent returns missing when a store that belongs to an account does not
// hold the id. The caller holds m.mu.
func requireParent[T any](m *MemoryStore, rows map[string]T, id string, missing error) error {
	if !m.strict() || id == "" {
		return nil
	}
	if _, ok := rows[id]; !ok {
		return missing
	}
	return nil
}
