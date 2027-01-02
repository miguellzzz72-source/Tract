package reconciliation

import (
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"time"
)

// standingRuns are the runs that say how things are now: the last of each statement, unless one
// over the whole source came later. The sample is not among them.
const standingRuns = `
	WITH last AS (
		SELECT DISTINCT ON (r.source_id, COALESCE(r.ingest_id, '')) r.id, r.source_id, r.ingest_id, r.record_count, r.matched, r.created_at
		FROM tract.reconciliation_runs r
		JOIN tract.reconciliation_sources s ON s.id = r.source_id AND s.owner_id = r.owner_id AND s.name <> $2
		WHERE r.owner_id = $1 AND r.status = 'completed'
		ORDER BY r.source_id, COALESCE(r.ingest_id, ''), r.created_at DESC, r.id DESC
	), standing AS (
		SELECT l.* FROM last l WHERE NOT EXISTS (
			SELECT 1 FROM last w WHERE w.source_id = l.source_id AND w.ingest_id IS NULL AND (w.created_at, w.id) > (l.created_at, l.id))
	)`

// Today implements Store.
func (s *PostgresStore) Today(ctx context.Context, since time.Time) (*Today, error) {
	out := &Today{}
	err := s.db.QueryRowContext(ctx, standingRuns+`
		SELECT COALESCE(SUM(record_count) FILTER (WHERE created_at >= $3), 0), COALESCE(SUM(matched) FILTER (WHERE created_at >= $3), 0), MIN(created_at)
		FROM standing`, s.owner, SampleSourceName, since).Scan(&out.Lines, &out.Matched, &out.Since)
	if err != nil {
		return nil, fmt.Errorf("how the account stands: %w", err)
	}

	var tallies []dayTally
	err = s.eachRow(ctx, standingRuns+`
		SELECT currency, MAX(precision),
		       COUNT(*) FILTER (WHERE open AND recent), COALESCE(SUM(money) FILTER (WHERE open AND recent), 0)::text,
		       COUNT(*) FILTER (WHERE open), COALESCE(SUM(money) FILTER (WHERE open), 0)::text,
		       COUNT(*) FILTER (WHERE found), COALESCE(SUM(money) FILTER (WHERE found), 0)::text,
		       COUNT(*) FILTER (WHERE found AND NOT open), COALESCE(SUM(money) FILTER (WHERE found AND NOT open), 0)::text
		FROM (
			SELECT c.currency, c.precision, ABS(c.unrecorded_minor) + ABS(c.unconfirmed_minor) AS money, st.created_at >= $3 AS recent,
			       `+openCase+` AS open,
			       EXISTS (SELECT 1 FROM tract.reconciliation_exceptions e
			               WHERE e.id = ANY(c.finding_ids) AND e.owner_id = c.owner_id
			                 AND (e.status = 'open' OR e.status = 'resolved' AND NOT (e.resolved_by = '`+settledBy+`' AND COALESCE(e.resolved_by_key, '') = ''))) AS found
			FROM tract.reconciliation_cases c
			JOIN standing st ON st.id = c.run_id
			WHERE c.owner_id = $1
		) c
		GROUP BY currency`, []any{s.owner, SampleSourceName, since}, func(rows *sql.Rows) error {
		t, sums := dayTally{}, [4]string{}
		if err := rows.Scan(&t.currency, &t.precision, &t.cases[0], &sums[0], &t.cases[1], &sums[1], &t.cases[2], &sums[2], &t.cases[3], &sums[3]); err != nil {
			return err
		}
		for i, text := range sums {
			n, ok := new(big.Int).SetString(text, 10)
			if !ok {
				return fmt.Errorf("the sum %q is not a whole number of minor units", text)
			}
			t.money[i] = n
		}
		tallies = append(tallies, t)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("add up the cases of the account: %w", err)
	}

	err = s.eachRow(ctx, `
		SELECT s.name FROM tract.reconciliation_sources s
		JOIN LATERAL (
			SELECT i.status, i.created_at FROM tract.reconciliation_ingests i
			WHERE i.source_id = s.id ORDER BY i.created_at DESC LIMIT 1
		) i ON TRUE
		WHERE s.owner_id = $1 AND s.active AND s.kind NOT IN ('file', 'push') AND i.status = 'failed' AND i.created_at >= $2
		ORDER BY s.name`, []any{s.owner, since}, func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		out.Failed = append(out.Failed, name)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("sources that failed: %w", err)
	}
	out.fill(tallies)
	return out, nil
}
