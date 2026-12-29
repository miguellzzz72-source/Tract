package reconciliation

// The statements that take a set of ids.

import (
	"context"
	"fmt"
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
