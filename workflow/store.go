package workflow

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

// ErrNoRun is returned when a run id does not exist.
var ErrNoRun = errors.New("workflow: run not found")

// ErrNoDefinition is returned when a definition id does not exist.
var ErrNoDefinition = errors.New("workflow: definition not found")

// ErrDefinitionImmutable is returned when a write targets a definition version
// that has already left draft. Published versions are read-only; the way to
// change a flow is to publish the next version, not to edit history.
var ErrDefinitionImmutable = errors.New("workflow: definition version is not a draft")

// ErrDefinitionConflict reports that the row could not be written because it
// collides with one that already exists. It exists so a storage-level conflict
// reaches the client as a 409 instead of surfacing as an opaque 500.
var ErrDefinitionConflict = errors.New("workflow: definition conflicts with an existing row")

// ErrLeaseLost is returned when a worker tries to renew a lease it no longer
// holds. The executor treats it as a signal to stop touching the run: another
// worker owns it now, and continuing would interleave two writers in one
// journal.
var ErrLeaseLost = errors.New("workflow: lease lost")

// ErrRunTerminal is returned when an operation requires a run that can still
// change state.
var ErrRunTerminal = errors.New("workflow: run is already terminal")

// ErrRunCompensating reports a cancellation attempted while the run is undoing
// what it already did. The reversal is the safety net; interrupting it halfway
// would leave money moved with no counterpart.
var ErrRunCompensating = errors.New("workflow: run is compensating and cannot be cancelled")

// Store is the persistence boundary. The Postgres implementation lives in
// store_postgres.go; MemoryStore exists so the engine can be tested without a
// database.
type Store interface {
	// SaveDefinition inserts or updates a draft version. Writing to a version
	// that is no longer a draft returns ErrDefinitionImmutable.
	SaveDefinition(ctx context.Context, d *Definition) error

	// Definition loads one version. version <= 0 loads the latest.
	Definition(ctx context.Context, id string, version int) (*Definition, error)

	// Definitions lists the latest version of every definition family.
	// status filters on that latest version; empty means no filter.
	Definitions(ctx context.Context, status string, limit, offset int) ([]*Definition, error)

	// DefinitionVersions lists every version of one family, newest first.
	DefinitionVersions(ctx context.Context, id string) ([]*Definition, error)

	// CreateVersion inserts a new version and fails if it already exists.
	//
	// It is separate from SaveDefinition on purpose. Saving a draft is an
	// upsert, which is right for "write my edits" and wrong for "open the next
	// version": two clients that open a version at the same moment would both
	// compute the same number and the second save would silently replace the
	// first one's graph. An insert-only write turns that into a conflict the
	// caller can see.
	CreateVersion(ctx context.Context, d *Definition) error

	// SetDefinitionStatus moves a version between draft, active and archived.
	SetDefinitionStatus(ctx context.Context, id string, version int, status string) error

	CreateRun(ctx context.Context, r *Run) error
	Run(ctx context.Context, id string) (*Run, error)
	UpdateRun(ctx context.Context, r *Run) error

	// Runs lists runs, optionally filtered by definition and status.
	Runs(ctx context.Context, definitionID, status string, limit, offset int) ([]*Run, error)

	// ClaimRun leases the oldest runnable run to workerID. It must return
	// (nil, nil) when nothing is available. A lease that expires without being
	// renewed makes the run claimable again, which is how crash recovery works.
	//
	// Runs in 'compensating' are claimable on purpose: a worker that dies while
	// undoing a transfer leaves the run in that state, and refusing to claim it
	// would strand money mid-reversal forever.
	ClaimRun(ctx context.Context, workerID string, lease time.Duration) (*Run, error)

	// RenewLease extends the lease held by workerID. ErrLeaseLost when the
	// lease moved to another worker.
	RenewLease(ctx context.Context, runID, workerID string, lease time.Duration) error

	// LeaseRun leases one specific run, unlike ClaimRun which takes the oldest
	// available. The API uses it to execute a run inline without racing a
	// worker for it.
	LeaseRun(ctx context.Context, runID, workerID string, lease time.Duration) (*Run, error)

	// ReleaseLease drops the lease so a worker can claim the run immediately
	// instead of waiting for it to expire.
	ReleaseLease(ctx context.Context, runID string) error

	// CancelRun marks a non-terminal run cancelled. Terminal runs return
	// ErrRunTerminal.
	CancelRun(ctx context.Context, runID string) error

	AppendStep(ctx context.Context, s *Step) error
	UpdateStep(ctx context.Context, s *Step) error
	Steps(ctx context.Context, runID string) ([]Step, error)
}

// MemoryStore is an in-process Store for tests and local experimentation.
type MemoryStore struct {
	mu          sync.Mutex
	definitions map[string]map[int]*Definition
	runs        map[string]*Run
	steps       map[string][]Step
	leases      map[string]time.Time
	owners      map[string]string
	order       []string
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		definitions: make(map[string]map[int]*Definition),
		runs:        make(map[string]*Run),
		steps:       make(map[string][]Step),
		leases:      make(map[string]time.Time),
		owners:      make(map[string]string),
	}
}

func (m *MemoryStore) SaveDefinition(_ context.Context, d *Definition) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.saveDefinitionLocked(d)
}

// saveDefinitionLocked is the body shared by the upsert and insert-only paths.
// The caller holds the lock.
func (m *MemoryStore) saveDefinitionLocked(d *Definition) error {
	versions, ok := m.definitions[d.ID]
	if !ok {
		versions = make(map[int]*Definition)
		m.definitions[d.ID] = versions
	}
	if existing, ok := versions[d.Version]; ok && existing.Status != StatusDraft {
		return ErrDefinitionImmutable
	}
	cp := d.CloneGraph()
	versions[d.Version] = cp
	return nil
}

func (m *MemoryStore) Definition(_ context.Context, id string, version int) (*Definition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	versions, ok := m.definitions[id]
	if !ok || len(versions) == 0 {
		return nil, ErrNoDefinition
	}
	if version <= 0 {
		for v := range versions {
			if version == 0 || v > version {
				version = v
			}
		}
	}
	d, ok := versions[version]
	if !ok {
		return nil, ErrNoDefinition
	}
	return d.CloneGraph(), nil
}

func (m *MemoryStore) Definitions(_ context.Context, status string, limit, offset int) ([]*Definition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var latest []*Definition
	for _, versions := range m.definitions {
		var best *Definition
		for _, d := range versions {
			// The filter selects which version represents the family, matching
			// PostgresStore: ?status=active still reports v1 while v2 is a draft.
			if status != "" && d.Status != status {
				continue
			}
			if best == nil || d.Version > best.Version {
				best = d
			}
		}
		if best != nil {
			latest = append(latest, best)
		}
	}
	sort.Slice(latest, func(i, j int) bool {
		if latest[i].Name == latest[j].Name {
			return latest[i].ID < latest[j].ID
		}
		return latest[i].Name < latest[j].Name
	})

	out := make([]*Definition, 0, len(latest))
	for _, d := range latest {
		out = append(out, d.CloneGraph())
	}
	return paginate(out, limit, offset), nil
}

// CreateVersion inserts a new draft version, refusing to overwrite an existing
// one. The memory store enforces it with a map lookup; Postgres with an
// insert-only statement.
func (m *MemoryStore) CreateVersion(_ context.Context, d *Definition) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if versions, ok := m.definitions[d.ID]; ok {
		if _, exists := versions[d.Version]; exists {
			return ErrDefinitionConflict
		}
	}
	return m.saveDefinitionLocked(d)
}

func (m *MemoryStore) DefinitionVersions(_ context.Context, id string) ([]*Definition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	versions, ok := m.definitions[id]
	if !ok || len(versions) == 0 {
		return nil, ErrNoDefinition
	}
	out := make([]*Definition, 0, len(versions))
	for _, d := range versions {
		out = append(out, d.CloneGraph())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version > out[j].Version })
	return out, nil
}

func (m *MemoryStore) SetDefinitionStatus(_ context.Context, id string, version int, status string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	d, ok := m.definitions[id][version]
	if !ok {
		return ErrNoDefinition
	}
	d.Status = status
	return nil
}

func (m *MemoryStore) CreateRun(_ context.Context, r *Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.DefinitionVersion <= 0 {
		return errors.New("workflow: run needs a definition version")
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	m.runs[r.ID] = r.Clone()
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
	return r.Clone(), nil
}

func (m *MemoryStore) UpdateRun(_ context.Context, r *Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.runs[r.ID]
	if !ok {
		return ErrNoRun
	}
	// Mirrors the Postgres guard: a terminal run is frozen, except when the
	// write is part of a reversal.
	if existing.Status.Terminal() && !isCompensationStatus(r.Status) {
		return ErrRunTerminal
	}
	m.runs[r.ID] = r.Clone()
	return nil
}

// isCompensationStatus reports whether a status belongs to the undo path, which
// is allowed to write over a cancelled or failed run.
func isCompensationStatus(s RunStatus) bool {
	return s == RunCompensating || s == RunCompensated
}

func (m *MemoryStore) Runs(_ context.Context, definitionID, status string, limit, offset int) ([]*Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]*Run, 0, len(m.order))
	// Newest first: the caller asking for runs wants the recent ones.
	for i := len(m.order) - 1; i >= 0; i-- {
		r := m.runs[m.order[i]]
		if r == nil {
			continue
		}
		if definitionID != "" && r.DefinitionID != definitionID {
			continue
		}
		if status != "" && string(r.Status) != status {
			continue
		}
		out = append(out, r.Clone())
	}
	return paginate(out, limit, offset), nil
}

func (m *MemoryStore) ClaimRun(_ context.Context, workerID string, lease time.Duration) (*Run, error) {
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
		m.owners[id] = workerID
		r.WorkerID = workerID
		return r.Clone(), nil
	}
	return nil, nil
}

func (m *MemoryStore) RenewLease(_ context.Context, runID, workerID string, lease time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if owner, ok := m.owners[runID]; ok && owner != workerID {
		return ErrLeaseLost
	}
	if _, ok := m.runs[runID]; !ok {
		return ErrNoRun
	}
	m.owners[runID] = workerID
	m.leases[runID] = time.Now().Add(lease)
	return nil
}

func (m *MemoryStore) LeaseRun(_ context.Context, runID, workerID string, lease time.Duration) (*Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	r, ok := m.runs[runID]
	if !ok {
		return nil, ErrNoRun
	}
	if r.Status.Terminal() {
		return nil, ErrRunTerminal
	}
	now := time.Now()
	if until, held := m.leases[runID]; held && until.After(now) && m.owners[runID] != workerID {
		return nil, ErrLeaseLost
	}
	m.leases[runID] = now.Add(lease)
	m.owners[runID] = workerID
	r.WorkerID = workerID
	return r, nil
}

func (m *MemoryStore) ReleaseLease(_ context.Context, runID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	r, ok := m.runs[runID]
	if !ok {
		return ErrNoRun
	}
	if r.Status.Terminal() {
		return ErrRunTerminal
	}
	delete(m.leases, runID)
	delete(m.owners, runID)
	r.WorkerID = ""
	return nil
}

func (m *MemoryStore) CancelRun(_ context.Context, runID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	r, ok := m.runs[runID]
	if !ok {
		return ErrNoRun
	}
	if r.Status.Terminal() {
		return ErrRunTerminal
	}
	// A reversal in progress is not cancellable: stopping it halfway leaves
	// the money moved with no counterpart.
	if r.Status == RunCompensating {
		return ErrRunCompensating
	}
	now := time.Now()
	r.Status = RunCancelled
	r.FinishedAt = &now
	return nil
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

func paginate[T any](in []T, limit, offset int) []T {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(in) {
		return []T{}
	}
	in = in[offset:]
	if limit > 0 && limit < len(in) {
		in = in[:limit]
	}
	return in
}
