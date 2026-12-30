package reconciliation

// The fee check of a stored run. It is computed when asked, from what the run
// paired and the contract the source has now, so correcting a rate shows at once.

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"time"
)

// SetFeeContract stores what was agreed with the provider of a source. An empty
// document removes it.
func (s *Service) SetFeeContract(ctx context.Context, sourceID string, data []byte) (*Source, error) {
	src, err := s.Store.Source(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	src.Config.FeeContract = nil
	if len(data) > 0 {
		if _, err := ParseContract(data, precisionOf(src)); err != nil {
			return nil, err
		}
		src.Config.FeeContract = json.RawMessage(data)
	}
	if err := s.Store.UpdateSource(ctx, src); err != nil {
		return nil, err
	}
	return src, nil
}

func precisionOf(src *Source) int {
	if src.Precision <= 0 {
		return 100
	}
	return src.Precision
}

// CheckRunFees compares the lines of a run with the source's contract. The
// report is nil when the source has none.
func (s *Service) CheckRunFees(ctx context.Context, src *Source, run *Run, cands CandidateSource) (*ContractReport, error) {
	if len(src.Config.FeeContract) == 0 {
		return nil, nil
	}
	precision := precisionOf(src)
	contract, err := ParseContract(src.Config.FeeContract, precision)
	if err != nil {
		return nil, err
	}
	if cands == nil {
		return nil, fmt.Errorf("%w: no ledger candidate source", ErrInvalidSource)
	}

	// The run's own pairs say which lines it saw: a source-wide run must not
	// pick up lines that arrived after it.
	var pairs []*Pair
	seen := map[string]bool{}
	for offset := 0; ; offset += pageSize {
		batch, err := s.Store.Pairs(ctx, run.ID, "", pageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, p := range batch {
			seen[p.RecordID] = true
			// A pair a person confirmed is as certain as one the matcher did.
			status := p.Status
			if status == PairConfirmed {
				status = PairMatched
			}
			pairs = append(pairs, &Pair{ExternalID: p.RecordID, InternalIDs: p.InternalIDs, Status: status})
		}
		if len(batch) < pageSize {
			break
		}
	}
	all, err := s.loadRecords(ctx, src, run.IngestID)
	if err != nil {
		return nil, err
	}
	records := make([]*Record, 0, len(seen))
	for _, rec := range all {
		if seen[rec.ID] {
			// The database hands back instants in its session's zone. Left there,
			// a bare date reads as 21:00 the day before, and dates move by one.
			rec = rec.clone()
			rec.OccurredAt = rec.OccurredAt.UTC()
			records = append(records, rec)
		}
	}

	from, to := recordSpan(records, run.Config.Window)
	pool, err := ledgerPool(ctx, src, cands, precision, from, to)
	if err != nil {
		return nil, fmt.Errorf("load ledger candidates: %w", err)
	}
	ledger := make(map[string]*Record, len(pool))
	entries := make([]*Record, 0, len(pool))
	for _, c := range pool {
		if c == nil || c.Amount == nil {
			continue
		}
		rec := &Record{ID: c.ID, Amount: new(big.Int).Set(c.Amount), Currency: c.Currency,
			OccurredAt: c.OccurredAt.UTC(), Reference: c.Reference, Description: c.Description}
		ledger[c.ID] = rec
		entries = append(entries, rec)
	}

	rejected, err := s.hasRejected(ctx, src.ID, run.IngestID)
	if err != nil {
		return nil, err
	}
	return checkContract(contract, records, ledger, pairs, precision, src.Currency, sourceQuality{
		statementRejected: rejected,
		statementTimed:    carriesTimes(records),
		ledgerTimed:       carriesTimes(entries),
	}), nil
}

// ledgerPool reads the ledger side of a source, scoped to its ledger when the
// provider can.
func ledgerPool(ctx context.Context, src *Source, cands CandidateSource, precision int, from, to time.Time) ([]*Candidate, error) {
	if scoped, ok := cands.(LedgerCandidateSource); ok {
		return scoped.CandidatesForLedger(ctx, src.ScopedLedgerID(), src.Currency, precision, from, to)
	}
	return cands.Candidates(ctx, src.Currency, precision, from, to)
}

// hasRejected reports whether rows of the statement could not be read.
func (s *Service) hasRejected(ctx context.Context, sourceID, ingestID string) (bool, error) {
	if ingestID != "" {
		ing, err := s.Store.Ingest(ctx, ingestID)
		if err != nil {
			return false, err
		}
		return ing.RejectedCount > 0, nil
	}
	ingests, err := s.Store.Ingests(ctx, sourceID, "", pageSize, 0)
	if err != nil {
		return false, err
	}
	for _, ing := range ingests {
		if ing.RejectedCount > 0 {
			return true, nil
		}
	}
	return false, nil
}
