package billing

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryStore is the in-memory Store used by tests and local demos.
type MemoryStore struct {
	mu              sync.Mutex
	subscriptions   map[string]*Subscription
	usage           map[string]map[string]*Usage
	events          map[string]bool
	accounts        map[string]*Account
	accountsByEmail map[string]string
	recurrences     []*Recurrence
	charges         []*Charge
	profiles        map[string]Profile
}

// NewMemoryStore creates an empty in-memory billing store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		subscriptions:   map[string]*Subscription{},
		usage:           map[string]map[string]*Usage{},
		events:          map[string]bool{},
		accounts:        map[string]*Account{},
		accountsByEmail: map[string]string{},
		profiles:        map[string]Profile{},
	}
}

func (m *MemoryStore) CreateAccount(_ context.Context, account *Account) error {
	if account == nil || strings.TrimSpace(account.AccountID) == "" {
		return fmt.Errorf("%w: account id is required", ErrInvalidRequest)
	}
	email := NormalizeEmail(account.Email)
	if email == "" {
		return fmt.Errorf("%w: email is required", ErrInvalidRequest)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.accountsByEmail[email]; exists {
		return ErrEmailTaken
	}
	if _, exists := m.accounts[account.AccountID]; exists {
		return fmt.Errorf("%w: duplicate account id", ErrInvalidRequest)
	}
	cp := *account
	cp.Email = email
	m.accounts[cp.AccountID] = &cp
	m.accountsByEmail[email] = cp.AccountID
	return nil
}

func (m *MemoryStore) Account(_ context.Context, accountID string) (*Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[accountID]
	if !ok {
		return nil, ErrStoreNotFound
	}
	cp := *account
	return &cp, nil
}

func (m *MemoryStore) AccountByEmail(_ context.Context, email string) (*Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.accountsByEmail[NormalizeEmail(email)]
	if !ok {
		return nil, ErrStoreNotFound
	}
	account := m.accounts[id]
	cp := *account
	return &cp, nil
}

func (m *MemoryStore) Subscription(_ context.Context, ownerID string) (*Subscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sub, ok := m.subscriptions[ownerID]
	if !ok {
		return nil, nil
	}
	cp := *sub
	return &cp, nil
}

func (m *MemoryStore) SaveSubscription(_ context.Context, sub *Subscription) error {
	if sub == nil || sub.OwnerID == "" {
		return ErrOwnerRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *sub
	m.subscriptions[sub.OwnerID] = &cp
	return nil
}

func (m *MemoryStore) Usage(_ context.Context, ownerID, period string) (Usage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if byPeriod, ok := m.usage[ownerID]; ok {
		if u, ok := byPeriod[period]; ok {
			return *u, nil
		}
	}
	return Usage{OwnerID: ownerID, Period: period}, nil
}

func (m *MemoryStore) AddUsage(_ context.Context, ownerID, period string, lines int64, allowance Allowance, at time.Time) (Usage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if lines < 0 {
		lines = 0
	}
	byPeriod, ok := m.usage[ownerID]
	if !ok {
		byPeriod = map[string]*Usage{}
		m.usage[ownerID] = byPeriod
	}
	u, ok := byPeriod[period]
	if !ok {
		u = &Usage{OwnerID: ownerID, Period: period}
		byPeriod[period] = u
	}
	over := allowance.over(u.Lines-u.BeforePlan, lines)
	u.Lines, u.OverLines, u.OverCents = u.Lines+lines, u.OverLines+over, u.OverCents+over*allowance.PerLineCents
	u.UpdatedAt = at.UTC()
	return *u, nil
}

func (m *MemoryStore) UsageHistory(_ context.Context, ownerID string, limit int) ([]Usage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Usage, 0, len(m.usage[ownerID]))
	for _, u := range m.usage[ownerID] {
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Period > out[j].Period })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryStore) RecordWebhookEvent(_ context.Context, ev WebhookEvent) (bool, error) {
	if ev.Provider == "" || ev.EventID == "" {
		return false, ErrWebhookEventMismatch
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := ev.Provider + ":" + ev.EventID
	if m.events[key] {
		return false, nil
	}
	m.events[key] = true
	return true, nil
}
