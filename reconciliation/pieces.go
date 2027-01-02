package reconciliation

// A statement that arrives in pieces.
//
// A file is a whole period, and a pass over it may say that a sale is not there. What a
// connector brings is not: the same day comes in one piece at dawn and another the next dawn,
// or one payment at a time when the provider calls. Each piece is matched on its own, so the
// pass has to know what the other pieces already said. Otherwise a sale paid in the first is
// missing from the second, and every sale of the day is missing from every payment.

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// settledBy signs a finding that a later piece answered. Nobody decided it.
const settledBy = "Tract"

const settledWhy = "O pagamento apareceu num extrato que chegou depois."

// TakenCandidate is a ledger entry that a line of another piece already explains.
type TakenCandidate struct {
	ID string
	// Sure is false while the pair waits for somebody to confirm it.
	Sure bool
	// AmountMinor and OccurredAt are of the line that took it.
	AmountMinor int64
	OccurredAt  time.Time
}

// OtherPieces is what the other statements of a source already said about the ledger.
type OtherPieces struct {
	Taken []TakenCandidate
	// Reported are the entries one of them already reported as missing from the statement.
	Reported []string
}

// otherPieces reads what the rest of the source says about the entries this pass may use. A pass
// over the whole source has no other pieces.
func (s *Service) otherPieces(ctx context.Context, run *Run, records []*Record, window time.Duration) (*OtherPieces, error) {
	if run.IngestID == "" {
		return &OtherPieces{}, nil
	}
	// Twice the window: an entry at the edge of the pool may be paired with a line that is as
	// far again on the other side.
	from, to := recordSpan(records, window)
	if window <= 0 {
		window = DefaultWindow
	}
	pieces, err := s.Store.OtherPieces(ctx, run.SourceID, run.IngestID, from.Add(-window), to.Add(window))
	if err != nil {
		return nil, fmt.Errorf("read the other statements of the source: %w", err)
	}
	return pieces, nil
}

// unused leaves out of the pool the entries that another piece already explains: one sale
// answers for one payment. An entry stays when this piece has a line like the one that took it,
// because then it is the same line again, sent in another file or format.
func (p *OtherPieces) unused(pool []*Candidate, records []*Record) []*Candidate {
	type line struct {
		amount int64
		day    string
	}
	day := func(t time.Time) string { return t.UTC().Format(time.DateOnly) }
	here := map[line]bool{}
	for _, r := range records {
		if r.Amount != nil && r.Amount.IsInt64() {
			here[line{r.Amount.Int64(), day(r.OccurredAt)}] = true
		}
	}
	taken := map[string]bool{}
	for _, t := range p.Taken {
		if t.Sure && !here[line{t.AmountMinor, day(t.OccurredAt)}] {
			taken[t.ID] = true
		}
	}
	if len(taken) == 0 {
		return pool
	}
	return slices.DeleteFunc(slices.Clone(pool), func(c *Candidate) bool { return c != nil && taken[c.ID] })
}

// news keeps the entries that no other piece explained or reported.
func (p *OtherPieces) news(orphans []*Candidate) []*Candidate {
	known := map[string]bool{}
	for _, t := range p.Taken {
		known[t.ID] = true
	}
	for _, id := range p.Reported {
		known[id] = true
	}
	return slices.DeleteFunc(orphans, func(c *Candidate) bool { return known[c.ID] })
}

// settleEarlier answers the findings of the other pieces that said an entry was missing, now that
// this one brought its payment.
func (s *Service) settleEarlier(ctx context.Context, run *Run, pairs []*StoredPair) error {
	if run.IngestID == "" {
		return nil
	}
	var ids []string
	for _, p := range pairs {
		if p.Status == PairMatched {
			ids = append(ids, p.InternalIDs...)
		}
	}
	return SettleMissing(ctx, s.Store, run.SourceID, run.ID, ids, s.now())
}

// SettleMissing closes the open findings that say these entries never reached the statement of
// the source, except those of one run.
func SettleMissing(ctx context.Context, store Store, sourceID, exceptRunID string, entryIDs []string, at time.Time) error {
	if len(entryIDs) == 0 {
		return nil
	}
	if _, err := store.SettleMissing(ctx, sourceID, exceptRunID, entryIDs, settledWhy, settledBy, at); err != nil {
		return fmt.Errorf("settle what was missing: %w", err)
	}
	return nil
}

// OtherPieces is the in-memory version of the query in store_postgres_pieces.go.
func (m *MemoryStore) OtherPieces(_ context.Context, sourceID, ingestID string, from, to time.Time) (*OtherPieces, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// The run that speaks for a piece: the last one over it, or over the whole source.
	speaks := func(ingest string) *Run {
		var last *Run
		for _, r := range m.runs {
			if r.SourceID == sourceID && r.Status == RunCompleted && (r.IngestID == ingest || r.IngestID == "") &&
				(last == nil || r.CreatedAt.After(last.CreatedAt) || r.CreatedAt.Equal(last.CreatedAt) && r.ID > last.ID) {
				last = r
			}
		}
		return last
	}
	out, seen := &OtherPieces{}, map[string]bool{}
	for ingest, list := range m.records {
		lines := map[string]*Record{}
		for _, r := range list {
			if r.SourceID == sourceID && !r.OccurredAt.Before(from) && !r.OccurredAt.After(to) {
				lines[r.ID] = r
			}
		}
		run := speaks(ingest)
		if ingest == ingestID || len(lines) == 0 || run == nil {
			continue
		}
		for _, id := range m.pairsByRun[run.ID] {
			p := m.pairs[id]
			line := lines[p.RecordID]
			if line == nil || line.Amount == nil || p.Status != PairMatched && p.Status != PairConfirmed && p.Status != PairReview {
				continue
			}
			for _, entry := range p.InternalIDs {
				out.Taken = append(out.Taken, TakenCandidate{entry, p.Status != PairReview, line.Amount.Int64(), line.OccurredAt})
			}
		}
		if seen[run.ID] {
			continue
		}
		seen[run.ID] = true
		for _, id := range m.exceptionsByRun[run.ID] {
			if e := m.exceptions[id]; e.Kind == ExcOrphanInLedger {
				out.Reported = append(out.Reported, e.InternalIDs...)
			}
		}
	}
	return out, nil
}

// SettleMissing implements Store.
func (m *MemoryStore) SettleMissing(_ context.Context, sourceID, exceptRunID string, entryIDs []string, why, by string, at time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	changed := 0
	for _, e := range m.exceptions {
		if e.SourceID != sourceID || e.RunID == exceptRunID || e.Kind != ExcOrphanInLedger || e.Status != ExcOpen ||
			!slices.ContainsFunc(e.InternalIDs, func(id string) bool { return slices.Contains(entryIDs, id) }) {
			continue
		}
		decidedAt := at
		e.Status, e.Resolution, e.ResolvedBy, e.ResolvedAt = ExcResolved, why, by, &decidedAt
		changed++
	}
	return changed, nil
}
