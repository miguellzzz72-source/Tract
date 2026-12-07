package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// graphDoc is the serialized form stored in workflow_definitions.graph. Only the
// graph lives there; identity and lifecycle live in columns, so there is one
// source of truth for each fact.
type graphDoc struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// terminalStatuses is the SQL mirror of RunStatus.Terminal(). Keeping it here
// rather than interpolating the Go switch keeps the two definitions visible
// side by side for review.
const terminalStatuses = `('completed', 'failed', 'compensated', 'cancelled')`

// PostgresStore is the durable Store. It uses the caller's *sql.DB so the
// workflow engine shares the ledger's connection pool instead of opening a
// second one.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgresStore wraps an existing connection pool.
func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

// SaveDefinition persists one version.
//
// Published versions are immutable: the ON CONFLICT clause only updates rows
// still in draft, so editing a version that already ran is impossible by
// construction. That is the point — a run records (id, version), and if the
// graph behind a version could change, the journal would describe a flow that
// no longer exists.
//
// The guarded UPDATE reports zero rows when the target is not a draft, which
// would otherwise look like success. It is surfaced as ErrDefinitionImmutable.
//
// Every mutable column is refreshed, not just the graph: a rename is the most
// common draft edit of all, and an UPDATE that only touches graph makes the
// rename silently vanish while still returning 200.
func (s *PostgresStore) SaveDefinition(ctx context.Context, d *Definition) error {
	graph, err := json.Marshal(graphDoc{Nodes: d.Nodes, Edges: d.Edges})
	if err != nil {
		return fmt.Errorf("marshal graph: %w", err)
	}
	status := d.Status
	if status == "" {
		status = StatusDraft
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.workflow_definitions (id, name, version, status, graph)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id, version) DO UPDATE
		SET name   = EXCLUDED.name,
		    status = EXCLUDED.status,
		    graph  = EXCLUDED.graph
		WHERE tract.workflow_definitions.status = 'draft'`,
		d.ID, d.Name, d.Version, status, graph)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: %v", ErrDefinitionConflict, err)
		}
		return fmt.Errorf("save definition: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDefinitionImmutable
	}
	d.Status = status
	return nil
}

// CreateVersion inserts a new version and fails if the row already exists.
//
// ON CONFLICT DO NOTHING rather than an error: it keeps the statement valid in
// a transaction that has already done work, and RowsAffected tells us what
// happened without parsing a message.
func (s *PostgresStore) CreateVersion(ctx context.Context, d *Definition) error {
	graph, err := json.Marshal(graphDoc{Nodes: d.Nodes, Edges: d.Edges})
	if err != nil {
		return fmt.Errorf("marshal graph: %w", err)
	}
	status := d.Status
	if status == "" {
		status = StatusDraft
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.workflow_definitions (id, name, version, status, graph)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id, version) DO NOTHING`,
		d.ID, d.Name, d.Version, status, graph)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: %v", ErrDefinitionConflict, err)
		}
		return fmt.Errorf("create version: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDefinitionConflict
	}
	d.Status = status
	return nil
}

// Definition loads one version. version <= 0 loads the latest.
func (s *PostgresStore) Definition(ctx context.Context, id string, version int) (*Definition, error) {
	const cols = `id, name, version, status, graph, created_at`

	var (
		row *sql.Row
	)
	if version > 0 {
		row = s.db.QueryRowContext(ctx, `
			SELECT `+cols+`
			FROM tract.workflow_definitions
			WHERE id = $1 AND version = $2`, id, version)
	} else {
		row = s.db.QueryRowContext(ctx, `
			SELECT `+cols+`
			FROM tract.workflow_definitions
			WHERE id = $1
			ORDER BY version DESC
			LIMIT 1`, id)
	}
	return scanDefinition(row)
}

// Definitions lists one version per workflow, newest families last so the
// ordering is stable across pagination.
//
// A status filter selects which version represents the workflow rather than
// discarding the workflow: with v1 active and v2 in draft, ?status=active must
// still report v1. Filtering after the window instead would hide a live version
// the moment someone opens the editor, which reads as "the workflow is gone".
func (s *PostgresStore) Definitions(ctx context.Context, status string, limit, offset int) ([]*Definition, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, version, status, graph, created_at
		FROM (
		    SELECT d.*,
		           ROW_NUMBER() OVER (PARTITION BY id ORDER BY version DESC) AS rn
		    FROM tract.workflow_definitions d
		    WHERE ($1 = '' OR d.status = $1)
		) latest
		WHERE rn = 1
		ORDER BY name, id
		LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list definitions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*Definition
	for rows.Next() {
		d, err := scanDefinitionRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PostgresStore) DefinitionVersions(ctx context.Context, id string) ([]*Definition, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, version, status, graph, created_at
		FROM tract.workflow_definitions
		WHERE id = $1
		ORDER BY version DESC`, id)
	if err != nil {
		return nil, fmt.Errorf("list definition versions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*Definition
	for rows.Next() {
		d, err := scanDefinitionRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, ErrNoDefinition
	}
	return out, rows.Err()
}

// SetDefinitionStatus moves a version between draft, active and archived.
// An archived version is final: it cannot be reactivated, because runs still
// point at it and "un-archiving" would change what the archive means.
func (s *PostgresStore) SetDefinitionStatus(ctx context.Context, id string, version int, status string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.workflow_definitions
		SET status = $3
		WHERE id = $1 AND version = $2 AND status <> 'archived'`,
		id, version, status)
	if err != nil {
		return fmt.Errorf("set definition status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoDefinition
	}
	return nil
}

func (s *PostgresStore) CreateRun(ctx context.Context, r *Run) error {
	if r.DefinitionVersion <= 0 {
		return errors.New("workflow: run needs a definition version")
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now()
	}
	if r.Status == "" {
		r.Status = RunPending
	}
	input, err := marshalMap(r.Input)
	if err != nil {
		return err
	}
	runCtx, err := marshalMap(r.Context)
	if err != nil {
		return err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO tract.workflow_runs
		    (id, definition_id, definition_version, status, input, context, current_node)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))`,
		r.ID, r.DefinitionID, r.DefinitionVersion, r.Status, input, runCtx, r.CurrentNode)
	if err != nil {
		return fmt.Errorf("create run: %w", err)
	}
	return nil
}

func (s *PostgresStore) Run(ctx context.Context, id string) (*Run, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, definition_id, definition_version, status, input, context,
		       COALESCE(current_node, ''), COALESCE(error, ''), COALESCE(locked_by, ''),
		       created_at, finished_at
		FROM tract.workflow_runs
		WHERE id = $1`, id)
	return scanRun(row)
}

func (s *PostgresStore) Runs(ctx context.Context, definitionID, status string, limit, offset int) ([]*Run, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, definition_id, definition_version, status, input, context,
		       COALESCE(current_node, ''), COALESCE(error, ''), COALESCE(locked_by, ''),
		       created_at, finished_at
		FROM tract.workflow_runs
		WHERE ($1 = '' OR definition_id = $1)
		  AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4`, definitionID, status, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*Run
	for rows.Next() {
		r, err := scanRunRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ClaimRun leases one runnable run to a worker.
//
// The inner SELECT uses FOR UPDATE SKIP LOCKED, so concurrent workers take
// different rows instead of queueing behind each other or double-claiming the
// same run. The lease is what makes crash recovery work: a worker that dies
// stops renewing, the lock expires, and the run becomes claimable again.
//
// 'compensating' is in the claimable set deliberately. A worker that dies while
// reversing a transfer leaves the run in that state; excluding it would strand
// the reversal forever, which is the one failure mode a ledger cannot tolerate.
func (s *PostgresStore) ClaimRun(ctx context.Context, workerID string, lease time.Duration) (*Run, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE tract.workflow_runs r
		SET status = CASE WHEN r.status = 'pending' THEN 'running' ELSE r.status END,
		    locked_until = now() + ($1::bigint * interval '1 millisecond'),
		    locked_by = $2
		WHERE r.id = (
		    SELECT id
		    FROM tract.workflow_runs
		    WHERE status IN ('pending', 'running', 'compensating')
		      AND (locked_until IS NULL OR locked_until < now())
		    ORDER BY created_at
		    LIMIT 1
		    FOR UPDATE SKIP LOCKED
		)
		RETURNING r.id, r.definition_id, r.definition_version, r.status, r.input,
		          r.context, COALESCE(r.current_node, ''), COALESCE(r.error, ''),
		          COALESCE(r.locked_by, ''), r.created_at, r.finished_at`,
		lease.Milliseconds(), workerID)

	run, err := scanRun(row)
	if errors.Is(err, ErrNoRun) {
		return nil, nil
	}
	return run, err
}

// RenewLease extends the lease held by workerID.
//
// A worker that loses its lease must stop writing to the run: another worker
// owns it now, and two writers in one journal produce attempts that describe a
// state that never existed. The condition on locked_by is what makes that
// detectable.
func (s *PostgresStore) RenewLease(ctx context.Context, runID, workerID string, lease time.Duration) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.workflow_runs
		SET locked_until = now() + ($3::bigint * interval '1 millisecond')
		WHERE id = $1 AND locked_by = $2
		  AND status NOT IN `+terminalStatuses,
		runID, workerID, lease.Milliseconds())
	if err != nil {
		return fmt.Errorf("renew lease: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Either the run is gone or someone else holds it. Distinguishing the
		// two matters: the first is a lost run, the second is a lost lease.
		var exists bool
		if err := s.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM tract.workflow_runs WHERE id = $1)`, runID).
			Scan(&exists); err != nil {
			return fmt.Errorf("renew lease: %w", err)
		}
		if !exists {
			return ErrNoRun
		}
		return ErrLeaseLost
	}
	return nil
}

// LeaseRun leases one specific run, unlike ClaimRun which takes the oldest
// available. The API uses it to execute a run inline without racing a worker
// for the same row.
func (s *PostgresStore) LeaseRun(ctx context.Context, runID, workerID string, lease time.Duration) (*Run, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE tract.workflow_runs r
		SET status = CASE WHEN r.status = 'pending' THEN 'running' ELSE r.status END,
		    locked_until = now() + ($3::bigint * interval '1 millisecond'),
		    locked_by = $2
		WHERE r.id = $1
		  AND status IN ('pending', 'running', 'compensating')
		  AND (locked_until IS NULL OR locked_until < now() OR locked_by = $2)
		RETURNING r.id, r.definition_id, r.definition_version, r.status, r.input,
		          r.context, COALESCE(r.current_node, ''), COALESCE(r.error, ''),
		          COALESCE(r.locked_by, ''), r.created_at, r.finished_at`,
		runID, workerID, lease.Milliseconds())

	run, err := scanRun(row)
	if errors.Is(err, ErrNoRun) {
		return nil, ErrNoRun
	}
	return run, err
}

// ReleaseLease drops the lease so the next worker claims the run immediately
// instead of waiting for the lease to expire. Used by the operator "resume"
// action after a worker dies mid-run.
func (s *PostgresStore) ReleaseLease(ctx context.Context, runID string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.workflow_runs
		SET locked_until = NULL, locked_by = NULL
		WHERE id = $1 AND status NOT IN `+terminalStatuses, runID)
	if err != nil {
		return fmt.Errorf("release lease: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var status string
		err := s.db.QueryRowContext(ctx,
			`SELECT status FROM tract.workflow_runs WHERE id = $1`, runID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoRun
		}
		if err != nil {
			return fmt.Errorf("release lease: %w", err)
		}
		return ErrRunTerminal
	}
	return nil
}

func (s *PostgresStore) CancelRun(ctx context.Context, runID string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.workflow_runs
		SET status = 'cancelled', finished_at = now()
		WHERE id = $1
		  AND status NOT IN `+terminalStatuses+`
		  AND status <> 'compensating'`, runID)
	if err != nil {
		return fmt.Errorf("cancel run: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var status string
		err := s.db.QueryRowContext(ctx,
			`SELECT status FROM tract.workflow_runs WHERE id = $1`, runID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoRun
		}
		if err != nil {
			return fmt.Errorf("cancel run: %w", err)
		}
		if status == string(RunCompensating) {
			return ErrRunCompensating
		}
		return ErrRunTerminal
	}
	return nil
}

// UpdateRun persists progress. It deliberately does not touch locked_until or
// locked_by: the lease belongs to the claim, and only RenewLease extends it.
//
// A terminal run is not writable. Without that guard a worker that finishes a
// node after an operator cancelled the run writes 'completed' over the
// cancellation, and the run comes back to life — after the operator was told
// it had stopped. Compensation is the deliberate exception: it is the reversal
// of money that already moved, so it outranks a cancellation. Blocking it
// would strand the ledger unbalanced with no automatic way back.
func (s *PostgresStore) UpdateRun(ctx context.Context, r *Run) error {
	runCtx, err := marshalMap(r.Context)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.workflow_runs
		SET status = $2,
		    context = $3,
		    current_node = NULLIF($4, ''),
		    error = NULLIF($5, ''),
		    finished_at = $6
		WHERE id = $1
		  AND (status NOT IN `+terminalStatuses+`
		       OR $2 IN ('compensating', 'compensated'))`,
		r.ID, string(r.Status), runCtx, r.CurrentNode, r.Error, r.FinishedAt)
	if err != nil {
		return fmt.Errorf("update run: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return s.runWriteConflict(ctx, r.ID)
	}
	return nil
}

// runWriteConflict explains a run update that matched no row.
//
// A terminal run is not an error the caller should retry: it means the world
// moved underneath it. Reporting ErrNoRun instead would send an operator
// hunting for a run that exists.
func (s *PostgresStore) runWriteConflict(ctx context.Context, runID string) error {
	var exists bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM tract.workflow_runs WHERE id = $1)`, runID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("update run: %w", err)
	}
	if !exists {
		return ErrNoRun
	}
	return ErrRunTerminal
}

func (s *PostgresStore) AppendStep(ctx context.Context, st *Step) error {
	if st.StartedAt.IsZero() {
		st.StartedAt = time.Now()
	}
	output, err := marshalMap(st.Output)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO tract.workflow_steps
		    (run_id, node_id, attempt, status, output, error, idempotency_key, started_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8)`,
		st.RunID, st.NodeID, st.Attempt, string(st.Status), output, st.Error,
		st.IdempotencyKey, st.StartedAt)
	if err != nil {
		return fmt.Errorf("append step: %w", err)
	}
	return nil
}

func (s *PostgresStore) UpdateStep(ctx context.Context, st *Step) error {
	output, err := marshalMap(st.Output)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE tract.workflow_steps
		SET status = $4,
		    output = $5,
		    error = NULLIF($6, ''),
		    finished_at = $7
		WHERE run_id = $1 AND node_id = $2 AND attempt = $3`,
		st.RunID, st.NodeID, st.Attempt, string(st.Status), output, st.Error, st.FinishedAt)
	if err != nil {
		return fmt.Errorf("update step: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("step %s/%s#%d not found", st.RunID, st.NodeID, st.Attempt)
	}
	return nil
}

func (s *PostgresStore) Steps(ctx context.Context, runID string) ([]Step, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT run_id, node_id, attempt, status, output, COALESCE(error, ''),
		       idempotency_key, started_at, finished_at
		FROM tract.workflow_steps
		WHERE run_id = $1
		ORDER BY id`, runID)
	if err != nil {
		return nil, fmt.Errorf("load steps: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Step
	for rows.Next() {
		var (
			st     Step
			output []byte
			fin    sql.NullTime
		)
		if err := rows.Scan(&st.RunID, &st.NodeID, &st.Attempt, &st.Status, &output,
			&st.Error, &st.IdempotencyKey, &st.StartedAt, &fin); err != nil {
			return nil, fmt.Errorf("scan step: %w", err)
		}
		st.Output = unmarshalMap(output)
		if fin.Valid {
			t := fin.Time
			st.FinishedAt = &t
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// scanner is the subset of *sql.Row and *sql.Rows the scan helpers need, so the
// single-row and multi-row paths share one decoding routine.
type scanner interface {
	Scan(dest ...any) error
}

// isUniqueViolation reports Postgres SQLSTATE 23505.
//
// It reads the error code rather than the message because the server
// localizes messages, so matching on text only works on an English cluster —
// which is exactly the kind of bug that never shows up in development.
func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code == "23505"
	}
	return false
}

func scanDefinition(row scanner) (*Definition, error) {
	d, err := scanDefinitionRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoDefinition
	}
	return d, err
}

func scanDefinitionRow(row scanner) (*Definition, error) {
	var (
		d     Definition
		graph []byte
	)
	if err := row.Scan(&d.ID, &d.Name, &d.Version, &d.Status, &graph, &d.CreatedAt); err != nil {
		return nil, err
	}
	var doc graphDoc
	if err := json.Unmarshal(graph, &doc); err != nil {
		return nil, fmt.Errorf("decode graph: %w", err)
	}
	d.Nodes = doc.Nodes
	d.Edges = doc.Edges
	d.Index()
	return &d, nil
}

func scanRun(row scanner) (*Run, error) {
	r, err := scanRunRows(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoRun
	}
	if err != nil {
		return nil, fmt.Errorf("scan run: %w", err)
	}
	return r, nil
}

func scanRunRows(row scanner) (*Run, error) {
	var (
		r      Run
		input  []byte
		runCtx []byte
		fin    sql.NullTime
		status string
	)
	err := row.Scan(&r.ID, &r.DefinitionID, &r.DefinitionVersion, &status, &input,
		&runCtx, &r.CurrentNode, &r.Error, &r.WorkerID, &r.CreatedAt, &fin)
	if err != nil {
		return nil, err
	}
	r.Status = RunStatus(status)
	r.Input = unmarshalMap(input)
	r.Context = unmarshalMap(runCtx)
	if r.Context == nil {
		r.Context = map[string]any{}
	}
	if fin.Valid {
		t := fin.Time
		r.FinishedAt = &t
	}
	return &r, nil
}

func marshalMap(m map[string]any) ([]byte, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

func unmarshalMap(b []byte) map[string]any {
	if len(b) == 0 {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]any{}
	}
	return m
}
