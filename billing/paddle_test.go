package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func signPaddle(secret string, ts int64, body []byte) http.Header {
	// The signed payload is "<ts>:<raw body>", exactly as Paddle documents.
	stamp := strconv.FormatInt(ts, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stamp))
	_, _ = mac.Write([]byte(":"))
	_, _ = mac.Write(body)
	h := http.Header{}
	h.Set("Paddle-Signature", "ts="+stamp+";h1="+hex.EncodeToString(mac.Sum(nil)))
	return h
}

func TestVerifyPaddleSignature(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	secret := "pdl_ntfset_test_secret"
	body := []byte(`{"event_id":"evt_1","event_type":"subscription.updated"}`)
	header := signPaddle(secret, now.Unix(), body)

	if err := VerifyPaddleSignature(secret, header, body, now, 0); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := VerifyPaddleSignature(secret, header, []byte(`{"event_id":"evt_1","event_type":"subscription.canceled"}`), now, 0); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("tampered body err = %v, want ErrInvalidSignature", err)
	}
	if err := VerifyPaddleSignature("wrong", header, body, now, 0); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("wrong secret err = %v", err)
	}
	if err := VerifyPaddleSignature(secret, header, body, now.Add(10*time.Minute), 0); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("stale timestamp err = %v", err)
	}
	if err := VerifyPaddleSignature(secret, http.Header{}, body, now, 0); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("missing header err = %v", err)
	}
	if err := VerifyPaddleSignature("", header, body, now, 0); !errors.Is(err, ErrWebhookUnavailable) {
		t.Fatalf("missing secret err = %v", err)
	}

	// Secret rotation: one stale h1 next to the valid one still verifies.
	mac := hmac.New(sha256.New, []byte(secret))
	stamp := strconv.FormatInt(now.Unix(), 10)
	_, _ = mac.Write([]byte(stamp + ":" + string(body)))
	rotated := "ts=" + stamp + ";h1=" + strings.Repeat("0", 64) + ";h1=" + hex.EncodeToString(mac.Sum(nil))
	h := http.Header{}
	h.Set("Paddle-Signature", rotated)
	if err := VerifyPaddleSignature(secret, h, body, now, 0); err != nil {
		t.Fatalf("rotated signature rejected: %v", err)
	}
}

func TestPaddleParseWebhookSubscriptionUpdated(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	secret := "pdl_ntfset_test_secret"
	body := []byte(`{
		"event_id":"evt_abc",
		"event_type":"subscription.updated",
		"data":{
			"id":"sub_01j",
			"status":"active",
			"custom_data":{"owner_id":"owner_1","plan_id":"starter","interval":"monthly"},
			"current_billing_period":{"starts_at":"2026-12-28T12:00:00.000Z","ends_at":"2027-01-28T12:00:00.000Z"},
			"scheduled_change":{"action":"cancel","effective_at":"2027-01-28T12:00:00.000Z"},
			"management_urls":{"view_subscription":"https://customer-portal.paddle.com/cpl_x?token=1"}
		}
	}`)
	client := &PaddleClient{WebhookSecret: secret, Now: func() time.Time { return now }}
	ev, err := client.ParseWebhook(signPaddle(secret, now.Unix(), body), body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.EventID != "evt_abc" || ev.Ignore || ev.OwnerID != "owner_1" || ev.PlanID != PlanStarter || ev.Interval != IntervalMonthly {
		t.Fatalf("event = %+v", ev)
	}
	if ev.SubscriptionID != "sub_01j" || ev.Status != StatusActive || !ev.CancelAtPeriodEnd {
		t.Fatalf("subscription mapping = %+v", ev)
	}
	if ev.CurrentPeriodEnd == nil || !ev.CurrentPeriodEnd.Equal(time.Date(2027, 1, 28, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("period end = %v", ev.CurrentPeriodEnd)
	}
	if ev.ManageURL == "" {
		t.Fatal("management url not captured")
	}
}

func TestPaddleParseWebhookFallsBackToPriceIDAndIgnoresNonSubscription(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	secret := "pdl_ntfset_test_secret"
	client := &PaddleClient{
		WebhookSecret: secret,
		Now:           func() time.Time { return now },
		Prices:        map[string]string{"pro:yearly": "pri_pro_year"},
	}

	body := []byte(`{"event_id":"evt_1","event_type":"subscription.canceled","data":{
		"id":"sub_9","status":"canceled","custom_data":{"owner_id":"owner_9"},
		"items":[{"price":{"id":"pri_pro_year"}}],"current_billing_period":null}}`)
	ev, err := client.ParseWebhook(signPaddle(secret, now.Unix(), body), body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.PlanID != PlanPro || ev.Interval != IntervalYearly || ev.Status != StatusCanceled || ev.CurrentPeriodEnd != nil {
		t.Fatalf("price fallback event = %+v", ev)
	}

	txBody := []byte(`{"event_id":"evt_2","event_type":"transaction.completed","data":{"id":"txn_1"}}`)
	tx, err := client.ParseWebhook(signPaddle(secret, now.Unix(), txBody), txBody)
	if err != nil {
		t.Fatal(err)
	}
	if !tx.Ignore || tx.EventID != "evt_2" {
		t.Fatalf("transaction event = %+v, want ignored", tx)
	}
}

type paddleRoundTripFunc func(*http.Request) (*http.Response, error)

func (f paddleRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func paddleStubResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestPaddleCreateCheckout(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody map[string]any
	client := &PaddleClient{
		APIKey:  "pdl_test_key",
		BaseURL: "https://paddle.stub",
		Prices:  map[string]string{"starter:monthly": "pri_starter_month"},
		HTTP: &http.Client{Transport: paddleRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &gotBody)
			return paddleStubResponse(http.StatusOK, `{"data":{"id":"txn_123","checkout":{"url":"https://checkout.paddle.com/txn_123"}}}`), nil
		})},
	}
	got, err := client.CreateCheckout(context.Background(), CheckoutRequest{
		OwnerID: "owner_1", PlanID: PlanStarter, Interval: IntervalMonthly, SuccessURL: "https://tract.example/obrigado",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://checkout.paddle.com/txn_123" || got.Reference != "txn_123" || got.Provider != "paddle" {
		t.Fatalf("checkout = %+v", got)
	}
	if gotAuth != "Bearer pdl_test_key" || gotPath != "/transactions" {
		t.Fatalf("request auth=%q path=%q", gotAuth, gotPath)
	}
	items, _ := gotBody["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %v", gotBody["items"])
	}
	first, _ := items[0].(map[string]any)
	if first["price_id"] != "pri_starter_month" || first["quantity"].(float64) != 1 {
		t.Fatalf("item = %v", first)
	}
	custom, _ := gotBody["custom_data"].(map[string]any)
	if custom["owner_id"] != "owner_1" || custom["plan_id"] != PlanStarter || custom["interval"] != IntervalMonthly {
		t.Fatalf("custom_data = %v", custom)
	}
	if gotBody["collection_mode"] != "automatic" {
		t.Fatalf("collection_mode = %v", gotBody["collection_mode"])
	}

	if _, err := client.CreateCheckout(context.Background(), CheckoutRequest{OwnerID: "o", PlanID: PlanPro, Interval: IntervalMonthly}); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("unconfigured price err = %v", err)
	}
}

func TestPaddleCreateCheckoutProviderError(t *testing.T) {
	client := &PaddleClient{
		APIKey:  "k",
		BaseURL: "https://paddle.stub",
		Prices:  map[string]string{"pro:monthly": "pri_x"},
		HTTP: &http.Client{Transport: paddleRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return paddleStubResponse(http.StatusBadRequest, `{"error":{"code":"validation","detail":"price is archived"}}`), nil
		})},
	}
	_, err := client.CreateCheckout(context.Background(), CheckoutRequest{OwnerID: "o", PlanID: PlanPro, Interval: IntervalMonthly})
	if !errors.Is(err, ErrProviderRejected) || !strings.Contains(err.Error(), "price is archived") {
		t.Fatalf("provider error = %v", err)
	}
}
