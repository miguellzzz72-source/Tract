package asaas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

const (
	currencyBRL     = "BRL"
	brlPrecision    = 100 // two decimal places
	defaultDueDates = 3   // days ahead when the caller does not set an expiry
)

// paymentResponse is the subset of POST /payments and GET /payments/{id} we act
// on. value is a json.Number so it never passes through float64.
type paymentResponse struct {
	ID             string      `json:"id"`
	Status         string      `json:"status"`
	Value          json.Number `json:"value"`
	NetValue       json.Number `json:"netValue"`
	BillingType    string      `json:"billingType"`
	DueDate        string      `json:"dueDate"`
	InvoiceURL     string      `json:"invoiceUrl"`
	BankSlipURL    string      `json:"bankSlipUrl"`
	ExternalRef    string      `json:"externalReference"`
	Description    string      `json:"description"`
	ClientPayDate  string      `json:"clientPaymentDate"`
	ConfirmedDate  string      `json:"confirmedDate"`
	OriginalDueDat string      `json:"originalDueDate"`
}

// pixQrCodeResponse is GET /payments/{id}/pixQrCode.
type pixQrCodeResponse struct {
	EncodedImage   string `json:"encodedImage"`
	Payload        string `json:"payload"`
	ExpirationDate string `json:"expirationDate"`
}

// InitiatePayment creates one charge at Asaas.
//
// Asaas has no idempotency header. externalReference is stored and queryable but
// is not enforced as unique, so a retried POST can create a second charge. The
// real guard is the workflow's idempotency key plus the uniqueness of the ledger
// reference downstream — this method does not pretend to add one.
func (c *Client) InitiatePayment(ctx context.Context, request providers.InitiatePaymentRequest) (providers.PaymentResult, error) {
	if c == nil {
		return providers.PaymentResult{}, errors.New("asaas client is nil")
	}
	if err := request.Amount.ValidatePositive(); err != nil {
		return providers.PaymentResult{}, err
	}
	if cur := strings.ToUpper(strings.TrimSpace(request.Amount.Currency)); cur != "" && cur != currencyBRL {
		return providers.PaymentResult{}, &providers.InvalidRequestError{Field: "currency", Reason: "Asaas supports BRL only"}
	}
	if strings.TrimSpace(c.customerID) == "" {
		return providers.PaymentResult{}, &providers.InvalidRequestError{
			Field:  "customer",
			Reason: "Asaas requires a customer for every charge; configure the deployment CustomerID",
		}
	}

	billingType := strings.ToUpper(strings.TrimSpace(request.Method.Type))
	switch billingType {
	case "PIX", "BOLETO", "CREDIT_CARD":
	default:
		return providers.PaymentResult{}, &providers.UnsupportedOperationError{
			Operation: fmt.Sprintf("initiate %s", strings.TrimSpace(request.Method.Type)),
		}
	}

	value, err := decimalLiteral(request.Amount)
	if err != nil {
		return providers.PaymentResult{}, err
	}

	body := map[string]any{
		"customer":          c.customerID,
		"billingType":       billingType,
		"dueDate":           dueDate(request.ExpiresIn),
		"value":             value,
		"externalReference": request.IdempotencyKey,
	}
	if description := strings.TrimSpace(request.Description); description != "" {
		body["description"] = description
	}

	raw, err := c.do(ctx, "POST", "/payments", body)
	if err != nil {
		return providers.PaymentResult{}, err
	}

	var created paymentResponse
	if err := json.Unmarshal(raw, &created); err != nil {
		return providers.PaymentResult{}, fmt.Errorf("decode Asaas payment: %w", err)
	}
	if strings.TrimSpace(created.ID) == "" {
		return providers.PaymentResult{}, errors.New("asaas returned a payment without id")
	}

	state, stateErr := mapPaymentState(created.Status)
	if stateErr != nil {
		// Creation succeeded; an unmapped status must not fail the charge.
		state = providers.PaymentStatePending
	}

	amount := request.Amount
	if created.Value != "" {
		if parsed, parseErr := moneyFromNumber(created.Value, currencyBRL, brlPrecision); parseErr == nil {
			amount = parsed
		}
	}

	action := providers.PaymentAction{RedirectURL: strings.TrimSpace(created.InvoiceURL)}
	if billingType == "PIX" {
		qr, qrErr := c.pixQrCode(ctx, created.ID)
		if qrErr == nil {
			action.PixCopyPaste = strings.TrimSpace(qr.Payload)
			action.QRCodeBase64 = strings.TrimSpace(qr.EncodedImage)
			if at, parseErr := time.Parse("2006-01-02 15:04:05", qr.ExpirationDate); parseErr == nil {
				action.ExpiresAt = at.UTC()
			}
		}
		// A missing QR code is not a failed charge: the payment exists and the
		// invoice URL still lets the payer complete it.
	}

	return providers.PaymentResult{
		PaymentID: providers.ExternalID(created.ID),
		Amount:    amount,
		State:     state,
		Action:    action,
	}, nil
}

// pixQrCode fetches the copy-and-paste payload and the QR image for a charge.
func (c *Client) pixQrCode(ctx context.Context, paymentID string) (pixQrCodeResponse, error) {
	raw, err := c.do(ctx, "GET", "/payments/"+url.PathEscape(paymentID)+"/pixQrCode", nil)
	if err != nil {
		return pixQrCodeResponse{}, err
	}
	var qr pixQrCodeResponse
	if err := json.Unmarshal(raw, &qr); err != nil {
		return pixQrCodeResponse{}, fmt.Errorf("decode Asaas pix qr code: %w", err)
	}
	return qr, nil
}

// Refund reverses a charge, fully when amount is zero and partially otherwise.
func (c *Client) Refund(ctx context.Context, paymentID providers.ExternalID, amount providers.Money) (providers.RefundResult, error) {
	if c == nil {
		return providers.RefundResult{}, errors.New("asaas client is nil")
	}
	id := strings.TrimSpace(string(paymentID))
	if id == "" {
		return providers.RefundResult{}, &providers.InvalidRequestError{Field: "payment_id", Reason: "payment id is required"}
	}

	body := map[string]any{}
	if amount.MinorUnits != nil && amount.MinorUnits.Sign() > 0 {
		value, err := decimalLiteral(amount)
		if err != nil {
			return providers.RefundResult{}, err
		}
		body["value"] = value
	}

	raw, err := c.do(ctx, "POST", "/payments/"+url.PathEscape(id)+"/refund", body)
	if err != nil {
		return providers.RefundResult{}, err
	}

	var refunded paymentResponse
	if err := json.Unmarshal(raw, &refunded); err != nil {
		return providers.RefundResult{}, fmt.Errorf("decode Asaas refund: %w", err)
	}

	state, stateErr := mapPaymentState(refunded.Status)
	if stateErr != nil {
		state = providers.PaymentStateRefunded
	}

	refundAmount := amount
	if refunded.Value != "" {
		if parsed, parseErr := moneyFromNumber(refunded.Value, currencyBRL, brlPrecision); parseErr == nil {
			refundAmount = parsed
		}
	}

	return providers.RefundResult{
		PaymentID: providers.ExternalID(id),
		Amount:    refundAmount,
		State:     state,
	}, nil
}

// Authorize is not part of the Asaas flow this adapter implements.
func (c *Client) Authorize(context.Context, providers.AuthorizeRequest) (providers.AuthResult, error) {
	return providers.AuthResult{}, &providers.UnsupportedOperationError{Operation: string(providers.OperationAuthorize)}
}

// Capture is not part of the Asaas flow this adapter implements.
func (c *Client) Capture(context.Context, providers.ExternalID, providers.Money) (providers.CaptureResult, error) {
	return providers.CaptureResult{}, &providers.UnsupportedOperationError{Operation: string(providers.OperationCapture)}
}

// Payout is not implemented: Asaas transfers use POST /transfers, whose payload
// has not been verified against the API yet. Declaring it supported would move
// the failure to runtime.
func (c *Client) Payout(context.Context, providers.PayoutRequest) (providers.PayoutResult, error) {
	return providers.PayoutResult{}, &providers.UnsupportedOperationError{Operation: string(providers.OperationPayout)}
}

// Transfer is not implemented, for the same reason as Payout.
func (c *Client) Transfer(context.Context, providers.TransferRequest) (providers.TransferResult, error) {
	return providers.TransferResult{}, &providers.UnsupportedOperationError{Operation: string(providers.OperationTransfer)}
}

// dueDate renders the YYYY-MM-DD that Asaas expects. A zero expiry means the
// charge is due in a few days rather than today, so a boleto has time to
// register.
func dueDate(expiresIn time.Duration) string {
	days := int(expiresIn.Hours() / 24)
	if days <= 0 {
		days = defaultDueDates
	}
	return time.Now().UTC().AddDate(0, 0, days).Format("2006-01-02")
}
