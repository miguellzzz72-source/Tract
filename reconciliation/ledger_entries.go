package reconciliation

// Naming the ledger side. Pairs and findings point at ledger entries by an internal id,
// which means nothing to the person deciding about them. This is what they recognise.

import (
	"context"
	"time"
)

// LedgerEntry is how a person recognises one entry of the ledger side.
type LedgerEntry struct {
	// ID is the internal id a pair or a finding carries.
	ID string
	// ExternalID is the identifier the client's own system gave it. A file without one
	// gets a derived id, and a transaction of the internal ledger has none.
	ExternalID  string
	Reference   string
	Description string
	OccurredAt  time.Time
}

// LedgerEntrySource is an optional capability of a CandidateSource: one whose candidates
// are not in the account's own store has to name them itself. Ids it does not know are
// left out.
type LedgerEntrySource interface {
	LedgerEntries(ctx context.Context, ids []string) ([]*LedgerEntry, error)
}

// LedgerEntries names imported entries by their internal id.
func (m *MemoryStore) LedgerEntries(_ context.Context, ids []string) ([]*LedgerEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	out := make([]*LedgerEntry, 0, len(ids))
	for _, c := range m.candidates {
		if wanted[c.ID] {
			out = append(out, &LedgerEntry{ID: c.ID, ExternalID: c.ExternalID, Reference: c.Reference,
				Description: c.Description, OccurredAt: c.OccurredAt})
		}
	}
	return out, nil
}
