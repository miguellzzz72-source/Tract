package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// PostgresStore is the durable Store. It shares the API's connection pool, the
// same way the reconciliation store does.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgresStore wraps an existing pool.
func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) CreateAccount(ctx context.Context, account *Account) error {
	if account == nil || account.AccountID == "" {
		return fmt.Errorf("%w: account id is required", ErrInvalidRequest)
	}
	email := NormalizeEmail(account.Email)
	if email == "" {
		return fmt.Errorf("%w: email is required", ErrInvalidRequest)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.billing_accounts (account_id, email, name, company, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		account.AccountID, email, account.Name, account.Company, account.CreatedAt.UTC())
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return ErrEmailTaken
		}
		return fmt.Errorf("create account: %w", err)
	}
	account.Email = email
	return nil
}

func scanAccount(row rowScanner) (*Account, error) {
	var account Account
	err := row.Scan(&account.AccountID, &account.Email, &account.Name, &account.Company, &account.CreatedAt)
	if err != nil {
		return nil, err
	}
	account.CreatedAt = account.CreatedAt.UTC()
	return &account, nil
}

func (s *PostgresStore) Account(ctx context.Context, accountID string) (*Account, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT account_id, email, name, company, created_at
		FROM tract.billing_accounts
		WHERE account_id = $1`, accountID)
	account, err := scanAccount(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrStoreNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load account: %w", err)
	}
	return account, nil
}

func (s *PostgresStore) AccountByEmail(ctx context.Context, email string) (*Account, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT account_id, email, name, company, created_at
		FROM tract.billing_accounts
		WHERE email = $1`, NormalizeEmail(email))
	account, err := scanAccount(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrStoreNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load account by email: %w", err)
	}
	return account, nil
}

func (s *PostgresStore) Subscription(ctx context.Context, ownerID string) (*Subscription, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT owner_id, subscription_id, plan_id, interval, status, provider, provider_ref,
		       trial_ends_at, current_period_start, current_period_end,
		       cancel_at_period_end, manage_url, created_at, updated_at, extra_users, extra_connections
		FROM tract.billing_subscriptions
		WHERE owner_id = $1`, ownerID)
	sub, err := scanSubscription(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load subscription: %w", err)
	}
	return sub, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSubscription(row rowScanner) (*Subscription, error) {
	var (
		sub                              Subscription
		status                           string
		trialEndsAt                      sql.NullTime
		periodStart, periodEnd           sql.NullTime
		cancelAtPeriodEnd                bool
		provider, providerRef, manageURL sql.NullString
	)
	err := row.Scan(
		&sub.OwnerID, &sub.SubscriptionID, &sub.PlanID, &sub.Interval, &status,
		&provider, &providerRef, &trialEndsAt, &periodStart, &periodEnd,
		&cancelAtPeriodEnd, &manageURL, &sub.CreatedAt, &sub.UpdatedAt, &sub.Extras.Users, &sub.Extras.Connections,
	)
	if err != nil {
		return nil, err
	}
	sub.Status = SubscriptionStatus(status)
	sub.CancelAtPeriodEnd = cancelAtPeriodEnd
	sub.Provider = provider.String
	sub.ProviderRef = providerRef.String
	sub.ManageURL = manageURL.String
	if trialEndsAt.Valid {
		t := trialEndsAt.Time.UTC()
		sub.TrialEndsAt = &t
	}
	if periodStart.Valid {
		t := periodStart.Time.UTC()
		sub.CurrentPeriodStart = &t
	}
	if periodEnd.Valid {
		t := periodEnd.Time.UTC()
		sub.CurrentPeriodEnd = &t
	}
	return &sub, nil
}

func (s *PostgresStore) SaveSubscription(ctx context.Context, sub *Subscription) error {
	if sub == nil || sub.OwnerID == "" {
		return ErrOwnerRequired
	}
	if sub.CreatedAt.IsZero() {
		sub.CreatedAt = time.Now().UTC()
	}
	if sub.UpdatedAt.IsZero() {
		sub.UpdatedAt = sub.CreatedAt
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.billing_subscriptions
			(owner_id, subscription_id, plan_id, interval, status, provider, provider_ref,
			 trial_ends_at, current_period_start, current_period_end,
			 cancel_at_period_end, manage_url, created_at, updated_at, extra_users, extra_connections)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (owner_id) DO UPDATE SET
			subscription_id = EXCLUDED.subscription_id,
			plan_id = EXCLUDED.plan_id,
			interval = EXCLUDED.interval,
			status = EXCLUDED.status,
			provider = EXCLUDED.provider,
			provider_ref = EXCLUDED.provider_ref,
			trial_ends_at = EXCLUDED.trial_ends_at,
			current_period_start = EXCLUDED.current_period_start,
			current_period_end = EXCLUDED.current_period_end,
			cancel_at_period_end = EXCLUDED.cancel_at_period_end,
			manage_url = EXCLUDED.manage_url,
			updated_at = EXCLUDED.updated_at,
			extra_users = EXCLUDED.extra_users,
			extra_connections = EXCLUDED.extra_connections`,
		sub.OwnerID, sub.SubscriptionID, sub.PlanID, sub.Interval, string(sub.Status),
		sub.Provider, sub.ProviderRef, nullTime(sub.TrialEndsAt),
		nullTime(sub.CurrentPeriodStart), nullTime(sub.CurrentPeriodEnd),
		sub.CancelAtPeriodEnd, sub.ManageURL, sub.CreatedAt.UTC(), sub.UpdatedAt.UTC(),
		sub.Extras.Users, sub.Extras.Connections)
	if err != nil {
		return fmt.Errorf("save subscription: %w", err)
	}
	return nil
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC()
}

const (
	usageColumns = `owner_id, period, lines, updated_at, before_plan, over_lines, over_cents, over_charge`
	// overNow is Allowance.over for the lines that arrive now, in the same statement that
	// counts them, so that two files at once do not both find the plan with room.
	overNow = `CASE WHEN $7::bigint <= 0 THEN 0 ELSE GREATEST(0, u.lines - u.before_plan + EXCLUDED.lines - $6::bigint)
				- GREATEST(0, u.lines - u.before_plan - $6::bigint) END`
)

func usageFields(u *Usage) []any {
	return []any{&u.OwnerID, &u.Period, &u.Lines, &u.UpdatedAt, &u.BeforePlan, &u.OverLines, &u.OverCents, &u.OverCharge}
}

func (s *PostgresStore) Usage(ctx context.Context, ownerID, period string) (Usage, error) {
	var u Usage
	err := s.db.QueryRowContext(ctx, `
		SELECT `+usageColumns+`
		FROM tract.billing_usage
		WHERE owner_id = $1 AND period = $2`, ownerID, period).
		Scan(usageFields(&u)...)
	if errors.Is(err, sql.ErrNoRows) {
		return Usage{OwnerID: ownerID, Period: period}, nil
	}
	if err != nil {
		return Usage{}, fmt.Errorf("load usage: %w", err)
	}
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}

func (s *PostgresStore) AddUsage(ctx context.Context, ownerID, period string, lines int64, allowance Allowance, at time.Time) (Usage, error) {
	if lines < 0 {
		lines = 0
	}
	var u Usage
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO tract.billing_usage AS u (owner_id, period, lines, updated_at, over_lines, over_cents)
		VALUES ($1, $2, $3, $4, $5, $5 * $7::bigint)
		ON CONFLICT (owner_id, period) DO UPDATE SET
			lines = u.lines + EXCLUDED.lines,
			updated_at = EXCLUDED.updated_at,
			over_lines = u.over_lines + `+overNow+`,
			over_cents = u.over_cents + `+overNow+` * $7::bigint
		RETURNING `+usageColumns,
		ownerID, period, lines, at.UTC(), allowance.over(0, lines), allowance.Included, allowance.PerLineCents).
		Scan(usageFields(&u)...)
	if err != nil {
		return Usage{}, fmt.Errorf("record usage: %w", err)
	}
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}

func (s *PostgresStore) UsageHistory(ctx context.Context, ownerID string, limit int) ([]Usage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+usageColumns+`
		FROM tract.billing_usage
		WHERE owner_id = $1
		ORDER BY period DESC
		LIMIT COALESCE(NULLIF($2, 0), 24)`, ownerID, limit)
	if err != nil {
		return nil, fmt.Errorf("list usage: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Usage
	for rows.Next() {
		var u Usage
		if err := rows.Scan(usageFields(&u)...); err != nil {
			return nil, fmt.Errorf("scan usage: %w", err)
		}
		u.UpdatedAt = u.UpdatedAt.UTC()
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate usage: %w", err)
	}
	return out, nil
}

func (s *PostgresStore) RecordWebhookEvent(ctx context.Context, ev WebhookEvent) (bool, error) {
	if ev.Provider == "" || ev.EventID == "" {
		return false, ErrWebhookEventMismatch
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO tract.billing_webhook_events (provider, event_id, event_type, received_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (provider, event_id) DO NOTHING`,
		ev.Provider, ev.EventID, ev.EventType, ev.ReceivedAt.UTC())
	if err != nil {
		return false, fmt.Errorf("record billing webhook event: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("record billing webhook event: %w", err)
	}
	return n > 0, nil
}
