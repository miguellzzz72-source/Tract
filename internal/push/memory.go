package push

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"
)

// MemoryStore is the Store of a test.
type MemoryStore struct {
	// Active says whether somebody can still sign in. Nil means everybody can.
	Active func(userID string) bool

	mu      sync.Mutex
	key     string
	devices map[string]*Device
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{devices: map[string]*Device{}} }

func (m *MemoryStore) Key(_ context.Context, fresh string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.key == "" {
		m.key = fresh
	}
	return m.key, nil
}

func (m *MemoryStore) pick(keep func(*Device) bool) []*Device {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []*Device{}
	for _, d := range m.devices {
		if keep(d) {
			c := *d
			out = append(out, &c)
		}
	}
	slices.SortFunc(out, func(a, b *Device) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func (m *MemoryStore) Add(_ context.Context, d *Device, limit int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, old := range m.devices {
		if old.endpoint == d.endpoint {
			delete(m.devices, id)
		} else if old.UserID == d.UserID {
			n++
		}
	}
	if n >= limit {
		return ErrLimit
	}
	c := *d
	m.devices[d.ID] = &c
	return nil
}

func (m *MemoryStore) List(_ context.Context, userID string) ([]*Device, error) {
	return m.pick(func(d *Device) bool { return d.UserID == userID }), nil
}

func (m *MemoryStore) Get(_ context.Context, userID, id string) (*Device, error) {
	if found := m.pick(func(d *Device) bool { return d.UserID == userID && d.ID == id }); len(found) == 1 {
		return found[0], nil
	}
	return nil, ErrNotFound
}

func (m *MemoryStore) change(userID, id string, change func(*Device)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.devices[id]
	if d == nil || userID != "" && d.UserID != userID {
		return ErrNotFound
	}
	change(d)
	return nil
}

func (m *MemoryStore) SetShowMoney(_ context.Context, userID, id string, show bool) error {
	return m.change(userID, id, func(d *Device) { d.ShowMoney = show })
}

func (m *MemoryStore) Remove(_ context.Context, userID, id string) error {
	return m.change(userID, id, func(*Device) { delete(m.devices, id) })
}

func (m *MemoryStore) due(d *Device, day string) bool {
	return d.lastDay < day && (m.Active == nil || m.Active(d.UserID))
}

func (m *MemoryStore) Owners(_ context.Context, day string) ([]string, error) {
	out := []string{}
	for _, d := range m.pick(func(d *Device) bool { return m.due(d, day) }) {
		if !slices.Contains(out, d.OwnerID) {
			out = append(out, d.OwnerID)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (m *MemoryStore) Due(_ context.Context, ownerID, day string) ([]*Device, error) {
	return m.pick(func(d *Device) bool { return d.OwnerID == ownerID && m.due(d, day) }), nil
}

func (m *MemoryStore) Sent(_ context.Context, id, day string, at time.Time) error {
	return m.change("", id, func(d *Device) {
		d.LastSentAt = &at
		if day != "" {
			d.lastDay = day
		}
	})
}
