package reconciliation

// The statements that take a set of ids.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"
)

// LedgerEntries names imported entries by their internal id. The id is derived from the
// client's own, so two accounts can hold the same one: the owner is part of the key.
func (s *PostgresStore) LedgerEntries(ctx context.Context, ids []string) ([]*LedgerEntry, error) {
	out := make([]*LedgerEntry, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, external_id, reference, description, occurred_at
		FROM tract.reconciliation_candidates
		WHERE owner_id = $1 AND id = ANY($2)`, s.owner, pq.Array(ids))
	if err != nil {
		return nil, fmt.Errorf("ledger entries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.ID, &e.ExternalID, &e.Reference, &e.Description, &e.OccurredAt); err != nil {
			return nil, fmt.Errorf("ledger entries: %w", err)
		}
		out = append(out, &e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ledger entries: %w", err)
	}
	return out, nil
}

// ResolveExceptions is one statement, so it happens entirely or not at all, and the
// guard in its WHERE clause keeps a decision somebody else made a moment earlier.
func (s *PostgresStore) ResolveExceptions(ctx context.Context, runID string, ids []string, status, resolution string, actor Actor, at time.Time) (int, error) {
	if err := checkResolution(status, resolution); err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_exceptions
		SET status = $4, resolution = $5, resolved_by = $6, resolved_by_key = $7, resolved_at = $8
		WHERE owner_id = $1 AND run_id = $2 AND id = ANY($3) AND status = 'open'`,
		s.owner, runID, pq.Array(ids), status, resolution,
		strings.TrimSpace(actor.Name), strings.TrimSpace(actor.Key), at)
	if err != nil {
		return 0, fmt.Errorf("resolve exceptions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("resolve exceptions: %w", err)
	}
	return int(n), nil
}

// withoutStoredRecords drops the rows already stored under their anonymous id. Only a
// file with composite columns has any, so most uploads ask nothing.
func (s *PostgresStore) withoutStoredRecords(ctx context.Context, records []*Record) ([]*Record, error) {
	var sources, ids []string
	for _, r := range records {
		if r.anonymousID != "" {
			sources = append(sources, r.SourceID)
			ids = append(ids, r.ExternalID, r.anonymousID)
		}
	}
	if len(ids) == 0 {
		return records, nil
	}
	slices.Sort(sources)
	rows, err := s.db.QueryContext(ctx, `
		SELECT source_id, external_id
		FROM tract.reconciliation_records
		WHERE owner_id = $1 AND source_id = ANY($2) AND external_id = ANY($3)`,
		s.owner, pq.Array(slices.Compact(sources)), pq.Array(ids))
	if err != nil {
		return nil, fmt.Errorf("look up stored records: %w", err)
	}
	defer func() { _ = rows.Close() }()

	known := map[string]bool{}
	for rows.Next() {
		var source, id string
		if err := rows.Scan(&source, &id); err != nil {
			return nil, fmt.Errorf("look up stored records: %w", err)
		}
		known[seenKey(source, id)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("look up stored records: %w", err)
	}
	return withoutStored(records, recordIdentities(records), known), nil
}

// withoutStoredCandidates is withoutStoredRecords for imported ledger entries.
func (s *PostgresStore) withoutStoredCandidates(ctx context.Context, tx *sql.Tx, candidates []*StoredCandidate) ([]*StoredCandidate, error) {
	var ids []string
	for _, c := range candidates {
		if c != nil && c.anonymousID != "" {
			ids = append(ids, c.ExternalID, c.anonymousID)
		}
	}
	if len(ids) == 0 {
		return candidates, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT external_id
		FROM tract.reconciliation_candidates
		WHERE owner_id = $1 AND external_id = ANY($2)`, s.owner, pq.Array(ids))
	if err != nil {
		return nil, fmt.Errorf("look up stored candidates: %w", err)
	}
	defer func() { _ = rows.Close() }()

	known := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("look up stored candidates: %w", err)
		}
		known[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("look up stored candidates: %w", err)
	}
	return withoutStored(candidates, candidateIdentities(candidates), known), nil
}
