package abacatepay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// This is AbacatePay's published webhook signing key; it is distinct from the
// per-account webhook secret configured by the merchant.
const abacatePayPublishedWebhookKey = "t9dXRhHHo3yDEj5pVDYz0frf7q6bMKyMRmxxCPIPp3RCplBfXRxqlC6ZpiWmOqj4L63qEaeUOtrCI8P0VMUgo6iIga2ri9ogaHFs0WIIywSMg0q7RmBfybe1E5XJcfC4IW3alNqym0tXoAKkzvfEjZxV6bE0oG2zJrNNYmUCKZyV0KZ3JS8Votf9EAWWYdiDkMkpbMdPggfh1EqHlVkMiTady6jOR3hyzGEHrIz2Ret0xHKMbiqkr9HS1JhNHDX9"

func signedWebhookHeaders(body []byte) http.Header {
	mac := hmac.New(sha256.New, []byte(abacatePayPublishedWebhookKey))
	_, _ = mac.Write(body)
	headers := make(http.Header)
	headers.Set("X-Webhook-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return headers
}

func webhookBody(eventType string) []byte {
	var data string
	switch eventType {
	case "transparent.completed":
		data = `"transparent":{"id":"pix_char_456","status":"PAID","amount":12345}`
	case "transparent.refunded":
		data = `"transparent":{"id":"pix_char_456","status":"REFUNDED","amount":12345}`
	case "transparent.disputed":
		data = `"transparent":{"id":"pix_char_456","status":"UNDER_DISPUTE","amount":12345}`
	case "transparent.lost":
		data = `"transparent":{"id":"pix_char_456","status":"REFUNDED","amount":12345}`
	case "payout.completed":
		data = `"withdraw":{"id":"wdw_456","status":"COMPLETE","amount":12345}`
	case "payout.failed":
		data = `"withdraw":{"id":"wdw_456","status":"FAILED","amount":12345}`
	case "transfer.completed":
		data = `"transfer":{"id":"pix_456","status":"COMPLETE","amount":12345}`
	case "transfer.failed":
		data = `"transfer":{"id":"pix_456","status":"FAILED","amount":12345}`
	default:
		data = `"future":{"id":"resource-456","status":"PAID"}`
	}
	return []byte(fmt.Sprintf(`{"id":"evt-123","event":%q,"apiVersion":2,"devMode":false,"data":{%s}}`, eventType, data))
}

func webhookBodyWithTransparentStatus(eventType, status string) []byte {
	data := fmt.Sprintf(`"transparent":{"id":"pix_char_456","status":%q,"amount":12345}`, status)
	return []byte(fmt.Sprintf(`{"id":"evt-123","event":%q,"apiVersion":2,"devMode":false,"data":{%s}}`, eventType, data))
}

func testWebhookRequest(body []byte, headers http.Header, query url.Values) providers.WebhookRequest {
	return providers.WebhookRequest{Body: body, Headers: headers, Query: query}
}

func signedRequest(body []byte, headerSecret string, query url.Values) providers.WebhookRequest {
	headers := signedWebhookHeaders(body)
	if headerSecret != "" {
		headers.Set("X-Webhook-Secret", headerSecret)
	}
	return testWebhookRequest(body, headers, query)
}

func TestParseWebhookRecognizesAllSupportedEventFamilies(t *testing.T) {
	tests := []struct {
		event          string
		resourceID     string
		resourceStatus string
		state          providers.PaymentState
	}{
		{event: "transparent.completed", resourceID: "pix_char_456", state: providers.PaymentStateSettled},
		{event: "transparent.refunded", resourceID: "pix_char_456", state: providers.PaymentStateRefunded},
		{event: "transparent.disputed", resourceID: "pix_char_456", state: providers.PaymentStateDisputed},
		{event: "transparent.disputed", resourceID: "pix_char_456", resourceStatus: "PAID", state: providers.PaymentStateSettled},
		{event: "transparent.disputed", resourceID: "pix_char_456", resourceStatus: "REFUNDED", state: providers.PaymentStateRefunded},
		{event: "transparent.lost", resourceID: "pix_char_456", state: providers.PaymentStateRefunded},
		{event: "transparent.lost", resourceID: "pix_char_456", resourceStatus: "PAID", state: providers.PaymentStateSettled},
		{event: "payout.completed", resourceID: "wdw_456", state: providers.PaymentStateSettled},
		{event: "payout.failed", resourceID: "wdw_456", state: providers.PaymentStateFailed},
		{event: "transfer.completed", resourceID: "pix_456", state: providers.PaymentStateSettled},
		{event: "transfer.failed", resourceID: "pix_456", state: providers.PaymentStateFailed},
	}
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("ParseWebhook must not perform HTTP requests")
		return nil, nil
	}))
	for _, tt := range tests {
		t.Run(tt.event+"/"+tt.resourceStatus, func(t *testing.T) {
			body := webhookBody(tt.event)
			if tt.resourceStatus != "" {
				body = webhookBodyWithTransparentStatus(tt.event, tt.resourceStatus)
			}
			request := signedRequest(body, "test-webhook-secret", nil)
			event, err := client.ParseWebhook(request)
			if err != nil {
				t.Fatalf("ParseWebhook(%q) error = %v", tt.event, err)
			}
			if !event.Recognized || event.ID != "evt-123" || event.Type != tt.event || event.State != tt.state {
				t.Errorf("parsed event = %+v, want recognized event %q in state %q", event, tt.event, tt.state)
			}
			if len(event.ResourceIDs) != 1 || event.ResourceIDs[0] != providers.ExternalID(tt.resourceID) {
				t.Errorf("resource IDs = %v, want [%s]", event.ResourceIDs, tt.resourceID)
			}
			if len(event.RawData) == 0 || event.RawData[0] != '{' {
				t.Errorf("raw data = %s, want nested event data", event.RawData)
			}
		})
	}
}

func TestParseWebhookValidatesConfiguredAndPresentedSecretChannels(t *testing.T) {
	body := webhookBody("transparent.completed")
	tests := []struct {
		name      string
		header    string
		query     string
		wantError bool
	}{
		{name: "header only", header: "test-webhook-secret"},
		{name: "query only", query: "test-webhook-secret"},
		{name: "both matching", header: "test-webhook-secret", query: "test-webhook-secret"},
		{name: "neither presented", wantError: true},
		{name: "wrong header", header: "wrong-header-secret", wantError: true},
		{name: "wrong query", query: "wrong-query-secret", wantError: true},
		{name: "valid header with mismatched query", header: "test-webhook-secret", query: "wrong-query-secret", wantError: true},
		{name: "mismatched header with valid query", header: "wrong-header-secret", query: "test-webhook-secret", wantError: true},
	}
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("ParseWebhook must not perform HTTP requests")
		return nil, nil
	}))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var query url.Values
			if tt.query != "" {
				query = url.Values{"webhookSecret": []string{tt.query}}
			}
			_, err := client.ParseWebhook(signedRequest(body, tt.header, query))
			if tt.wantError && err == nil {
				t.Fatal("ParseWebhook() succeeded with absent or invalid secret channel")
			}
			if !tt.wantError && err != nil {
				t.Fatalf("ParseWebhook() error = %v", err)
			}
		})
	}
}

func TestParseWebhookRejectsPresentedSecretWhenNoneConfigured(t *testing.T) {
	client, err := New(Config{
		APIKey:  "test-api-key",
		BaseURL: "https://api.abacatepay.com",
		Transport: testRoundTripper(func(*http.Request) (*http.Response, error) {
			t.Fatal("ParseWebhook must not perform HTTP requests")
			return nil, nil
		}),
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	body := webhookBody("transparent.completed")
	request := signedRequest(body, "test-webhook-secret", nil)
	if _, err := client.ParseWebhook(request); err == nil {
		t.Fatal("ParseWebhook() accepted a presented secret without a configured secret")
	}
}

func TestParseWebhookRejectsAlteredRawBody(t *testing.T) {
	body := webhookBody("transparent.completed")
	request := signedRequest(body, "test-webhook-secret", nil)
	request.Body = append(append([]byte(nil), request.Body...), ' ')
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("ParseWebhook must not perform HTTP requests")
		return nil, nil
	}))
	if _, err := client.ParseWebhook(request); err == nil {
		t.Fatal("ParseWebhook() accepted body bytes altered after signing")
	}
}

func TestParseWebhookRepeatedParsePreservesEventID(t *testing.T) {
	body := webhookBody("transparent.completed")
	request := signedRequest(body, "test-webhook-secret", nil)
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("ParseWebhook must not perform HTTP requests")
		return nil, nil
	}))
	first, err := client.ParseWebhook(request)
	if err != nil {
		t.Fatalf("first ParseWebhook() error = %v", err)
	}
	second, err := client.ParseWebhook(request)
	if err != nil {
		t.Fatalf("second ParseWebhook() error = %v", err)
	}
	if first.ID != "evt-123" || second.ID != first.ID {
		t.Fatalf("event IDs = %q then %q, want preserved evt-123", first.ID, second.ID)
	}
}

func TestParseWebhookRejectsMalformedPayloads(t *testing.T) {
	bodies := map[string][]byte{
		"invalid JSON":          []byte(`{"id":`),
		"missing event ID":      []byte(`{"event":"transparent.completed","apiVersion":2,"data":{}}`),
		"string API version":    []byte(`{"id":"evt-1","event":"transparent.completed","apiVersion":"2","data":{}}`),
		"missing nested object": []byte(`{"id":"evt-1","event":"transparent.completed","apiVersion":2,"data":{}}`),
	}
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("ParseWebhook must not perform HTTP requests")
		return nil, nil
	}))
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			request := signedRequest(body, "test-webhook-secret", nil)
			if _, err := client.ParseWebhook(request); err == nil {
				t.Fatal("ParseWebhook() succeeded, want malformed-payload error")
			}
		})
	}
}

func TestParseWebhookPreservesUnknownEventWithoutInventingState(t *testing.T) {
	body := webhookBody("future.resource.updated")
	request := signedRequest(body, "test-webhook-secret", nil)
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("ParseWebhook must not perform HTTP requests")
		return nil, nil
	}))
	event, err := client.ParseWebhook(request)
	if err != nil {
		t.Fatalf("ParseWebhook() error = %v", err)
	}
	if event.Recognized || event.State != "" {
		t.Errorf("unknown event = %+v, want Recognized=false and no invented state", event)
	}
	if event.ID != "evt-123" || event.Type != "future.resource.updated" || len(event.RawData) == 0 {
		t.Errorf("unknown event did not preserve envelope data: %+v", event)
	}
}

// Lost event names are preserved; state normalization follows the resource status.
