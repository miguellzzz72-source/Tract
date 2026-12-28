package billing

import (
	"context"
	"net/http"
	"time"
)

// CheckoutRequest asks a provider for a hosted checkout page for one plan.
type CheckoutRequest struct {
	OwnerID    string
	PlanID     string
	Interval   string
	SuccessURL string
}

// Checkout is what the client redirects to after POST /billing/checkout.
type Checkout struct {
	Provider  string `json:"provider"`
	URL       string `json:"checkout_url"`
	Reference string `json:"reference,omitempty"`
}

// ProviderEvent is a normalized webhook delivery. Only subscription state
// events carry a status; everything else sets Ignore so the receiver can answer
// 2xx without touching the account.
type ProviderEvent struct {
	EventID            string
	Type               string
	Ignore             bool
	OwnerID            string
	PlanID             string
	Interval           string
	SubscriptionID     string
	Status             SubscriptionStatus
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	CancelAtPeriodEnd  bool
	ManageURL          string
}

// Provider is one payment provider capable of selling a subscription. Checkout
// creation and webhook verification live together because both depend on the
// same provider configuration.
type Provider interface {
	Name() string
	CreateCheckout(ctx context.Context, req CheckoutRequest) (Checkout, error)
	ParseWebhook(header http.Header, body []byte) (ProviderEvent, error)
}
