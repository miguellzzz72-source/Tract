package workflow

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrNoRun is returned when a run id does not exist.
var ErrNoRun = errors.New("workflow: run not found")

// ErrNoDefinition is returned when a definition id does not exist.
var ErrNoDefinition = errors.New("workflow: definition not found")

// Store is the persistence boundary. The Postgres implementation lives in
// store_postgres.go; MemoryStore exists so the engine can be tested without a
// database.
type Store interface {
	SaveDefinition(ctx context.Context, d *Definition) error
	Definition(ctx context.Context, id string) (*Definition, error)

	CreateRun(ctx context.Context, r *Run) error
	Run(ctx context.Context, id string) (*Run, error)
	UpdateRun(ctx context.Context, r *Run) error

	// ClaimRun leases the oldest runnable run to workerID. It must return
	// (nil, nil) when nothing is available. A lease that expires without being
	// renewed makes the run claimable again, which is how crash recovery works.
	ClaimRun(ctx context.Context, workerID string, lease time.Duration) (*Run, error)

	AppendStep(ctx context.Context, s *Step) error
	UpdateStep(ctx context.Context, s *Step) error
	Steps(ctx context.Context, runID string) ([]Step, error)
}

// MemoryStore is an in-process Store for tests and local experimentation.
type MemoryStore struct {
	mu          sync.Mutex
	definitions map[string]*Definition
	runs        map[string]*Run
	steps       map[string][]Step
	leases      map[string]time.Time
	order       []string
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		definitions: make(map[string]*Definition),
		runs:        make(map[string]*Run),
		steps:       make(map[string][]Step),
		leases:      make(map[string]time.Time),
	}
}

func (m *MemoryStore) SaveDefinition(_ context.Context, d *Definition) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.definitions[d.ID] = d
	return nil
}

func (m *MemoryStore) Definition(_ context.Context, id string) (*Definition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.definitions[id]
	if !ok {
		return nil, ErrNoDefinition
	}
	return d, nil
}

func (m *MemoryStore) CreateRun(_ context.Context, r *Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	m.runs[r.ID] = r
	m.order = append(m.order, r.ID)
	return nil
}

func (m *MemoryStore) Run(_ context.Context, id string) (*Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	if !ok {
		return nil, ErrNoRun
	}
	return r, nil
}

func (m *MemoryStore) UpdateRun(_ context.Context, r *Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[r.ID]; !ok {
		return ErrNoRun
	}
	m.runs[r.ID] = r
	return nil
}

func (m *MemoryStore) ClaimRun(_ context.Context, _ string, lease time.Duration) (*Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for _, id := range m.order {
		r := m.runs[id]
		if r == nil || r.Status.Terminal() {
			continue
		}
		if until, held := m.leases[id]; held && until.After(now) {
			continue
		}
		m.leases[id] = now.Add(lease)
		return r, nil
	}
	return nil, nil
}

func (m *MemoryStore) AppendStep(_ context.Context, s *Step) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.steps[s.RunID] = append(m.steps[s.RunID], *s)
	return nil
}

func (m *MemoryStore) UpdateStep(_ context.Context, s *Step) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.steps[s.RunID] {
		cur := &m.steps[s.RunID][i]
		if cur.NodeID == s.NodeID && cur.Attempt == s.Attempt {
			*cur = *s
			return nil
		}
	}
	return errors.New("workflow: step not found")
}

func (m *MemoryStore) Steps(_ context.Context, runID string) ([]Step, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Step, len(m.steps[runID]))
	copy(out, m.steps[runID])
	return out, nil
}
