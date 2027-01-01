package webhooks

import (
	"context"
	"slices"
	"sync"
	"time"
)

// offProblem is why a delivery to an address that was turned off failed.
const offProblem = "off"

// MemoryStore keeps everything in the process. It is for tests.
type MemoryStore struct {
	mu         sync.Mutex
	webhooks   []Webhook
	deliveries []Delivery // in the order they were added
}

func (m *MemoryStore) find(ownerID, id string) int {
	return slices.IndexFunc(m.webhooks, func(w Webhook) bool { return w.ID == id && w.OwnerID == ownerID })
}

func (m *MemoryStore) delivery(id string) int {
	return slices.IndexFunc(m.deliveries, func(d Delivery) bool { return d.ID == id })
}

func (m *MemoryStore) Create(_ context.Context, w *Webhook, limit int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, other := range m.webhooks {
		if other.OwnerID == w.OwnerID {
			n++
		}
	}
	if n >= limit {
		return ErrLimit
	}
	m.webhooks = append(m.webhooks, *w)
	return nil
}

func (m *MemoryStore) List(_ context.Context, ownerID string) ([]*Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []*Webhook{}
	for _, w := range m.webhooks {
		if w.OwnerID == ownerID {
			out = append(out, &w)
		}
	}
	return out, nil
}

func (m *MemoryStore) Get(_ context.Context, ownerID, id string) (*Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.find(ownerID, id)
	if i < 0 {
		return nil, ErrNotFound
	}
	w := m.webhooks[i]
	return &w, nil
}

// stop needs the lock.
func (m *MemoryStore) stop(webhookID string) {
	for i := range m.deliveries {
		if d := &m.deliveries[i]; d.WebhookID == webhookID && d.Status == Pending {
			d.Status, d.Problem, d.NextAt = Failed, offProblem, nil
		}
	}
}

func (m *MemoryStore) Update(_ context.Context, w *Webhook) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.find(w.OwnerID, w.ID)
	if i < 0 {
		return ErrNotFound
	}
	m.webhooks[i] = *w
	if !w.Active {
		m.stop(w.ID)
	}
	return nil
}

func (m *MemoryStore) Delete(_ context.Context, ownerID, id string) (*Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.find(ownerID, id)
	if i < 0 {
		return nil, ErrNotFound
	}
	w := m.webhooks[i]
	m.webhooks = slices.Delete(m.webhooks, i, i+1)
	m.deliveries = slices.DeleteFunc(m.deliveries, func(d Delivery) bool { return d.WebhookID == id })
	return &w, nil
}

func (m *MemoryStore) AddDeliveries(_ context.Context, list []*Delivery) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range list {
		m.deliveries = append(m.deliveries, *d)
	}
	return nil
}

func (m *MemoryStore) Deliveries(_ context.Context, webhookID, status, before string, limit int) ([]*Delivery, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	from := len(m.deliveries)
	if before != "" {
		from = max(m.delivery(before), 0)
	}
	out := []*Delivery{}
	for i := from - 1; i >= 0 && len(out) < limit; i-- {
		if d := m.deliveries[i]; d.WebhookID == webhookID && (status == "" || status == d.Status) {
			d.Payload = nil
			out = append(out, &d)
		}
	}
	return out, nil
}

func (m *MemoryStore) Delivery(_ context.Context, ownerID, webhookID, id string) (*Delivery, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.delivery(id)
	if i < 0 || m.deliveries[i].WebhookID != webhookID || m.find(ownerID, webhookID) < 0 {
		return nil, ErrNotFound
	}
	d := m.deliveries[i]
	return &d, nil
}

func (m *MemoryStore) Claim(_ context.Context, id string, attempt int, now time.Time) (*Delivery, *Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.delivery(id)
	if i < 0 || m.deliveries[i].Status != Pending || m.deliveries[i].Attempts != attempt {
		return nil, nil, ErrNotFound
	}
	at := slices.IndexFunc(m.webhooks, func(w Webhook) bool { return w.ID == m.deliveries[i].WebhookID && w.Active })
	if at < 0 {
		return nil, nil, ErrNotFound
	}
	m.deliveries[i].Attempts++
	m.deliveries[i].NextAt = &now
	d, w := m.deliveries[i], m.webhooks[at]
	return &d, &w, nil
}

func (m *MemoryStore) Settle(_ context.Context, d *Delivery, w *Webhook) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.delivery(d.ID); i >= 0 {
		m.deliveries[i] = *d
	}
	if i := m.find(w.OwnerID, w.ID); i >= 0 {
		m.webhooks[i].FailingSince = w.FailingSince
		if !w.Active && m.webhooks[i].Active {
			m.webhooks[i].Active, m.webhooks[i].GaveUpAt = false, w.GaveUpAt
			m.stop(w.ID)
		}
	}
	return nil
}

func (m *MemoryStore) Retry(_ context.Context, id string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.delivery(id); i >= 0 {
		m.deliveries[i].Status, m.deliveries[i].Attempts, m.deliveries[i].NextAt = Pending, 0, &now
	}
	return nil
}

func (m *MemoryStore) Overdue(_ context.Context, before time.Time, limit int) ([]*Delivery, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []*Delivery{}
	for _, d := range m.deliveries {
		if d.Status == Pending && d.NextAt != nil && d.NextAt.Before(before) && len(out) < limit {
			out = append(out, &d)
		}
	}
	return out, nil
}

func (m *MemoryStore) Prune(_ context.Context, before time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	had := len(m.deliveries)
	m.deliveries = slices.DeleteFunc(m.deliveries, func(d Delivery) bool { return d.CreatedAt.Before(before) })
	return int64(had - len(m.deliveries)), nil
}
