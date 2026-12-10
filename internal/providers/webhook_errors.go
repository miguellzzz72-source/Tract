package providers

import "errors"

// Webhook delivery errors. Adapters wrap these sentinels so the HTTP receiver
// can map a delivery to the status the provider's retry policy understands:
// fail closed on our own misconfiguration, refuse their bad credentials and
// malformed bodies without asking for a retry, and leave anything unexpected as
// a 5xx so a real event is retried instead of dropped.
var (
	// ErrWebhookNotConfigured reports a receiver that has no secret to verify
	// with. It is the deployment's problem, not the provider's: a 5xx asks for the
	// retry that will succeed once the secret is configured.
	ErrWebhookNotConfigured = errors.New("webhook receiver is not configured")
	// ErrWebhookUnauthorized reports missing, invalid, or forged credentials.
	ErrWebhookUnauthorized = errors.New("webhook authentication failed")
	// ErrInvalidWebhook reports a body the adapter cannot parse as a delivery.
	ErrInvalidWebhook = errors.New("invalid webhook delivery")
)
