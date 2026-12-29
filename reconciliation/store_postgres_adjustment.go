package reconciliation

// The durable half of the adjustment store.
//
// Two invariants are enforced twice on purpose — once here and once by a
// database constraint — because both of them are about money moving twice:
//
//   - reconciliation_adjustment_drafts_live_idx is a partial unique index on
//     (exception_id) WHERE status <> 'rejected'. It makes a second live draft
//     for one finding impossible even if two API processes race.
//   - reconciliation_adjustment_drafts_decided_check refuses an approved row
//     without a named approver and a rejected row without a reason, so no code
//     path can leave a half-decided entry behind.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/lib/pq"
)

// liveDraftIndex is the partial unique index guarding one live draft per
// finding. Naming it here lets the store tell "this finding already has an
// adjustment" apart from any other uniqueness error.
const liveDraftIndex = "reconciliation_adjustment_drafts_live_idx"

const ruleColumns = `id, name, COALESCE(source_id, ''), kind, ledger_account,
	offset_account, COALESCE(memo, ''), max_amount, approvers, active,
	created_at, updated_at`

const draftColumns = `id, exception_id, run_id, source_id, rule_id, kind, currency,
	precision, amount_minor, lines, memo, posting_date, status, prepared_at,
	COALESCE(approved_by, ''), approved_at, COALESCE(rejection, ''),
	COALESCE(rejected_by, ''), rejected_at, COALESCE(ledger_account, '')`

// SaveAdjustmentRule stores a rule.
func (s *PostgresStore) SaveAdjustmentRule(ctx context.Context, r *AdjustmentRule) error {
	if r == nil {
		return fmt.Errorf("%w: nil rule", ErrInvalidRule)
	}
	if err := r.Validate(); err != nil {
		return err
	}

	if r.ID == "" {
		r.ID = newID("arule_")
	}
	now := time.Now()
	if r.CreatedAt.IsZero() {
		r.CreatedAt = now
	}
	r.UpdatedAt = now

	if err := s.requireOwned(ctx, s.db, ownedSources, ErrNoSource, r.SourceID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.reconciliation_adjustment_rules AS r
			(id, name, source_id, kind, ledger_account, offset_account, memo,
			 max_amount, approvers, active, created_at, updated_at, owner_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::text[],$10,$11,$12,$13)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			source_id = EXCLUDED.source_id,
			kind = EXCLUDED.kind,
			ledger_account = EXCLUDED.ledger_account,
			offset_account = EXCLUDED.offset_account,
			memo = EXCLUDED.memo,
			max_amount = EXCLUDED.max_amount,
			approvers = EXCLUDED.approvers,
			active = EXCLUDED.active,
			updated_at = EXCLUDED.updated_at
		WHERE r.owner_id = EXCLUDED.owner_id`,
		r.ID, r.Name, nullString(r.SourceID), r.Kind, r.LedgerAccount,
		r.OffsetAccount, nullString(r.Memo), r.MaxAmount,
		pqStringArray(r.Approvers), r.Active, r.CreatedAt, r.UpdatedAt, s.owner)
	if err != nil {
		return fmt.Errorf("save adjustment rule: %w", err)
	}
	return affectedOr(res, ErrNoRule, "save adjustment rule")
}

// AdjustmentRule reads one rule.
func (s *PostgresStore) AdjustmentRule(ctx context.Context, id string) (*AdjustmentRule, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+ruleColumns+` FROM tract.reconciliation_adjustment_rules WHERE id = $1 AND owner_id = $2`, id, s.owner)
	return scanRule(row)
}

// AdjustmentRules lists rules.
func (s *PostgresStore) AdjustmentRules(ctx context.Context, sourceID, kind string, activeOnly bool, limit, offset int) ([]*AdjustmentRule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+ruleColumns+`
		FROM tract.reconciliation_adjustment_rules
		WHERE owner_id = $6
		  AND ($1 = '' OR source_id IS NULL OR source_id = '' OR source_id = $1)
		  AND ($2 = '' OR kind = $2)
		  AND (NOT $3 OR active)
		ORDER BY name, id
		LIMIT NULLIF($4, 0) OFFSET $5`, sourceID, kind, activeOnly, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list adjustment rules: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*AdjustmentRule, 0, limit)
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeactivateAdjustmentRule switches a rule off.
func (s *PostgresStore) DeactivateAdjustmentRule(ctx context.Context, id string, at time.Time) (*AdjustmentRule, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_adjustment_rules
		SET active = false, updated_at = $2
		WHERE id = $1 AND owner_id = $3`, id, at, s.owner)
	if err != nil {
		return nil, fmt.Errorf("deactivate adjustment rule: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return nil, ErrNoRule
	}
	return s.AdjustmentRule(ctx, id)
}

// SaveAdjustment stores a prepared entry.
func (s *PostgresStore) SaveAdjustment(ctx context.Context, a *AdjustmentDraft) error {
	if a == nil {
		return fmt.Errorf("%w: nil adjustment", ErrInvalidDecision)
	}
	if len(a.Lines) == 0 {
		return fmt.Errorf("%w: the entry has no lines", ErrInvalidDecision)
	}
	if bal := a.Balance(); bal.Sign() != 0 {
		return fmt.Errorf("%w: the entry does not balance (%s)", ErrInvalidDecision, bal.String())
	}
	if a.Status != "" && a.Status != AdjDraft {
		// Decisions go through ApproveAdjustment and RejectAdjustment, which
		// carry a signature. Inserting an approved row here would produce an
		// entry nobody authorised, and the database would refuse it anyway.
		return fmt.Errorf("%w: a new entry must be a draft, not %s", ErrInvalidDecision, a.Status)
	}
	if a.PostingDate.IsZero() {
		return fmt.Errorf("%w: the entry has no posting date", ErrInvalidDecision)
	}

	if a.ID == "" {
		a.ID = newID("adj_")
	}
	if a.PreparedAt.IsZero() {
		a.PreparedAt = time.Now()
	}
	a.Status = AdjDraft

	lines, err := json.Marshal(a.Lines)
	if err != nil {
		return fmt.Errorf("marshal adjustment lines: %w", err)
	}

	for _, parent := range []struct {
		query, id string
		missing   error
	}{
		{ownedExceptions, a.ExceptionID, ErrNoException},
		{ownedRuns, a.RunID, ErrNoRun},
		{ownedSources, a.SourceID, ErrNoSource},
		{ownedRules, a.RuleID, ErrNoRule},
	} {
		if err := s.requireOwned(ctx, s.db, parent.query, parent.missing, parent.id); err != nil {
			return err
		}
	}

	// The posting date crosses as a date literal, not as an instant. Sending a
	// timestamp and letting Postgres cast it to date applies the session's
	// timezone to a value that has no time in it: 2026-12-07T00:00Z becomes
	// 2026-12-06 anywhere west of Greenwich, and every entry lands a day early.
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO tract.reconciliation_adjustment_drafts
			(id, exception_id, run_id, source_id, rule_id, kind, currency,
			 precision, amount_minor, lines, memo, posting_date, status, prepared_at,
			 ledger_account, owner_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,$12::date,$13,$14,$15,$16)`,
		a.ID, a.ExceptionID, a.RunID, a.SourceID, a.RuleID, a.Kind, a.Currency,
		a.Precision, minorToInt64(a.Amount), string(lines), a.Memo,
		a.PostingDate.UTC().Format("2006-01-02"), a.Status, a.PreparedAt,
		strings.TrimSpace(a.LedgerAccount), s.owner)
	if err != nil {
		if isUniqueViolationOn(err, liveDraftIndex) {
			return fmt.Errorf("%w: finding %s", ErrAdjustmentExists, a.ExceptionID)
		}
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: adjustment %s", ErrAlreadyExists, a.ID)
		}
		return fmt.Errorf("insert adjustment: %w", err)
	}
	return nil
}

// Adjustment reads one draft.
func (s *PostgresStore) Adjustment(ctx context.Context, id string) (*AdjustmentDraft, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+draftColumns+` FROM tract.reconciliation_adjustment_drafts WHERE id = $1 AND owner_id = $2`, id, s.owner)
	return scanDraft(row)
}

// AdjustmentsByRun lists a run's drafts, newest first.
func (s *PostgresStore) AdjustmentsByRun(ctx context.Context, runID, status string, limit, offset int) ([]*AdjustmentDraft, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+draftColumns+`
		FROM tract.reconciliation_adjustment_drafts
		WHERE run_id = $1 AND owner_id = $5 AND ($2 = '' OR status = $2)
		ORDER BY prepared_at DESC, id DESC
		LIMIT NULLIF($3, 0) OFFSET $4`, runID, status, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list adjustments: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return collectDrafts(rows, limit)
}

// AdjustmentsByException lists every draft prepared for one finding.
func (s *PostgresStore) AdjustmentsByException(ctx context.Context, exceptionID string) ([]*AdjustmentDraft, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+draftColumns+`
		FROM tract.reconciliation_adjustment_drafts
		WHERE exception_id = $1 AND owner_id = $2
		ORDER BY prepared_at DESC, id DESC`, exceptionID, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list adjustments of finding: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return collectDrafts(rows, 0)
}

// ApproveAdjustment records an authorised approval.
//
// The update is guarded by status = 'draft', so two approvers racing produce one
// approval and one ErrAdjustmentDecided rather than two signatures on one entry.
func (s *PostgresStore) ApproveAdjustment(ctx context.Context, id, approver string, at time.Time) (*AdjustmentDraft, error) {
	draft, err := s.Adjustment(ctx, id)
	if err != nil {
		return nil, err
	}
	if draft.Status != AdjDraft {
		return nil, fmt.Errorf("%w: the entry is %s", ErrAdjustmentDecided, draft.Status)
	}
	if strings.TrimSpace(approver) == "" {
		return nil, fmt.Errorf("%w: an approval must name who gave it", ErrNotAuthorized)
	}
	rule, err := s.AdjustmentRule(ctx, draft.RuleID)
	if err != nil {
		return nil, err
	}
	if !rule.allows(approver) {
		return nil, fmt.Errorf("%w: %q is not on the approver list of rule %s",
			ErrNotAuthorized, approver, rule.ID)
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_adjustment_drafts
		SET status = 'approved', approved_by = $2, approved_at = $3
		WHERE id = $1 AND owner_id = $4 AND status = 'draft'`, id, strings.TrimSpace(approver), at, s.owner)
	if err != nil {
		return nil, fmt.Errorf("approve adjustment: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		// Somebody else decided between the read and the write.
		return nil, fmt.Errorf("%w: the entry is no longer a draft", ErrAdjustmentDecided)
	}
	return s.Adjustment(ctx, id)
}

// RejectAdjustment records a refusal with its reason.
func (s *PostgresStore) RejectAdjustment(ctx context.Context, id, reviewer, reason string, at time.Time) (*AdjustmentDraft, error) {
	if strings.TrimSpace(reviewer) == "" {
		return nil, fmt.Errorf("%w: a rejection must name who gave it", ErrNotAuthorized)
	}
	if strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("%w: a rejection must say why", ErrInvalidDecision)
	}

	draft, err := s.Adjustment(ctx, id)
	if err != nil {
		return nil, err
	}
	if draft.Status != AdjDraft {
		return nil, fmt.Errorf("%w: the entry is %s", ErrAdjustmentDecided, draft.Status)
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_adjustment_drafts
		SET status = 'rejected', rejected_by = $2, rejection = $3, rejected_at = $4
		WHERE id = $1 AND owner_id = $5 AND status = 'draft'`,
		id, strings.TrimSpace(reviewer), strings.TrimSpace(reason), at, s.owner)
	if err != nil {
		return nil, fmt.Errorf("reject adjustment: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return nil, fmt.Errorf("%w: the entry is no longer a draft", ErrAdjustmentDecided)
	}
	return s.Adjustment(ctx, id)
}

// scanRule reads a rule row.
func scanRule(row scanner) (*AdjustmentRule, error) {
	var (
		r         AdjustmentRule
		approvers pq.StringArray
	)
	err := row.Scan(&r.ID, &r.Name, &r.SourceID, &r.Kind, &r.LedgerAccount,
		&r.OffsetAccount, &r.Memo, &r.MaxAmount, &approvers, &r.Active,
		&r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoRule
	}
	if err != nil {
		return nil, fmt.Errorf("scan adjustment rule: %w", err)
	}
	r.Approvers = []string(approvers)
	return &r, nil
}

// scanDraft reads a draft row.
func scanDraft(row scanner) (*AdjustmentDraft, error) {
	var (
		d                    AdjustmentDraft
		minor                int64
		rawLines             []byte
		approvedAt, rejected sql.NullTime
	)
	err := row.Scan(&d.ID, &d.ExceptionID, &d.RunID, &d.SourceID, &d.RuleID,
		&d.Kind, &d.Currency, &d.Precision, &minor, &rawLines, &d.Memo,
		&d.PostingDate, &d.Status, &d.PreparedAt, &d.ApprovedBy, &approvedAt,
		&d.Rejection, &d.RejectedBy, &rejected, &d.LedgerAccount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoAdjustment
	}
	if err != nil {
		return nil, fmt.Errorf("scan adjustment: %w", err)
	}

	d.Amount = big.NewInt(minor)
	if len(rawLines) > 0 {
		if err := json.Unmarshal(rawLines, &d.Lines); err != nil {
			return nil, fmt.Errorf("decode adjustment lines of %s: %w", d.ID, err)
		}
	}
	if approvedAt.Valid {
		t := approvedAt.Time
		d.ApprovedAt = &t
	}
	if rejected.Valid {
		t := rejected.Time
		d.RejectedAt = &t
	}
	return &d, nil
}

// collectDrafts drains a draft result set.
func collectDrafts(rows *sql.Rows, capacity int) ([]*AdjustmentDraft, error) {
	out := make([]*AdjustmentDraft, 0, capacity)
	for rows.Next() {
		d, err := scanDraft(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// isUniqueViolationOn reports whether err is a unique violation of one named
// constraint. Checking the constraint name keeps "this finding already has an
// adjustment" from being confused with any other duplicate.
func isUniqueViolationOn(err error, constraint string) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code == "23505" && pqErr.Constraint == constraint
	}
	return false
}
