package reconciliation

// Payments read from the stored lines, in memory and in PostgreSQL.

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"
)

// --- memory ------------------------------------------------------------------

// chosenPayments returns every payment of the filter. The caller holds m.mu.
func (m *MemoryStore) chosenPayments(f PaymentFilter) []*Payment {
	var records []*Record
	for _, list := range m.records {
		records = append(records, list...)
	}
	all := groupPayments(records)
	for source, picture := range m.open {
		all = mergeOpen(all, source, picture.list, picture.asOf)
	}
	slices.SortFunc(all, paymentLess)
	return slices.DeleteFunc(all, func(p *Payment) bool { return !f.matches(p) })
}

// openPicture is the last answer about the open charges of a source.
type openPicture struct {
	list []*OpenPayment
	asOf time.Time
}

// ReplaceOpenPayments stores the open charges of a source in place of the last ones.
func (m *MemoryStore) ReplaceOpenPayments(_ context.Context, sourceID string, list []*OpenPayment, asOf time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sources[sourceID]; !ok {
		return ErrNoSource
	}
	picture := openPicture{asOf: asOf}
	for _, o := range list {
		picture.list = append(picture.list, o.clone())
	}
	m.open[sourceID] = picture
	return nil
}

// Payments lists the chosen payments, newest first, with their lines.
func (m *MemoryStore) Payments(_ context.Context, f PaymentFilter) ([]*Payment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	latest := map[string]*StoredPair{}
	at := map[string]time.Time{}
	for _, pair := range m.pairs {
		run := m.runs[pair.RunID]
		if run == nil || run.Status != RunCompleted {
			continue
		}
		if old, ok := at[pair.RecordID]; !ok || run.CreatedAt.After(old) {
			latest[pair.RecordID], at[pair.RecordID] = pair, run.CreatedAt
		}
	}
	page := paginate(m.chosenPayments(f), f.Limit, f.Offset)
	for _, p := range page {
		if src := m.sources[p.SourceID]; src != nil {
			p.Provider = src.Kind
		}
		for i := range p.Movements {
			if pair := latest[p.Movements[i].RecordID]; pair != nil {
				p.Movements[i].Book, p.Movements[i].InternalIDs = bookState(pair.Status), slices.Clone(pair.InternalIDs)
			}
		}
	}
	return page, nil
}

// SummarizePayments adds up the chosen payments by currency.
func (m *MemoryStore) SummarizePayments(_ context.Context, f PaymentFilter) ([]*PaymentTotal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	totals := []*PaymentTotal{}
	for _, p := range m.chosenPayments(f) {
		i := slices.IndexFunc(totals, func(t *PaymentTotal) bool { return t.Currency == p.Currency && t.Precision == p.Precision })
		if i < 0 {
			i, totals = len(totals), append(totals, newPaymentTotal(p.Currency, p.Precision))
		}
		totals[i].add(p)
	}
	slices.SortFunc(totals, func(a, b *PaymentTotal) int {
		return cmp.Or(cmp.Compare(a.Currency, b.Currency), cmp.Compare(a.Precision, b.Precision))
	})
	return totals, nil
}

// --- PostgreSQL --------------------------------------------------------------

// chosenPayments is the payments of an account that a filter chooses. Its values are
// $1 to $9; see paymentArgs.
const chosenPayments = `
	WITH line AS (
		SELECT source_id, payment_id, currency, precision, movement, amount_minor, occurred_at, id,
		       reference, description, method,
		       ROW_NUMBER() OVER (
		           PARTITION BY source_id, payment_id, currency, precision
		           ORDER BY (movement = 'payment') DESC, occurred_at, id) AS place
		FROM tract.reconciliation_records
		WHERE owner_id = $1 AND payment_id <> '' AND ($2 = '' OR source_id = $2)
	), added AS (
		SELECT source_id, payment_id, currency, precision,
		       COALESCE(SUM(amount_minor) FILTER (WHERE movement = 'payment'), 0)  AS gross,
		       COALESCE(-SUM(amount_minor) FILTER (WHERE movement = 'fee'), 0)     AS fee,
		       COALESCE(-SUM(amount_minor) FILTER (WHERE movement = 'refund'), 0)  AS refunded,
		       COALESCE(-SUM(amount_minor) FILTER (WHERE movement = 'dispute'), 0) AS disputed,
		       COALESCE(SUM(amount_minor) FILTER (WHERE movement NOT IN ('payment', 'fee', 'refund', 'dispute')), 0) AS other,
		       SUM(amount_minor) AS net,
		       MAX(reference)   FILTER (WHERE place = 1) AS reference,
		       MAX(description) FILTER (WHERE place = 1) AS description,
		       MAX(method)      FILTER (WHERE place = 1) AS method,
		       MAX(occurred_at) FILTER (WHERE place = 1) AS occurred_at,
		       MAX(occurred_at) AS updated_at,
		       BOOL_OR(LOWER(reference) LIKE $5 OR LOWER(description) LIKE $5 OR LOWER(payment_id) LIKE $5) AS found
		FROM line
		GROUP BY source_id, payment_id, currency, precision
	), said AS (
		SELECT *, CASE
			WHEN disputed > 0 THEN 'disputed'
			WHEN refunded > 0 AND refunded >= gross THEN 'refunded'
			WHEN refunded > 0 THEN 'partially_refunded'
			WHEN gross > 0 THEN 'paid'
			ELSE 'charges_only' END AS status
		FROM added
	), open AS (
		SELECT *, LOWER(reference) LIKE $5 OR LOWER(description) LIKE $5 OR LOWER(payment_id) LIKE $5 AS found
		FROM tract.reconciliation_open_payments
		WHERE owner_id = $1 AND ($2 = '' OR source_id = $2)
	), both_sides AS (
		SELECT s.*, o.status AS open_status, o.amount_minor, o.reference AS open_reference, o.description AS open_description,
		       o.method AS open_method, o.created_at, o.due_at, o.as_of, o.found AS open_found,
		       o.source_id AS o_source, o.payment_id AS o_payment, o.currency AS o_currency, o.precision AS o_precision,
		       COALESCE(s.status, 'charges_only') = 'charges_only' AND o.status IS NOT NULL AS is_open
		FROM said s
		FULL JOIN open o ON o.source_id = s.source_id AND o.payment_id = s.payment_id
		                AND o.currency = s.currency AND o.precision = s.precision
	), payment AS (
		SELECT COALESCE(source_id, o_source) AS source_id, COALESCE(payment_id, o_payment) AS payment_id,
		       COALESCE(currency, o_currency) AS currency, COALESCE(precision, o_precision) AS precision,
		       COALESCE(gross, 0) AS gross, COALESCE(fee, 0) AS fee, COALESCE(refunded, 0) AS refunded,
		       COALESCE(disputed, 0) AS disputed, COALESCE(other, 0) AS other, COALESCE(net, 0) AS net,
		       CASE WHEN is_open OR open_status = 'receivable' THEN amount_minor ELSE 0 END AS open,
		       CASE WHEN is_open THEN open_status ELSE status END AS status,
		       CASE WHEN is_open THEN open_reference ELSE reference END AS reference,
		       CASE WHEN is_open THEN open_description ELSE description END AS description,
		       CASE WHEN is_open THEN open_method ELSE method END AS method,
		       CASE WHEN is_open THEN created_at ELSE occurred_at END AS occurred_at,
		       COALESCE(updated_at, as_of) AS updated_at, due_at, as_of,
		       source_id IS NOT NULL AS moved, COALESCE(found, false) OR COALESCE(open_found, false) AS found
		FROM both_sides
	), chosen AS (
		SELECT * FROM payment
		WHERE ($3 = '' OR status = $3) AND ($4 = '' OR method = $4)
		  AND ($5 = '%%' OR found OR gross * $6 = $7::numeric * precision
		       OR (open > 0 AND open * $6 = $7::numeric * precision))
		  AND ($8::timestamptz IS NULL OR occurred_at >= $8) AND ($9::timestamptz IS NULL OR occurred_at < $9)
	)`

// amountScale is the precision a searched amount is read at, finer than any currency.
const amountScale = 10000

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (s *PostgresStore) paymentArgs(f PaymentFilter) []any {
	bound := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t
	}
	var amount any
	if value, ok := searchedAmount(f.Search, amountScale); ok {
		amount = value.String()
	}
	pattern := "%" + likeEscaper.Replace(strings.ToLower(strings.TrimSpace(f.Search))) + "%"
	return []any{s.owner, f.SourceID, f.Status, f.Method, pattern, amountScale, amount, bound(f.From), bound(f.To)}
}

// Payments lists the chosen payments, newest first, with their lines.
func (s *PostgresStore) Payments(ctx context.Context, f PaymentFilter) ([]*Payment, error) {
	rows, err := s.db.QueryContext(ctx, chosenPayments+`
		SELECT c.source_id, c.payment_id, src.kind, c.reference, c.description, c.method, c.status, c.currency, c.precision,
		       c.gross::text, c.fee::text, c.refunded::text, c.disputed::text, c.other::text, c.net::text,
		       c.open::text, c.due_at, c.as_of, c.occurred_at, c.updated_at
		FROM chosen c
		JOIN tract.reconciliation_sources src ON src.id = c.source_id AND src.owner_id = $1
		ORDER BY c.occurred_at DESC, c.source_id COLLATE "C", c.payment_id COLLATE "C", c.currency COLLATE "C"
		LIMIT NULLIF($10, 0) OFFSET $11`, append(s.paymentArgs(f), f.Limit, f.Offset)...)
	if err != nil {
		return nil, fmt.Errorf("list payments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := []*Payment{}
	for rows.Next() {
		var p Payment
		var gross, fee, refunded, disputed, other, net, open string
		var due, asOf sql.NullTime
		if err := rows.Scan(&p.SourceID, &p.PaymentID, &p.Provider, &p.Reference, &p.Description, &p.Method, &p.Status,
			&p.Currency, &p.Precision, &gross, &fee, &refunded, &disputed, &other, &net,
			&open, &due, &asOf, &p.OccurredAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan payment: %w", err)
		}
		if err := scanMinors([]string{gross, fee, refunded, disputed, other, net, open},
			&p.Gross, &p.Fee, &p.Refunded, &p.Disputed, &p.Other, &p.Net, &p.Open); err != nil {
			return nil, err
		}
		p.DueAt, p.AsOf = due.Time, asOf.Time
		out = append(out, &p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list payments: %w", err)
	}
	return out, s.addMovements(ctx, out)
}

func scanMinors(texts []string, into ...**big.Int) error {
	for i, text := range texts {
		value, err := minorFromText(text)
		if err != nil {
			return err
		}
		*into[i] = value
	}
	return nil
}

// addMovements reads the lines of some payments, each with what the latest run said.
func (s *PostgresStore) addMovements(ctx context.Context, payments []*Payment) error {
	if len(payments) == 0 {
		return nil
	}
	type key struct {
		source, payment, currency string
		precision                 int
	}
	byKey := map[key]*Payment{}
	var sources, ids []string
	for _, p := range payments {
		byKey[key{p.SourceID, p.PaymentID, p.Currency, p.Precision}] = p
		sources, ids = append(sources, p.SourceID), append(ids, p.PaymentID)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.source_id, r.payment_id, r.currency, r.precision, r.id, r.movement, r.description,
		       r.amount_minor, r.occurred_at, COALESCE(latest.status, ''), COALESCE(latest.internal_ids, '{}')
		FROM tract.reconciliation_records r
		JOIN UNNEST($2::text[], $3::text[]) AS wanted (source_id, payment_id)
		  ON r.source_id = wanted.source_id AND r.payment_id = wanted.payment_id
		LEFT JOIN LATERAL (
			SELECT p.status, p.internal_ids
			FROM tract.reconciliation_pairs p
			JOIN tract.reconciliation_runs run ON run.id = p.run_id AND run.owner_id = $1 AND run.status = 'completed'
			WHERE p.record_id = r.id AND p.owner_id = $1
			ORDER BY run.created_at DESC, p.id LIMIT 1) latest ON true
		WHERE r.owner_id = $1
		ORDER BY r.occurred_at, r.id COLLATE "C"`, s.owner, pq.Array(sources), pq.Array(ids))
	if err != nil {
		return fmt.Errorf("lines of payments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	seen := map[string]bool{}
	for rows.Next() {
		var (
			k         key
			m         PaymentMovement
			minor     int64
			status    string
			internals pq.StringArray
		)
		if err := rows.Scan(&k.source, &k.payment, &k.currency, &k.precision, &m.RecordID, &m.Kind, &m.Description,
			&minor, &m.OccurredAt, &status, &internals); err != nil {
			return fmt.Errorf("lines of payments: %w", err)
		}
		p := byKey[k]
		// A payment in two currencies is asked for twice.
		if p == nil || seen[m.RecordID] {
			continue
		}
		seen[m.RecordID] = true
		m.Amount, m.Book = big.NewInt(minor), bookState(status)
		if len(internals) > 0 {
			m.InternalIDs = internals
		}
		p.Movements = append(p.Movements, m)
	}
	return rows.Err()
}

// SummarizePayments adds up the chosen payments by currency.
func (s *PostgresStore) SummarizePayments(ctx context.Context, f PaymentFilter) ([]*PaymentTotal, error) {
	rows, err := s.db.QueryContext(ctx, chosenPayments+`
		SELECT currency, precision, COUNT(*) FILTER (WHERE moved), SUM(gross)::text, SUM(fee)::text, SUM(refunded)::text,
		       SUM(disputed)::text, SUM(other)::text, SUM(net)::text,
		       COALESCE(SUM(open) FILTER (WHERE status = 'pending'), 0)::text,
		       COALESCE(SUM(open) FILTER (WHERE status = 'overdue'), 0)::text,
		       COALESCE(SUM(open) FILTER (WHERE status NOT IN ('pending', 'overdue', 'failed')), 0)::text
		FROM chosen GROUP BY currency, precision ORDER BY currency COLLATE "C", precision`, s.paymentArgs(f)...)
	if err != nil {
		return nil, fmt.Errorf("summarize payments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := []*PaymentTotal{}
	for rows.Next() {
		var t PaymentTotal
		var gross, fee, refunded, disputed, other, net, pending, overdue, receivable string
		if err := rows.Scan(&t.Currency, &t.Precision, &t.Count, &gross, &fee, &refunded, &disputed, &other, &net,
			&pending, &overdue, &receivable); err != nil {
			return nil, fmt.Errorf("summarize payments: %w", err)
		}
		if err := scanMinors([]string{gross, fee, refunded, disputed, other, net, pending, overdue, receivable},
			&t.Gross, &t.Fee, &t.Refunded, &t.Disputed, &t.Other, &t.Net, &t.Pending, &t.Overdue, &t.Receivable); err != nil {
			return nil, err
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

// ReplaceOpenPayments stores the open charges of a source in place of the last ones.
func (s *PostgresStore) ReplaceOpenPayments(ctx context.Context, sourceID string, list []*OpenPayment, asOf time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("replace open payments: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.requireOwned(ctx, tx, ownedSources, ErrNoSource, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM tract.reconciliation_open_payments WHERE source_id = $1 AND owner_id = $2`, sourceID, s.owner); err != nil {
		return fmt.Errorf("replace open payments: %w", err)
	}
	n := len(list)
	text := make([][]string, 6)
	precisions, amounts := make([]int64, n), make([]int64, n)
	created, due := make([]string, n), make([]sql.NullString, n)
	for i, o := range list {
		for column, value := range []string{o.PaymentID, o.Currency, o.Status, o.Reference, o.Description, o.Method} {
			text[column] = append(text[column], value)
		}
		precisions[i], amounts[i] = int64(o.Precision), minorToInt64(o.Amount)
		created[i] = o.CreatedAt.UTC().Format(time.RFC3339Nano)
		if !o.DueAt.IsZero() {
			due[i] = sql.NullString{String: o.DueAt.UTC().Format(time.RFC3339Nano), Valid: true}
		}
	}
	if n > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tract.reconciliation_open_payments
				(source_id, owner_id, as_of, payment_id, currency, status, reference, description, method,
				 precision, amount_minor, created_at, due_at)
			SELECT $1, $2, $3, * FROM UNNEST($4::text[], $5::text[], $6::text[], $7::text[], $8::text[], $9::text[],
			                                 $10::int[], $11::bigint[], $12::timestamptz[], $13::timestamptz[])`,
			sourceID, s.owner, asOf.UTC(), pq.Array(text[0]), pq.Array(text[1]), pq.Array(text[2]), pq.Array(text[3]),
			pq.Array(text[4]), pq.Array(text[5]), pq.Array(precisions), pq.Array(amounts), pq.Array(created), pq.Array(due)); err != nil {
			return fmt.Errorf("replace open payments: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("replace open payments: %w", err)
	}
	return nil
}

// fillPayments says which payment some stored lines belong to, when they were stored
// before Tract knew. Everything else about a stored line stays as it was.
func (s *PostgresStore) fillPayments(ctx context.Context, chunk []*Record) error {
	var sources, externals, payments, movements, methods []string
	for _, r := range chunk {
		if r.Movement != "" {
			sources, externals = append(sources, r.SourceID), append(externals, r.ExternalID)
			payments, movements, methods = append(payments, r.PaymentID), append(movements, r.Movement), append(methods, r.Method)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE tract.reconciliation_records r
		SET payment_id = n.payment_id, movement = n.movement, method = n.method
		FROM UNNEST($2::text[], $3::text[], $4::text[], $5::text[], $6::text[])
		     AS n (source_id, external_id, payment_id, movement, method)
		WHERE r.owner_id = $1 AND r.source_id = n.source_id AND r.external_id = n.external_id AND r.movement = ''`,
		s.owner, pq.Array(sources), pq.Array(externals), pq.Array(payments), pq.Array(movements), pq.Array(methods)); err != nil {
		return fmt.Errorf("fill payments: %w", err)
	}
	return nil
}
