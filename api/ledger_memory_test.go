package api

import (
	"context"
	"math/big"
	"slices"
	"sync"
	"time"

	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/filter"
	coremodel "github.com/miguellzzz72-source/tract/model"
)

// memoryLedger is the part of the ledger that an account reaches, for tests without a
// database. It keeps whose each record is, as PostgreSQL does. Any other call panics.
type memoryLedger struct {
	database.IDataSource
	mu         sync.Mutex
	owners     map[string]string // by "kind id"
	ledgers    []coremodel.Ledger
	balances   []coremodel.Balance
	identities []coremodel.Identity
}

func newMemoryLedger() *memoryLedger { return &memoryLedger{owners: map[string]string{}} }

func (m *memoryLedger) own(kind coremodel.Owned, id, owner string) {
	if owner == "" {
		owner = coremodel.DefaultOwner
	}
	m.owners[string(kind)+" "+id] = owner
}

func (m *memoryLedger) OwnerOf(_ context.Context, kind coremodel.Owned, id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if owner, ok := m.owners[string(kind)+" "+id]; ok {
		return owner, nil
	}
	return "", apierror.NewAPIError(apierror.ErrNotFound, "not found", nil)
}

func (m *memoryLedger) CountOwned(_ context.Context, kind coremodel.Owned, owner string) (n int64, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, holder := range m.owners {
		if holder == owner && len(key) > len(kind) && key[:len(kind)] == string(kind) {
			n++
		}
	}
	return n, nil
}

// pick lists one owner's records among those the filters ask for.
func pick[T any](m *memoryLedger, kind coremodel.Owned, all []T, id func(T) string, filters *filter.QueryFilterSet, opts *filter.QueryOptions) ([]T, *int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := filter.BuildWithOptions(filters, map[coremodel.Owned]string{coremodel.OwnedLedger: "ledgers",
		coremodel.OwnedBalance: "balances", coremodel.OwnedIdentity: "identity"}[kind], "", 1, opts); err != nil {
		return nil, nil, apierror.NewAPIError(apierror.ErrBadRequest, err.Error(), err)
	}
	owner := opts.Owner
	if owner == "" {
		owner = coremodel.DefaultOwner
	}
	out := []T{}
	for _, record := range all {
		if m.owners[string(kind)+" "+id(record)] != owner {
			continue
		}
		wanted := filters == nil || len(filters.Filters) == 0
		if !wanted {
			for _, f := range filters.Filters {
				wanted = wanted || f.Operator == filter.OpIsNotNull || slices.Contains(append([]any{f.Value}, f.Values...), any(id(record)))
			}
		}
		if wanted {
			out = append(out, record)
		}
	}
	n := int64(len(out))
	return out, &n, nil
}

func (m *memoryLedger) CreateLedger(l coremodel.Ledger) (coremodel.Ledger, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l.LedgerID, l.CreatedAt = coremodel.GenerateUUIDWithSuffix("ldg"), time.Now()
	m.own(coremodel.OwnedLedger, l.LedgerID, l.OwnerID)
	m.ledgers = append(m.ledgers, l)
	return l, nil
}

func (m *memoryLedger) GetLedgerByID(id string) (*coremodel.Ledger, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range m.ledgers {
		if l.LedgerID == id {
			return &l, nil
		}
	}
	return nil, apierror.NewAPIError(apierror.ErrNotFound, "Ledger not found", nil)
}

func (m *memoryLedger) GetAllLedgersWithFilterAndOptions(_ context.Context, f *filter.QueryFilterSet, o *filter.QueryOptions, _, _ int) ([]coremodel.Ledger, *int64, error) {
	return pick(m, coremodel.OwnedLedger, m.ledgers, func(l coremodel.Ledger) string { return l.LedgerID }, f, o)
}

func (m *memoryLedger) CreateBalance(b coremodel.Balance) (coremodel.Balance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b.BalanceID, b.CreatedAt = coremodel.GenerateUUIDWithSuffix("bln"), time.Now()
	b.Balance, b.CreditBalance, b.DebitBalance = big.NewInt(0), big.NewInt(0), big.NewInt(0)
	m.own(coremodel.OwnedBalance, b.BalanceID, m.owners["ledger "+b.LedgerID])
	m.balances = append(m.balances, b)
	return b, nil
}

func (m *memoryLedger) GetBalanceByID(id string, _ []string, _ bool) (*coremodel.Balance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.balances {
		if b.BalanceID == id {
			return &b, nil
		}
	}
	return nil, apierror.NewAPIError(apierror.ErrNotFound, "Balance not found", nil)
}

func (m *memoryLedger) GetAllBalancesWithFilterAndOptions(_ context.Context, f *filter.QueryFilterSet, o *filter.QueryOptions, _, _ int) ([]coremodel.Balance, *int64, error) {
	return pick(m, coremodel.OwnedBalance, m.balances, func(b coremodel.Balance) string { return b.BalanceID }, f, o)
}

func (m *memoryLedger) CreateIdentity(i coremodel.Identity) (coremodel.Identity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i.IdentityID, i.CreatedAt = coremodel.GenerateUUIDWithSuffix("idt"), time.Now()
	m.own(coremodel.OwnedIdentity, i.IdentityID, i.OwnerID)
	m.identities = append(m.identities, i)
	return i, nil
}

func (m *memoryLedger) GetIdentityByID(id string) (*coremodel.Identity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, i := range m.identities {
		if i.IdentityID == id {
			return &i, nil
		}
	}
	return nil, apierror.NewAPIError(apierror.ErrNotFound, "Identity not found", nil)
}

func (m *memoryLedger) GetAllIdentitiesWithFilterAndOptions(_ context.Context, f *filter.QueryFilterSet, o *filter.QueryOptions, _, _ int) ([]coremodel.Identity, *int64, error) {
	return pick(m, coremodel.OwnedIdentity, m.identities, func(i coremodel.Identity) string { return i.IdentityID }, f, o)
}
