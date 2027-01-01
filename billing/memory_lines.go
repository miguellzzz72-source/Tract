package billing

import (
	"cmp"
	"context"
	"slices"
	"time"
)

func (m *MemoryStore) StartCounting(_ context.Context, ownerID, period string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u := m.usage[ownerID][period]; u != nil {
		u.BeforePlan, u.UpdatedAt = u.Lines, at.UTC()
	}
	return nil
}

// toCharge needs the lock.
func (m *MemoryStore) toCharge(ownerID, before string) (out []*Usage) {
	for period, u := range m.usage[ownerID] {
		if u.OverCents > 0 && u.OverCharge == "" && period < before {
			out = append(out, u)
		}
	}
	return out
}

func (m *MemoryStore) Owing(_ context.Context, before string) (owners []string, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for owner := range m.usage {
		if len(m.toCharge(owner, before)) > 0 {
			owners = append(owners, owner)
		}
	}
	return owners, nil
}

func (m *MemoryStore) ChargeLines(_ context.Context, ownerID, before string, least int64, c *Charge) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	months := m.toCharge(ownerID, before)
	var cents, lines int64
	for _, u := range months {
		cents, lines = cents+u.OverCents, lines+u.OverLines
	}
	var last *Recurrence
	for _, r := range m.recurrences {
		if r.OwnerID == ownerID && (last == nil || !r.CreatedAt.Before(last.CreatedAt)) {
			last = r
		}
	}
	if cents < least || len(months) == 0 || last == nil {
		return false, nil
	}
	for _, u := range months {
		u.OverCharge = c.ID
	}
	c.RecurrenceID, c.AmountCents, c.Lines = last.ID, cents, lines
	cp := *c
	m.charges = append(m.charges, &cp)
	return true, nil
}

func (m *MemoryStore) LineReceipts(_ context.Context, ownerID string) ([]Receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Receipt{}
	for _, c := range m.charges {
		if r := m.receipt(c); c.Kind == KindLines && (ownerID == "" || r.Recurrence.OwnerID == ownerID) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b Receipt) int { return cmp.Or(b.Due.Compare(a.Due), cmp.Compare(a.ID, b.ID)) })
	return out, nil
}
