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

// The in-memory implementation of the adjustment store, kept beside the
// matching one for the same reason: two implementations force the interface to
// describe behaviour instead of SQL, and the invariants get tested without a
// database.

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// SaveAdjustmentRule stores a rule.
func (m *MemoryStore) SaveAdjustmentRule(_ context.Context, r *AdjustmentRule) error {
	if r == nil {
		return fmt.Errorf("%w: nil rule", ErrInvalidRule)
	}
	if err := r.Validate(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if r.ID == "" {
		r.ID = newID("arule_")
	}
	now := time.Now()
	if r.CreatedAt.IsZero() {
		r.CreatedAt = now
	}
	r.UpdatedAt = now

	if _, exists := m.adjRules[r.ID]; !exists {
		m.adjRuleOrder = append(m.adjRuleOrder, r.ID)
	}
	m.adjRules[r.ID] = r.clone()
	return nil
}

// AdjustmentRule returns one rule.
func (m *MemoryStore) AdjustmentRule(_ context.Context, id string) (*AdjustmentRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	r, ok := m.adjRules[id]
	if !ok {
		return nil, ErrNoRule
	}
	return r.clone(), nil
}

// AdjustmentRules lists rules, newest first within name order.
func (m *MemoryStore) AdjustmentRules(_ context.Context, sourceID, kind string, activeOnly bool, limit, offset int) ([]*AdjustmentRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]*AdjustmentRule, 0, len(m.adjRuleOrder))
	for _, id := range m.adjRuleOrder {
		r := m.adjRules[id]
		if r == nil {
			continue
		}
		if activeOnly && !r.Active {
			continue
		}
		if sourceID != "" && r.SourceID != "" && r.SourceID != sourceID {
			continue
		}
		if kind != "" && r.Kind != kind {
			continue
		}
		out = append(out, r.clone())
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return paginate(out, limit, offset), nil
}

// DeactivateAdjustmentRule switches a rule off without deleting it.
//
// Rules are never deleted: a draft that was prepared under one has to keep
// pointing at the permission it was prepared under.
func (m *MemoryStore) DeactivateAdjustmentRule(_ context.Context, id string, at time.Time) (*AdjustmentRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	r, ok := m.adjRules[id]
	if !ok {
		return nil, ErrNoRule
	}
	r.Active = false
	r.UpdatedAt = at
	return r.clone(), nil
}

// SaveAdjustment stores a prepared entry.
//
// Two invariants live here rather than in the caller, because both of them are
// about money that would otherwise move twice:
//
//   - the entry balances, and
//   - a finding has at most one live draft.
func (m *MemoryStore) SaveAdjustment(_ context.Context, a *AdjustmentDraft) error {
	if a == nil {
		return fmt.Errorf("%w: nil adjustment", ErrInvalidDecision)
	}
	if bal := a.Balance(); bal.Sign() != 0 {
		return fmt.Errorf("%w: the entry does not balance (%s)", ErrInvalidDecision, bal.String())
	}
	if len(a.Lines) == 0 {
		return fmt.Errorf("%w: the entry has no lines", ErrInvalidDecision)
	}
	if a.Status != "" && a.Status != AdjDraft {
		// A decision carries a signature. Letting a caller insert an approved
		// row directly would produce an entry nobody authorised.
		return fmt.Errorf("%w: a new entry must be a draft, not %s", ErrInvalidDecision, a.Status)
	}
	if a.PostingDate.IsZero() {
		return fmt.Errorf("%w: the entry has no posting date", ErrInvalidDecision)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, id := range m.adjByException[a.ExceptionID] {
		existing := m.adjustments[id]
		if existing == nil || existing.Status == AdjRejected {
			continue
		}
		return fmt.Errorf("%w: %s", ErrAdjustmentExists, existing.ID)
	}

	if a.ID == "" {
		a.ID = newID("adj_")
	}
	if a.PreparedAt.IsZero() {
		a.PreparedAt = time.Now()
	}
	a.Status = AdjDraft
	if _, exists := m.adjustments[a.ID]; exists {
		return fmt.Errorf("%w: adjustment %s", ErrAlreadyExists, a.ID)
	}

	m.adjustments[a.ID] = a.clone()
	m.adjByRun[a.RunID] = append(m.adjByRun[a.RunID], a.ID)
	m.adjByException[a.ExceptionID] = append(m.adjByException[a.ExceptionID], a.ID)
	return nil
}

// Adjustment returns one draft.
func (m *MemoryStore) Adjustment(_ context.Context, id string) (*AdjustmentDraft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	a, ok := m.adjustments[id]
	if !ok {
		return nil, ErrNoAdjustment
	}
	return a.clone(), nil
}

// AdjustmentsByRun lists a run's drafts, newest first.
func (m *MemoryStore) AdjustmentsByRun(_ context.Context, runID, status string, limit, offset int) ([]*AdjustmentDraft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]*AdjustmentDraft, 0, len(m.adjByRun[runID]))
	for _, id := range m.adjByRun[runID] {
		a := m.adjustments[id]
		if a == nil {
			continue
		}
		if status != "" && a.Status != status {
			continue
		}
		out = append(out, a.clone())
	}
	sortDrafts(out)
	return paginate(out, limit, offset), nil
}

// AdjustmentsByException lists every draft ever prepared for one finding, so a
// rejection and the retry after it are both visible.
func (m *MemoryStore) AdjustmentsByException(_ context.Context, exceptionID string) ([]*AdjustmentDraft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]*AdjustmentDraft, 0, len(m.adjByException[exceptionID]))
	for _, id := range m.adjByException[exceptionID] {
		if a := m.adjustments[id]; a != nil {
			out = append(out, a.clone())
		}
	}
	sortDrafts(out)
	return out, nil
}

// ApproveAdjustment records that a named, authorised human allowed the entry to
// be posted.
//
// The rule is re-read here rather than trusted from preparation time. Who may
// approve is a permission, and a permission checked once at the start of a
// workflow is a permission that outlives its revocation.
func (m *MemoryStore) ApproveAdjustment(_ context.Context, id, approver string, at time.Time) (*AdjustmentDraft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	a, ok := m.adjustments[id]
	if !ok {
		return nil, ErrNoAdjustment
	}
	if a.Status != AdjDraft {
		return nil, fmt.Errorf("%w: the entry is %s", ErrAdjustmentDecided, a.Status)
	}
	if strings.TrimSpace(approver) == "" {
		return nil, fmt.Errorf("%w: an approval must name who gave it", ErrNotAuthorized)
	}
	rule, ok := m.adjRules[a.RuleID]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoRule, a.RuleID)
	}
	if !rule.allows(approver) {
		return nil, fmt.Errorf("%w: %q is not on the approver list of rule %s",
			ErrNotAuthorized, approver, rule.ID)
	}

	a.Status = AdjApproved
	a.ApprovedBy = strings.TrimSpace(approver)
	approved := at
	a.ApprovedAt = &approved
	return a.clone(), nil
}

// RejectAdjustment records a refusal. A reason is required for the same reason a
// closure needs one: "rejected" alone tells the next person nothing.
func (m *MemoryStore) RejectAdjustment(_ context.Context, id, reviewer, reason string, at time.Time) (*AdjustmentDraft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	a, ok := m.adjustments[id]
	if !ok {
		return nil, ErrNoAdjustment
	}
	if a.Status != AdjDraft {
		return nil, fmt.Errorf("%w: the entry is %s", ErrAdjustmentDecided, a.Status)
	}
	if strings.TrimSpace(reviewer) == "" {
		return nil, fmt.Errorf("%w: a rejection must name who gave it", ErrNotAuthorized)
	}
	if strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("%w: a rejection must say why", ErrInvalidDecision)
	}

	a.Status = AdjRejected
	a.RejectedBy = strings.TrimSpace(reviewer)
	a.Rejection = strings.TrimSpace(reason)
	rejected := at
	a.RejectedAt = &rejected
	return a.clone(), nil
}

// sortDrafts orders drafts deterministically: newest first, id as the tie-break.
func sortDrafts(list []*AdjustmentDraft) {
	sort.SliceStable(list, func(i, j int) bool {
		if !list[i].PreparedAt.Equal(list[j].PreparedAt) {
			return list[i].PreparedAt.After(list[j].PreparedAt)
		}
		return list[i].ID > list[j].ID
	})
}
