package abacatepay

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

func TestParseWebhookUnknownStatusIsRecordedWithoutInventingState(t *testing.T) {
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("ParseWebhook must not perform HTTP requests")
		return nil, nil
	}))
	body := webhookBodyWithTransparentStatus("transparent.completed", "SOMETHING_NEW")

	event, err := client.ParseWebhook(signedRequest(body, "test-webhook-secret", nil))
	if err != nil {
		t.Fatalf("ParseWebhook() error = %v, want the delivery recorded as unrecognized", err)
	}
	if event.Recognized || event.State != "" {
		t.Errorf("unknown status = %+v, want Recognized=false and no invented state", event)
	}
	if len(event.ResourceIDs) != 1 || event.ResourceIDs[0] != "pix_char_456" {
		t.Errorf("resource IDs = %v, want the delivered resource", event.ResourceIDs)
	}
	if event.ID == "" || len(event.RawData) == 0 {
		t.Errorf("unknown status event did not preserve the envelope: %+v", event)
	}
}

func TestParseWebhookErrorsAreTypedForReceiverMapping(t *testing.T) {
	client := testClient(t, testRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("ParseWebhook must not perform HTTP requests")
		return nil, nil
	}))
	noSecret, err := New(Config{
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
	tamperedHeaders := signedWebhookHeaders(body)
	tamperedHeaders.Set("X-Webhook-Secret", "test-webhook-secret")

	tests := []struct {
		name   string
		client *Client
		req    providers.WebhookRequest
		want   error
	}{
		{
			name:   "no secret configured",
			client: noSecret,
			req:    signedRequest(body, "anything", nil),
			want:   providers.ErrWebhookNotConfigured,
		},
		{
			name:   "secret not presented",
			client: client,
			req:    testWebhookRequest(body, signedWebhookHeaders(body), nil),
			want:   providers.ErrWebhookUnauthorized,
		},
		{
			name:   "wrong header secret",
			client: client,
			req:    signedRequest(body, "wrong-secret", nil),
			want:   providers.ErrWebhookUnauthorized,
		},
		{
			name:   "wrong query secret",
			client: client,
			req:    signedRequest(body, "", url.Values{"webhookSecret": {"wrong-secret"}}),
			want:   providers.ErrWebhookUnauthorized,
		},
		{
			name:   "signature does not match body",
			client: client,
			req:    testWebhookRequest([]byte(`{"tampered":true}`), tamperedHeaders, nil),
			want:   providers.ErrWebhookUnauthorized,
		},
		{
			name:   "malformed JSON body",
			client: client,
			req:    signedRequest([]byte(`{`), "test-webhook-secret", nil),
			want:   providers.ErrInvalidWebhook,
		},
		{
			name:   "envelope missing required fields",
			client: client,
			req:    signedRequest([]byte(`{"apiVersion":2}`), "test-webhook-secret", nil),
			want:   providers.ErrInvalidWebhook,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.client.ParseWebhook(tt.req)
			if err == nil {
				t.Fatal("ParseWebhook error = nil, want a typed error")
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("ParseWebhook error = %v, want errors.Is(..., %v)", err, tt.want)
			}
		})
	}
}
