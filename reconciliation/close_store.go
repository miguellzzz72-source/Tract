/*
Copyright 2024 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package reconciliation

// The in-memory half of the close store.
//
// A close has one invariant that matters more than the others and it lives
// here as well as in the database: one close per run. A close is a signed
// statement about a moment, so a second one does not correct the first — it
// replaces it, and the first signature disappears. Refusing the second write is
// the only way the record stays a record.

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// clone copies a close, including the amounts and the identifier lists it owns.
//
// Every store hands out copies. Without this, a caller that reads a close and
// adjusts a total in place would rewrite history in the map, and the immutable
// snapshot would stop being immutable the first time somebody was careless.
func (c *Close) clone() *Close {
	out := *c
	out.StatementTotal = copyAmount(c.StatementTotal)
	out.LedgerTotal = copyAmount(c.LedgerTotal)
	out.Difference = copyAmount(c.Difference)
	out.AdjustmentTotal = copyAmount(c.AdjustmentTotal)
	out.Residual = copyAmount(c.Residual)
	out.OpenExceptionIDs = append([]string(nil), c.OpenExceptionIDs...)
	out.ApprovedAdjustmentIDs = append([]string(nil), c.ApprovedAdjustmentIDs...)
	return &out
}

// copyAmount copies a nullable amount.
func copyAmount(v *big.Int) *big.Int {
	if v == nil {
		return nil
	}
	return new(big.Int).Set(v)
}

// CreateClose stores a signed close.
func (m *MemoryStore) CreateClose(_ context.Context, c *Close) error {
	if c == nil {
		return fmt.Errorf("%w: nil close", ErrCloseBlocked)
	}
	if err := validateClose(c); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if existing, ok := m.closeByRun[c.RunID]; ok {
		return fmt.Errorf("%w: run %s was closed by %s as %s",
			ErrAlreadyClosed, c.RunID, m.closes[existing].ClosedBy, existing)
	}
	if c.ID == "" {
		c.ID = newID("cls_")
	}
	if _, ok := m.closes[c.ID]; ok {
		return fmt.Errorf("%w: close %s", ErrAlreadyExists, c.ID)
	}
	c.Status = CloseClosed

	m.closes[c.ID] = c.clone()
	m.closeByRun[c.RunID] = c.ID
	m.closeOrder = append(m.closeOrder, c.ID)
	return nil
}

// Close returns one close by its own identifier.
func (m *MemoryStore) Close(_ context.Context, id string) (*Close, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.closes[id]
	if !ok {
		return nil, ErrNoClose
	}
	return c.clone(), nil
}

// CloseForRun returns the close of one run, or ErrNoClose when it has none.
//
// ErrNoClose here is an answer, not a failure: "this run is not closed yet" is
// the normal state of a run, and the caller distinguishes it with errors.Is.
func (m *MemoryStore) CloseForRun(_ context.Context, runID string) (*Close, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	id, ok := m.closeByRun[runID]
	if !ok {
		return nil, ErrNoClose
	}
	c, ok := m.closes[id]
	if !ok {
		return nil, ErrNoClose
	}
	return c.clone(), nil
}

// Closes lists closes, newest first.
func (m *MemoryStore) Closes(_ context.Context, sourceID string, limit, offset int) ([]*Close, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]*Close, 0, len(m.closeOrder))
	for _, id := range m.closeOrder {
		c := m.closes[id]
		if c == nil {
			continue
		}
		if sourceID != "" && c.SourceID != sourceID {
			continue
		}
		out = append(out, c.clone())
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].ClosedAt.Equal(out[j].ClosedAt) {
			return out[i].ClosedAt.After(out[j].ClosedAt)
		}
		return out[i].ID > out[j].ID
	})
	return paginate(out, limit, offset), nil
}

// validateClose refuses a close that cannot be a record.
//
// The checks mirror the database constraints rather than duplicating them for
// their own sake: the in-memory store is what the tests exercise, and a test
// that passes against a store with weaker rules than production proves nothing
// about production.
func validateClose(c *Close) error {
	if strings.TrimSpace(c.RunID) == "" {
		return fmt.Errorf("%w: a close must name the run it closes", ErrCloseBlocked)
	}
	if strings.TrimSpace(c.ClosedBy) == "" {
		return fmt.Errorf("%w: a close must name who signed it", ErrMissingActor)
	}
	if c.Status != "" && c.Status != CloseClosed {
		// There is no state machine here. A close is signed or it does not
		// exist, and a "pending close" is a run that is not closed.
		return fmt.Errorf("%w: a close is %s, not %q", ErrCloseBlocked, CloseClosed, c.Status)
	}
	if c.ClosedAt.IsZero() {
		return fmt.Errorf("%w: a close must record when it was signed", ErrCloseBlocked)
	}
	if c.PeriodStart.IsZero() || c.PeriodEnd.IsZero() {
		return fmt.Errorf("%w: a close must name the period it covers", ErrCloseBlocked)
	}
	if c.PeriodEnd.Before(c.PeriodStart) {
		return fmt.Errorf("%w: the period ends before it starts", ErrCloseBlocked)
	}
	if c.Precision < 1 {
		return fmt.Errorf("%w: the close has no precision", ErrCloseBlocked)
	}
	for _, v := range []*big.Int{c.StatementTotal, c.LedgerTotal, c.Difference, c.AdjustmentTotal, c.Residual} {
		if v == nil {
			return fmt.Errorf("%w: the close is missing part of its arithmetic", ErrCloseBlocked)
		}
	}
	// The residual is defined, not stored independently. Recomputing it here
	// means a close whose numbers were edited after signing is refused instead
	// of persisted as a record that does not add up.
	want := new(big.Int).Sub(c.Difference, c.AdjustmentTotal)
	if c.Residual.Cmp(want) != 0 {
		return fmt.Errorf("%w: the residual does not follow from the difference and the adjustments",
			ErrCloseBlocked)
	}
	if c.Residual.Sign() != 0 && strings.TrimSpace(c.Note) == "" {
		return fmt.Errorf("%w: %s", ErrCloseNeedsNote, FormatAmount(c.Residual, c.Precision))
	}
	return nil
}
