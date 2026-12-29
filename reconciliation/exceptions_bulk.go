package reconciliation

// Deciding many findings with one note. A first reconciliation can leave hundreds with
// the same explanation, and closing them one by one teaches people to stop reading.

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// MaxBulkFindings bounds one bulk decision. Beyond it the caller sends another request,
// so nobody signs for more than they were shown a count of. The console repeats it in
// selection.js.
const MaxBulkFindings = 1000

// checkResolution refuses a decision that would say nothing to whoever audits it.
func checkResolution(status, resolution string) error {
	if status != ExcResolved && status != ExcIgnored {
		return fmt.Errorf("%w: %s", ErrInvalidDecision, status)
	}
	if strings.TrimSpace(resolution) == "" {
		return fmt.Errorf("%w: a resolution must say what was done", ErrInvalidDecision)
	}
	return nil
}

// ResolveExceptions records one decision on several findings of a run and reports how
// many it changed. See Store.
func (m *MemoryStore) ResolveExceptions(_ context.Context, runID string, ids []string, status, resolution string, actor Actor, at time.Time) (int, error) {
	if err := checkResolution(status, resolution); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	changed := 0
	for _, id := range m.exceptionsByRun[runID] {
		e := m.exceptions[id]
		if e == nil || !wanted[id] || e.Status != ExcOpen {
			continue
		}
		decidedAt := at
		e.Status = status
		e.Resolution = resolution
		e.ResolvedBy = strings.TrimSpace(actor.Name)
		e.ResolvedByKey = strings.TrimSpace(actor.Key)
		e.ResolvedAt = &decidedAt
		changed++
	}
	return changed, nil
}
