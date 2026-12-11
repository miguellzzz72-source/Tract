package pagarme

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// Pagar.me signs the raw body with HMAC-SHA256 using the webhook secret and sends
// it as X-Hub-Signature in the "sha256=<hex>" form used by GitHub and Stripe.
// The comparison is constant-time over the decoded digest.
const signatureHeader = "X-Hub-Signature"

type webhookEnvelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type webhookCharge struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Order  struct {
		ID string `json:"id"`
	} `json:"order"`
}

// ParseWebhook authenticates the exact raw body before decoding it.
func (c *Client) ParseWebhook(request providers.WebhookRequest) (providers.Event, error) {
	if c == nil || strings.TrimSpace(c.webhookSecret) == "" {
		return providers.Event{}, fmt.Errorf("%w: configured webhook secret is required", providers.ErrWebhookNotConfigured)
	}

	presented := strings.TrimSpace(request.Headers.Get(signatureHeader))
	if presented == "" {
		return providers.Event{}, fmt.Errorf("%w: %s header is missing", providers.ErrWebhookUnauthorized, signatureHeader)
	}
	digest := presented
	if before, after, found := strings.Cut(presented, "="); found {
		if !strings.EqualFold(strings.TrimSpace(before), "sha256") {
			return providers.Event{}, fmt.Errorf("%w: unsupported signature algorithm %q", providers.ErrWebhookUnauthorized, before)
		}
		digest = strings.TrimSpace(after)
	}
	decoded, err := hex.DecodeString(digest)
	if err != nil {
		return providers.Event{}, fmt.Errorf("%w: signature is not valid hex", providers.ErrWebhookUnauthorized)
	}

	mac := hmac.New(sha256.New, []byte(c.webhookSecret))
	_, _ = mac.Write(request.Body)
	if !hmac.Equal(decoded, mac.Sum(nil)) {
		return providers.Event{}, fmt.Errorf("%w: signature does not match", providers.ErrWebhookUnauthorized)
	}

	var envelope webhookEnvelope
	if err := json.Unmarshal(request.Body, &envelope); err != nil {
		return providers.Event{}, fmt.Errorf("%w: decode Pagar.me webhook: %w", providers.ErrInvalidWebhook, err)
	}
	if strings.TrimSpace(envelope.Type) == "" || len(envelope.Data) == 0 {
		return providers.Event{}, fmt.Errorf("%w: webhook is missing type or data", providers.ErrInvalidWebhook)
	}

	var charge webhookCharge
	if err := json.Unmarshal(envelope.Data, &charge); err != nil {
		return providers.Event{}, fmt.Errorf("%w: decode Pagar.me webhook data: %w", providers.ErrInvalidWebhook, err)
	}
	if strings.TrimSpace(charge.ID) == "" {
		return providers.Event{}, fmt.Errorf("%w: webhook data has no charge id", providers.ErrInvalidWebhook)
	}

	event := providers.Event{
		// Pagar.me sends no event identifier, so the ID is derived from what
		// makes a delivery unique. A retry of the same transition deduplicates.
		ID:          fmt.Sprintf("%s:%s:%s", envelope.Type, charge.ID, charge.Status),
		Type:        envelope.Type,
		ResourceIDs: []providers.ExternalID{providers.ExternalID(charge.ID)},
		RawData:     append(json.RawMessage(nil), envelope.Data...),
	}

	state, stateErr := mapChargeState(charge.Status)
	if stateErr != nil {
		// A status we do not recognize must not be refused, or Pagar.me retries
		// and eventually disables the endpoint. Record it unrecognized.
		var unknown *providers.UnknownStateError
		if errors.As(stateErr, &unknown) {
			return event, nil
		}
		return providers.Event{}, stateErr
	}
	event.State = state
	event.Recognized = true
	return event, nil
}
