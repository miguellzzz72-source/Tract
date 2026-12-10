package abacatepay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
)

type createTransparentRequest struct {
	Method string `json:"method"`
	Data   struct {
		Amount      json.Number `json:"amount"`
		ExternalID  string      `json:"externalId"`
		Description string      `json:"description,omitempty"`
		ExpiresIn   int64       `json:"expiresIn,omitempty"`
	} `json:"data"`
}

type operationRequest struct {
	Amount      json.Number `json:"amount"`
	ExternalID  string      `json:"externalId"`
	Description string      `json:"description,omitempty"`
	Pix         struct {
		Key  string `json:"key"`
		Type string `json:"type"`
	} `json:"pix"`
}

type paymentResponseData struct {
	ID              string      `json:"id"`
	OriginalID      string      `json:"originalId"`
	Status          string      `json:"status"`
	UpSellProductID string      `json:"upSellProductId"`
	Amount          json.Number `json:"amount"`
	PaidAmount      json.Number `json:"paidAmount"`
	Currency        string      `json:"currency"`
	BRCode          string      `json:"brCode"`
	BRCodeBase64    string      `json:"brCodeBase64"`
	ExpiresAt       string      `json:"expiresAt"`
}

func moneyToCentavos(amount providers.Money, positive bool) (*big.Int, error) {
	if positive {
		if err := amount.ValidatePositive(); err != nil {
			return nil, err
		}
	} else if err := amount.Validate(); err != nil {
		return nil, err
	}
	if amount.Currency != "BRL" {
		return nil, fmt.Errorf("unsupported currency %q: BRL is required", amount.Currency)
	}
	units := new(big.Int).Set(amount.MinorUnits)
	numerator := new(big.Int).Mul(units, big.NewInt(100))
	precision := new(big.Int).SetUint64(uint64(amount.Precision))
	centavos, remainder := new(big.Int), new(big.Int)
	centavos.QuoRem(numerator, precision, remainder)
	if remainder.Sign() != 0 {
		return nil, errors.New("amount is not exact to one centavo")
	}
	if positive && centavos.Sign() <= 0 {
		return nil, errors.New("operation amount must be at least one centavo")
	}
	limit, _ := new(big.Int).SetString(maxSafeJSONNumber, 10)
	if centavos.Cmp(limit) > 0 {
		return nil, errors.New("amount exceeds safe JSON integer ceiling")
	}
	return centavos, nil
}

func moneyFromCentavos(amount *big.Int) providers.Money {
	return providers.Money{MinorUnits: new(big.Int).Set(amount), Currency: "BRL", Precision: 100}
}

func responseAmount(value json.Number) (*big.Int, error) {
	if value == "" {
		return nil, errors.New("provider response omitted amount")
	}
	return parseSafeInteger(value)
}

func responseData(raw []byte) (paymentResponseData, error) {
	var envelope apiEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return paymentResponseData{}, fmt.Errorf("decode provider response: %w", err)
	}
	if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return paymentResponseData{}, errors.New("provider response omitted data")
	}
	var data paymentResponseData
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		return paymentResponseData{}, fmt.Errorf("decode provider response data: %w", err)
	}
	return data, nil
}

// InitiatePayment creates a Pix transparent payment using the workflow key as externalId.
func (c *Client) InitiatePayment(ctx context.Context, req providers.InitiatePaymentRequest) (providers.PaymentResult, error) {
	if req.Method.Type != "PIX" {
		return providers.PaymentResult{}, &providers.UnsupportedOperationError{Operation: "InitiatePayment(" + req.Method.Type + ")"}
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return providers.PaymentResult{}, asRequestError(errors.New("idempotency key is required"))
	}
	centavos, err := moneyToCentavos(req.Amount, true)
	if err != nil {
		return providers.PaymentResult{}, asRequestError(err)
	}
	body := createTransparentRequest{Method: "PIX"}
	body.Data.Amount = json.Number(centavos.String())
	body.Data.ExternalID = req.IdempotencyKey
	body.Data.Description = req.Description
	if req.ExpiresIn > 0 {
		body.Data.ExpiresIn = int64(req.ExpiresIn / time.Second)
	}
	response, err := c.do(ctx, http.MethodPost, "/v2/transparents/create", nil, body)
	if err != nil {
		return providers.PaymentResult{}, err
	}
	data, err := responseData(response)
	if err != nil {
		return providers.PaymentResult{}, err
	}
	if data.ID == "" {
		return providers.PaymentResult{}, errors.New("provider response omitted payment ID")
	}
	state, err := mapPaymentState(data.Status, "transparent")
	if err != nil {
		return providers.PaymentResult{}, err
	}
	returnedAmount, err := responseAmount(data.Amount)
	if err != nil {
		return providers.PaymentResult{}, err
	}
	if returnedAmount.Cmp(centavos) != 0 {
		return providers.PaymentResult{}, errors.New("provider response amount did not match requested amount")
	}
	result := providers.PaymentResult{
		PaymentID: providers.ExternalID(data.ID),
		Amount:    moneyFromCentavos(returnedAmount),
		State:     state,
		Action: providers.PaymentAction{
			PixCopyPaste: data.BRCode,
			QRCodeBase64: data.BRCodeBase64,
		},
	}
	if data.ExpiresAt != "" {
		result.Action.ExpiresAt, err = time.Parse(time.RFC3339, data.ExpiresAt)
		if err != nil {
			return providers.PaymentResult{}, fmt.Errorf("invalid provider expiry time: %w", err)
		}
	}
	return result, nil
}

// Authorize is not supported by the transparent Pix flow.
func (c *Client) Authorize(context.Context, providers.AuthorizeRequest) (providers.AuthResult, error) {
	return providers.AuthResult{}, &providers.UnsupportedOperationError{Operation: "Authorize"}
}

// Capture is not supported because this integration does not create authorizations.
func (c *Client) Capture(context.Context, providers.ExternalID, providers.Money) (providers.CaptureResult, error) {
	return providers.CaptureResult{}, &providers.UnsupportedOperationError{Operation: "Capture"}
}

// Refund allows only a full refund after looking up the original resource amount.
func (c *Client) Refund(ctx context.Context, paymentID providers.ExternalID, amount providers.Money) (providers.RefundResult, error) {
	requested, err := moneyToCentavos(amount, true)
	if err != nil {
		return providers.RefundResult{}, asRequestError(err)
	}
	id := string(paymentID)
	var lookupPath, refundPath, resource string
	switch {
	case strings.HasPrefix(id, "pix_char_"):
		lookupPath, refundPath, resource = "/v2/transparents/list", "/v2/transparents/refund", "transparent"
	case strings.HasPrefix(id, "bill_"):
		lookupPath, refundPath, resource = "/v2/checkouts/get", "/v2/checkouts/refund", "checkout"
	default:
		return providers.RefundResult{}, asRequestError(errors.New("unsupported payment ID for refund"))
	}
	if id == "" {
		return providers.RefundResult{}, errors.New("payment ID is required")
	}
	query := url.Values{"id": []string{id}}
	lookup, err := c.do(ctx, http.MethodGet, lookupPath, query, nil)
	if err != nil {
		return providers.RefundResult{}, err
	}
	original, err := lookupRefundAmount(lookup, id, resource)
	if err != nil {
		return providers.RefundResult{}, err
	}
	if requested.Cmp(original.amount) != 0 {
		return providers.RefundResult{}, asRequestError(errors.New("partial refunds are not supported"))
	}
	if original.status == "REFUNDED" {
		return completedRefundResult(paymentID, original), nil
	}
	if original.status != "PAID" {
		return providers.RefundResult{}, asRequestError(errors.New("only paid resources can be refunded"))
	}
	refundResponse, err := c.do(ctx, http.MethodPost, refundPath, nil, struct {
		ID string `json:"id"`
	}{ID: id})
	if err != nil {
		return c.recoverRefundOrError(ctx, paymentID, lookupPath, resource, requested, err)
	}
	if err := validateRefundEnvelope(refundResponse); err != nil {
		return c.recoverRefundOrError(ctx, paymentID, lookupPath, resource, requested, err)
	}
	data, err := responseData(refundResponse)
	if err != nil {
		return c.recoverRefundOrError(ctx, paymentID, lookupPath, resource, requested, err)
	}
	if strings.TrimSpace(data.ID) == "" {
		return c.recoverRefundOrError(ctx, paymentID, lookupPath, resource, requested, errors.New("refund response omitted refund ID"))
	}
	if data.OriginalID != id {
		return c.recoverRefundOrError(ctx, paymentID, lookupPath, resource, requested, errors.New("refund response original ID did not match payment ID"))
	}
	refundAmount, err := responseAmount(data.Amount)
	if err != nil {
		return c.recoverRefundOrError(ctx, paymentID, lookupPath, resource, requested, fmt.Errorf("invalid refund response amount: %w", err))
	}
	if refundAmount.Cmp(original.amount) != 0 {
		return c.recoverRefundOrError(ctx, paymentID, lookupPath, resource, requested, errors.New("refund response amount did not match the full original amount"))
	}
	if data.Status != "COMPLETE" {
		return c.recoverRefundOrError(ctx, paymentID, lookupPath, resource, requested, fmt.Errorf("unexpected refund response status %q", data.Status))
	}
	return providers.RefundResult{RefundID: providers.ExternalID(data.ID), PaymentID: paymentID, Amount: moneyFromCentavos(original.amount), State: providers.PaymentStateRefunded}, nil
}

func (c *Client) recoverRefundOrError(ctx context.Context, paymentID providers.ExternalID, lookupPath, resource string, requested *big.Int, cause error) (providers.RefundResult, error) {
	result, outcome := c.recoverCompletedRefund(ctx, paymentID, lookupPath, resource, requested)
	switch outcome {
	case recoveryConfirmed:
		return result, nil
	case recoveryAmbiguous:
		return providers.RefundResult{}, &providers.AmbiguousResultError{
			Operation: "refund",
			Reason:    "checkout contains an upsell and still reports PAID after the refund request; verify the primary payment's refund status in AbacatePay before retrying",
		}
	default:
		// A refund POST that failed without a definitive rejection may or may not
		// have moved money, and the provider documents no idempotency key: a retry
		// can refund twice. Only a 4xx refusal proves nothing happened.
		if definitiveRejection(cause) {
			return providers.RefundResult{}, cause
		}
		return providers.RefundResult{}, &providers.AmbiguousResultError{
			Operation: "refund",
			Reason:    "the refund request failed without a definitive refusal and the lookup did not confirm it; verify the payment's refund status in AbacatePay before retrying",
		}
	}
}

// definitiveRejection reports whether err proves the provider refused the
// request before acting on it. A 4xx is a decision; a timeout or a 5xx is not.
// 408 is excluded on purpose: it is a 4xx that says nothing about whether the
// request was processed.
func definitiveRejection(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.StatusCode >= 400 &&
		apiErr.StatusCode < 500 &&
		apiErr.StatusCode != http.StatusRequestTimeout
}

type recoveryOutcome int

const (
	recoveryNotConfirmed recoveryOutcome = iota
	recoveryConfirmed
	recoveryAmbiguous
)

// recoverCompletedRefund reconciles an ambiguous refund result against the
// resource status. Checkout status can lag the primary payment when it has an upsell.
func (c *Client) recoverCompletedRefund(ctx context.Context, paymentID providers.ExternalID, lookupPath, resource string, requested *big.Int) (providers.RefundResult, recoveryOutcome) {
	query := url.Values{"id": []string{string(paymentID)}}
	lookup, err := c.do(ctx, http.MethodGet, lookupPath, query, nil)
	if err != nil {
		return providers.RefundResult{}, recoveryNotConfirmed
	}
	original, err := lookupRefundAmount(lookup, string(paymentID), resource)
	if err != nil || original.amount == nil || original.amount.Cmp(requested) != 0 {
		return providers.RefundResult{}, recoveryNotConfirmed
	}
	if original.status == "REFUNDED" {
		return completedRefundResult(paymentID, original), recoveryConfirmed
	}
	if resource == "checkout" && original.hasUpsell && original.status == "PAID" {
		return providers.RefundResult{}, recoveryAmbiguous
	}
	return providers.RefundResult{}, recoveryNotConfirmed
}

func completedRefundResult(paymentID providers.ExternalID, original refundOriginal) providers.RefundResult {
	return providers.RefundResult{
		PaymentID: paymentID,
		Amount:    moneyFromCentavos(original.amount),
		State:     providers.PaymentStateRefunded,
	}
}

func validateRefundEnvelope(raw []byte) error {
	var envelope apiEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("decode refund response envelope: %w", err)
	}
	var success bool
	if !isJSONValue(envelope.Success) || json.Unmarshal(envelope.Success, &success) != nil || !success {
		return errors.New("refund response did not explicitly report boolean success")
	}
	if strings.TrimSpace(string(envelope.Error)) != "null" {
		return errors.New("refund response error field must be null")
	}
	return nil
}

type refundOriginal struct {
	amount    *big.Int
	status    string
	hasUpsell bool
}

func lookupRefundAmount(raw []byte, id, resource string) (refundOriginal, error) {
	var envelope apiEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return refundOriginal{}, fmt.Errorf("decode refund lookup: %w", err)
	}
	if resource == "transparent" {
		var records []paymentResponseData
		if err := json.Unmarshal(envelope.Data, &records); err != nil {
			return refundOriginal{}, fmt.Errorf("decode transparent lookup: %w", err)
		}
		for _, record := range records {
			if record.ID == id {
				if record.Status == "" {
					return refundOriginal{}, errors.New("transparent lookup omitted status")
				}
				amount, err := responseAmount(record.Amount)
				return refundOriginal{amount: amount, status: record.Status}, err
			}
		}
		return refundOriginal{}, errors.New("transparent payment not found")
	}
	var record paymentResponseData
	if err := json.Unmarshal(envelope.Data, &record); err != nil {
		return refundOriginal{}, fmt.Errorf("decode checkout lookup: %w", err)
	}
	if record.ID != id {
		return refundOriginal{}, errors.New("checkout ID did not match lookup result")
	}
	if record.Status == "" {
		return refundOriginal{}, errors.New("checkout lookup omitted status")
	}
	parsed, err := responseAmount(record.PaidAmount)
	return refundOriginal{amount: parsed, status: record.Status, hasUpsell: strings.TrimSpace(record.UpSellProductID) != ""}, err
}

// Payout withdraws funds to the account owner's own Pix key.
func (c *Client) Payout(ctx context.Context, req providers.PayoutRequest) (providers.PayoutResult, error) {
	amount, err := moneyToCentavos(req.Amount, true)
	if err != nil {
		return providers.PayoutResult{}, asRequestError(err)
	}
	if amount.Cmp(big.NewInt(350)) < 0 {
		return providers.PayoutResult{}, asRequestError(errors.New("payout minimum is 350 centavos"))
	}
	if err := validateDestination(req.Destination); err != nil {
		return providers.PayoutResult{}, asRequestError(err)
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return providers.PayoutResult{}, asRequestError(errors.New("idempotency key is required"))
	}
	body := newOperationRequest(amount, req.IdempotencyKey, req.Description, req.Destination)
	response, err := c.do(ctx, http.MethodPost, "/v2/payouts/create", nil, body)
	if err != nil {
		return providers.PayoutResult{}, err
	}
	data, err := responseData(response)
	if err != nil {
		return providers.PayoutResult{}, err
	}
	return payoutResult(data, amount)
}

// Transfer sends funds to a third-party beneficiary Pix key.
func (c *Client) Transfer(ctx context.Context, req providers.TransferRequest) (providers.TransferResult, error) {
	amount, err := moneyToCentavos(req.Amount, true)
	if err != nil {
		return providers.TransferResult{}, asRequestError(err)
	}
	if amount.Cmp(big.NewInt(100)) < 0 {
		return providers.TransferResult{}, asRequestError(errors.New("transfer minimum is 100 centavos"))
	}
	if err := validateDestination(req.Destination); err != nil {
		return providers.TransferResult{}, asRequestError(err)
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return providers.TransferResult{}, asRequestError(errors.New("idempotency key is required"))
	}
	body := newOperationRequest(amount, req.IdempotencyKey, req.Description, req.Destination)
	response, err := c.do(ctx, http.MethodPost, "/v2/pix/send", nil, body)
	if err != nil {
		return providers.TransferResult{}, err
	}
	data, err := responseData(response)
	if err != nil {
		return providers.TransferResult{}, err
	}
	state, err := mapPaymentState(data.Status, "transfer")
	if err != nil {
		return providers.TransferResult{}, err
	}
	returnedAmount, err := responseAmount(data.Amount)
	if err != nil {
		return providers.TransferResult{}, err
	}
	if returnedAmount.Cmp(amount) != 0 {
		return providers.TransferResult{}, errors.New("provider response amount did not match requested amount")
	}
	if data.ID == "" {
		return providers.TransferResult{}, errors.New("provider response omitted transfer ID")
	}
	return providers.TransferResult{TransferID: providers.ExternalID(data.ID), Amount: moneyFromCentavos(returnedAmount), State: state}, nil
}

func payoutResult(data paymentResponseData, requested *big.Int) (providers.PayoutResult, error) {
	state, err := mapPaymentState(data.Status, "payout")
	if err != nil {
		return providers.PayoutResult{}, err
	}
	amount, err := responseAmount(data.Amount)
	if err != nil {
		return providers.PayoutResult{}, err
	}
	if amount.Cmp(requested) != 0 {
		return providers.PayoutResult{}, errors.New("provider response amount did not match requested amount")
	}
	if data.ID == "" {
		return providers.PayoutResult{}, errors.New("provider response omitted payout ID")
	}
	return providers.PayoutResult{PayoutID: providers.ExternalID(data.ID), Amount: moneyFromCentavos(amount), State: state}, nil
}

func newOperationRequest(amount *big.Int, externalID, description string, destination providers.Destination) operationRequest {
	var request operationRequest
	request.Amount = json.Number(amount.String())
	request.ExternalID = externalID
	request.Description = description
	request.Pix.Key = destination.Value
	request.Pix.Type = strings.ToUpper(strings.TrimSpace(destination.Type))
	return request
}

func validateDestination(destination providers.Destination) error {
	if !strings.EqualFold(strings.TrimSpace(destination.Network), "PIX") {
		return errors.New("destination network must be PIX")
	}
	if strings.TrimSpace(destination.Value) == "" || strings.TrimSpace(destination.Value) != destination.Value {
		return errors.New("Pix key value is required and must not have surrounding whitespace")
	}
	keyType := strings.ToUpper(strings.TrimSpace(destination.Type))
	switch keyType {
	case "CPF":
		if len(destination.Value) != 11 || !asciiDigits(destination.Value) {
			return errors.New("CPF Pix key must contain exactly 11 digits")
		}
	case "CNPJ":
		if len(destination.Value) != 14 || !asciiDigits(destination.Value) {
			return errors.New("CNPJ Pix key must contain exactly 14 digits")
		}
	case "EMAIL":
		if len(destination.Value) > 77 || destination.Value != strings.ToLower(destination.Value) {
			return errors.New("email Pix key must be lowercase and no longer than 77 characters")
		}
		address, err := mail.ParseAddress(destination.Value)
		if err != nil || address.Address != destination.Value {
			return errors.New("email Pix key is malformed")
		}
	case "PHONE":
		if !validBrazilianPhone(destination.Value) {
			return errors.New("phone Pix key must be a Brazilian phone number with area code, optionally prefixed with +55")
		}
	case "RANDOM":
		if !validUUID(destination.Value) {
			return errors.New("random Pix key must use UUID syntax")
		}
	case "BR_CODE":
		if !strings.HasPrefix(destination.Value, "000201") {
			return errors.New("BR_CODE Pix key must start with the documented 000201 prefix")
		}
	default:
		return fmt.Errorf("unsupported Pix key type %q", destination.Type)
	}
	return nil
}

func asciiDigits(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func validBrazilianPhone(value string) bool {
	number := value
	if strings.HasPrefix(value, "+55") {
		number = strings.TrimPrefix(value, "+55")
	}
	if (len(number) != 10 && len(number) != 11) || number[0] < '1' || number[0] > '9' || !asciiDigits(number) {
		return false
	}
	// An 8-digit subscriber number is a fixed line; a subscriber beginning with
	// 9 requires the 9th digit, as in the national mobile example.
	return len(number) != 10 || number[2] != '9'
}

func validUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	for i, r := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}
