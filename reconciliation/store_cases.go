package reconciliation

// Where cases are kept: in memory and in PostgreSQL.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"

	"github.com/lib/pq"
)

// --- memory ------------------------------------------------------------------

// SaveCases stores the cases of a run.
func (m *MemoryStore) SaveCases(_ context.Context, runID string, list []*Case) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[runID]; !ok {
		return ErrNoRun
	}
	known := map[string]bool{}
	for _, id := range m.exceptionsByRun[runID] {
		known[id] = true
	}
	for _, c := range list {
		if slices.ContainsFunc(c.Findings, func(id string) bool { return !known[id] }) {
			return ErrNoException
		}
	}
	if len(list) > 0 && len(m.casesByRun[runID]) > 0 {
		return fmt.Errorf("%w: cases of run %s", ErrAlreadyExists, runID)
	}
	for _, c := range list {
		m.casesByRun[runID] = append(m.casesByRun[runID], c.clone())
	}
	return nil
}

// readCase is a copy of a stored case with its state. The caller holds m.mu.
func (m *MemoryStore) readCase(c *Case) *Case {
	out := c.clone()
	out.Status = CaseDecided
	for _, id := range c.Findings {
		e := m.exceptions[id]
		if e == nil {
			continue
		}
		if e.Status == ExcOpen {
			out.Status = CaseOpen
		} else if e.ResolvedAt != nil && (out.Decision == nil || e.ResolvedAt.After(out.Decision.ResolvedAt)) {
			out.Decision = &CaseDecision{e.Status, e.Resolution, e.ResolvedBy, *e.ResolvedAt}
		}
	}
	return out
}

// Cases lists a run's cases in order.
func (m *MemoryStore) Cases(_ context.Context, runID, status string, limit, offset int) ([]*Case, error) {
	if err := checkCaseStatus(status); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Case, 0, len(m.casesByRun[runID]))
	for _, stored := range m.casesByRun[runID] {
		if c := m.readCase(stored); status == "" || c.Status == status {
			out = append(out, c)
		}
	}
	return paginate(out, limit, offset), nil
}

// SummarizeCases counts a run's cases and adds up the open ones.
func (m *MemoryStore) SummarizeCases(_ context.Context, runID string) (*CaseSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	open, explained, precision, sums := 0, 0, 100, caseSums{}
	for _, stored := range m.casesByRun[runID] {
		precision = stored.Precision
		if c := m.readCase(stored); c.Status == CaseOpen {
			open++
			if len(c.Causes) > 0 {
				explained++
			}
			sums.add(c.LocalCase, c.UnrecordedMinor, c.UnconfirmedMinor)
		}
	}
	return summarizeCases(open, explained, len(m.casesByRun[runID])-open, sums, precision), nil
}

// --- PostgreSQL --------------------------------------------------------------

// SaveCases stores the cases of a run in one transaction.
func (s *PostgresStore) SaveCases(ctx context.Context, runID string, list []*Case) error {
	if len(list) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save cases: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := s.requireOwned(ctx, tx, ownedRuns, ErrNoRun, runID); err != nil {
		return err
	}
	var findings []string
	for _, c := range list {
		findings = append(findings, c.Findings...)
	}
	if err := s.requireRunFindings(ctx, tx, runID, findings); err != nil {
		return err
	}

	const columns, perInsert = 12, 400
	for chunk := range slices.Chunk(list, perInsert) {
		var sb strings.Builder
		args := make([]any, 0, len(chunk)*columns)
		sb.WriteString(`INSERT INTO tract.reconciliation_cases
			(run_id, position, owner_id, currency, precision, unrecorded_minor, unconfirmed_minor,
			 money_in, claimed_in, finding_ids, body, created_at)
			VALUES `)
		for i, c := range chunk {
			body, err := json.Marshal(c)
			if err != nil {
				return fmt.Errorf("encode case %s: %w", c.ID, err)
			}
			if i > 0 {
				sb.WriteString(",")
			}
			for col := range columns {
				sb.WriteString(map[bool]string{true: "(", false: ","}[col == 0])
				fmt.Fprintf(&sb, "$%d", i*columns+col+1)
			}
			sb.WriteString(")")
			args = append(args, runID, c.Position, s.owner, c.Currency, c.Precision,
				c.UnrecordedMinor.String(), c.UnconfirmedMinor.String(), c.MoneyIn, c.claimedIn,
				pq.Array(c.Findings), string(body), c.CreatedAt)
		}
		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: cases of run %s", ErrAlreadyExists, runID)
			}
			return fmt.Errorf("insert cases: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit cases: %w", err)
	}
	return nil
}

// requireRunFindings returns ErrNoException unless every id is a finding of this run and
// this account.
func (s *PostgresStore) requireRunFindings(ctx context.Context, tx *sql.Tx, runID string, ids []string) error {
	unique := distinct(ids)
	if len(unique) == 0 {
		return nil
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tract.reconciliation_exceptions
		WHERE owner_id = $1 AND id = ANY($2) AND run_id = $3`, s.owner, pq.Array(unique), runID).Scan(&n); err != nil {
		return fmt.Errorf("check findings: %w", err)
	}
	if n != len(unique) {
		return ErrNoException
	}
	return nil
}

// openCase tells whether a case c still has an open finding.
const openCase = `EXISTS (
	SELECT 1 FROM tract.reconciliation_exceptions e
	WHERE e.id = ANY(c.finding_ids) AND e.owner_id = c.owner_id AND e.status = 'open')`

// Cases lists a run's cases in order.
func (s *PostgresStore) Cases(ctx context.Context, runID, status string, limit, offset int) ([]*Case, error) {
	if err := checkCaseStatus(status); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.body, c.claimed_in, c.unrecorded_minor::text, c.unconfirmed_minor::text, c.open,
		       d.status, d.resolution, d.resolved_by, d.resolved_at
		FROM (SELECT c.*, `+openCase+` AS open
		      FROM tract.reconciliation_cases c
		      WHERE c.run_id = $1 AND c.owner_id = $2) c
		LEFT JOIN LATERAL (
			SELECT e.status, e.resolution, e.resolved_by, e.resolved_at
			FROM tract.reconciliation_exceptions e
			WHERE e.id = ANY(c.finding_ids) AND e.owner_id = c.owner_id AND e.status <> 'open'
			ORDER BY e.resolved_at DESC NULLS LAST, e.id LIMIT 1) d ON true
		WHERE $3 = '' OR c.open = ($3 = 'open')
		ORDER BY c.position
		LIMIT NULLIF($4, 0) OFFSET $5`, runID, s.owner, status, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list cases: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*Case, 0, limit)
	for rows.Next() {
		c, err := scanCase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanCase(row scanner) (*Case, error) {
	var (
		c                       Case
		body                    []byte
		unrecorded, unconfirmed string
		open                    bool
		status, resolution, by  sql.NullString
		at                      sql.NullTime
	)
	if err := row.Scan(&body, &c.claimedIn, &unrecorded, &unconfirmed, &open, &status, &resolution, &by, &at); err != nil {
		return nil, fmt.Errorf("scan case: %w", err)
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return nil, fmt.Errorf("decode case: %w", err)
	}
	var err error
	if c.UnrecordedMinor, err = minorFromText(unrecorded); err != nil {
		return nil, err
	}
	if c.UnconfirmedMinor, err = minorFromText(unconfirmed); err != nil {
		return nil, err
	}
	c.Status = CaseDecided
	if open {
		c.Status = CaseOpen
	}
	if status.Valid {
		c.Decision = &CaseDecision{status.String, resolution.String, by.String, at.Time}
	}
	return &c, nil
}

func minorFromText(text string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(text, 10)
	if !ok {
		return nil, errors.New("scan case: the amount is not a whole number of minor units")
	}
	return n, nil
}

// SummarizeCases counts a run's cases and adds up the open ones.
func (s *PostgresStore) SummarizeCases(ctx context.Context, runID string) (*CaseSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT open, currency, precision, money_in, claimed_in, COUNT(*),
		       COUNT(*) FILTER (WHERE body->'causes' IS NOT NULL),
		       SUM(unrecorded_minor)::text, COUNT(*) FILTER (WHERE unrecorded_minor <> 0),
		       SUM(unconfirmed_minor)::text, COUNT(*) FILTER (WHERE unconfirmed_minor <> 0)
		FROM (SELECT c.*, `+openCase+` AS open
		      FROM tract.reconciliation_cases c
		      WHERE c.run_id = $1 AND c.owner_id = $2) c
		GROUP BY open, currency, precision, money_in, claimed_in`, runID, s.owner)
	if err != nil {
		return nil, fmt.Errorf("summarize cases: %w", err)
	}
	defer func() { _ = rows.Close() }()

	open, explained, decided, precision, sums := 0, 0, 0, 100, caseSums{}
	for rows.Next() {
		var (
			isOpen, moneyIn, claimedIn         bool
			currency                           string
			cases, known, nUnrecorded, nUnconf int
			unrecorded, unconfirmed            string
		)
		if err := rows.Scan(&isOpen, &currency, &precision, &moneyIn, &claimedIn, &cases, &known,
			&unrecorded, &nUnrecorded, &unconfirmed, &nUnconf); err != nil {
			return nil, fmt.Errorf("summarize cases: %w", err)
		}
		if !isOpen {
			decided += cases
			continue
		}
		open += cases
		explained += known
		for _, side := range []struct {
			text  string
			key   caseSum
			cases int
		}{
			{unrecorded, caseSum{moneyIn, true, currency}, nUnrecorded},
			{unconfirmed, caseSum{claimedIn, false, currency}, nUnconf},
		} {
			amount, err := minorFromText(side.text)
			if err != nil {
				return nil, err
			}
			sums.count(side.key, amount, side.cases)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("summarize cases: %w", err)
	}
	return summarizeCases(open, explained, decided, sums, precision), nil
}
