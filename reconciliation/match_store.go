package reconciliation

// A matching run is one pass of the matcher over a set of records, kept with
// every pair it proposed and the reasoning behind it.
//
// The run is stored rather than recomputed because a close is an audit: months
// later, someone has to be able to see what the matcher saw, what it decided,
// and who overrode it. Recomputing would answer a different question — what the
// matcher would decide today, against a ledger that has moved.

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// Run statuses.
const (
	RunPending   = "pending"
	RunRunning   = "running"
	RunCompleted = "completed"
	RunFailed    = "failed"
)

// Pair review statuses, extending the matcher's own.
const (
	// PairConfirmed is a pair a human accepted. It is the only status that
	// means "this reconciliation is agreed".
	PairConfirmed = "confirmed"
	// PairRejected is a pair a human refused. The record goes back to the pool.
	PairRejected = "rejected"
	// PairUnmatched is a record the matcher could not explain at all. It is
	// stored as a pair with no ledger side so a run describes every record it
	// saw: a count tells an operator how much is open, not which line.
	PairUnmatched = "unmatched"
)

// RunConfig is the matcher configuration as it was used, stored with the run so
// the outcome can be reproduced.
type RunConfig struct {
	// Tolerance is a decimal string in major units, e.g. "2.90". It is parsed
	// against the source precision when the run starts, never earlier.
	Tolerance string `json:"tolerance,omitempty"`
	// TolerancePercent is a proportional tolerance in percent of the record
	// amount, e.g. "4" for 4%, added to Tolerance. It covers fee shapes that
	// are a percentage plus a fixed cent amount; empty disables it.
	TolerancePercent string        `json:"tolerance_percent,omitempty"`
	Window           time.Duration `json:"window_ns,omitempty"`
	MinScore         int           `json:"min_score,omitempty"`
	AutoScore        int           `json:"auto_score,omitempty"`
	AllowGroups      bool          `json:"allow_groups,omitempty"`
	MaxGroupSize     int           `json:"max_group_size,omitempty"`
}

// Run is one matching pass.
type Run struct {
	ID           string     `json:"run_id"`
	SourceID     string     `json:"source_id"`
	IngestID     string     `json:"ingest_id,omitempty"`
	Status       string     `json:"status"`
	Config       RunConfig  `json:"config"`
	Matched      int        `json:"matched"`
	Review       int        `json:"review"`
	Ambiguous    int        `json:"ambiguous"`
	Unmatched    int        `json:"unmatched"`
	RecordCount  int        `json:"record_count"`
	CandidateCnt int        `json:"candidate_count"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

// StoredPair is a proposed pair with its explanation and review state.
type StoredPair struct {
	ID       string `json:"pair_id"`
	RunID    string `json:"run_id"`
	SourceID string `json:"source_id"`
	RecordID string `json:"record_id"`
	// ExternalID is the provider's identifier, carried here so a reviewer does
	// not need a second request to know which row they are looking at.
	ExternalID  string        `json:"external_id"`
	InternalIDs []string      `json:"internal_ids"`
	Score       int           `json:"score"`
	Status      string        `json:"status"`
	Signals     []Signal      `json:"signals"`
	AmountDiff  *big.Int      `json:"-"`
	TimeDiff    time.Duration `json:"-"`
	Grouped     bool          `json:"grouped"`
	ReviewedBy  string        `json:"reviewed_by,omitempty"`
	// ReviewedByKey is the API key that authenticated the decision, when the
	// deployment uses named keys. Empty means the master key, which names nobody.
	// The declaration and the credential answer different questions; see Actor.
	ReviewedByKey string     `json:"reviewed_by_key,omitempty"`
	ReviewedAt    *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// Counts is the tally of one run's outcome.
type Counts struct {
	Matched   int
	Review    int
	Ambiguous int
	Unmatched int
}

// Tally counts the pairs by status.
func Tally(pairs []*Pair) Counts {
	var c Counts
	for _, p := range pairs {
		switch p.Status {
		case PairMatched:
			c.Matched++
		case PairAmbiguous:
			c.Ambiguous++
		default:
			c.Review++
		}
	}
	return c
}

// --- store ----------------------------------------------------------------

// CreateRun stores a run.
func (m *MemoryStore) CreateRun(_ context.Context, r *Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := requireParent(m, m.sources, r.SourceID, ErrNoSource); err != nil {
		return err
	}
	if err := requireParent(m, m.ingests, r.IngestID, ErrNoIngest); err != nil {
		return err
	}
	if _, ok := m.runs[r.ID]; ok {
		return fmt.Errorf("%w: run %s", ErrAlreadyExists, r.ID)
	}
	m.runs[r.ID] = r.clone()
	return nil
}

// UpdateRun replaces a stored run.
func (m *MemoryStore) UpdateRun(_ context.Context, r *Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[r.ID]; !ok {
		return ErrNoRun
	}
	m.runs[r.ID] = r.clone()
	return nil
}

// Run returns one run.
func (m *MemoryStore) Run(_ context.Context, id string) (*Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	if !ok {
		return nil, ErrNoRun
	}
	return r.clone(), nil
}

// Runs lists runs, newest first.
func (m *MemoryStore) Runs(_ context.Context, sourceID, status string, limit, offset int) ([]*Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Run, 0, len(m.runs))
	for _, r := range m.runs {
		if sourceID != "" && r.SourceID != sourceID {
			continue
		}
		if status != "" && r.Status != status {
			continue
		}
		out = append(out, r.clone())
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return paginate(out, limit, offset), nil
}

// SavePairs stores the pairs of a run.
func (m *MemoryStore) SavePairs(_ context.Context, runID string, pairs []*StoredPair) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[runID]; !ok {
		return ErrNoRun
	}
	for _, p := range pairs {
		if err := m.requireRunChild(p.SourceID, p.RecordID); err != nil {
			return err
		}
	}
	for _, p := range pairs {
		if p.ID == "" {
			p.ID = newID("pair_")
		}
		if p.CreatedAt.IsZero() {
			p.CreatedAt = time.Now()
		}
		if _, exists := m.pairs[p.ID]; exists {
			return fmt.Errorf("%w: pair %s", ErrAlreadyExists, p.ID)
		}
		m.pairs[p.ID] = p.clone()
		m.pairsByRun[runID] = append(m.pairsByRun[runID], p.ID)
	}
	return nil
}

// requireRunChild checks the source and record a pair or a finding names. The
// caller holds m.mu.
func (m *MemoryStore) requireRunChild(sourceID, recordID string) error {
	if err := requireParent(m, m.sources, sourceID, ErrNoSource); err != nil {
		return err
	}
	if !m.strict() || recordID == "" {
		return nil
	}
	for _, batch := range m.records {
		for _, r := range batch {
			if r.ID == recordID {
				return nil
			}
		}
	}
	return ErrNoRecord
}

// Pairs lists the pairs of a run, best score first.
func (m *MemoryStore) Pairs(_ context.Context, runID, status string, limit, offset int) ([]*StoredPair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := m.pairsByRun[runID]
	out := make([]*StoredPair, 0, len(ids))
	for _, id := range ids {
		p := m.pairs[id]
		if p == nil {
			continue
		}
		if status != "" && p.Status != status {
			continue
		}
		out = append(out, p.clone())
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	return paginate(out, limit, offset), nil
}

// Pair returns one pair.
func (m *MemoryStore) Pair(_ context.Context, id string) (*StoredPair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pairs[id]
	if !ok {
		return nil, ErrNoPair
	}
	return p.clone(), nil
}

// ReviewPair records a human decision on a pair.
//
// Only a proposed pair can be reviewed: confirming a rejected pair, or rejecting
// a confirmed one, would rewrite a decision someone already made and signed.
func (m *MemoryStore) ReviewPair(_ context.Context, id, status string, actor Actor, at time.Time) (*StoredPair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pairs[id]
	if !ok {
		return nil, ErrNoPair
	}
	if !isReviewable(p.Status) {
		return nil, fmt.Errorf("%w: pair is %s", ErrPairReviewed, p.Status)
	}
	if !isDecision(status) {
		return nil, fmt.Errorf("%w: %s", ErrInvalidDecision, status)
	}
	p.Status = status
	p.ReviewedBy = strings.TrimSpace(actor.Name)
	p.ReviewedByKey = strings.TrimSpace(actor.Key)
	p.ReviewedAt = &at
	return p.clone(), nil
}

// RecordsBySource lists records across every ingest of a source.
func (m *MemoryStore) RecordsBySource(_ context.Context, sourceID string, limit, offset int) ([]*Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Record, 0, len(m.records))
	for _, batch := range m.records {
		for _, r := range batch {
			if r.SourceID == sourceID {
				out = append(out, r.clone())
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].OccurredAt.Equal(out[j].OccurredAt) {
			return out[i].OccurredAt.Before(out[j].OccurredAt)
		}
		return out[i].ID < out[j].ID
	})
	return paginate(out, limit, offset), nil
}

// isReviewable reports whether a pair still awaits a human decision.
func isReviewable(status string) bool {
	switch status {
	case PairMatched, PairReview, PairAmbiguous:
		return true
	}
	return false
}

// isDecision reports whether a status is a human verdict.
func isDecision(status string) bool {
	return status == PairConfirmed || status == PairRejected
}

// clone copies a run so callers cannot mutate stored state.
func (r *Run) clone() *Run {
	out := *r
	if r.FinishedAt != nil {
		t := *r.FinishedAt
		out.FinishedAt = &t
	}
	return &out
}

// clone copies a pair, including the slices and big.Int it owns.
func (p *StoredPair) clone() *StoredPair {
	out := *p
	if p.InternalIDs != nil {
		out.InternalIDs = append([]string(nil), p.InternalIDs...)
	}
	if p.Signals != nil {
		out.Signals = append([]Signal(nil), p.Signals...)
	}
	if p.AmountDiff != nil {
		out.AmountDiff = new(big.Int).Set(p.AmountDiff)
	}
	if p.ReviewedAt != nil {
		t := *p.ReviewedAt
		out.ReviewedAt = &t
	}
	return &out
}

// --- exceptions ------------------------------------------------------------

// SaveExceptions stores the exceptions of a run in one go.
func (m *MemoryStore) SaveExceptions(_ context.Context, runID string, list []*Exception) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[runID]; !ok {
		return ErrNoRun
	}
	for _, e := range list {
		if err := m.requireRunChild(e.SourceID, e.RecordID); err != nil {
			return err
		}
	}
	for _, e := range list {
		if e.ID == "" {
			e.ID = newID("exc_")
		}
		if e.CreatedAt.IsZero() {
			e.CreatedAt = time.Now()
		}
		if _, exists := m.exceptions[e.ID]; exists {
			return fmt.Errorf("%w: exception %s", ErrAlreadyExists, e.ID)
		}
		m.exceptions[e.ID] = e.clone()
		m.exceptionsByRun[runID] = append(m.exceptionsByRun[runID], e.ID)
	}
	return nil
}

// Exceptions lists a run's exceptions, most urgent first.
func (m *MemoryStore) Exceptions(_ context.Context, runID, status, kind string, limit, offset int) ([]*Exception, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Exception, 0, len(m.exceptionsByRun[runID]))
	for _, id := range m.exceptionsByRun[runID] {
		e := m.exceptions[id]
		if e == nil {
			continue
		}
		if status != "" && e.Status != status {
			continue
		}
		if kind != "" && e.Kind != kind {
			continue
		}
		out = append(out, e.clone())
	}
	sortExceptions(out)
	return paginate(out, limit, offset), nil
}

// Exception returns one exception.
func (m *MemoryStore) Exception(_ context.Context, id string) (*Exception, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.exceptions[id]
	if !ok {
		return nil, ErrNoException
	}
	return e.clone(), nil
}

// ResolveException records a human decision on an exception.
//
// Like a pair review, the decision is final: an exception is a finding, and
// re-deciding it would erase who cleared it and why.
func (m *MemoryStore) ResolveException(_ context.Context, id, status, resolution string, actor Actor, at time.Time) (*Exception, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.exceptions[id]
	if !ok {
		return nil, ErrNoException
	}
	if e.Status != ExcOpen {
		return nil, fmt.Errorf("%w: exception is %s", ErrExceptionClosed, e.Status)
	}
	if status != ExcResolved && status != ExcIgnored {
		return nil, fmt.Errorf("%w: %s", ErrInvalidDecision, status)
	}
	if strings.TrimSpace(resolution) == "" {
		return nil, fmt.Errorf("%w: a resolution must say what was done", ErrInvalidDecision)
	}
	e.Status = status
	e.Resolution = resolution
	e.ResolvedBy = strings.TrimSpace(actor.Name)
	e.ResolvedByKey = strings.TrimSpace(actor.Key)
	e.ResolvedAt = &at
	return e.clone(), nil
}

// CountExceptions returns how many exceptions of each severity a run has, so a
// dashboard does not need to page through them.
func (m *MemoryStore) CountExceptions(_ context.Context, runID string) (map[string]int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]int{SeverityHigh: 0, SeverityMedium: 0, SeverityLow: 0}
	for _, id := range m.exceptionsByRun[runID] {
		e := m.exceptions[id]
		if e == nil || e.Status != ExcOpen {
			continue
		}
		out[e.Severity]++
	}
	return out, nil
}

// clone copies an exception, including the slices and big.Int it owns.
func (e *Exception) clone() *Exception {
	out := *e
	if e.InternalIDs != nil {
		out.InternalIDs = append([]string(nil), e.InternalIDs...)
	}
	if e.Amount != nil {
		out.Amount = new(big.Int).Set(e.Amount)
	}
	if e.ResolvedAt != nil {
		t := *e.ResolvedAt
		out.ResolvedAt = &t
	}
	return &out
}
