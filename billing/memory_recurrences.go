package billing

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// recurrence and charge find what is stored, not a copy. They need the lock.
func (m *MemoryStore) recurrence(match func(*Recurrence) bool) *Recurrence {
	if i := slices.IndexFunc(m.recurrences, match); i >= 0 {
		return m.recurrences[i]
	}
	return nil
}

func (m *MemoryStore) charge(id string) *Charge {
	if i := slices.IndexFunc(m.charges, func(c *Charge) bool { return c.ID == id }); i >= 0 {
		return m.charges[i]
	}
	return nil
}

func (m *MemoryStore) StartRecurrence(ctx context.Context, rec *Recurrence, first *Charge) error {
	m.mu.Lock()
	if m.recurrence(func(r *Recurrence) bool { return r.OwnerID == rec.OwnerID && r.EndedAt == nil }) != nil {
		m.mu.Unlock()
		return ErrRecurrenceOpen
	}
	cp := *rec
	m.recurrences = append(m.recurrences, &cp)
	m.mu.Unlock()
	return m.AddCharge(ctx, first)
}

func (m *MemoryStore) OpenRecurrence(ctx context.Context, ownerID string) (*Recurrence, error) {
	all, _ := m.OpenRecurrences(ctx)
	for _, r := range all {
		if r.OwnerID == ownerID {
			return r, nil
		}
	}
	return nil, nil
}

func (m *MemoryStore) OpenRecurrences(context.Context) ([]*Recurrence, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Recurrence
	for _, r := range m.recurrences {
		if r.EndedAt == nil {
			cp := *r
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (m *MemoryStore) EndRecurrence(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.recurrence(func(r *Recurrence) bool { return r.ID == id }); r != nil && r.EndedAt == nil {
		r.EndedAt = &at
	}
	m.charges = slices.DeleteFunc(m.charges, func(c *Charge) bool {
		return c.RecurrenceID == id && c.Kind != KindLines && c.Status == ChargeOpen && c.ClaimedAt == nil
	})
	return nil
}

func (m *MemoryStore) AddCharge(_ context.Context, charge *Charge) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.ContainsFunc(m.charges, func(c *Charge) bool {
		return c.RecurrenceID == charge.RecurrenceID && c.Kind != KindLines && c.Due.Equal(charge.Due)
	}) {
		cp := *charge
		m.charges = append(m.charges, &cp)
	}
	return nil
}

func (m *MemoryStore) Charges(_ context.Context, recurrenceID string) ([]Charge, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Charge{}
	for _, c := range m.charges {
		if c.RecurrenceID == recurrenceID && c.Kind != KindLines {
			out = append(out, *c)
		}
	}
	slices.SortFunc(out, func(a, b Charge) int { return b.Due.Compare(a.Due) })
	return out, nil
}

// receipt needs the lock.
func (m *MemoryStore) receipt(c *Charge) Receipt {
	return Receipt{Charge: *c, Recurrence: *m.recurrence(func(r *Recurrence) bool { return r.ID == c.RecurrenceID })}
}

func (m *MemoryStore) Receipt(_ context.Context, chargeID string) (*Receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.charge(chargeID); c != nil {
		r := m.receipt(c)
		return &r, nil
	}
	return nil, ErrNoCharge
}

func (m *MemoryStore) Receipts(_ context.Context, limit int) ([]Receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Receipt{}
	for _, c := range m.charges {
		out = append(out, m.receipt(c))
	}
	rank := func(r Receipt) int {
		switch {
		case r.waiting():
			return 0
		case r.Status == ChargeOpen:
			return 1
		}
		return 2
	}
	slices.SortFunc(out, func(a, b Receipt) int {
		if order := cmp.Compare(rank(a), rank(b)); order != 0 {
			return order
		}
		if a.SettledAt != nil && b.SettledAt != nil {
			return b.SettledAt.Compare(*a.SettledAt)
		}
		return a.Due.Compare(b.Due)
	})
	return out[:min(len(out), limit)], nil
}

func (m *MemoryStore) ClaimCharge(_ context.Context, ownerID, chargeID string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.charge(chargeID)
	if c == nil || c.Status != ChargeOpen || m.receipt(c).Recurrence.OwnerID != ownerID {
		return ErrNoCharge
	}
	if c.ClaimedAt == nil {
		c.ClaimedAt = &at
	}
	return nil
}

func (m *MemoryStore) SettleCharge(_ context.Context, found Charge, due *time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.charge(found.ID)
	if c == nil {
		return ErrNoCharge
	}
	if found.BankLine != "" && slices.ContainsFunc(m.charges, func(o *Charge) bool { return o.ID != c.ID && o.BankLine == found.BankLine }) {
		return ErrLineUsed
	}
	c.Status, c.SettledBy, c.SettledAt, c.BankLine = found.Status, found.SettledBy, found.SettledAt, found.BankLine
	if c.Status == ChargeOpen {
		c.ClaimedAt = nil
	}
	if due != nil {
		c.Due = *due
		m.recurrence(func(r *Recurrence) bool { return r.ID == c.RecurrenceID }).FirstDue = *due
	}
	return nil
}

func (m *MemoryStore) MarkReminded(_ context.Context, chargeID string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.charge(chargeID); c != nil {
		c.RemindedAt = &at
	}
	return nil
}

func (m *MemoryStore) UsedLines(context.Context) (map[string]bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	used := map[string]bool{}
	for _, c := range m.charges {
		if c.BankLine != "" {
			used[c.BankLine] = true
		}
	}
	return used, nil
}
