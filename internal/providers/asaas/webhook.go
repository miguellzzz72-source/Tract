package asaas

import (
	"crypto/hmac"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// asaasWebhookHeader is the header Asaas fills with the token configured in the
// panel. Asaas signs with a shared token, not an HMAC, so the comparison is
// constant-time over the token itself.
const asaasWebhookHeader = "Asaas-Access-Token"

type webhookEnvelope struct {
	Event   string          `json:"event"`
	Payment json.RawMessage `json:"payment"`
}

type webhookPayment struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// ParseWebhook authenticates the delivery before reading any event data.
//
// Asaas does not send an event identifier, so the ID is derived from what makes
// a delivery unique: the event name, the payment and the status it reports. A
// retry of the same transition carries the same triple and deduplicates; a
// different transition of the same payment does not, which is what we want.
func (c *Client) ParseWebhook(request providers.WebhookRequest) (providers.Event, error) {
	if c == nil || strings.TrimSpace(c.webhookSecret) == "" {
		return providers.Event{}, fmt.Errorf("%w: configured webhook token is required", providers.ErrWebhookNotConfigured)
	}

	presented := request.Headers.Get(asaasWebhookHeader)
	if strings.TrimSpace(presented) == "" {
		return providers.Event{}, fmt.Errorf("%w: %s header is missing", providers.ErrWebhookUnauthorized, asaasWebhookHeader)
	}
	if !hmac.Equal([]byte(presented), []byte(c.webhookSecret)) {
		return providers.Event{}, fmt.Errorf("%w: webhook token does not match", providers.ErrWebhookUnauthorized)
	}

	var envelope webhookEnvelope
	if err := json.Unmarshal(request.Body, &envelope); err != nil {
		return providers.Event{}, fmt.Errorf("%w: decode Asaas webhook: %w", providers.ErrInvalidWebhook, err)
	}
	if strings.TrimSpace(envelope.Event) == "" || len(envelope.Payment) == 0 {
		return providers.Event{}, fmt.Errorf("%w: webhook is missing event or payment", providers.ErrInvalidWebhook)
	}

	var payment webhookPayment
	if err := json.Unmarshal(envelope.Payment, &payment); err != nil {
		return providers.Event{}, fmt.Errorf("%w: decode Asaas webhook payment: %w", providers.ErrInvalidWebhook, err)
	}
	if strings.TrimSpace(payment.ID) == "" {
		return providers.Event{}, fmt.Errorf("%w: webhook payment has no id", providers.ErrInvalidWebhook)
	}

	event := providers.Event{
		ID:          fmt.Sprintf("%s:%s:%s", envelope.Event, payment.ID, payment.Status),
		Type:        envelope.Event,
		ResourceIDs: []providers.ExternalID{providers.ExternalID(payment.ID)},
		RawData:     append(json.RawMessage(nil), envelope.Payment...),
	}

	state, err := mapPaymentState(payment.Status)
	if err != nil {
		// A status we do not recognize must not be refused: Asaas retries on a
		// non-2xx and eventually disables the webhook. Record it unrecognized.
		var unknown *providers.UnknownStateError
		if errors.As(err, &unknown) {
			return event, nil
		}
		return providers.Event{}, err
	}
	event.State = state
	event.Recognized = true
	return event, nil
}
