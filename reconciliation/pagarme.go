package reconciliation

// The Pagar.me connector.
//
// Pagar.me retired GET /core/v5/balance/operations. The replacement is not one
// endpoint but the entities that used to feed it:
//
//   - GET /core/v5/payables?status=paid lists settled receivables (credits,
//     refunds, chargebacks, reversals and agenda adjustments). Each payable
//     carries a signed amount in centavos and up to three fees (fee,
//     anticipation_fee, fraud_coverage_fee); the connector emits #gross and a
//     negated #fee record with their sum so the ledger's separate entries can
//     match each movement.
//   - GET /core/v5/transfers?status=transferred lists bank withdrawals. The
//     transfer object carries a positive amount and fee; both are emitted
//     negated because the money leaves the Pagar.me account.
//
// Paid payables already represent the settlement of each receivable (including
// the settlement_id link), so /settlements is not emitted as another line: a
// settlement batch sums the same payables and adding both would double-count
// the balance. fee_collection was discontinued and its adjustments now arrive
// as payable rows with originator_model financial_adjustment / cross_balance.
//
// Pagination differs per endpoint: payables uses the forward_cursor returned
// in paging.forward_cursor; transfers uses the x-cursor-nextpage response
// header and the cursor query parameter. Window filters are calendar dates in
// UTC for payables, with the same [from, to) bounds applied to the record date;
// transfers are filtered by the same bounds client-side because the endpoint's
// date filter is a single day. Authentication is HTTP Basic with the secret
// key as username and an empty password.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	pagarMeHost          = "api.pagar.me"
	pagarMeDefaultBase   = "https://" + pagarMeHost
	pagarMePayablesPath  = "/core/v5/payables"
	pagarMeTransfersPath = "/core/v5/transfers"
	// pagarMePageSize is the maximum both list endpoints accept.
	pagarMePageSize = 1000
	// pagarMeMaxPages bounds one ingest across both endpoints; a connector
	// that loops forever on a broken provider is worse than one that stops and
	// says so.
	pagarMeMaxPages = 200
	// pagarMePrecision is centavos.
	pagarMePrecision = 100
	// pagarMeMaxPageBytes caps the response body read for one page.
	pagarMeMaxPageBytes = 16 << 20
)

type pagarMePayable struct {
	ID                providerScalar `json:"id"`
	Status            string         `json:"status"`
	Amount            providerScalar `json:"amount"`
	Fee               providerScalar `json:"fee"`
	AnticipationFee   providerScalar `json:"anticipation_fee"`
	FraudCoverageFee  providerScalar `json:"fraud_coverage_fee"`
	Type              string         `json:"type"`
	PaymentMethod     string         `json:"payment_method"`
	OriginatorModel   string         `json:"originator_model"`
	OriginatorModelID providerScalar `json:"originator_model_id"`
	ChargeID          providerScalar `json:"charge_id"`
	TransactionID     providerScalar `json:"transaction_id"`
	PaymentDate       string         `json:"payment_date"`
	AccrualAt         string         `json:"accrual_at"`
	CreatedAt         string         `json:"created_at"`
	DateCreated       string         `json:"date_created"`
	SettlementID      providerScalar `json:"settlement_id"`
	Installment       providerScalar `json:"installment"`
}

// PagarMePage is one parsed page and the cursor for the next request.
type PagarMePage struct {
	Records []*Record
	RowErrs []error
	// PageSize is the number of raw items in the response.
	PageSize int
	// Cursor is the next-page token: paging.forward_cursor for payables and,
	// for transfers, paging.forward_cursor when present (the header token is
	// read by the fetcher).
	Cursor string
}

// PagarMePayablesURL builds one payables page request for a window.
func PagarMePayablesURL(status string, from, to time.Time, cursor string) string {
	return PagarMePayablesURLAt(pagarMeDefaultBase, status, from, to, cursor)
}

// PagarMePayablesURLAt builds one payables page request against an endpoint.
// The endpoint is operator-owned (sandbox or stub), never reachable from a
// source.
func PagarMePayablesURLAt(base, status string, from, to time.Time, cursor string) string {
	base = pagarMeBase(base)
	q := url.Values{}
	q.Set("size", strconv.Itoa(pagarMePageSize))
	if status = strings.ToLower(strings.TrimSpace(status)); status != "" {
		q.Set("status", status)
	}
	if since, until, ok := pagarMePaymentDateRange(from, to); ok {
		if since != "" {
			q.Set("payment_date_since", since)
		}
		if until != "" {
			q.Set("payment_date_until", until)
		}
	}
	if cursor = strings.TrimSpace(cursor); cursor != "" {
		q.Set("forward_cursor", cursor)
	}
	return base + pagarMePayablesPath + "?" + q.Encode()
}

func pagarMeBase(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = pagarMeDefaultBase
	}
	return base
}

// pagarMePaymentDateRange turns the [from, to) window into the inclusive
// calendar dates the payables endpoint expects. The upper date is the last day
// touched by the half-open window, so a one-day window sends the same date on
// both ends instead of fetching an extra day.
func pagarMePaymentDateRange(from, to time.Time) (since, until string, ok bool) {
	if from.IsZero() && to.IsZero() {
		return "", "", false
	}
	if !from.IsZero() {
		since = from.UTC().Format("2006-01-02")
	}
	if !to.IsZero() {
		end := to
		if !from.IsZero() && to.After(from) {
			end = to.Add(-time.Second)
		}
		until = end.UTC().Format("2006-01-02")
	}
	return since, until, true
}

// ParsePagarMePayables turns one payables page into records. A paid paycheck
// emits #gross and, when any fee is non-zero, #fee (negated). Envelopes with
// data/paging and older bare arrays are both accepted.
func ParsePagarMePayables(body io.Reader, opts ParseOptions) (PagarMePage, error) {
	payables, cursor, err := decodePagarMePayables(body)
	if err != nil {
		return PagarMePage{}, err
	}
	precision, currency := pagarMeParseDefaults(opts)
	page := PagarMePage{PageSize: len(payables), Cursor: cursor}

	for _, p := range payables {
		id := p.ID.String()
		if id == "" {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("payable without id"))
			continue
		}
		if pagarMeUnsettledPayable(p.Status) {
			continue
		}
		occurredAt, derr := pagarMePayableOccurredAt(p)
		if derr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("payable %s: %w", id, derr))
			continue
		}
		amount, aerr := providerIntegerMinorAmount(p.Amount.String(), pagarMePrecision, precision)
		if aerr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("payable %s amount: %w", id, aerr))
			continue
		}
		reference := pagarMePayableReference(p, id)
		description := pagarMePayableDescription(p)
		externalID := "payable:" + id
		movement := pagarMeMovement(p.Type, p.OriginatorModel)
		paymentID := pagarMePaymentID(p, movement, id)
		method := PaymentMethod(p.PaymentMethod)

		page.Records = append(page.Records, &Record{
			IngestID:    opts.IngestID,
			SourceID:    opts.SourceID,
			ExternalID:  externalID + "#gross",
			Reference:   reference,
			Amount:      amount,
			Precision:   precision,
			Currency:    currency,
			Description: description,
			OccurredAt:  occurredAt.UTC(),
			PaymentID:   paymentID,
			Movement:    movement,
			Method:      method,
		})

		fees, ferr := pagarMePayableFees(p, precision)
		if ferr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("payable %s fee: %w", id, ferr))
			continue
		}
		if fees.Sign() == 0 {
			continue
		}
		// Fees are costs; negate the sum so the ledger sees money leaving. A
		// provider-sent negative fee becomes a credit by the same rule.
		page.Records = append(page.Records, &Record{
			IngestID:    opts.IngestID,
			SourceID:    opts.SourceID,
			ExternalID:  externalID + "#fee",
			Reference:   reference,
			Amount:      new(big.Int).Neg(fees),
			Precision:   precision,
			Currency:    currency,
			Description: description + " · fee",
			OccurredAt:  occurredAt.UTC(),
			PaymentID:   paymentID,
			Movement:    MovementFee,
			Method:      method,
		})
	}
	return page, nil
}

func pagarMeParseDefaults(opts ParseOptions) (precision int, currency string) {
	precision = opts.Precision
	if precision <= 0 {
		precision = pagarMePrecision
	}
	currency = strings.ToUpper(strings.TrimSpace(opts.Currency))
	if currency == "" {
		currency = "BRL"
	}
	return precision, currency
}

func pagarMeUnsettledPayable(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "waiting_funds", "prepaid":
		return true
	}
	return false
}

func pagarMePayableFees(p pagarMePayable, precision int) (*big.Int, error) {
	total := new(big.Int)
	fields := []struct {
		name string
		raw  providerScalar
	}{
		{"fee", p.Fee},
		{"anticipation_fee", p.AnticipationFee},
		{"fraud_coverage_fee", p.FraudCoverageFee},
	}
	for _, field := range fields {
		raw := field.raw.String()
		if raw == "" {
			continue
		}
		value, err := providerIntegerMinorAmount(raw, pagarMePrecision, precision)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field.name, err)
		}
		total.Add(total, value)
	}
	return total, nil
}

func pagarMePayableReference(p pagarMePayable, id string) string {
	for _, candidate := range []string{
		p.OriginatorModelID.String(),
		p.ChargeID.String(),
		p.TransactionID.String(),
	} {
		if candidate != "" {
			return candidate
		}
	}
	return id
}

// pagarMePaymentID is the charge behind a payable. Charges from before July 2023 do not
// name it; then a sale stands on its own, and a refund cannot be tied to its sale.
func pagarMePaymentID(p pagarMePayable, movement, id string) string {
	for _, candidate := range []string{p.ChargeID.String(), p.TransactionID.String()} {
		if candidate != "" {
			return candidate
		}
	}
	if movement == MovementPayment {
		return id
	}
	return ""
}

func pagarMePayableOccurredAt(p pagarMePayable) (time.Time, error) {
	for _, raw := range []string{p.PaymentDate, p.AccrualAt, p.CreatedAt, p.DateCreated} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		return ParseTime(raw)
	}
	return time.Time{}, fmt.Errorf("%w: date is empty", ErrEmptyValue)
}

func pagarMePayableDescription(p pagarMePayable) string {
	return pagarMeDescription("payable", p.Type, p.PaymentMethod, p.OriginatorModel)
}

func pagarMeDescription(parts ...string) string {
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, value := range parts {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] {
			continue
		}
		seen[strings.ToLower(value)] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return "Pagar.me"
	}
	return strings.Join(out, " · ")
}

func decodePagarMePayables(body io.Reader) ([]pagarMePayable, string, error) {
	trimmed, err := readPagarMeBody(body)
	if err != nil {
		return nil, "", err
	}
	if trimmed[0] == '[' {
		var payables []pagarMePayable
		if err := json.Unmarshal(trimmed, &payables); err != nil {
			return nil, "", fmt.Errorf("%w: %v", ErrNotANumber, err)
		}
		return payables, "", nil
	}
	var envelope struct {
		Data   []pagarMePayable `json:"data"`
		Paging struct {
			ForwardCursor providerScalar `json:"forward_cursor"`
		} `json:"paging"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrNotANumber, err)
	}
	return envelope.Data, envelope.Paging.ForwardCursor.String(), nil
}

func readPagarMeBody(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, pagarMeMaxPageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if len(data) > pagarMeMaxPageBytes {
		return nil, fmt.Errorf("%w: pagar.me page exceeds %d bytes",
			ErrTooManyRecords, pagarMeMaxPageBytes)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%w: empty pagar.me response", ErrNotANumber)
	}
	return trimmed, nil
}
