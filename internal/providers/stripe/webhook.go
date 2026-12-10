package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// signatureTolerance is Stripe's default replay window. A timestamp outside it
// is a delivery we refuse; the signature over it would still verify.
const signatureTolerance = 5 * time.Minute

type eventEnvelope struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object json.RawMessage `json:"object"`
	} `json:"data"`
}

// ParseWebhook authenticates the exact raw body before decoding any event data.
func (c *Client) ParseWebhook(req providers.WebhookRequest) (providers.Event, error) {
	if c == nil || strings.TrimSpace(c.webhookSecret) == "" {
		return providers.Event{}, fmt.Errorf("%w: configured webhook secret is required", providers.ErrWebhookNotConfigured)
	}

	timestamp, signatures, err := parseSignatureHeader(req.Headers.Get("Stripe-Signature"))
	if err != nil {
		return providers.Event{}, err
	}
	age := time.Since(timestamp)
	if age > signatureTolerance || age < -signatureTolerance {
		return providers.Event{}, fmt.Errorf("%w: signature timestamp is outside the tolerance window", providers.ErrWebhookUnauthorized)
	}

	mac := hmac.New(sha256.New, []byte(c.webhookSecret))
	_, _ = mac.Write([]byte(strconv.FormatInt(timestamp.Unix(), 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(req.Body)
	expected := mac.Sum(nil)

	matched := false
	for _, signature := range signatures {
		decoded, decodeErr := hex.DecodeString(signature)
		if decodeErr != nil {
			continue
		}
		if hmac.Equal(decoded, expected) {
			matched = true
			break
		}
	}
	if !matched {
		return providers.Event{}, fmt.Errorf("%w: signature does not match", providers.ErrWebhookUnauthorized)
	}

	var envelope eventEnvelope
	if err := json.Unmarshal(req.Body, &envelope); err != nil {
		return providers.Event{}, fmt.Errorf("%w: decode Stripe event: %w", providers.ErrInvalidWebhook, err)
	}
	if strings.TrimSpace(envelope.ID) == "" || strings.TrimSpace(envelope.Type) == "" || len(envelope.Data.Object) == 0 {
		return providers.Event{}, fmt.Errorf("%w: event envelope is missing required fields", providers.ErrInvalidWebhook)
	}

	event := providers.Event{
		ID:      envelope.ID,
		Type:    envelope.Type,
		RawData: append(json.RawMessage(nil), envelope.Data.Object...),
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(envelope.Data.Object, &object); err != nil || object == nil {
		return providers.Event{}, fmt.Errorf("%w: event data object must be a JSON object", providers.ErrInvalidWebhook)
	}
	if id := rawString(object["id"]); id != "" {
		event.ResourceIDs = append(event.ResourceIDs, providers.ExternalID(id))
	}
	if raw, ok := object["payment_intent"]; ok {
		if id := rawString(raw); id != "" {
			event.ResourceIDs = append(event.ResourceIDs, providers.ExternalID(id))
		} else {
			var nested struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(raw, &nested) == nil && nested.ID != "" {
				event.ResourceIDs = append(event.ResourceIDs, providers.ExternalID(nested.ID))
			}
		}
	}

	state, recognized := eventState(envelope.Type, object)
	event.State = state
	event.Recognized = recognized
	return event, nil
}

// parseSignatureHeader reads Stripe-Signature. Unknown keys (v0, secret,
// destination, payload) are ignored: only t and v1 participate in verification.
func parseSignatureHeader(header string) (time.Time, []string, error) {
	if strings.TrimSpace(header) == "" {
		return time.Time{}, nil, fmt.Errorf("%w: Stripe-Signature header is missing", providers.ErrWebhookUnauthorized)
	}
	var timestamp int64
	haveTimestamp := false
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "t":
			parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil {
				return time.Time{}, nil, fmt.Errorf("%w: signature timestamp is invalid", providers.ErrWebhookUnauthorized)
			}
			timestamp = parsed
			haveTimestamp = true
		case "v1":
			signature := strings.TrimSpace(value)
			if signature != "" {
				signatures = append(signatures, signature)
			}
		}
	}
	if !haveTimestamp {
		return time.Time{}, nil, fmt.Errorf("%w: signature timestamp is missing", providers.ErrWebhookUnauthorized)
	}
	if len(signatures) == 0 {
		return time.Time{}, nil, fmt.Errorf("%w: no v1 signature was presented", providers.ErrWebhookUnauthorized)
	}
	return time.Unix(timestamp, 0), signatures, nil
}

// eventState maps Stripe event types to normalized states. A type we do not
// recognize (or a status we cannot map) is recorded as unrecognized rather than
// refused: refusing it would have Stripe disable the endpoint after retries.
func eventState(eventType string, object map[string]json.RawMessage) (providers.PaymentState, bool) {
	switch eventType {
	case "payment_intent.succeeded":
		return providers.PaymentStateSettled, true
	case "payment_intent.amount_capturable_updated":
		return providers.PaymentStateRequiresCapture, true
	case "payment_intent.processing", "payment_intent.requires_action":
		return providers.PaymentStatePending, true
	case "payment_intent.payment_failed":
		return providers.PaymentStateFailed, true
	case "payment_intent.canceled":
		return providers.PaymentStateCancelled, true
	case "checkout.session.completed":
		if rawString(object["payment_status"]) == "paid" {
			return providers.PaymentStateSettled, true
		}
		return providers.PaymentStatePending, true
	case "checkout.session.async_payment_succeeded":
		return providers.PaymentStateSettled, true
	case "checkout.session.async_payment_failed":
		return providers.PaymentStateFailed, true
	case "checkout.session.expired":
		return providers.PaymentStateExpired, true
	case "charge.refunded":
		return providers.PaymentStateRefunded, true
	case "refund.updated":
		state, err := mapRefundStatus(rawString(object["status"]))
		if err != nil {
			return "", false
		}
		return state, true
	case "payout.paid":
		return providers.PaymentStateSettled, true
	case "payout.failed":
		return providers.PaymentStateFailed, true
	case "transfer.created", "transfer.updated":
		return providers.PaymentStateSettled, true
	case "transfer.reversed":
		return providers.PaymentStateCancelled, true
	default:
		return "", false
	}
}

func rawString(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) == nil {
		return strings.TrimSpace(value)
	}
	return ""
}

var _ providers.Provider = (*Client)(nil)
