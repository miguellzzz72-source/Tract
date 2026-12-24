package pagarme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

const (
	currencyBRL  = "BRL"
	brlPrecision = 100
)

// chargeResponse is the subset of GetChargeResponse we act on. Amount is in
// cents, so it is read as an integer and never divided.
type chargeResponse struct {
	ID            string      `json:"id"`
	Status        string      `json:"status"`
	Amount        int64       `json:"amount"`
	PaidAmount    int64       `json:"paid_amount"`
	CanceledAmt   int64       `json:"canceled_amount"`
	PaymentMethod string      `json:"payment_method"`
	LastTrans     transaction `json:"last_transaction"`
}

type transaction struct {
	QRCode     string `json:"qr_code"`
	QRCodeURL  string `json:"qr_code_url"`
	ExpiresAt  string `json:"expires_at"`
	Status     string `json:"status"`
	AcquirerID string `json:"acquirer_id"`
}

// orderResponse is the subset of GetOrderResponse we act on.
type orderResponse struct {
	ID         string           `json:"id"`
	Status     string           `json:"status"`
	Amount     int64            `json:"amount"`
	Charges    []chargeResponse `json:"charges"`
	InvoiceURL string           `json:"invoice_url"`
}

// InitiatePayment creates one closed order with a single payment and returns the
// charge it produced.
//
// Pagar.me creates charges through an order, so this is one POST /orders with
// closed=true rather than a charge call. The Idempotency-Key header is sent, and
// Pagar.me honours it — a retried create with the same key does not produce a
// second charge.
func (c *Client) InitiatePayment(ctx context.Context, request providers.InitiatePaymentRequest) (providers.PaymentResult, error) {
	if c == nil {
		return providers.PaymentResult{}, errors.New("pagarme client is nil")
	}
	if err := request.Amount.ValidatePositive(); err != nil {
		return providers.PaymentResult{}, err
	}
	if cur := strings.ToUpper(strings.TrimSpace(request.Amount.Currency)); cur != "" && cur != currencyBRL {
		return providers.PaymentResult{}, &providers.InvalidRequestError{Field: "currency", Reason: "Pagar.me adapter supports BRL only"}
	}
	if strings.TrimSpace(c.customerID) == "" {
		return providers.PaymentResult{}, &providers.InvalidRequestError{
			Field:  "customer",
			Reason: "Pagar.me requires a customer; configure the deployment CustomerID",
		}
	}

	method, paymentDetails, err := paymentMethod(request.Method.Type, request.ExpiresIn)
	if err != nil {
		return providers.PaymentResult{}, err
	}

	cents, err := amountInCents(request.Amount)
	if err != nil {
		return providers.PaymentResult{}, err
	}

	payment := map[string]any{
		"payment_method": method,
		"amount":         cents,
	}
	if paymentDetails != nil {
		payment[method] = paymentDetails
	}

	description := strings.TrimSpace(request.Description)
	if description == "" {
		description = "Tract payment"
	}

	order := map[string]any{
		"code":        request.IdempotencyKey,
		"closed":      true,
		"customer_id": c.customerID,
		"items": []map[string]any{{
			"amount":      cents,
			"description": description,
			"quantity":    1,
			"code":        request.IdempotencyKey,
		}},
		"payments": []map[string]any{payment},
	}
	// The generated SDK schema marks `customer` as required and `customer_id` as
	// optional, while the prose docs show customer_id alone. Sending both when
	// the data exists satisfies either reading; without the data, customer_id
	// alone is all we can honestly send.
	if customer := c.inlineCustomer(); customer != nil {
		order["customer"] = customer
	}

	raw, err := c.do(ctx, "POST", "/orders", request.IdempotencyKey, order)
	if err != nil {
		return providers.PaymentResult{}, err
	}

	var created orderResponse
	if err := json.Unmarshal(raw, &created); err != nil {
		return providers.PaymentResult{}, fmt.Errorf("decode Pagar.me order: %w", err)
	}
	if len(created.Charges) == 0 {
		return providers.PaymentResult{}, fmt.Errorf("pagarme order %q has no charges", created.ID)
	}
	charge := created.Charges[0]
	if strings.TrimSpace(charge.ID) == "" {
		return providers.PaymentResult{}, errors.New("pagarme charge has no id")
	}

	state, stateErr := mapChargeState(charge.Status)
	if stateErr != nil {
		// The order exists; an unmapped status must not fail the charge.
		state = providers.PaymentStatePending
	}

	action := providers.PaymentAction{
		RedirectURL:  strings.TrimSpace(created.InvoiceURL),
		PixCopyPaste: strings.TrimSpace(charge.LastTrans.QRCode),
	}
	if action.RedirectURL == "" {
		action.RedirectURL = strings.TrimSpace(charge.LastTrans.QRCodeURL)
	}
	if raw := strings.TrimSpace(charge.LastTrans.ExpiresAt); raw != "" {
		// Expiry is advisory: an unparseable value must not fail a charge that
		// Pagar.me already created.
		if parsed, perr := time.Parse(time.RFC3339Nano, raw); perr == nil {
			action.ExpiresAt = parsed.UTC()
		}
	}

	return providers.PaymentResult{
		PaymentID: providers.ExternalID(charge.ID),
		Amount:    providers.Money{MinorUnits: bigFromCents(charge.Amount), Currency: currencyBRL, Precision: brlPrecision},
		State:     state,
		Action:    action,
	}, nil
}

// Refund cancels a charge, fully when amount is zero and partially otherwise.
func (c *Client) Refund(ctx context.Context, paymentID providers.ExternalID, amount providers.Money) (providers.RefundResult, error) {
	if c == nil {
		return providers.RefundResult{}, errors.New("pagarme client is nil")
	}
	id := strings.TrimSpace(string(paymentID))
	if id == "" {
		return providers.RefundResult{}, &providers.InvalidRequestError{Field: "charge_id", Reason: "charge id is required"}
	}

	body := map[string]any{}
	refundCents := int64(0)
	if amount.MinorUnits != nil && amount.MinorUnits.Sign() > 0 {
		cents, err := amountInCents(amount)
		if err != nil {
			return providers.RefundResult{}, err
		}
		refundCents = cents
		body["amount"] = cents
	}

	// A retried refund must not refund twice when the first response was lost.
	// The key is derived from the charge and the amount, so a retry produces
	// the same key while a different refund produces a different one.
	key := "refund:" + id + ":full"
	if refundCents > 0 {
		key = "refund:" + id + ":" + strconv.FormatInt(refundCents, 10)
	}
	raw, err := c.do(ctx, "DELETE", "/charges/"+url.PathEscape(id), key, body)
	if err != nil {
		return providers.RefundResult{}, err
	}

	var canceled chargeResponse
	if err := json.Unmarshal(raw, &canceled); err != nil {
		return providers.RefundResult{}, fmt.Errorf("decode Pagar.me cancel: %w", err)
	}

	state, stateErr := mapChargeState(canceled.Status)
	if stateErr != nil {
		state = providers.PaymentStateRefunded
	}

	refundAmount := amount
	if canceled.CanceledAmt > 0 {
		refundAmount = providers.Money{MinorUnits: bigFromCents(canceled.CanceledAmt), Currency: currencyBRL, Precision: brlPrecision}
	} else if canceled.Amount > 0 {
		refundAmount = providers.Money{MinorUnits: bigFromCents(canceled.Amount), Currency: currencyBRL, Precision: brlPrecision}
	}

	return providers.RefundResult{
		PaymentID: providers.ExternalID(id),
		Amount:    refundAmount,
		State:     state,
	}, nil
}

// Capture captures a previously authorized card charge. Pagar.me exposes it as
// POST /charges/{id}/capture.
func (c *Client) Capture(ctx context.Context, authorizationID providers.ExternalID, amount providers.Money) (providers.CaptureResult, error) {
	if c == nil {
		return providers.CaptureResult{}, errors.New("pagarme client is nil")
	}
	id := strings.TrimSpace(string(authorizationID))
	if id == "" {
		return providers.CaptureResult{}, &providers.InvalidRequestError{Field: "charge_id", Reason: "charge id is required"}
	}

	body := map[string]any{}
	captureCents := int64(0)
	if amount.MinorUnits != nil && amount.MinorUnits.Sign() > 0 {
		cents, err := amountInCents(amount)
		if err != nil {
			return providers.CaptureResult{}, err
		}
		captureCents = cents
		body["amount"] = cents
	}

	// Same reasoning as Refund: a retried capture must be the same request.
	key := "capture:" + id + ":full"
	if captureCents > 0 {
		key = "capture:" + id + ":" + strconv.FormatInt(captureCents, 10)
	}
	raw, err := c.do(ctx, "POST", "/charges/"+url.PathEscape(id)+"/capture", key, body)
	if err != nil {
		return providers.CaptureResult{}, err
	}

	var captured chargeResponse
	if err := json.Unmarshal(raw, &captured); err != nil {
		return providers.CaptureResult{}, fmt.Errorf("decode Pagar.me capture: %w", err)
	}

	state, stateErr := mapChargeState(captured.Status)
	if stateErr != nil {
		state = providers.PaymentStateSettled
	}

	// paid_amount can be omitted on a capture response; fall back to the
	// requested amount and then to the charge's own amount instead of recording
	// a zero-value capture.
	settledCents := captured.PaidAmount
	if settledCents <= 0 {
		settledCents = captureCents
	}
	if settledCents <= 0 {
		settledCents = captured.Amount
	}
	if settledCents <= 0 {
		return providers.CaptureResult{}, fmt.Errorf("pagarme capture %q returned no amount", id)
	}

	return providers.CaptureResult{
		CaptureID: providers.ExternalID(id),
		Amount:    providers.Money{MinorUnits: bigFromCents(settledCents), Currency: currencyBRL, Precision: brlPrecision},
		State:     state,
	}, nil
}

// Authorize is not implemented: Pagar.me authorizes as part of creating a card
// charge, and mapping that to a separate authorization id needs its own design.
func (c *Client) Authorize(context.Context, providers.AuthorizeRequest) (providers.AuthResult, error) {
	return providers.AuthResult{}, &providers.UnsupportedOperationError{Operation: string(providers.OperationAuthorize)}
}

// Payout is not implemented: the recipient/transfer payload was not verified.
func (c *Client) Payout(context.Context, providers.PayoutRequest) (providers.PayoutResult, error) {
	return providers.PayoutResult{}, &providers.UnsupportedOperationError{Operation: string(providers.OperationPayout)}
}

// Transfer is not implemented, for the same reason as Payout.
func (c *Client) Transfer(context.Context, providers.TransferRequest) (providers.TransferResult, error) {
	return providers.TransferResult{}, &providers.UnsupportedOperationError{Operation: string(providers.OperationTransfer)}
}

// paymentMethod maps a Tract method name to Pagar.me's payment_method value and
// the per-method object Pagar.me requires.
func paymentMethod(method string, expiresIn time.Duration) (string, map[string]any, error) {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "PIX":
		seconds := int64(3600)
		if expiresIn > 0 {
			seconds = int64(expiresIn / time.Second)
			if seconds < 1 {
				seconds = 1
			}
		}
		return "pix", map[string]any{"expires_in": seconds}, nil
	case "BOLETO":
		return "boleto", map[string]any{}, nil
	case "CREDIT_CARD":
		return "credit_card", map[string]any{}, nil
	case "":
		return "", nil, &providers.InvalidRequestError{Field: "method", Reason: "Pagar.me requires a payment method (PIX, BOLETO or CREDIT_CARD)"}
	default:
		return "", nil, &providers.UnsupportedOperationError{Operation: fmt.Sprintf("initiate %s", strings.TrimSpace(method))}
	}
}

// inlineCustomer builds the customer object Pagar.me may require. It returns nil
// unless a name is configured, because an empty object would fail validation and
// hide the real cause.
func (c *Client) inlineCustomer() map[string]any {
	if c == nil || strings.TrimSpace(c.customerName) == "" {
		return nil
	}
	customer := map[string]any{"name": c.customerName}
	if c.customerDoc != "" {
		customer["document"] = c.customerDoc
		customer["type"] = "individual"
	}
	if c.customerEmail != "" {
		customer["email"] = c.customerEmail
	}
	return customer
}
