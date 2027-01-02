package reconciliation

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// speaks names, for each other piece of a source with a line in the period, the run that speaks
// for it: the last one over that piece, or over the whole source when that came later.
const speaks = `
	WITH whole AS (
		SELECT id, created_at FROM tract.reconciliation_runs
		WHERE owner_id = $1 AND source_id = $2 AND status = 'completed' AND ingest_id IS NULL
		ORDER BY created_at DESC, id DESC LIMIT 1
	), pieces AS (
		SELECT DISTINCT ingest_id FROM tract.reconciliation_records
		WHERE owner_id = $1 AND source_id = $2 AND ingest_id <> $3 AND occurred_at BETWEEN $4 AND $5
	), speaks AS (
		SELECT p.ingest_id, CASE WHEN own.id IS NULL OR whole.created_at > own.created_at THEN whole.id ELSE own.id END AS run_id
		FROM pieces p
		LEFT JOIN whole ON TRUE
		LEFT JOIN LATERAL (
			SELECT r.id, r.created_at FROM tract.reconciliation_runs r
			WHERE r.owner_id = $1 AND r.ingest_id = p.ingest_id AND r.status = 'completed'
			ORDER BY r.created_at DESC, r.id DESC LIMIT 1
		) own ON TRUE
	)`

// OtherPieces implements Store.
func (s *PostgresStore) OtherPieces(ctx context.Context, sourceID, ingestID string, from, to time.Time) (*OtherPieces, error) {
	out := &OtherPieces{}
	args := []any{s.owner, sourceID, ingestID, from, to}
	err := s.eachRow(ctx, speaks+`
		SELECT unnest(p.internal_ids), p.status <> 'review', r.amount_minor, r.occurred_at
		FROM speaks
		JOIN tract.reconciliation_records r ON r.ingest_id = speaks.ingest_id AND r.occurred_at BETWEEN $4 AND $5
		JOIN tract.reconciliation_pairs p ON p.run_id = speaks.run_id AND p.record_id = r.id
		WHERE p.owner_id = $1 AND p.status IN ('matched', 'confirmed', 'review')`, args, func(rows *sql.Rows) error {
		var t TakenCandidate
		if err := rows.Scan(&t.ID, &t.Sure, &t.AmountMinor, &t.OccurredAt); err != nil {
			return err
		}
		out.Taken = append(out.Taken, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("entries taken by other statements: %w", err)
	}
	err = s.eachRow(ctx, speaks+`
		SELECT DISTINCT unnest(e.internal_ids)
		FROM tract.reconciliation_exceptions e
		WHERE e.owner_id = $1 AND e.run_id IN (SELECT run_id FROM speaks) AND e.kind = 'orphan_in_ledger'`, args, func(rows *sql.Rows) error {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		out.Reported = append(out.Reported, id)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("entries reported by other statements: %w", err)
	}
	return out, nil
}

func (s *PostgresStore) eachRow(ctx context.Context, query string, args []any, read func(*sql.Rows) error) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// SettleMissing implements Store.
func (s *PostgresStore) SettleMissing(ctx context.Context, sourceID, exceptRunID string, entryIDs []string, why, by string, at time.Time) (int, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_exceptions
		SET status = 'resolved', resolution = $5, resolved_by = $6, resolved_at = $7
		WHERE owner_id = $1 AND source_id = $2 AND run_id <> $3 AND kind = 'orphan_in_ledger' AND status = 'open'
		  AND internal_ids && $4`, s.owner, sourceID, exceptRunID, pq.Array(entryIDs), why, by, at)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
