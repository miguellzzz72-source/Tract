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

// Pagar.me can authenticate a webhook in two ways depending on how the account
// is configured: an HMAC-SHA256 signature of the raw body in "sha256=<hex>" form
// (the default assumed here), or a shared token sent as-is. Which one is in use
// is deployment configuration, not a guess made in code, and both compare in
// constant time.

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

	presented := strings.TrimSpace(request.Headers.Get(c.webhookHeader))
	if presented == "" {
		return providers.Event{}, fmt.Errorf("%w: %s header is missing", providers.ErrWebhookUnauthorized, c.webhookHeader)
	}

	if c.webhookMode == webhookModeToken {
		if !hmac.Equal([]byte(presented), []byte(c.webhookSecret)) {
			return providers.Event{}, fmt.Errorf("%w: webhook token does not match", providers.ErrWebhookUnauthorized)
		}
	} else {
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

	// Pagar.me sends no event identifier. type:charge:status alone collapses two
	// genuine deliveries that end in the same status (two partial refunds), so a
	// short digest of the signed data is appended: an exact retry carries the
	// same data and still deduplicates, while a distinct delivery differs.
	payloadDigest := sha256.Sum256(envelope.Data)
	event := providers.Event{
		ID: fmt.Sprintf("%s:%s:%s:%s", envelope.Type, charge.ID, charge.Status,
			hex.EncodeToString(payloadDigest[:6])),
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
