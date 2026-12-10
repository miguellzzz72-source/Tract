package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

const webhookTestSecret = "whsec_test"

func signatureHex(body []byte, at time.Time) string {
	mac := hmac.New(sha256.New, []byte(webhookTestSecret))
	_, _ = mac.Write([]byte(strconv.FormatInt(at.Unix(), 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func signStripe(body []byte, at time.Time) string {
	return "t=" + strconv.FormatInt(at.Unix(), 10) + ",v1=" + signatureHex(body, at)
}

func signWith(body []byte, secret string, at time.Time) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(at.Unix(), 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return "t=" + strconv.FormatInt(at.Unix(), 10) + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func webhookClient(t *testing.T, secret string) *Client {
	t.Helper()
	client, err := New(Config{
		APIKey:        "sk_test_123",
		BaseURL:       "https://api.stripe.com",
		WebhookSecret: secret,
		Transport: testRoundTripper(func(*http.Request) (*http.Response, error) {
			t.Fatal("ParseWebhook must not perform HTTP requests")
			return nil, nil
		}),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}

func webhookRequest(body []byte, signature string) providers.WebhookRequest {
	headers := make(http.Header)
	if signature != "" {
		headers.Set("Stripe-Signature", signature)
	}
	return providers.WebhookRequest{Body: body, Headers: headers}
}

func TestParseWebhookMapsEvents(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		wantState      providers.PaymentState
		wantRecognized bool
		wantIDs        []providers.ExternalID
	}{
		{
			name:           "payment intent settled",
			body:           `{"id":"evt_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_1","status":"succeeded"}}}`,
			wantState:      providers.PaymentStateSettled,
			wantRecognized: true,
			wantIDs:        []providers.ExternalID{"pi_1"},
		},
		{
			name:           "amount capturable",
			body:           `{"id":"evt_1","type":"payment_intent.amount_capturable_updated","data":{"object":{"id":"pi_1","status":"requires_capture"}}}`,
			wantState:      providers.PaymentStateRequiresCapture,
			wantRecognized: true,
		},
		{
			name:           "payment failed",
			body:           `{"id":"evt_1","type":"payment_intent.payment_failed","data":{"object":{"id":"pi_1","status":"requires_payment_method"}}}`,
			wantState:      providers.PaymentStateFailed,
			wantRecognized: true,
		},
		{
			name:           "payment canceled",
			body:           `{"id":"evt_1","type":"payment_intent.canceled","data":{"object":{"id":"pi_1","status":"canceled"}}}`,
			wantState:      providers.PaymentStateCancelled,
			wantRecognized: true,
		},
		{
			name:           "checkout paid",
			body:           `{"id":"evt_2","type":"checkout.session.completed","data":{"object":{"id":"cs_1","payment_intent":"pi_1","payment_status":"paid"}}}`,
			wantState:      providers.PaymentStateSettled,
			wantRecognized: true,
			wantIDs:        []providers.ExternalID{"cs_1", "pi_1"},
		},
		{
			name:           "checkout awaiting payment",
			body:           `{"id":"evt_2","type":"checkout.session.completed","data":{"object":{"id":"cs_1","payment_intent":"pi_1","payment_status":"unpaid"}}}`,
			wantState:      providers.PaymentStatePending,
			wantRecognized: true,
		},
		{
			name:           "pix async succeeded",
			body:           `{"id":"evt_2","type":"checkout.session.async_payment_succeeded","data":{"object":{"id":"cs_1","payment_intent":"pi_1","payment_status":"paid"}}}`,
			wantState:      providers.PaymentStateSettled,
			wantRecognized: true,
			wantIDs:        []providers.ExternalID{"cs_1", "pi_1"},
		},
		{
			name:           "pix async failed",
			body:           `{"id":"evt_2","type":"checkout.session.async_payment_failed","data":{"object":{"id":"cs_1","payment_intent":"pi_1"}}}`,
			wantState:      providers.PaymentStateFailed,
			wantRecognized: true,
		},
		{
			name:           "checkout expired",
			body:           `{"id":"evt_2","type":"checkout.session.expired","data":{"object":{"id":"cs_1"}}}`,
			wantState:      providers.PaymentStateExpired,
			wantRecognized: true,
		},
		{
			name:           "charge refunded",
			body:           `{"id":"evt_3","type":"charge.refunded","data":{"object":{"id":"ch_1","payment_intent":"pi_1"}}}`,
			wantState:      providers.PaymentStateRefunded,
			wantRecognized: true,
			wantIDs:        []providers.ExternalID{"ch_1", "pi_1"},
		},
		{
			name:           "refund succeeded",
			body:           `{"id":"evt_3","type":"refund.updated","data":{"object":{"id":"re_1","status":"succeeded"}}}`,
			wantState:      providers.PaymentStateRefunded,
			wantRecognized: true,
		},
		{
			name:           "refund status unknown",
			body:           `{"id":"evt_3","type":"refund.updated","data":{"object":{"id":"re_1","status":"from_the_future"}}}`,
			wantRecognized: false,
		},
		{
			name:           "payout paid",
			body:           `{"id":"evt_4","type":"payout.paid","data":{"object":{"id":"po_1"}}}`,
			wantState:      providers.PaymentStateSettled,
			wantRecognized: true,
		},
		{
			name:           "transfer reversed",
			body:           `{"id":"evt_5","type":"transfer.reversed","data":{"object":{"id":"tr_1"}}}`,
			wantState:      providers.PaymentStateCancelled,
			wantRecognized: true,
		},
		{
			name:           "unknown event",
			body:           `{"id":"evt_6","type":"future.event","data":{"object":{"id":"xx_1"}}}`,
			wantRecognized: false,
		},
	}

	client := webhookClient(t, webhookTestSecret)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(tt.body)
			event, err := client.ParseWebhook(webhookRequest(body, signStripe(body, time.Now())))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if event.State != tt.wantState || event.Recognized != tt.wantRecognized {
				t.Fatalf("event = %+v, want state %q recognized %v", event, tt.wantState, tt.wantRecognized)
			}
			if len(tt.wantIDs) > 0 {
				if len(event.ResourceIDs) != len(tt.wantIDs) {
					t.Fatalf("resource IDs = %v, want %v", event.ResourceIDs, tt.wantIDs)
				}
				for i := range tt.wantIDs {
					if event.ResourceIDs[i] != tt.wantIDs[i] {
						t.Fatalf("resource IDs = %v, want %v", event.ResourceIDs, tt.wantIDs)
					}
				}
			}
			if event.ID == "" || event.Type == "" || len(event.RawData) == 0 {
				t.Fatalf("envelope not preserved: %+v", event)
			}
		})
	}
}

func TestParseWebhookSignatureValidation(t *testing.T) {
	body := []byte(`{"id":"evt_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_1"}}}`)
	now := time.Now()

	tests := []struct {
		name   string
		client *Client
		header string
		want   error
	}{
		{name: "secret not configured", client: webhookClient(t, ""), header: signStripe(body, now), want: providers.ErrWebhookNotConfigured},
		{name: "header missing", client: webhookClient(t, webhookTestSecret), header: "", want: providers.ErrWebhookUnauthorized},
		{name: "wrong secret", client: webhookClient(t, webhookTestSecret), header: signWith(body, "other-secret", now), want: providers.ErrWebhookUnauthorized},
		{name: "tampered body", client: webhookClient(t, webhookTestSecret), header: signStripe([]byte(`{"id":"evt_0"}`), now), want: providers.ErrWebhookUnauthorized},
		{name: "expired timestamp", client: webhookClient(t, webhookTestSecret), header: signStripe(body, now.Add(-6*time.Minute)), want: providers.ErrWebhookUnauthorized},
		{name: "future timestamp", client: webhookClient(t, webhookTestSecret), header: signStripe(body, now.Add(6*time.Minute)), want: providers.ErrWebhookUnauthorized},
		{name: "malformed timestamp", client: webhookClient(t, webhookTestSecret), header: "t=abc,v1=deadbeef", want: providers.ErrWebhookUnauthorized},
		{name: "no v1 signature", client: webhookClient(t, webhookTestSecret), header: "t=" + strconv.FormatInt(now.Unix(), 10), want: providers.ErrWebhookUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.client.ParseWebhook(webhookRequest(body, tt.header))
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want errors.Is(..., %v)", err, tt.want)
			}
		})
	}
}

func TestParseWebhookAcceptsAnyMatchingSignatureAndIgnoresUnknownKeys(t *testing.T) {
	body := []byte(`{"id":"evt_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_1"}}}`)
	now := time.Now()
	// Debug entries and a non-matching v1 surround the real signature.
	header := "t=" + strconv.FormatInt(now.Unix(), 10) +
		",v0=ignored,secret=redacted,destination=we_1,payload=abc" +
		",v1=deadbeef" +
		",v1=" + signatureHex(body, now)

	client := webhookClient(t, webhookTestSecret)
	event, err := client.ParseWebhook(webhookRequest(body, header))
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if !event.Recognized || event.ID != "evt_1" {
		t.Fatalf("event = %+v", event)
	}
}

func TestParseWebhookRejectsInvalidEnvelopes(t *testing.T) {
	client := webhookClient(t, webhookTestSecret)
	bodies := map[string]string{
		"invalid JSON":       `{"id":`,
		"missing id":         `{"type":"payment_intent.succeeded","data":{"object":{"id":"pi_1"}}}`,
		"missing type":       `{"id":"evt_1","data":{"object":{"id":"pi_1"}}}`,
		"missing data":       `{"id":"evt_1","type":"payment_intent.succeeded"}`,
		"data not an object": `{"id":"evt_1","type":"payment_intent.succeeded","data":{"object":"nope"}}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			raw := []byte(body)
			_, err := client.ParseWebhook(webhookRequest(raw, signStripe(raw, time.Now())))
			if !errors.Is(err, providers.ErrInvalidWebhook) {
				t.Fatalf("error = %v, want ErrInvalidWebhook", err)
			}
		})
	}
}
