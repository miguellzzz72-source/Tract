package abacatepay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

const publishedWebhookSigningKey = "t9dXRhHHo3yDEj5pVDYz0frf7q6bMKyMRmxxCPIPp3RCplBfXRxqlC6ZpiWmOqj4L63qEaeUOtrCI8P0VMUgo6iIga2ri9ogaHFs0WIIywSMg0q7RmBfybe1E5XJcfC4IW3alNqym0tXoAKkzvfEjZxV6bE0oG2zJrNNYmUCKZyV0KZ3JS8Votf9EAWWYdiDkMkpbMdPggfh1EqHlVkMiTady6jOR3hyzGEHrIz2Ret0xHKMbiqkr9HS1JhNHDX9"

type webhookEnvelope struct {
	ID         string          `json:"id"`
	Event      string          `json:"event"`
	APIVersion int             `json:"apiVersion"`
	Data       json.RawMessage `json:"data"`
}

type webhookResource struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// ParseWebhook authenticates the exact raw body before decoding any event data.
func (c *Client) ParseWebhook(request providers.WebhookRequest) (providers.Event, error) {
	if c == nil || strings.TrimSpace(c.webhookSecret) == "" {
		return providers.Event{}, errors.New("configured webhook secret is required")
	}
	headerSecret := request.Headers.Get("X-Webhook-Secret")
	querySecret := ""
	if request.Query != nil {
		querySecret = request.Query.Get("webhookSecret")
	}
	if headerSecret == "" && querySecret == "" {
		return providers.Event{}, errors.New("webhook shared secret was not presented")
	}
	if headerSecret != "" && !hmac.Equal([]byte(headerSecret), []byte(c.webhookSecret)) {
		return providers.Event{}, errors.New("invalid webhook header secret")
	}
	if querySecret != "" && !hmac.Equal([]byte(querySecret), []byte(c.webhookSecret)) {
		return providers.Event{}, errors.New("invalid webhook query secret")
	}

	signature, err := base64.StdEncoding.DecodeString(request.Headers.Get("X-Webhook-Signature"))
	if err != nil {
		return providers.Event{}, errors.New("invalid webhook signature encoding")
	}
	mac := hmac.New(sha256.New, []byte(publishedWebhookSigningKey))
	_, _ = mac.Write(request.Body)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return providers.Event{}, errors.New("invalid webhook signature")
	}

	var envelope webhookEnvelope
	if err := json.Unmarshal(request.Body, &envelope); err != nil {
		return providers.Event{}, fmt.Errorf("decode webhook envelope: %w", err)
	}
	if envelope.ID == "" || envelope.Event == "" || envelope.APIVersion != 2 || len(envelope.Data) == 0 {
		return providers.Event{}, errors.New("webhook envelope is missing required fields or has unsupported API version")
	}
	var dataObject map[string]json.RawMessage
	if err := json.Unmarshal(envelope.Data, &dataObject); err != nil || dataObject == nil {
		return providers.Event{}, errors.New("webhook data must be a JSON object")
	}
	event := providers.Event{ID: envelope.ID, Type: envelope.Event, RawData: append(json.RawMessage(nil), envelope.Data...)}
	resourceName, resourceKind, known := webhookResourceType(envelope.Event)
	if !known {
		return event, nil
	}
	rawResource, exists := dataObject[resourceName]
	if !exists {
		return providers.Event{}, fmt.Errorf("webhook event %q is missing %s resource", envelope.Event, resourceName)
	}
	var resource webhookResource
	if err := json.Unmarshal(rawResource, &resource); err != nil || resource.ID == "" || resource.Status == "" {
		return providers.Event{}, fmt.Errorf("webhook event %q has invalid %s resource", envelope.Event, resourceName)
	}
	state, err := mapPaymentState(resource.Status, resourceKind)
	if err != nil {
		return providers.Event{}, err
	}
	event.ResourceIDs = []providers.ExternalID{providers.ExternalID(resource.ID)}
	event.State = state
	event.Recognized = true
	return event, nil
}

func webhookResourceType(eventType string) (name, kind string, known bool) {
	switch eventType {
	case "transparent.completed", "transparent.refunded", "transparent.disputed", "transparent.lost":
		return "transparent", "transparent", true
	case "payout.completed", "payout.failed":
		return "withdraw", "payout", true
	case "transfer.completed", "transfer.failed":
		return "transfer", "transfer", true
	default:
		return "", "", false
	}
}
