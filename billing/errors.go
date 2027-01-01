package billing

import "errors"

// Sentinel errors. The API layer maps each one to a stable error code and HTTP
// status, so the distinction between "you typed a bad plan" and "the payment
// provider is down" never collapses into a generic 500.
var (
	ErrInvalidRequest       = errors.New("billing: invalid request")
	ErrOwnerRequired        = errors.New("billing: owner is required")
	ErrEmailTaken           = errors.New("billing: email already registered")
	ErrRecurrenceOpen       = errors.New("billing: the account is already being charged for a plan")
	ErrNoRecurrence         = errors.New("billing: the account has no renewal to cancel")
	ErrLineUsed             = errors.New("billing: this bank line already paid another charge")
	ErrNoCharge             = errors.New("billing: charge not found")
	ErrClaimWaiting         = errors.New("billing: a payment is being confirmed; change the plan after that")
	ErrPlanUnavailable      = errors.New("billing: plan is not available for self-serve checkout")
	ErrTrialAlreadyUsed     = errors.New("billing: trial already used")
	ErrProviderUnavailable  = errors.New("billing: checkout provider is not configured")
	ErrProviderRejected     = errors.New("billing: payment provider rejected the request")
	ErrUnknownProvider      = errors.New("billing: unknown billing provider")
	ErrWebhookUnavailable   = errors.New("billing: webhook secret is not configured")
	ErrInvalidWebhook       = errors.New("billing: invalid webhook delivery")
	ErrInvalidSignature     = errors.New("billing: invalid webhook signature")
	ErrLicenseUnavailable   = errors.New("billing: license signing key is not configured")
	ErrLicenseNotActive     = errors.New("billing: an active plan is required to issue a license")
	ErrLicenseNotInPlan     = errors.New("billing: the plan does not include a license")
	ErrLicenseInvalid       = errors.New("billing: invalid license")
	ErrLicenseExpired       = errors.New("billing: license expired")
	ErrLicenseWrongKey      = errors.New("billing: license was not signed by this key")
	ErrWebhookEventMismatch = errors.New("billing: webhook event id is missing")
)
