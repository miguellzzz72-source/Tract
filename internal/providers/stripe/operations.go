package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

// requireIdempotencyKey refuses a money-moving request the caller cannot make
// idempotent. Stripe deduplicates by this key; without it a retry after a
// timeout can move the money twice.
func requireIdempotencyKey(key string) error {
	if strings.TrimSpace(key) == "" {
		return asRequestError(errors.New("idempotency key is required"))
	}
	return nil
}

const (
	minCheckoutExpiry = 30 * time.Minute
	maxCheckoutExpiry = 24 * time.Hour
)

type checkoutSession struct {
	ID            string          `json:"id"`
	URL           string          `json:"url"`
	PaymentStatus string          `json:"payment_status"`
	ExpiresAt     int64           `json:"expires_at"`
	PaymentIntent json.RawMessage `json:"payment_intent"`
}

type paymentIntent struct {
	ID               string `json:"id"`
	Status           string `json:"status"`
	AmountCapturable int64  `json:"amount_capturable"`
	AmountReceived   int64  `json:"amount_received"`
}

type refundObject struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Amount int64  `json:"amount"`
}

type transferObject struct {
	ID       string `json:"id"`
	Reversed bool   `json:"reversed"`
}

func paymentMethodType(method string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "PIX":
		return "pix", nil
	case "CARD":
		return "card", nil
	default:
		return "", &providers.InvalidRequestError{
			Field:  "method.type",
			Reason: "Stripe supports PIX and CARD",
		}
	}
}

func clampExpiry(d time.Duration) time.Duration {
	if d < minCheckoutExpiry {
		return minCheckoutExpiry
	}
	if d > maxCheckoutExpiry {
		return maxCheckoutExpiry
	}
	return d
}

// checkoutForm builds the shared body of a hosted Checkout Session.
func (c *Client) checkoutForm(req providers.InitiatePaymentRequest, methodType string) (url.Values, error) {
	minCents, err := amountMinor(req.Amount)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.successURL) == "" || strings.TrimSpace(c.cancelURL) == "" {
		return nil, &providers.InvalidRequestError{
			Field:  "stripe_success_url",
			Reason: "success_url and cancel_url are required for hosted checkout",
		}
	}

	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("payment_method_types[0]", methodType)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(strings.TrimSpace(req.Amount.Currency)))
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(minCents, 10))
	name := strings.TrimSpace(req.Description)
	if name == "" {
		name = "Payment"
	}
	form.Set("line_items[0][price_data][product_data][name]", name)
	if strings.TrimSpace(req.Description) != "" {
		form.Set("line_items[0][price_data][product_data][description]", req.Description)
	}
	form.Set("success_url", c.successURL)
	form.Set("cancel_url", c.cancelURL)
	if key := strings.TrimSpace(req.IdempotencyKey); key != "" {
		form.Set("client_reference_id", key)
		form.Set("metadata[tract_reference]", key)
	}
	if req.ExpiresIn > 0 {
		expires := time.Now().Add(clampExpiry(req.ExpiresIn))
		form.Set("expires_at", strconv.FormatInt(expires.Unix(), 10))
	}
	return form, nil
}

// InitiatePayment opens a hosted Checkout Session.
//
// Pix via Checkout is asynchronous: the returned state is pending and the
// settlement arrives by webhook. The session URL is the whole instruction the
// customer needs, which is why it goes in RedirectURL and the Pix code fields
// stay empty.
func (c *Client) InitiatePayment(ctx context.Context, req providers.InitiatePaymentRequest) (providers.PaymentResult, error) {
	if err := requireIdempotencyKey(req.IdempotencyKey); err != nil {
		return providers.PaymentResult{}, err
	}
	methodType, err := paymentMethodType(req.Method.Type)
	if err != nil {
		return providers.PaymentResult{}, err
	}
	form, err := c.checkoutForm(req, methodType)
	if err != nil {
		return providers.PaymentResult{}, err
	}

	body, err := c.do(ctx, http.MethodPost, "/v1/checkout/sessions", nil, form, req.IdempotencyKey)
	if err != nil {
		return providers.PaymentResult{}, err
	}
	var session checkoutSession
	if err := decodeJSON(body, &session); err != nil {
		return providers.PaymentResult{}, err
	}
	if strings.TrimSpace(session.ID) == "" || strings.TrimSpace(session.URL) == "" {
		return providers.PaymentResult{}, fmt.Errorf("Stripe checkout session response is incomplete")
	}

	action := providers.PaymentAction{RedirectURL: session.URL}
	if session.ExpiresAt > 0 {
		action.ExpiresAt = time.Unix(session.ExpiresAt, 0).UTC()
	}
	return providers.PaymentResult{
		PaymentID: providers.ExternalID(session.ID),
		Amount:    req.Amount,
		State:     providers.PaymentStatePending,
		Action:    action,
	}, nil
}

// Authorize creates a manual-capture PaymentIntent confirmed server-side.
//
// Hosted Checkout cannot represent an authorization: its result carries no URL
// the caller could hand to a customer. The contract's Authorize only takes an
// instrument reference, so the caller must supply a Stripe payment_method
// (pm_...). Pix has no authorization step and is refused.
func (c *Client) Authorize(ctx context.Context, req providers.AuthorizeRequest) (providers.AuthResult, error) {
	if err := requireIdempotencyKey(req.IdempotencyKey); err != nil {
		return providers.AuthResult{}, err
	}
	if strings.EqualFold(strings.TrimSpace(req.Method.Type), "PIX") {
		return providers.AuthResult{}, &providers.UnsupportedOperationError{Operation: "Authorize PIX"}
	}
	if _, err := paymentMethodType(req.Method.Type); err != nil {
		return providers.AuthResult{}, err
	}
	instrument := strings.TrimSpace(req.Method.InstrumentReference)
	if !strings.HasPrefix(instrument, "pm_") {
		return providers.AuthResult{}, &providers.InvalidRequestError{
			Field:  "method.instrument_reference",
			Reason: "Stripe authorize requires a payment_method id (pm_...)",
		}
	}
	minCents, err := amountMinor(req.Amount)
	if err != nil {
		return providers.AuthResult{}, err
	}

	form := url.Values{}
	form.Set("amount", strconv.FormatInt(minCents, 10))
	form.Set("currency", strings.ToLower(strings.TrimSpace(req.Amount.Currency)))
	form.Set("capture_method", "manual")
	form.Set("payment_method", instrument)
	form.Set("confirm", "true")
	form.Set("automatic_payment_methods[enabled]", "false")
	if strings.TrimSpace(req.Description) != "" {
		form.Set("description", req.Description)
	}
	if key := strings.TrimSpace(req.IdempotencyKey); key != "" {
		form.Set("metadata[tract_reference]", key)
	}
	if strings.TrimSpace(c.successURL) != "" {
		form.Set("return_url", c.successURL)
	}

	body, err := c.do(ctx, http.MethodPost, "/v1/payment_intents", nil, form, req.IdempotencyKey)
	if err != nil {
		return providers.AuthResult{}, err
	}
	var pi paymentIntent
	if err := decodeJSON(body, &pi); err != nil {
		return providers.AuthResult{}, err
	}
	if strings.TrimSpace(pi.ID) == "" {
		return providers.AuthResult{}, fmt.Errorf("Stripe payment intent response omitted an id")
	}
	if pi.Status == "requires_action" {
		// The customer must complete SCA/3DS, and AuthResult has no URL to send
		// them to. Returning pending would hand the workflow a capture that can
		// never succeed; refuse instead of pretending.
		return providers.AuthResult{}, &providers.InvalidRequestError{
			Field:  "method.instrument_reference",
			Reason: "payment intent requires customer action (SCA/3DS), which the authorize contract cannot represent",
		}
	}
	state, err := mapIntentStatus(pi.Status)
	if err != nil {
		return providers.AuthResult{}, err
	}
	return providers.AuthResult{
		AuthorizationID: providers.ExternalID(pi.ID),
		Amount:          req.Amount,
		State:           state,
	}, nil
}

// resolveIntent finds the PaymentIntent behind a pi_ id or a cs_ session id.
func (c *Client) resolveIntent(ctx context.Context, id providers.ExternalID) (paymentIntent, error) {
	value := strings.TrimSpace(string(id))
	switch {
	case strings.HasPrefix(value, "pi_"):
		body, err := c.do(ctx, http.MethodGet, "/v1/payment_intents/"+url.PathEscape(value), nil, nil, "")
		if err != nil {
			return paymentIntent{}, err
		}
		var pi paymentIntent
		if err := decodeJSON(body, &pi); err != nil {
			return paymentIntent{}, err
		}
		if strings.TrimSpace(pi.ID) == "" {
			return paymentIntent{}, fmt.Errorf("Stripe payment intent response omitted an id")
		}
		return pi, nil

	case strings.HasPrefix(value, "cs_"):
		query := url.Values{"expand[]": {"payment_intent"}}
		body, err := c.do(ctx, http.MethodGet, "/v1/checkout/sessions/"+url.PathEscape(value), query, nil, "")
		if err != nil {
			return paymentIntent{}, err
		}
		var session checkoutSession
		if err := decodeJSON(body, &session); err != nil {
			return paymentIntent{}, err
		}
		pi, expandedID := sessionPaymentIntent(session.PaymentIntent)
		if pi.ID == "" {
			pi.ID = expandedID
		}
		if strings.TrimSpace(pi.ID) == "" {
			// The customer has not completed checkout yet. That is transient, not
			// a refusal: an untyped error is retried by the executor's policy.
			return paymentIntent{}, fmt.Errorf("Stripe checkout session %s has no payment intent yet", value)
		}
		return pi, nil

	default:
		return paymentIntent{}, &providers.InvalidRequestError{
			Field:  "payment_id",
			Reason: "must be a Stripe payment intent (pi_...) or checkout session (cs_...)",
		}
	}
}

// sessionPaymentIntent accepts both the expanded object and the plain id (which
// is what Stripe returns when payment_intent was not expanded).
func sessionPaymentIntent(raw json.RawMessage) (paymentIntent, string) {
	var pi paymentIntent
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "{") {
		_ = json.Unmarshal(raw, &pi)
	}
	var id string
	if pi.ID == "" {
		_ = json.Unmarshal(raw, &id)
	}
	return pi, id
}

// Capture captures an authorized PaymentIntent.
//
// The contract gives Capture no idempotency key, so the key is derived from the
// target and the amount: a retry after a timeout repeats the same key instead of
// capturing twice.
func (c *Client) Capture(ctx context.Context, authorizationID providers.ExternalID, amount providers.Money) (providers.CaptureResult, error) {
	minCents, err := amountMinor(amount)
	if err != nil {
		return providers.CaptureResult{}, err
	}
	pi, err := c.resolveIntent(ctx, authorizationID)
	if err != nil {
		return providers.CaptureResult{}, err
	}
	switch pi.Status {
	case "succeeded":
		// The capture itself may have succeeded before the response was lost.
		// Reporting success here is what makes the derived idempotency key whole;
		// reporting failure would have the workflow compensate captured money.
		if pi.AmountReceived >= minCents {
			return providers.CaptureResult{
				CaptureID: providers.ExternalID(pi.ID),
				Amount:    amount,
				State:     providers.PaymentStateSettled,
			}, nil
		}
		return providers.CaptureResult{}, &providers.InvalidRequestError{
			Field:  "authorization_id",
			Reason: fmt.Sprintf("payment intent already succeeded with %d captured, less than the requested %d", pi.AmountReceived, minCents),
		}
	case "requires_capture":
		// proceed
	default:
		return providers.CaptureResult{}, &providers.InvalidRequestError{
			Field:  "authorization_id",
			Reason: fmt.Sprintf("payment intent is %q, not requires_capture", pi.Status),
		}
	}

	form := url.Values{"amount_to_capture": {strconv.FormatInt(minCents, 10)}}
	key := "capture:" + string(authorizationID) + ":" + strconv.FormatInt(minCents, 10)
	body, err := c.do(ctx, http.MethodPost, "/v1/payment_intents/"+url.PathEscape(pi.ID)+"/capture", nil, form, key)
	if err != nil {
		return providers.CaptureResult{}, err
	}
	var captured paymentIntent
	if err := decodeJSON(body, &captured); err != nil {
		return providers.CaptureResult{}, err
	}
	state, err := mapIntentStatus(captured.Status)
	if err != nil {
		return providers.CaptureResult{}, err
	}
	return providers.CaptureResult{
		CaptureID: providers.ExternalID(captured.ID),
		Amount:    amount,
		State:     state,
	}, nil
}

// Refund refunds a captured payment, or cancels an authorization that was never
// captured. Stripe models those as different operations; refunding an
// uncaptured intent would fail.
func (c *Client) Refund(ctx context.Context, paymentID providers.ExternalID, amount providers.Money) (providers.RefundResult, error) {
	if err := amount.ValidatePositive(); err != nil {
		return providers.RefundResult{}, err
	}
	pi, err := c.resolveIntent(ctx, paymentID)
	if err != nil {
		return providers.RefundResult{}, err
	}

	switch pi.Status {
	case "requires_capture", "requires_confirmation", "requires_action":
		body, err := c.do(ctx, http.MethodPost, "/v1/payment_intents/"+url.PathEscape(pi.ID)+"/cancel", nil, url.Values{}, "")
		if err != nil {
			return providers.RefundResult{}, err
		}
		var cancelled paymentIntent
		if err := decodeJSON(body, &cancelled); err != nil {
			return providers.RefundResult{}, err
		}
		return providers.RefundResult{
			PaymentID: providers.ExternalID(pi.ID),
			Amount:    amount,
			State:     providers.PaymentStateCancelled,
		}, nil
	case "succeeded":
		// fall through to a refund
	default:
		return providers.RefundResult{}, &providers.InvalidRequestError{
			Field:  "payment_id",
			Reason: fmt.Sprintf("payment intent is %q and cannot be refunded", pi.Status),
		}
	}

	minCents, err := amountMinor(amount)
	if err != nil {
		return providers.RefundResult{}, err
	}
	form := url.Values{}
	form.Set("payment_intent", pi.ID)
	form.Set("amount", strconv.FormatInt(minCents, 10))
	// The key uses the resolved intent id, so a cs_… and its pi_… produce the
	// same key and cannot refund twice.
	key := "refund:" + pi.ID + ":" + strconv.FormatInt(minCents, 10)
	body, err := c.do(ctx, http.MethodPost, "/v1/refunds", nil, form, key)
	if err != nil {
		return providers.RefundResult{}, err
	}
	var refund refundObject
	if err := decodeJSON(body, &refund); err != nil {
		return providers.RefundResult{}, err
	}
	state, err := mapRefundStatus(refund.Status)
	if err != nil {
		return providers.RefundResult{}, err
	}
	if state == providers.PaymentStateFailed || state == providers.PaymentStateCancelled {
		return providers.RefundResult{}, &RequestError{Err: fmt.Errorf("Stripe refund ended as %q", refund.Status)}
	}
	return providers.RefundResult{
		RefundID:  providers.ExternalID(refund.ID),
		PaymentID: providers.ExternalID(pi.ID),
		Amount:    amount,
		State:     state,
	}, nil
}

// Payout is not representable: Stripe pays out to a bank account or connected
// account, not to an arbitrary destination an API can choose per request.
func (c *Client) Payout(context.Context, providers.PayoutRequest) (providers.PayoutResult, error) {
	return providers.PayoutResult{}, &providers.UnsupportedOperationError{Operation: "Payout"}
}

// Transfer moves value to a connected account (Connect).
func (c *Client) Transfer(ctx context.Context, req providers.TransferRequest) (providers.TransferResult, error) {
	if err := requireIdempotencyKey(req.IdempotencyKey); err != nil {
		return providers.TransferResult{}, err
	}
	destination := strings.TrimSpace(req.Destination.Value)
	if !strings.HasPrefix(destination, "acct_") {
		return providers.TransferResult{}, &providers.InvalidRequestError{
			Field:  "destination.value",
			Reason: "Stripe transfers require a connected account id (acct_...)",
		}
	}
	minCents, err := amountMinor(req.Amount)
	if err != nil {
		return providers.TransferResult{}, err
	}

	form := url.Values{}
	form.Set("amount", strconv.FormatInt(minCents, 10))
	form.Set("currency", strings.ToLower(strings.TrimSpace(req.Amount.Currency)))
	form.Set("destination", destination)
	if strings.TrimSpace(req.Description) != "" {
		form.Set("description", req.Description)
	}
	if key := strings.TrimSpace(req.IdempotencyKey); key != "" {
		form.Set("metadata[tract_reference]", key)
	}

	body, err := c.do(ctx, http.MethodPost, "/v1/transfers", nil, form, req.IdempotencyKey)
	if err != nil {
		return providers.TransferResult{}, err
	}
	var transfer transferObject
	if err := decodeJSON(body, &transfer); err != nil {
		return providers.TransferResult{}, err
	}
	if strings.TrimSpace(transfer.ID) == "" {
		return providers.TransferResult{}, fmt.Errorf("Stripe transfer response omitted an id")
	}
	return providers.TransferResult{
		TransferID: providers.ExternalID(transfer.ID),
		Amount:     req.Amount,
		State:      providers.PaymentStateSettled,
	}, nil
}
