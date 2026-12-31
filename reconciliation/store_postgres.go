package reconciliation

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

// recordsPerInsert keeps the statement under Postgres' 65535 bind-parameter
// limit (12 columns per row) with room to spare.
const recordsPerInsert = 500

// PostgresStore is the durable Store of one account. It shares the ledger's
// connection pool rather than opening a second one.
//
// Every statement below filters by owner_id or stamps it, and a write that points
// at a parent checks the parent has the same owner. Get one from Stores.For.
type PostgresStore struct {
	db     *sql.DB
	owner  string
	limits accountLimits
	// turn is nil for the operator; see beginCounted.
	turn chan struct{}
}

func (s *PostgresStore) SaveSource(ctx context.Context, src *Source) error {
	if err := s.limits.checkSource(src); err != nil {
		return err
	}
	if src.ID == "" {
		src.ID = newID("src_")
	}
	now := time.Now()
	if src.CreatedAt.IsZero() {
		src.CreatedAt = now
	}
	src.UpdatedAt = now

	// Seal the credentials into a copy. The caller's Source keeps plaintext,
	// because the same object is usually handed straight back to the pull path;
	// sealing in place would leave the process with a token it cannot use.
	stored := src.Config
	headers, err := sealHeaders(stored.Headers)
	if err != nil {
		return fmt.Errorf("seal credentials: %w", err)
	}
	stored.Headers = headers

	cfg, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("marshal source config: %w", err)
	}

	tx, done, err := s.beginCounted(ctx)
	if err != nil {
		return fmt.Errorf("save source: %w", err)
	}
	defer done()
	if s.limits.sources > 0 {
		var others int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM tract.reconciliation_sources WHERE owner_id = $1 AND id <> $2`,
			s.owner, src.ID).Scan(&others); err != nil {
			return fmt.Errorf("count sources: %w", err)
		}
		if err := s.limits.checkSourceCount(others); err != nil {
			return err
		}
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO tract.reconciliation_sources AS s
			(id, name, kind, config, currency, precision, active, created_at, updated_at, owner_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (id) DO UPDATE
		SET name = EXCLUDED.name,
		    kind = EXCLUDED.kind,
		    config = EXCLUDED.config,
		    currency = EXCLUDED.currency,
		    precision = EXCLUDED.precision,
		    active = EXCLUDED.active,
		    updated_at = EXCLUDED.updated_at
		WHERE s.owner_id = EXCLUDED.owner_id`,
		src.ID, src.Name, src.Kind, cfg, src.Currency, src.Precision, src.Active,
		src.CreatedAt, src.UpdatedAt, s.owner)
	if err != nil {
		return fmt.Errorf("save source: %w", err)
	}
	if err := affectedOr(res, ErrNoSource, "save source"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save source: %w", err)
	}
	return nil
}

// affectedOr returns missing when a write touched no row. On an upsert that means
// the id exists and belongs to another account.
func affectedOr(res sql.Result, missing error, what string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if n == 0 {
		return missing
	}
	return nil
}

func (s *PostgresStore) UpdateSource(ctx context.Context, src *Source) error {
	// SaveSource is already an upsert; a separate update would be a second
	// definition of the same write. Kept as a distinct method because the
	// interface promises "update must fail if it does not exist".
	existing, err := s.Source(ctx, src.ID)
	if err != nil {
		return err
	}
	src.CreatedAt = existing.CreatedAt
	return s.SaveSource(ctx, src)
}

func (s *PostgresStore) Source(ctx context.Context, id string) (*Source, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, kind, config, currency, precision, active, created_at, updated_at
		FROM tract.reconciliation_sources
		WHERE id = $1 AND owner_id = $2`, id, s.owner)
	return scanSource(row)
}

func (s *PostgresStore) Sources(ctx context.Context, activeOnly bool, limit, offset int) ([]*Source, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, kind, config, currency, precision, active, created_at, updated_at
		FROM tract.reconciliation_sources
		WHERE owner_id = $4 AND ($1 = false OR active = true)
		ORDER BY name, id
		LIMIT NULLIF($2, 0) OFFSET $3`, activeOnly, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*Source, 0, 8)
	for rows.Next() {
		src, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

func (s *PostgresStore) CreateIngest(ctx context.Context, ing *Ingest) error {
	if ing.ID == "" {
		ing.ID = newID("ing_")
	}
	if ing.CreatedAt.IsZero() {
		ing.CreatedAt = time.Now()
	}
	if err := s.requireOwned(ctx, s.db, ownedSources, ErrNoSource, ing.SourceID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.reconciliation_ingests
			(id, source_id, status, window_start, window_end, record_count,
			 skipped_count, error, created_at, finished_at, owner_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9, $10, $11)`,
		ing.ID, ing.SourceID, ing.Status, ing.WindowStart, ing.WindowEnd,
		ing.RecordCount, ing.SkippedCount, ing.Error, ing.CreatedAt, ing.FinishedAt, s.owner)
	if err != nil {
		return fmt.Errorf("create ingest: %w", err)
	}
	return nil
}

func (s *PostgresStore) UpdateIngest(ctx context.Context, ing *Ingest) error {
	rejected := []byte("[]")
	if len(ing.Rejected) > 0 {
		var err error
		if rejected, err = json.Marshal(ing.Rejected); err != nil {
			return fmt.Errorf("marshal rejected rows: %w", err)
		}
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_ingests
		SET status = $2,
		    record_count = $3,
		    skipped_count = $4,
		    error = NULLIF($5, ''),
		    finished_at = $6,
		    rejected = $8,
		    rejected_count = $9
		WHERE id = $1 AND owner_id = $7`,
		ing.ID, ing.Status, ing.RecordCount, ing.SkippedCount, ing.Error, ing.FinishedAt, s.owner,
		rejected, ing.RejectedCount)
	if err != nil {
		return fmt.Errorf("update ingest: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoIngest
	}
	return nil
}

func (s *PostgresStore) Ingest(ctx context.Context, id string) (*Ingest, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, source_id, status, window_start, window_end,
		       record_count, skipped_count, COALESCE(error, ''), created_at, finished_at,
		       rejected, rejected_count
		FROM tract.reconciliation_ingests
		WHERE id = $1 AND owner_id = $2`, id, s.owner)
	return scanIngest(row)
}

func (s *PostgresStore) Ingests(ctx context.Context, sourceID, status string, limit, offset int) ([]*Ingest, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source_id, status, window_start, window_end,
		       record_count, skipped_count, COALESCE(error, ''), created_at, finished_at,
		       rejected, rejected_count
		FROM tract.reconciliation_ingests
		WHERE owner_id = $5
		  AND ($1 = '' OR source_id = $1)
		  AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC, id DESC
		LIMIT NULLIF($3, 0) OFFSET $4`, sourceID, status, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list ingests: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*Ingest, 0, 16)
	for rows.Next() {
		ing, err := scanIngest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ing)
	}
	return out, rows.Err()
}

// AppendRecords inserts in chunks, skipping duplicates.
//
// ON CONFLICT DO NOTHING rather than a pre-check SELECT: the database decides
// what is a duplicate, so two ingests arriving at the same moment cannot both
// pass a check and then both insert.
func (s *PostgresStore) AppendRecords(ctx context.Context, records []*Record) (int, int, error) {
	if len(records) == 0 {
		return 0, 0, nil
	}

	total := len(records)
	records, err := s.withoutStoredRecords(ctx, records)
	if err != nil {
		return 0, 0, err
	}

	stored := 0
	for start := 0; start < len(records); start += recordsPerInsert {
		end := start + recordsPerInsert
		if end > len(records) {
			end = len(records)
		}
		n, err := s.appendChunk(ctx, records[start:end])
		if err != nil {
			return stored, total - stored - n, err
		}
		stored += n
	}
	return stored, total - stored, nil
}

func (s *PostgresStore) appendChunk(ctx context.Context, chunk []*Record) (int, error) {
	const columns = 15
	var (
		placeholders = make([]string, 0, len(chunk))
		args         = make([]any, 0, len(chunk)*columns)
		sources      = make([]string, 0, len(chunk))
		ingests      = make([]string, 0, len(chunk))
	)
	for _, r := range chunk {
		sources = append(sources, r.SourceID)
		ingests = append(ingests, r.IngestID)
	}
	if err := s.requireOwned(ctx, s.db, ownedSources, ErrNoSource, sources...); err != nil {
		return 0, err
	}
	if err := s.requireOwned(ctx, s.db, ownedIngests, ErrNoIngest, ingests...); err != nil {
		return 0, err
	}

	for i, r := range chunk {
		if r.ID == "" {
			r.ID = newID("rec_")
		}
		if r.Precision <= 0 {
			r.Precision = 100
		}
		base := i * columns
		placeholders = append(placeholders, fmt.Sprintf(
			"($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
			base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8,
			base+9, base+10, base+11, base+12, base+13, base+14, base+15))
		args = append(args,
			r.ID, r.IngestID, r.SourceID, r.ExternalID, r.Reference,
			minorToInt64(r.Amount), r.Precision, r.Currency, r.Description,
			r.OccurredAt, rawOrNil(r.Raw), s.owner, r.PaymentID, r.Movement, r.Method)
	}

	query := `
		INSERT INTO tract.reconciliation_records
			(id, ingest_id, source_id, external_id, reference, amount_minor,
			 precision, currency, description, occurred_at, raw, owner_id, payment_id, movement, method)
		VALUES ` + strings.Join(placeholders, ",") + `
		ON CONFLICT (source_id, external_id) DO NOTHING`

	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("append records: %w", err)
	}
	n, _ := res.RowsAffected()
	if int(n) < len(chunk) {
		if err := s.fillPayments(ctx, chunk); err != nil {
			return int(n), err
		}
	}
	return int(n), nil
}

func (s *PostgresStore) Records(ctx context.Context, ingestID string, limit, offset int) ([]*Record, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ingest_id, source_id, external_id, reference, amount_minor,
		       precision, currency, description, occurred_at, raw,
		       payment_id, movement, method
		FROM tract.reconciliation_records
		WHERE ingest_id = $1 AND owner_id = $4
		ORDER BY occurred_at, id
		LIMIT NULLIF($2, 0) OFFSET $3`, ingestID, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list records: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*Record, 0, 64)
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// RecordWebhookEvent stores one delivery and reports whether it is new.
//
// The insert is the check: ON CONFLICT DO NOTHING reports zero rows affected when
// the source already has the id, so two concurrent deliveries of the same retry
// cannot both see "new". A SELECT followed by an INSERT would have that race, and
// the consequence would be two pulls for one event.
func (s *PostgresStore) RecordWebhookEvent(ctx context.Context, eventID, sourceID, event string, at time.Time) (bool, error) {
	if strings.TrimSpace(eventID) == "" {
		return false, fmt.Errorf("%w: empty event id", ErrInvalidWebhook)
	}

	if err := s.requireOwned(ctx, s.db, ownedSources, ErrNoSource, sourceID); err != nil {
		return false, err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.reconciliation_webhook_events (id, source_id, event, received_at, owner_id)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (source_id, id) DO NOTHING`,
		eventID, sourceID, event, at.UTC(), s.owner)
	if err != nil {
		return false, fmt.Errorf("record webhook event: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("record webhook event: %w", err)
	}
	return affected > 0, nil
}

// PruneWebhookEvents drops deliveries received before the cutoff.
//
// The cutoff is passed in rather than computed here so the retention policy lives
// in one place — the caller — and the store stays a store.
func (s *PostgresStore) PruneWebhookEvents(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM tract.reconciliation_webhook_events WHERE received_at < $1 AND owner_id = $2`,
		before.UTC(), s.owner)
	if err != nil {
		return 0, fmt.Errorf("prune webhook events: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("prune webhook events: %w", err)
	}
	return n, nil
}

func (s *PostgresStore) CountRecords(ctx context.Context, ingestID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM tract.reconciliation_records WHERE ingest_id = $1 AND owner_id = $2`,
		ingestID, s.owner).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count records: %w", err)
	}
	return n, nil
}

// --- scanning --------------------------------------------------------------

// scanner is the shared contract of *sql.Row and *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

func scanSource(row scanner) (*Source, error) {
	var (
		src    Source
		rawCfg []byte
	)
	err := row.Scan(&src.ID, &src.Name, &src.Kind, &rawCfg, &src.Currency,
		&src.Precision, &src.Active, &src.CreatedAt, &src.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoSource
	}
	if err != nil {
		return nil, fmt.Errorf("scan source: %w", err)
	}
	if len(rawCfg) > 0 {
		if err := json.Unmarshal(rawCfg, &src.Config); err != nil {
			return nil, fmt.Errorf("decode source config: %w", err)
		}
	}
	// Credentials are stored sealed and handed out plain, because every caller of
	// Source is either the pull path (which needs the real token) or the API
	// (which redacts it before serialising). A caller that forgot to redact would
	// leak, so redaction lives in the response type, not here.
	headers, err := openHeaders(src.Config.Headers)
	if err != nil {
		return nil, fmt.Errorf("open credentials of source %s: %w", src.ID, err)
	}
	src.Config.Headers = headers
	return &src, nil
}

func scanIngest(row scanner) (*Ingest, error) {
	var (
		ing        Ingest
		windowFrom sql.NullTime
		windowTo   sql.NullTime
		rejected   []byte
	)
	err := row.Scan(&ing.ID, &ing.SourceID, &ing.Status, &windowFrom, &windowTo,
		&ing.RecordCount, &ing.SkippedCount, &ing.Error, &ing.CreatedAt, &ing.FinishedAt,
		&rejected, &ing.RejectedCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoIngest
	}
	if err != nil {
		return nil, fmt.Errorf("scan ingest: %w", err)
	}
	if err := json.Unmarshal(rejected, &ing.Rejected); err != nil {
		return nil, fmt.Errorf("decode rejected rows: %w", err)
	}
	if windowFrom.Valid {
		ing.WindowStart = windowFrom.Time
	}
	if windowTo.Valid {
		ing.WindowEnd = windowTo.Time
	}
	return &ing, nil
}

func scanRecord(row scanner) (*Record, error) {
	var (
		rec   Record
		minor int64
		raw   []byte
	)
	err := row.Scan(&rec.ID, &rec.IngestID, &rec.SourceID, &rec.ExternalID, &rec.Reference,
		&minor, &rec.Precision, &rec.Currency, &rec.Description, &rec.OccurredAt, &raw,
		&rec.PaymentID, &rec.Movement, &rec.Method)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoRecord
	}
	if err != nil {
		return nil, fmt.Errorf("scan record: %w", err)
	}
	rec.Amount = big.NewInt(minor)
	if len(raw) > 0 {
		rec.Raw = json.RawMessage(raw)
	}
	return &rec, nil
}

// minorToInt64 converts an amount for storage, refusing to truncate.
func minorToInt64(minor *big.Int) int64 {
	if minor == nil {
		return 0
	}
	if !minor.IsInt64() {
		// The parse layer already bounds this; reaching here means a caller
		// built a Record by hand. Truncating would silently change money.
		panic("reconciliation: amount does not fit in int64")
	}
	return minor.Int64()
}

func rawOrNil(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}

// --- matching --------------------------------------------------------------

// RecordsBySource reads every record of a source, oldest first.
func (s *PostgresStore) RecordsBySource(ctx context.Context, sourceID string, limit, offset int) ([]*Record, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ingest_id, source_id, external_id, reference, amount_minor,
		       precision, currency, description, occurred_at, raw,
		       payment_id, movement, method
		FROM tract.reconciliation_records
		WHERE source_id = $1 AND owner_id = $4
		ORDER BY occurred_at, id
		LIMIT NULLIF($2, 0) OFFSET $3`, sourceID, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list records by source: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return collectRecords(rows)
}

// CreateRun inserts a matching run.
func (s *PostgresStore) CreateRun(ctx context.Context, r *Run) error {
	if r.ID == "" {
		r.ID = newID("run_")
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	cfg, err := json.Marshal(r.Config)
	if err != nil {
		return fmt.Errorf("marshal run config: %w", err)
	}
	if err := s.requireOwned(ctx, s.db, ownedSources, ErrNoSource, r.SourceID); err != nil {
		return err
	}
	if err := s.requireOwned(ctx, s.db, ownedIngests, ErrNoIngest, r.IngestID); err != nil {
		return err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO tract.reconciliation_runs
			(id, source_id, ingest_id, status, config, matched, review, ambiguous,
			 unmatched, record_count, candidate_count, error, created_at, finished_at, owner_id)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8, $9, $10, $11,
		        NULLIF($12, ''), $13, $14, $15)`,
		r.ID, r.SourceID, r.IngestID, r.Status, cfg, r.Matched, r.Review, r.Ambiguous,
		r.Unmatched, r.RecordCount, r.CandidateCnt, r.Error, r.CreatedAt, r.FinishedAt, s.owner)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: run %s", ErrAlreadyExists, r.ID)
		}
		return fmt.Errorf("create run: %w", err)
	}
	return nil
}

// UpdateRun rewrites a run's mutable fields.
//
// The source and creation time are not updated: a run belongs to the source it
// was started for, and moving it would make its results unattributable.
func (s *PostgresStore) UpdateRun(ctx context.Context, r *Run) error {
	cfg, err := json.Marshal(r.Config)
	if err != nil {
		return fmt.Errorf("marshal run config: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_runs
		SET status = $2, config = $3, matched = $4, review = $5, ambiguous = $6,
		    unmatched = $7, record_count = $8, candidate_count = $9,
		    error = NULLIF($10, ''), finished_at = $11
		WHERE id = $1 AND owner_id = $12`,
		r.ID, r.Status, cfg, r.Matched, r.Review, r.Ambiguous, r.Unmatched,
		r.RecordCount, r.CandidateCnt, r.Error, r.FinishedAt, s.owner)
	if err != nil {
		return fmt.Errorf("update run: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update run: %w", err)
	}
	if n == 0 {
		return ErrNoRun
	}
	return nil
}

// Run reads one run.
func (s *PostgresStore) Run(ctx context.Context, id string) (*Run, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, source_id, COALESCE(ingest_id, ''), status, config, matched,
		       review, ambiguous, unmatched, record_count, candidate_count,
		       COALESCE(error, ''), created_at, finished_at
		FROM tract.reconciliation_runs
		WHERE id = $1 AND owner_id = $2`, id, s.owner)
	return scanRun(row)
}

// Runs lists runs, newest first.
func (s *PostgresStore) Runs(ctx context.Context, sourceID, status string, limit, offset int) ([]*Run, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source_id, COALESCE(ingest_id, ''), status, config, matched,
		       review, ambiguous, unmatched, record_count, candidate_count,
		       COALESCE(error, ''), created_at, finished_at
		FROM tract.reconciliation_runs
		WHERE owner_id = $5
		  AND ($1 = '' OR source_id = $1)
		  AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC, id DESC
		LIMIT NULLIF($3, 0) OFFSET $4`, sourceID, status, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*Run, 0, limit)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SavePairs inserts the pairs of a run in one transaction, so a run is never
// half-visible: a reader either sees the whole proposal set or none of it.
func (s *PostgresStore) SavePairs(ctx context.Context, runID string, pairs []*StoredPair) error {
	if len(pairs) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save pairs: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	sources := make([]string, 0, len(pairs))
	records := make([]string, 0, len(pairs))
	for _, p := range pairs {
		sources = append(sources, p.SourceID)
		records = append(records, p.RecordID)
	}
	if err := s.requireRunChildren(ctx, tx, runID, sources, records); err != nil {
		return err
	}

	// 14 columns per row, so 500 rows stays far under the 65535 bind limit.
	const perInsert = 500
	const columns = 14

	for start := 0; start < len(pairs); start += perInsert {
		end := start + perInsert
		if end > len(pairs) {
			end = len(pairs)
		}
		chunk := pairs[start:end]

		var sb strings.Builder
		args := make([]any, 0, len(chunk)*columns)
		sb.WriteString(`INSERT INTO tract.reconciliation_pairs
			(id, run_id, source_id, record_id, external_id, internal_ids, score,
			 status, signals, amount_diff_minor, time_diff_ns, grouped, created_at, owner_id)
			VALUES `)

		for i, p := range chunk {
			if p.ID == "" {
				p.ID = newID("pair_")
			}
			if p.CreatedAt.IsZero() {
				p.CreatedAt = time.Now()
			}
			signals, err := json.Marshal(p.Signals)
			if err != nil {
				return fmt.Errorf("marshal signals: %w", err)
			}
			if i > 0 {
				sb.WriteString(",")
			}
			base := i * columns
			sb.WriteString("(")
			for c := 1; c <= columns; c++ {
				if c > 1 {
					sb.WriteString(",")
				}
				fmt.Fprintf(&sb, "$%d", base+c)
				// Column 6 is the internal id list, a text[]. The cast makes
				// the parameter type explicit instead of relying on inference.
				if c == 6 {
					sb.WriteString("::text[]")
				}
			}
			sb.WriteString(")")
			args = append(args,
				p.ID, runID, p.SourceID, p.RecordID, p.ExternalID,
				pqStringArray(p.InternalIDs), p.Score, p.Status, signals,
				minorToInt64(p.AmountDiff), int64(p.TimeDiff), p.Grouped, p.CreatedAt,
				s.owner,
			)
		}

		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: pairs of run %s", ErrAlreadyExists, runID)
			}
			return fmt.Errorf("insert pairs: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit pairs: %w", err)
	}
	return nil
}

// Pairs lists a run's pairs, best score first.
func (s *PostgresStore) Pairs(ctx context.Context, runID, status string, limit, offset int) ([]*StoredPair, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, run_id, source_id, record_id, external_id, internal_ids, score,
		       status, signals, amount_diff_minor, time_diff_ns, grouped,
		       COALESCE(reviewed_by, ''), COALESCE(reviewed_by_key, ''),
		       reviewed_at, created_at
		FROM tract.reconciliation_pairs
		WHERE run_id = $1 AND owner_id = $5
		  AND ($2 = '' OR status = $2)
		ORDER BY score DESC, id
		LIMIT NULLIF($3, 0) OFFSET $4`, runID, status, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list pairs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*StoredPair, 0, limit)
	for rows.Next() {
		p, err := scanPair(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Pair reads one pair.
func (s *PostgresStore) Pair(ctx context.Context, id string) (*StoredPair, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, run_id, source_id, record_id, external_id, internal_ids, score,
		       status, signals, amount_diff_minor, time_diff_ns, grouped,
		       COALESCE(reviewed_by, ''), COALESCE(reviewed_by_key, ''),
		       reviewed_at, created_at
		FROM tract.reconciliation_pairs
		WHERE id = $1 AND owner_id = $2`, id, s.owner)
	return scanPair(row)
}

// ReviewPair records a human decision, refusing to overwrite an earlier one.
//
// The guard lives in the WHERE clause rather than in a read-then-write, so two
// reviewers clicking at once cannot both succeed.
func (s *PostgresStore) ReviewPair(ctx context.Context, id, status string, actor Actor, at time.Time) (*StoredPair, error) {
	if !isDecision(status) {
		return nil, fmt.Errorf("%w: %s", ErrInvalidDecision, status)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_pairs
		SET status = $2, reviewed_by = $3, reviewed_by_key = $4, reviewed_at = $5
		WHERE id = $1 AND owner_id = $6
		  AND status IN ('matched', 'review', 'ambiguous')`,
		id, status, strings.TrimSpace(actor.Name), strings.TrimSpace(actor.Key), at, s.owner)
	if err != nil {
		return nil, fmt.Errorf("review pair: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("review pair: %w", err)
	}
	if n == 0 {
		// Either the pair does not exist or it already carries a decision.
		if _, err := s.Pair(ctx, id); err != nil {
			return nil, ErrNoPair
		}
		return nil, ErrPairReviewed
	}
	return s.Pair(ctx, id)
}

// scanRun reads a run row.
func scanRun(row scanner) (*Run, error) {
	var (
		r      Run
		rawCfg []byte
		ingest string
		finish sql.NullTime
	)
	err := row.Scan(&r.ID, &r.SourceID, &ingest, &r.Status, &rawCfg, &r.Matched,
		&r.Review, &r.Ambiguous, &r.Unmatched, &r.RecordCount, &r.CandidateCnt,
		&r.Error, &r.CreatedAt, &finish)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoRun
	}
	if err != nil {
		return nil, fmt.Errorf("scan run: %w", err)
	}
	r.IngestID = ingest
	if len(rawCfg) > 0 {
		if err := json.Unmarshal(rawCfg, &r.Config); err != nil {
			return nil, fmt.Errorf("decode run config: %w", err)
		}
	}
	if finish.Valid {
		t := finish.Time
		r.FinishedAt = &t
	}
	return &r, nil
}

// scanPair reads a pair row.
func scanPair(row scanner) (*StoredPair, error) {
	var (
		p StoredPair
		// A TEXT[] needs the array wrapper; database/sql cannot scan one into a
		// plain []string, and the failure surfaces as a 500 on every read.
		internals pq.StringArray
		signals   []byte
		minor     int64
		timeDiff  int64
		reviewed  sql.NullTime
	)
	err := row.Scan(&p.ID, &p.RunID, &p.SourceID, &p.RecordID, &p.ExternalID,
		&internals, &p.Score, &p.Status, &signals, &minor, &timeDiff, &p.Grouped,
		&p.ReviewedBy, &p.ReviewedByKey, &reviewed, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoPair
	}
	if err != nil {
		return nil, fmt.Errorf("scan pair: %w", err)
	}
	p.InternalIDs = []string(internals)
	p.AmountDiff = big.NewInt(minor)
	p.TimeDiff = time.Duration(timeDiff)
	if len(signals) > 0 {
		if err := json.Unmarshal(signals, &p.Signals); err != nil {
			return nil, fmt.Errorf("decode pair signals: %w", err)
		}
	}
	if reviewed.Valid {
		t := reviewed.Time
		p.ReviewedAt = &t
	}
	return &p, nil
}

// collectRecords drains a record row set.
func collectRecords(rows *sql.Rows) ([]*Record, error) {
	out := make([]*Record, 0, 16)
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// pqStringArray renders a text[] literal for a bind parameter. The driver has no
// native slice support without lib/pq's pq.Array, and importing it only for this
// would add a dependency the rest of the package does not need.
func pqStringArray(values []string) string {
	if len(values) == 0 {
		return "{}"
	}
	parts := make([]string, 0, len(values))
	for _, v := range values {
		// Escape the characters that would break the array literal.
		escaped := strings.NewReplacer(
			`\`, `\\`,
			`"`, `\"`,
		).Replace(v)
		parts = append(parts, `"`+escaped+`"`)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// isUniqueViolation reports whether err is a Postgres unique-constraint
// violation. It reads the SQLSTATE rather than the message, which is localized
// and would make this check depend on the server's language.
func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code == "23505"
	}
	return false
}

// requireRunChildren checks the parents of a run's pairs or findings: the run, and
// the sources and records the rows name.
func (s *PostgresStore) requireRunChildren(ctx context.Context, tx *sql.Tx, runID string, sources, records []string) error {
	if err := s.requireOwned(ctx, tx, ownedRuns, ErrNoRun, runID); err != nil {
		return err
	}
	if err := s.requireOwned(ctx, tx, ownedSources, ErrNoSource, sources...); err != nil {
		return err
	}
	return s.requireOwned(ctx, tx, ownedRecords, ErrNoRecord, records...)
}

// --- exceptions ------------------------------------------------------------

// SaveExceptions inserts a run's exceptions in one transaction.
func (s *PostgresStore) SaveExceptions(ctx context.Context, runID string, list []*Exception) error {
	if len(list) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save exceptions: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	sources := make([]string, 0, len(list))
	records := make([]string, 0, len(list))
	for _, e := range list {
		sources = append(sources, e.SourceID)
		records = append(records, e.RecordID)
	}
	if err := s.requireRunChildren(ctx, tx, runID, sources, records); err != nil {
		return err
	}

	const columns = 17
	const perInsert = 400

	for start := 0; start < len(list); start += perInsert {
		end := start + perInsert
		if end > len(list) {
			end = len(list)
		}
		chunk := list[start:end]

		var sb strings.Builder
		args := make([]any, 0, len(chunk)*columns)
		sb.WriteString(`INSERT INTO tract.reconciliation_exceptions
			(id, run_id, source_id, kind, severity, record_id, external_id,
			 internal_ids, amount_minor, currency, precision, explanation,
			 suggestion, status, created_at, occurred_at, owner_id)
			VALUES `)

		for i, e := range chunk {
			if e.ID == "" {
				e.ID = newID("exc_")
			}
			if e.CreatedAt.IsZero() {
				e.CreatedAt = time.Now()
			}
			if e.OccurredAt.IsZero() {
				e.OccurredAt = e.CreatedAt
			}
			if i > 0 {
				sb.WriteString(",")
			}
			base := i * columns
			sb.WriteString("(")
			for c := 1; c <= columns; c++ {
				if c > 1 {
					sb.WriteString(",")
				}
				fmt.Fprintf(&sb, "$%d", base+c)
				if c == 8 {
					sb.WriteString("::text[]")
				}
			}
			sb.WriteString(")")
			args = append(args,
				e.ID, runID, e.SourceID, e.Kind, e.Severity,
				nullString(e.RecordID), nullString(e.ExternalID),
				pqStringArray(e.InternalIDs), minorToInt64(e.Amount),
				e.Currency, e.Precision, e.Explanation, e.Suggestion,
				e.Status, e.CreatedAt, e.OccurredAt, s.owner,
			)
		}

		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: exceptions of run %s", ErrAlreadyExists, runID)
			}
			return fmt.Errorf("insert exceptions: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit exceptions: %w", err)
	}
	return nil
}

// Exceptions lists a run's exceptions, most urgent first.
func (s *PostgresStore) Exceptions(ctx context.Context, runID, status, kind string, limit, offset int) ([]*Exception, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, run_id, source_id, kind, severity, COALESCE(record_id, ''),
		       COALESCE(external_id, ''), internal_ids, amount_minor, currency,
		       precision, occurred_at, explanation, suggestion, status,
		       COALESCE(resolution, ''), COALESCE(resolved_by, ''),
		       COALESCE(resolved_by_key, ''), resolved_at,
		       created_at
		FROM tract.reconciliation_exceptions
		WHERE run_id = $1 AND owner_id = $6
		  AND ($2 = '' OR status = $2)
		  AND ($3 = '' OR kind = $3)
		ORDER BY CASE severity WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END,
		         kind, external_id, id
		LIMIT NULLIF($4, 0) OFFSET $5`, runID, status, kind, limit, offset, s.owner)
	if err != nil {
		return nil, fmt.Errorf("list exceptions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*Exception, 0, limit)
	for rows.Next() {
		e, err := scanException(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Exception reads one exception.
func (s *PostgresStore) Exception(ctx context.Context, id string) (*Exception, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, run_id, source_id, kind, severity, COALESCE(record_id, ''),
		       COALESCE(external_id, ''), internal_ids, amount_minor, currency,
		       precision, occurred_at, explanation, suggestion, status,
		       COALESCE(resolution, ''), COALESCE(resolved_by, ''),
		       COALESCE(resolved_by_key, ''), resolved_at,
		       created_at
		FROM tract.reconciliation_exceptions
		WHERE id = $1 AND owner_id = $2`, id, s.owner)
	return scanException(row)
}

// ResolveException records a decision, refusing to overwrite an earlier one.
func (s *PostgresStore) ResolveException(ctx context.Context, id, status, resolution string, actor Actor, at time.Time) (*Exception, error) {
	if err := checkResolution(status, resolution); err != nil {
		return nil, err
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_exceptions
		SET status = $2, resolution = $3, resolved_by = $4, resolved_by_key = $5,
		    resolved_at = $6
		WHERE id = $1 AND owner_id = $7 AND status = 'open'`,
		id, status, resolution, strings.TrimSpace(actor.Name),
		strings.TrimSpace(actor.Key), at, s.owner)
	if err != nil {
		return nil, fmt.Errorf("resolve exception: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("resolve exception: %w", err)
	}
	if n == 0 {
		if _, err := s.Exception(ctx, id); err != nil {
			return nil, ErrNoException
		}
		return nil, ErrExceptionClosed
	}
	return s.Exception(ctx, id)
}

// CountExceptions returns the open exceptions of a run by severity.
func (s *PostgresStore) CountExceptions(ctx context.Context, runID string) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT severity, COUNT(*)
		FROM tract.reconciliation_exceptions
		WHERE run_id = $1 AND owner_id = $2 AND status = 'open'
		GROUP BY severity`, runID, s.owner)
	if err != nil {
		return nil, fmt.Errorf("count exceptions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := map[string]int{SeverityHigh: 0, SeverityMedium: 0, SeverityLow: 0}
	for rows.Next() {
		var (
			severity string
			n        int
		)
		if err := rows.Scan(&severity, &n); err != nil {
			return nil, fmt.Errorf("scan exception count: %w", err)
		}
		out[severity] = n
	}
	return out, rows.Err()
}

// scanException reads an exception row.
func scanException(row scanner) (*Exception, error) {
	var (
		e          Exception
		internals  pq.StringArray
		minor      int64
		resolvedAt sql.NullTime
	)
	err := row.Scan(&e.ID, &e.RunID, &e.SourceID, &e.Kind, &e.Severity, &e.RecordID,
		&e.ExternalID, &internals, &minor, &e.Currency, &e.Precision, &e.OccurredAt,
		&e.Explanation, &e.Suggestion, &e.Status, &e.Resolution, &e.ResolvedBy,
		&e.ResolvedByKey, &resolvedAt, &e.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoException
	}
	if err != nil {
		return nil, fmt.Errorf("scan exception: %w", err)
	}
	e.InternalIDs = []string(internals)
	e.Amount = big.NewInt(minor)
	if resolvedAt.Valid {
		t := resolvedAt.Time
		e.ResolvedAt = &t
	}
	return &e, nil
}

// nullString renders an empty string as SQL NULL, so a missing record id is
// absent rather than an empty string that reads like a value.
func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// AppendCandidates stores imported ledger entries, skipping known external ids.
//
// One transaction and one prepared statement: an import of a few thousand rows is
// the normal case, and a statement per row without a transaction would be a few
// thousand round trips. ON CONFLICT DO NOTHING reports zero rows affected for a
// row already there, which is how the skip count is produced without a second
// query per row.
func (s *PostgresStore) AppendCandidates(ctx context.Context, candidates []*StoredCandidate) (int, int, error) {
	if len(candidates) == 0 {
		return 0, 0, nil
	}

	tx, done, err := s.beginCounted(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("append candidates: %w", err)
	}
	defer done()

	known := 0
	if s.limits.ledgerEntries > 0 {
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM tract.reconciliation_candidates WHERE owner_id = $1`, s.owner).Scan(&known); err != nil {
			return 0, 0, fmt.Errorf("count candidates: %w", err)
		}
	}

	total := len(candidates)
	if candidates, err = s.withoutStoredCandidates(ctx, tx, candidates); err != nil {
		return 0, 0, err
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO tract.reconciliation_candidates
			(id, external_id, amount_minor, currency, precision, occurred_at,
			 reference, description, import_label, owner_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (owner_id, external_id) DO NOTHING`)
	if err != nil {
		return 0, 0, fmt.Errorf("append candidates: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	stored, skipped := 0, total-len(candidates)
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if strings.TrimSpace(c.ExternalID) == "" {
			return 0, 0, fmt.Errorf("%w: candidate without an external id", ErrInvalidSource)
		}
		res, err := stmt.ExecContext(ctx,
			c.ID, c.ExternalID, amountString(c.Amount), c.Currency, c.Precision,
			c.OccurredAt.UTC(), c.Reference, c.Description, c.ImportLabel, s.owner)
		if err != nil {
			return 0, 0, fmt.Errorf("append candidates: %w", err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, 0, fmt.Errorf("append candidates: %w", err)
		}
		if affected > 0 {
			stored++
			if err := s.limits.checkEntryCount(known + stored); err != nil {
				return 0, 0, err
			}
		} else {
			skipped++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("append candidates: %w", err)
	}
	return stored, skipped, nil
}

// CandidatesInWindow returns the imported entries the matcher reads.
//
// The precision filter is not decoration: comparing a ledger stored in hundredths
// of a cent against a statement in cents would be off by a hundred on every row,
// and the error would look like a systematic divergence rather than a unit
// mismatch.
func (s *PostgresStore) CandidatesInWindow(ctx context.Context, currency string, precision int, from, to time.Time) ([]*Candidate, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, amount_minor, currency, occurred_at, reference, description
		FROM tract.reconciliation_candidates
		WHERE owner_id = $5 AND currency = $1 AND precision = $2
		  AND occurred_at >= $3 AND occurred_at <= $4
		ORDER BY occurred_at`,
		currency, precision, from.UTC(), to.UTC(), s.owner)
	if err != nil {
		return nil, fmt.Errorf("candidates in window: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]*Candidate, 0, 64)
	for rows.Next() {
		var (
			c      Candidate
			amount string
		)
		if err := rows.Scan(&c.ID, &amount, &c.Currency, &c.OccurredAt,
			&c.Reference, &c.Description); err != nil {
			return nil, fmt.Errorf("candidates in window: %w", err)
		}
		v, ok := new(big.Int).SetString(amount, 10)
		if !ok {
			return nil, fmt.Errorf("candidates in window: unreadable amount %q", amount)
		}
		c.Amount = v
		out = append(out, &c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("candidates in window: %w", err)
	}
	return out, nil
}
