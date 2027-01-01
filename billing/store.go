package billing

import (
	"context"
	"errors"
	"time"
)

// ErrStoreNotFound is returned by stores when an owner has no row yet. The
// service treats "no subscription" and "not found" the same way: the account is
// on the free plan.
var ErrStoreNotFound = errors.New("billing: not found")

// Usage is the metered consumption of one owner in one period (UTC month,
// "2006-01"). Lines counts unique statement records accepted by ingestion;
// re-uploading the same statement does not count again because ingestion
// deduplicates on (source, external id) before returning the stored count.
type Usage struct {
	OwnerID   string    `json:"owner_id"`
	Period    string    `json:"period"`
	Lines     int64     `json:"lines"`
	UpdatedAt time.Time `json:"updated_at"`
	// BeforePlan are the lines of the month from before the current plan began.
	BeforePlan int64 `json:"-"`
	// OverLines and OverCents are what went over the plan, at the price of that moment, and
	// OverCharge the charge they went to.
	OverLines  int64  `json:"over_lines"`
	OverCents  int64  `json:"over_cents"`
	OverCharge string `json:"-"`
}

// WebhookEvent is one provider delivery remembered for idempotency. Providers
// retry; the same event id must never apply twice.
type WebhookEvent struct {
	Provider   string
	EventID    string
	EventType  string
	ReceivedAt time.Time
}

// Store is the persistence boundary of billing.
type Store interface {
	RecurrenceStore
	LinesStore
	ProfileStore

	// Subscription returns the owner's subscription or (nil, nil) when none
	// exists. A missing subscription is not an error; it means "free plan".
	Subscription(ctx context.Context, ownerID string) (*Subscription, error)
	// SaveSubscription inserts or replaces the owner's subscription.
	SaveSubscription(ctx context.Context, sub *Subscription) error

	// Usage returns consumption for one period; a missing row is zero lines.
	Usage(ctx context.Context, ownerID, period string) (Usage, error)
	// AddUsage atomically increments the period counter, and what went over the allowance,
	// and returns the new total.
	AddUsage(ctx context.Context, ownerID, period string, lines int64, allowance Allowance, at time.Time) (Usage, error)
	// UsageHistory lists the most recent periods first.
	UsageHistory(ctx context.Context, ownerID string, limit int) ([]Usage, error)

	// RecordWebhookEvent remembers a delivery and reports whether it is new.
	// False means it was already handled and the receiver must not act again.
	RecordWebhookEvent(ctx context.Context, ev WebhookEvent) (bool, error)

	// CreateAccount stores a self-serve account, refusing a duplicate email
	// with ErrEmailTaken. Account returns ErrStoreNotFound when the id is
	// unknown; AccountByEmail matches case-insensitively.
	CreateAccount(ctx context.Context, account *Account) error
	Account(ctx context.Context, accountID string) (*Account, error)
	AccountByEmail(ctx context.Context, email string) (*Account, error)
}
