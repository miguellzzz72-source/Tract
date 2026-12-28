package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	paddleDefaultBaseURL   = "https://api.paddle.com"
	paddleDefaultTolerance = 5 * time.Minute
)

// PaddleClient sells subscriptions as Merchant of Record: Paddle collects
// card payments, handles tax and sends subscription lifecycle webhooks.
//
// APIKey is the server-side key used to create transactions. WebhookSecret is
// the notification secret Paddle shows when the destination is created
// ("pdl_ntfset_..."); it is the HMAC key for signature verification.
type PaddleClient struct {
	APIKey        string
	WebhookSecret string
	BaseURL       string
	// Prices maps "plan:interval" (e.g. "starter:monthly") to Paddle price ids.
	Prices map[string]string
	HTTP   *http.Client
	// Now is injectable so signature-timestamp tests are not clock-dependent.
	Now func() time.Time
	// SignatureTolerance bounds how old a signed delivery may be. Zero uses
	// five minutes.
	SignatureTolerance time.Duration
}

// Name implements Provider.
func (p *PaddleClient) Name() string { return "paddle" }

func (p *PaddleClient) baseURL() string {
	if strings.TrimSpace(p.BaseURL) != "" {
		return strings.TrimRight(p.BaseURL, "/")
	}
	return paddleDefaultBaseURL
}

func (p *PaddleClient) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *PaddleClient) priceID(planID, interval string) string {
	return strings.TrimSpace(p.Prices[planID+":"+interval])
}

func (p *PaddleClient) planForPrice(priceID string) (planID, interval string) {
	for key, id := range p.Prices {
		if id == priceID {
			parts := strings.SplitN(key, ":", 2)
			if len(parts) == 2 {
				return parts[0], parts[1]
			}
		}
	}
	return "", ""
}

type paddleTransactionRequest struct {
	Items          []paddleTransactionItem `json:"items"`
	CollectionMode string                  `json:"collection_mode"`
	CustomData     map[string]string       `json:"custom_data"`
	Checkout       *paddleCheckoutOptions  `json:"checkout,omitempty"`
}

type paddleTransactionItem struct {
	PriceID  string `json:"price_id"`
	Quantity int    `json:"quantity"`
}

type paddleCheckoutOptions struct {
	URL string `json:"url,omitempty"`
}

// CreateCheckout creates a Paddle transaction and returns its hosted checkout
// URL. Customer identity and address are collected by Paddle's checkout page;
// the account is carried in custom_data, which Paddle copies onto the
// subscription so later webhooks can be routed without a local lookup table.
func (p *PaddleClient) CreateCheckout(ctx context.Context, req CheckoutRequest) (Checkout, error) {
	if strings.TrimSpace(p.APIKey) == "" {
		return Checkout{}, fmt.Errorf("%w: paddle api key is not configured", ErrProviderUnavailable)
	}
	priceID := p.priceID(req.PlanID, req.Interval)
	if priceID == "" {
		return Checkout{}, fmt.Errorf("%w: no paddle price configured for %s/%s", ErrProviderUnavailable, req.PlanID, req.Interval)
	}

	body := paddleTransactionRequest{
		Items:          []paddleTransactionItem{{PriceID: priceID, Quantity: 1}},
		CollectionMode: "automatic",
		CustomData: map[string]string{
			"owner_id": req.OwnerID,
			"plan_id":  req.PlanID,
			"interval": req.Interval,
		},
	}
	if strings.TrimSpace(req.SuccessURL) != "" {
		body.Checkout = &paddleCheckoutOptions{URL: req.SuccessURL}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return Checkout{}, fmt.Errorf("encode paddle transaction: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/transactions", bytes.NewReader(payload))
	if err != nil {
		return Checkout{}, fmt.Errorf("build paddle request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Paddle-Version", "1")

	client := p.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return Checkout{}, fmt.Errorf("%w: %v", ErrProviderRejected, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Checkout{}, fmt.Errorf("%w: paddle answered %d: %s", ErrProviderRejected, resp.StatusCode, paddleErrorDetail(raw))
	}

	var out struct {
		Data struct {
			ID       string `json:"id"`
			Checkout *struct {
				URL string `json:"url"`
			} `json:"checkout"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Checkout{}, fmt.Errorf("%w: unreadable paddle response", ErrProviderRejected)
	}
	if out.Data.Checkout == nil || strings.TrimSpace(out.Data.Checkout.URL) == "" {
		return Checkout{}, fmt.Errorf("%w: paddle response had no checkout url", ErrProviderRejected)
	}
	return Checkout{Provider: p.Name(), URL: out.Data.Checkout.URL, Reference: out.Data.ID}, nil
}

func paddleErrorDetail(raw []byte) string {
	var env struct {
		Error struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &env) == nil && (env.Error.Code != "" || env.Error.Detail != "") {
		return strings.TrimSpace(env.Error.Code + ": " + env.Error.Detail)
	}
	msg := strings.TrimSpace(string(raw))
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return msg
}

// VerifyPaddleSignature checks the Paddle-Signature header: "ts=<unix>;h1=<hex>"
// where h1 is HMAC-SHA256(secret, "<ts>:<raw body>"). Multiple h1 entries are
// accepted so Paddle can rotate secrets without a gap.
func VerifyPaddleSignature(secret string, header http.Header, body []byte, now time.Time, tolerance time.Duration) error {
	if strings.TrimSpace(secret) == "" {
		return ErrWebhookUnavailable
	}
	raw := header.Get("Paddle-Signature")
	if raw == "" {
		return fmt.Errorf("%w: missing Paddle-Signature header", ErrInvalidSignature)
	}
	var (
		ts   string
		sigs []string
	)
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "ts":
			ts = strings.TrimSpace(value)
		case "h1":
			sigs = append(sigs, strings.ToLower(strings.TrimSpace(value)))
		}
	}
	if ts == "" || len(sigs) == 0 {
		return fmt.Errorf("%w: malformed Paddle-Signature header", ErrInvalidSignature)
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: non-numeric signature timestamp", ErrInvalidSignature)
	}
	if tolerance <= 0 {
		tolerance = paddleDefaultTolerance
	}
	if delta := now.Sub(time.Unix(unix, 0)); delta > tolerance || delta < -tolerance {
		return fmt.Errorf("%w: signature timestamp outside tolerance", ErrInvalidSignature)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts))
	_, _ = mac.Write([]byte(":"))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, sig := range sigs {
		if subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1 {
			return nil
		}
	}
	return fmt.Errorf("%w: signature mismatch", ErrInvalidSignature)
}

// ParseWebhook verifies and normalizes a Paddle notification. Only
// subscription lifecycle events change account state; everything else is
// acknowledged and ignored.
func (p *PaddleClient) ParseWebhook(header http.Header, body []byte) (ProviderEvent, error) {
	if err := VerifyPaddleSignature(p.WebhookSecret, header, body, p.now(), p.SignatureTolerance); err != nil {
		return ProviderEvent{}, err
	}
	var env struct {
		EventID   string          `json:"event_id"`
		EventType string          `json:"event_type"`
		Data      json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil || strings.TrimSpace(env.EventID) == "" {
		return ProviderEvent{}, fmt.Errorf("%w: event envelope is unreadable", ErrInvalidWebhook)
	}
	ev := ProviderEvent{EventID: env.EventID, Type: env.EventType, Ignore: true}
	if !strings.HasPrefix(env.EventType, "subscription.") {
		return ev, nil
	}

	var data struct {
		ID                   string         `json:"id"`
		Status               string         `json:"status"`
		CustomData           map[string]any `json:"custom_data"`
		CurrentBillingPeriod *struct {
			StartsAt string `json:"starts_at"`
			EndsAt   string `json:"ends_at"`
		} `json:"current_billing_period"`
		ScheduledChange *struct {
			Action string `json:"action"`
		} `json:"scheduled_change"`
		ManagementURLs map[string]string `json:"management_urls"`
		Items          []struct {
			Price struct {
				ID string `json:"id"`
			} `json:"price"`
		} `json:"items"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || strings.TrimSpace(data.ID) == "" {
		return ProviderEvent{}, fmt.Errorf("%w: subscription payload is unreadable", ErrInvalidWebhook)
	}

	ev.Ignore = false
	ev.SubscriptionID = data.ID
	ev.OwnerID = customDataString(data.CustomData, "owner_id")
	ev.PlanID = customDataString(data.CustomData, "plan_id")
	ev.Interval = customDataString(data.CustomData, "interval")
	if ev.PlanID == "" && len(data.Items) > 0 {
		if planID, interval := p.planForPrice(data.Items[0].Price.ID); planID != "" {
			ev.PlanID = planID
			if ev.Interval == "" {
				ev.Interval = interval
			}
		}
	}
	switch data.Status {
	case "active":
		ev.Status = StatusActive
	case "trialing":
		ev.Status = StatusTrialing
	case "past_due":
		ev.Status = StatusPastDue
	case "paused":
		ev.Status = StatusPaused
	case "canceled":
		ev.Status = StatusCanceled
	default:
		// Unknown status from a newer API version: leave it ignored rather than
		// inventing an entitlement from a state we do not understand.
		ev.Ignore = true
		return ev, nil
	}
	if data.CurrentBillingPeriod != nil {
		ev.CurrentPeriodStart = parsePaddleTime(data.CurrentBillingPeriod.StartsAt)
		ev.CurrentPeriodEnd = parsePaddleTime(data.CurrentBillingPeriod.EndsAt)
	}
	if data.ScheduledChange != nil && data.ScheduledChange.Action == "cancel" {
		ev.CancelAtPeriodEnd = true
	}
	if url := strings.TrimSpace(data.ManagementURLs["view_subscription"]); url != "" {
		ev.ManageURL = url
	} else if url := strings.TrimSpace(data.ManagementURLs["update_payment_method"]); url != "" {
		ev.ManageURL = url
	}
	return ev, nil
}

func customDataString(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	switch v := data[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return ""
	}
}

func parsePaddleTime(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil
	}
	t = t.UTC()
	return &t
}
