/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package reconciliation

// Receiving a provider webhook.
//
// The event does not carry the money into the books. It says "something happened"
// and triggers a pull, and the pull is what writes records. That is a deliberate
// refusal to do the obvious thing, for two reasons:
//
//   - The same payment arrives twice by two routes. The pull stores it with the
//     identity the statement gives it (tran_x#0); a webhook would store it with
//     the event's identity. Two records for one movement of money, and a
//     reconciliation that is wrong in the direction nobody checks.
//   - The event payload is a different shape per event, and the money is in a
//     nested structure that the provider is free to extend. A pull reads the one
//     endpoint whose shape is documented and already tested.
//
// So the receiver is small on purpose: authenticate, remember, trigger. Everything
// that touches money stays in one code path.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrWebhookUnauthorized reports a delivery whose secret did not match.
var ErrWebhookUnauthorized = errors.New("reconciliation: webhook secret does not match")

// ErrWebhookSignature reports a body that does not match its signature.
var ErrWebhookSignature = errors.New("reconciliation: webhook signature does not match")

// AbacatePayPublicKey is the key the provider signs deliveries with.
//
// It is published in their documentation and is the same for every account, which
// is the whole point: a signature made with a public key proves the body arrived
// intact, not that it came from them. Anyone can compute it. Origin is proven by
// the shared secret, and that is why both checks are required — dropping either one
// leaves a different hole.
const AbacatePayPublicKey = "t9dXRhHHo3yDEj5pVDYz0frf7q6bMKyMRmxxCPIPp3RCplBfXRxqlC6ZpiWmOqj4L63qEaeUOtrCI8P0VMUgo6iIga2ri9ogaHFs0WIIywSMg0q7RmBfybe1E5XJcfC4IW3alNqym0tXoAKkzvfEjZxV6bE0oG2zJrNNYmUCKZyV0KZ3JS8Votf9EAWWYdiDkMkpbMdPggfh1EqHlVkMiTady6jOR3hyzGEHrIz2Ret0xHKMbiqkr9HS1JhNHDX9"

// WebhookRequest is one delivery, already read off the wire.
//
// A struct rather than five arguments: the receiver needs four pieces of the
// request, and a caller that passes them positionally will eventually pass the
// secret where the signature goes.
type WebhookRequest struct {
	// Body is the raw bytes. The signature is computed over these, never over a
	// re-serialised payload: parsing and re-encoding changes spacing and key order,
	// and the signature stops matching.
	Body []byte
	// SecretHeader and SecretQuery are the two places the provider sends the secret.
	SecretHeader string
	SecretQuery  string
	// Signature is the X-Webhook-Signature header, base64.
	Signature string
}

// ErrWebhookNotConfigured reports a receiver with no secret set.
//
// It is separate from a mismatch because the answer differs: a mismatch is
// somebody else's traffic, a missing configuration is ours, and telling them apart
// is the difference between "check your webhook settings" and "the deployment is
// not ready".
var ErrWebhookNotConfigured = errors.New("reconciliation: no webhook secret configured")

// ErrInvalidWebhook reports an envelope that cannot be acted on.
var ErrInvalidWebhook = errors.New("reconciliation: malformed webhook event")

// WebhookEvent is the envelope every delivery shares.
//
// Data is kept raw: this module never reads it. Decoding it into a struct would
// create a dependency on a shape that changes per event and that the provider
// explicitly extends, and the first new field would break the receiver.
type WebhookEvent struct {
	// ID identifies the delivery. It is the same across automatic retries, which
	// is what makes it usable for deduplication — and it is NOT the same on a
	// manual resend, which is why the pull has to be idempotent on its own.
	ID         string          `json:"id"`
	Event      string          `json:"event"`
	APIVersion int             `json:"apiVersion"`
	DevMode    bool            `json:"devMode"`
	Data       json.RawMessage `json:"data"`
}

// WebhookOutcome is what happened to one delivery.
type WebhookOutcome struct {
	// EventID is the delivery identifier, echoed for the log.
	EventID string `json:"event_id"`
	// Event is the event name.
	Event string `json:"event"`
	// Duplicate is true when this delivery had already been recorded, in which
	// case nothing was triggered. The caller must still answer 2xx: the provider
	// retries on failure, and retrying a duplicate forever is how a webhook gets
	// disabled.
	Duplicate bool `json:"duplicate"`
	// TriggerPull says whether the caller should pull now.
	TriggerPull bool `json:"trigger_pull"`
}

// VerifyWebhookSecret compares the presented secret with the configured one.
//
// Constant time, because a comparison that returns early on the first differing
// byte tells an attacker how much of the secret they guessed correctly — and this
// secret is the only thing standing between a public URL and the reconciliation
// trigger.
//
// The provider sends it twice, in a header and in the query string. Both are
// accepted because a proxy or a client may drop either, and refusing a delivery
// over the transport's choice of field would mean a lost event that nobody sees.
func VerifyWebhookSecret(configured, header, query string) error {
	configured = strings.TrimSpace(configured)
	if configured == "" {
		// Fail closed. An endpoint that accepts anything when unconfigured is a
		// public trigger for reconciliation, and "it was not set up yet" is not a
		// defence anyone accepts after an incident.
		return ErrWebhookNotConfigured
	}

	presented := strings.TrimSpace(header)
	if presented == "" {
		presented = strings.TrimSpace(query)
	}
	if presented == "" {
		return ErrWebhookUnauthorized
	}

	if subtle.ConstantTimeCompare([]byte(configured), []byte(presented)) != 1 {
		return ErrWebhookUnauthorized
	}
	return nil
}

// VerifyAbacatePaySignature checks the body against the signature header.
//
// HMAC-SHA256 over the raw body, base64, compared in constant time. The comparison
// is constant time for the same reason the secret one is: a comparison that returns
// early on the first differing byte tells an attacker how much of a guess was right.
func VerifyAbacatePaySignature(rawBody []byte, signature string) error {
	signature = strings.TrimSpace(signature)
	if signature == "" {
		// Fail closed. A delivery with no signature is not a delivery from a v2
		// webhook, and accepting it would make the check optional in practice.
		return fmt.Errorf("%w: no signature header", ErrWebhookSignature)
	}

	mac := hmac.New(sha256.New, []byte(AbacatePayPublicKey))
	mac.Write(rawBody)
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	if subtle.ConstantTimeCompare([]byte(expected), []byte(signature)) != 1 {
		return ErrWebhookSignature
	}
	return nil
}

// ParseWebhookEvent decodes the envelope and checks the parts that must exist.
func ParseWebhookEvent(body []byte) (*WebhookEvent, error) {
	if len(body) == 0 {
		return nil, fmt.Errorf("%w: empty body", ErrInvalidWebhook)
	}

	var ev WebhookEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWebhook, err)
	}
	if strings.TrimSpace(ev.ID) == "" {
		// Without the delivery id there is no way to tell a retry from a new
		// event, so accepting it would mean pulling once per attempt.
		return nil, fmt.Errorf("%w: no event id", ErrInvalidWebhook)
	}
	if strings.TrimSpace(ev.Event) == "" {
		return nil, fmt.Errorf("%w: no event name", ErrInvalidWebhook)
	}
	return &ev, nil
}

// HandleWebhook authenticates a delivery and records it, without pulling.
//
// The pull is left to the caller so this stays a decision and not a side effect:
// the HTTP handler answers the provider first and pulls after, because the
// provider gives 30 seconds and a slow pull would turn into a retry.
func (s *Service) HandleWebhook(ctx context.Context, src *Source, req WebhookRequest, configuredSecret string) (*WebhookOutcome, error) {
	if src == nil {
		return nil, ErrNoSource
	}
	// Both proofs, in this order: the secret says the request came from the
	// provider, the signature says the body arrived intact. Checking only the
	// secret would accept a body altered in transit; checking only the signature
	// would accept a forgery, because the signing key is public.
	if err := VerifyWebhookSecret(configuredSecret, req.SecretHeader, req.SecretQuery); err != nil {
		return nil, err
	}
	if err := VerifyAbacatePaySignature(req.Body, req.Signature); err != nil {
		return nil, err
	}
	body := req.Body
	if src.Kind != KindAbacatePay && src.Kind != KindHTTP {
		// A webhook on an upload source has nothing to pull.
		return nil, fmt.Errorf("%w: source %s is %s, which cannot be pulled",
			ErrInvalidSource, src.ID, src.Kind)
	}

	ev, err := ParseWebhookEvent(body)
	if err != nil {
		return nil, err
	}

	outcome := &WebhookOutcome{EventID: ev.ID, Event: ev.Event}

	isNew, err := s.Store.RecordWebhookEvent(ctx, ev.ID, src.ID, ev.Event, s.now())
	if err != nil {
		return nil, fmt.Errorf("record webhook event: %w", err)
	}
	if !isNew {
		outcome.Duplicate = true
		return outcome, nil
	}

	outcome.TriggerPull = true
	return outcome, nil
}

// WebhookEventRecord is one delivery that has been seen.
type WebhookEventRecord struct {
	ID         string    `json:"event_id"`
	SourceID   string    `json:"source_id"`
	Event      string    `json:"event"`
	ReceivedAt time.Time `json:"received_at"`
}

// DefaultWebhookRetention is how long a delivery is remembered.
//
// The provider retries for about eighteen hours, so a day would be enough to
// deduplicate. A month is not for deduplication — it is for the question that
// always comes later: "o pagamento do dia 12 chegou?". Keeping the rows answers it
// without asking the provider, and the table stays small enough that the index
// does the work.
const DefaultWebhookRetention = 30 * 24 * time.Hour

// PruneWebhookEvents forgets deliveries older than the retention window.
//
// Without this the table grows with every payment forever. It is the one part of
// this module that gets worse on its own with time, which is why it is a scheduled
// job and not a note in a comment.
func (s *Service) PruneWebhookEvents(ctx context.Context, retention time.Duration) (int64, error) {
	if retention <= 0 {
		retention = DefaultWebhookRetention
	}
	before := s.now().Add(-retention)
	return s.Store.PruneWebhookEvents(ctx, before)
}
