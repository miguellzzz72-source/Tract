package reconciliation

// The Mercado Pago connector.
//
// It pulls GET /v1/payments/search, the payments that moved the account. Four
// properties of that API are why a field map cannot express it:
//
//   - A payment is not one movement. The gross amount, each fee the seller
//     absorbs and every refund are separate lines in a ledger, so the connector
//     emits #gross, #fee and #refund records instead of collapsing them into a
//     net amount.
//   - transaction_amount is a decimal in major units (sometimes a string,
//     sometimes a number), while fee_payer says whether the seller or the buyer
//     paid a fee. A buyer-paid financing fee never left the seller's balance and
//     must not be booked as a cost.
//   - Only settled statuses move money. Pending, in_process, authorized,
//     rejected, cancelled and in_mediation payments are skipped.
//   - Pagination is offset-based with a maximum offset of 10000, so a busy
//     window has to be split by date instead of walking past the limit.
//
// Everything is taken from Mercado Pago's published OpenAPI specification for
// GET /v1/payments/search and the payment resource.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	mercadoPagoHost         = "api.mercadopago.com"
	mercadoPagoDefaultBase  = "https://" + mercadoPagoHost
	mercadoPagoPaymentsPath = "/v1/payments/search"
	// mercadoPagoPageLimit is the maximum the API accepts.
	mercadoPagoPageLimit = 50
	// mercadoPagoMaxOffset is the API's offset ceiling. A window with more
	// payments than this is split by date.
	mercadoPagoMaxOffset = 10000
	// mercadoPagoMaxPages bounds one ingest across every split window.
	mercadoPagoMaxPages = 1000
	// mercadoPagoMaxSplitDepth bounds recursive window splitting.
	mercadoPagoMaxSplitDepth = 12
	// mercadoPagoPrecision is centavos.
	mercadoPagoPrecision = 100
	// mercadoPagoMaxPageBytes caps the response body read for one page, like
	// the Pagar.me connector: a misbehaving provider must not exhaust memory.
	mercadoPagoMaxPageBytes = 16 << 20
	// mercadoPagoRangeCreated and mercadoPagoRangeUpdated are the two windows
	// the search API can filter on. A refund changes date_last_updated, not
	// date_created, so a refund of an older payment only appears in the second.
	mercadoPagoRangeCreated = "date_created"
	mercadoPagoRangeUpdated = "date_last_updated"
)

type mercadoPagoSearch struct {
	Paging struct {
		Total providerScalar `json:"total"`
	} `json:"paging"`
	Results []mercadoPagoPayment `json:"results"`
}

type mercadoPagoPayment struct {
	ID                        providerScalar `json:"id"`
	Status                    string         `json:"status"`
	StatusDetail              string         `json:"status_detail"`
	ExternalReference         providerScalar `json:"external_reference"`
	TransactionAmount         providerScalar `json:"transaction_amount"`
	TransactionAmountRefunded providerScalar `json:"transaction_amount_refunded"`
	CurrencyID                string         `json:"currency_id"`
	DateCreated               string         `json:"date_created"`
	DateApproved              string         `json:"date_approved"`
	DateLastUpdated           string         `json:"date_last_updated"`
	Description               string         `json:"description"`
	PaymentMethodID           string         `json:"payment_method_id"`
	PaymentTypeID             string         `json:"payment_type_id"`
	FeeDetails                []struct {
		Type     string         `json:"type"`
		Amount   providerScalar `json:"amount"`
		FeePayer string         `json:"fee_payer"`
	} `json:"fee_details"`
	Refunds []struct {
		ID          providerScalar `json:"id"`
		Amount      providerScalar `json:"amount"`
		DateCreated string         `json:"date_created"`
		Status      string         `json:"status"`
	} `json:"refunds"`
}

// MercadoPagoPage is one parsed page and the pagination facts the fetcher needs.
type MercadoPagoPage struct {
	Records []*Record
	RowErrs []error
	// Total is paging.total, counting every payment in the window, including
	// those skipped for status.
	Total int
	// PageSize is the number of raw results, which is how far offset advances.
	PageSize int
}

// MercadoPagoPaymentsURL builds one page request for a window.
func MercadoPagoPaymentsURL(from, to time.Time, offset int) string {
	return MercadoPagoPaymentsURLAt(mercadoPagoDefaultBase, from, to, offset)
}

// MercadoPagoPaymentsURLAt builds one page request against a given endpoint.
// The endpoint is operator-owned (sandbox or stub), never reachable from a
// source. The window filters on date_created; the fetcher also queries
// date_last_updated to find refunds of older payments.
func MercadoPagoPaymentsURLAt(base string, from, to time.Time, offset int) string {
	return mercadoPagoPaymentsURLAtRange(base, from, to, offset, mercadoPagoRangeCreated)
}

func mercadoPagoPaymentsURLAtRange(base string, from, to time.Time, offset int, rangeField string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = mercadoPagoDefaultBase
	}
	q := url.Values{}
	q.Set("sort", rangeField)
	q.Set("criteria", "desc")
	q.Set("range", rangeField)
	q.Set("limit", strconv.Itoa(mercadoPagoPageLimit))
	q.Set("offset", strconv.Itoa(offset))
	if !from.IsZero() {
		q.Set("begin_date", from.UTC().Format("2006-01-02T15:04:05.000Z"))
	}
	if !to.IsZero() {
		q.Set("end_date", to.UTC().Format("2006-01-02T15:04:05.000Z"))
	}
	return base + mercadoPagoPaymentsPath + "?" + q.Encode()
}

// Settled statuses move money; the rest are still promises or already reversed
// before settling. An empty status is tolerated because some exports omit it,
// and a status we do not recognise is processed rather than dropped: the ledger
// comparison will surface it if it should not be there.
func mercadoPagoSettled(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "pending", "in_process", "authorized", "rejected",
		"cancelled", "canceled", "in_mediation":
		return false
	default:
		return true
	}
}

// mercadoPagoCurrencyPrecision maps the site's currency to its decimal
// precision. CLP is the only Mercado Pago currency without decimal places.
func mercadoPagoCurrencyPrecision(currency string) int {
	if strings.EqualFold(strings.TrimSpace(currency), "CLP") {
		return 1
	}
	return mercadoPagoPrecision
}

// ParseMercadoPagoPayments turns one search response into records.
//
// One payment produces a gross record, a fee record when the seller absorbs a
// non-zero fee, and one negative record per approved refund. If the refunds
// array is missing but transaction_amount_refunded is positive, the residual is
// emitted as a single #refund record so the reversal is not lost.
func ParseMercadoPagoPayments(body io.Reader, opts ParseOptions) (MercadoPagoPage, error) {
	var payload mercadoPagoSearch
	dec := json.NewDecoder(body)
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return MercadoPagoPage{}, fmt.Errorf("%w: %v", ErrNotANumber, err)
	}
	total, err := parseProviderScalarInt(payload.Paging.Total, "paging.total")
	if err != nil {
		return MercadoPagoPage{}, err
	}

	precision := opts.Precision
	if precision <= 0 {
		precision = mercadoPagoPrecision
	}

	page := MercadoPagoPage{Total: total, PageSize: len(payload.Results)}
	for _, payment := range payload.Results {
		paymentID := payment.ID.String()
		if paymentID == "" {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("payment without id"))
			continue
		}
		if !mercadoPagoSettled(payment.Status) {
			continue
		}

		occurredAt, err := mercadoPagoOccurredAt(payment)
		if err != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("payment %s: %w", paymentID, err))
			continue
		}

		currency := strings.ToUpper(strings.TrimSpace(payment.CurrencyID))
		if currency == "" {
			currency = strings.ToUpper(strings.TrimSpace(opts.Currency))
		}
		reference := payment.ExternalReference.String()
		if reference == "" {
			reference = paymentID
		}
		description := mercadoPagoDescription(payment)
		method := paymentMethod(payment.PaymentMethodID, payment.PaymentTypeID)
		// What came back of a payment that ended in a chargeback was taken, not refunded.
		returned := MovementRefund
		if strings.EqualFold(strings.TrimSpace(payment.Status), "charged_back") {
			returned = MovementDispute
		}

		gross, err := mercadoPagoAmount(payment.TransactionAmount.String(), precision)
		if err != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("payment %s amount: %w", paymentID, err))
		} else {
			page.Records = append(page.Records, &Record{
				IngestID:    opts.IngestID,
				SourceID:    opts.SourceID,
				ExternalID:  paymentID + "#gross",
				Reference:   reference,
				Amount:      gross,
				Precision:   precision,
				Currency:    currency,
				Description: description,
				OccurredAt:  occurredAt.UTC(),
				PaymentID:   paymentID,
				Movement:    MovementPayment,
				Method:      method,
			})
		}

		// Fees absorbed by the buyer (fee_payer "payer") do not reduce the
		// seller's balance, so only collector fees are booked. The sum is
		// negated: a fee is money leaving the account.
		feeTotal := new(big.Int)
		feeOK := true
		hasFee := false
		for i, fee := range payment.FeeDetails {
			if strings.EqualFold(strings.TrimSpace(fee.FeePayer), "payer") {
				continue
			}
			value, ferr := mercadoPagoAmount(fee.Amount.String(), precision)
			if ferr != nil {
				page.RowErrs = append(page.RowErrs, fmt.Errorf("payment %s fee %d: %w", paymentID, i, ferr))
				feeOK = false
				continue
			}
			feeTotal.Add(feeTotal, value)
			hasFee = true
		}
		if feeOK && hasFee && feeTotal.Sign() != 0 {
			page.Records = append(page.Records, &Record{
				IngestID:    opts.IngestID,
				SourceID:    opts.SourceID,
				ExternalID:  paymentID + "#fee",
				Reference:   reference,
				Amount:      new(big.Int).Neg(feeTotal),
				Precision:   precision,
				Currency:    currency,
				Description: description + " · fee",
				OccurredAt:  occurredAt.UTC(),
				PaymentID:   paymentID,
				Movement:    MovementFee,
				Method:      method,
			})
		}

		// Refunds are negative movements. Per-refund records keep each one
		// matchable against its own ledger entry; the residual from
		// transaction_amount_refunded covers payloads that omit the array.
		refundedTotal := new(big.Int)
		emittedRefunds := new(big.Int)
		for i, refund := range payment.Refunds {
			status := strings.ToLower(strings.TrimSpace(refund.Status))
			switch status {
			case "", "approved":
			case "rejected", "in_process", "authorized", "cancelled", "canceled":
				// "authorized" is a refund that exists but was not captured yet:
				// no money left the account, so there is nothing to book.
				continue
			default:
				page.RowErrs = append(page.RowErrs,
					fmt.Errorf("payment %s refund %d: unknown status %q", paymentID, i, refund.Status))
				continue
			}

			value, rerr := mercadoPagoAmount(refund.Amount.String(), precision)
			if rerr != nil {
				page.RowErrs = append(page.RowErrs, fmt.Errorf("payment %s refund %d: %w", paymentID, i, rerr))
				continue
			}
			magnitude := new(big.Int).Abs(value)

			refundedAt := occurredAt
			if strings.TrimSpace(refund.DateCreated) != "" {
				parsed, derr := ParseTime(refund.DateCreated)
				if derr != nil {
					page.RowErrs = append(page.RowErrs,
						fmt.Errorf("payment %s refund %d date: %w", paymentID, i, derr))
					continue
				}
				refundedAt = parsed
			}

			externalID := fmt.Sprintf("%s#refund_%d", paymentID, i)
			if refundID := refund.ID.String(); refundID != "" {
				externalID = fmt.Sprintf("%s#refund_%s", paymentID, refundID)
			}
			page.Records = append(page.Records, &Record{
				IngestID:    opts.IngestID,
				SourceID:    opts.SourceID,
				ExternalID:  externalID,
				Reference:   reference,
				Amount:      new(big.Int).Neg(new(big.Int).Set(magnitude)),
				Precision:   precision,
				Currency:    currency,
				Description: description + " · refund",
				OccurredAt:  refundedAt.UTC(),
				PaymentID:   paymentID,
				Movement:    returned,
				Method:      method,
			})
			emittedRefunds.Add(emittedRefunds, magnitude)
		}

		if raw := payment.TransactionAmountRefunded.String(); raw != "" {
			value, rerr := mercadoPagoAmount(raw, precision)
			if rerr != nil {
				page.RowErrs = append(page.RowErrs, fmt.Errorf("payment %s refunded amount: %w", paymentID, rerr))
			} else {
				refundedTotal.Abs(value)
				residual := new(big.Int).Sub(refundedTotal, emittedRefunds)
				if residual.Sign() > 0 {
					// The refunds array omitted the individual dates; the payment's
					// last update is the closest honest date for the reversal.
					residualAt := occurredAt
					if raw := strings.TrimSpace(payment.DateLastUpdated); raw != "" {
						if parsed, derr := ParseTime(raw); derr == nil {
							residualAt = parsed
						}
					}
					page.Records = append(page.Records, &Record{
						IngestID:    opts.IngestID,
						SourceID:    opts.SourceID,
						ExternalID:  paymentID + "#refund",
						Reference:   reference,
						Amount:      new(big.Int).Neg(residual),
						Precision:   precision,
						Currency:    currency,
						Description: description + " · refund",
						OccurredAt:  residualAt.UTC(),
						PaymentID:   paymentID,
						Movement:    returned,
						Method:      method,
					})
				}
			}
		}
	}

	return page, nil
}

// mercadoPagoAmount reads a decimal string in major units and scales it to the
// source precision without rounding.
func mercadoPagoAmount(raw string, precision int) (*big.Int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrEmptyValue
	}
	return ParseAmount(raw, precision, FormatPlain)
}

// mercadoPagoOccurredAt prefers the creation date and falls back to approval or
// last update when an export omits it.
func mercadoPagoOccurredAt(payment mercadoPagoPayment) (time.Time, error) {
	for _, raw := range []string{payment.DateCreated, payment.DateApproved, payment.DateLastUpdated} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		return ParseTime(raw)
	}
	return time.Time{}, fmt.Errorf("%w: date is empty", ErrEmptyValue)
}

func mercadoPagoDescription(payment mercadoPagoPayment) string {
	parts := make([]string, 0, 3)
	seen := map[string]bool{}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] {
			return
		}
		seen[strings.ToLower(value)] = true
		parts = append(parts, value)
	}
	add(payment.Description)
	add(payment.PaymentTypeID)
	add(payment.PaymentMethodID)
	if len(parts) == 0 {
		return "Mercado Pago"
	}
	return strings.Join(parts, " · ")
}

// fetchMercadoPago walks every settled payment in the window, splitting the
// window recursively when the API reports more than its offset ceiling holds.
func (p *HTTPProvider) fetchMercadoPago(ctx context.Context, src *Source, from, to time.Time) ([]*Record, []error, error) {
	base, err := providerBaseURL("mercadopago", p.MercadoPagoBaseURL, mercadoPagoDefaultBase)
	if err != nil {
		return nil, nil, err
	}
	f := &mercadoPagoFetcher{
		client: p.providerClient(src),
		src:    src,
		base:   base,
		opts: ParseOptions{
			SourceID:  src.ID,
			Currency:  src.Currency,
			Precision: src.Precision,
		},
		seen: map[string]bool{},
	}
	// First the payments created in the window, then the payments updated in the
	// window. A refund or chargeback changes date_last_updated, not
	// date_created, so a refund of an older payment only appears in the second
	// pass. Overlapping payments are deduplicated by ExternalID in appendPage.
	if err := f.fetchWindow(ctx, from, to, 0, mercadoPagoRangeCreated); err != nil {
		return nil, nil, err
	}
	if err := f.fetchWindow(ctx, from, to, 0, mercadoPagoRangeUpdated); err != nil {
		return nil, nil, err
	}
	return f.records, f.rowErrs, nil
}

type mercadoPagoFetcher struct {
	client  *http.Client
	src     *Source
	base    string
	opts    ParseOptions
	pages   int
	seen    map[string]bool
	records []*Record
	rowErrs []error
}

func (f *mercadoPagoFetcher) fetchWindow(ctx context.Context, from, to time.Time, depth int, rangeField string) error {
	offset := 0
	for {
		if f.pages >= mercadoPagoMaxPages {
			return fmt.Errorf("%w: mercado pago statement did not finish after %d pages",
				ErrTooManyRecords, mercadoPagoMaxPages)
		}
		page, err := f.fetchPage(ctx, from, to, offset, rangeField)
		if err != nil {
			return err
		}
		f.pages++

		// A window with more payments than the offset ceiling can address is
		// split in half. The page that revealed the total is discarded and both
		// halves are fetched in full; boundary duplicates are removed by
		// ExternalID afterwards.
		if offset == 0 && page.Total > mercadoPagoMaxOffset {
			if depth >= mercadoPagoMaxSplitDepth || from.IsZero() || to.IsZero() || !to.After(from) {
				return fmt.Errorf("%w: mercado pago window holds %d payments and cannot be split further",
					ErrTooManyRecords, page.Total)
			}
			mid := from.Add(to.Sub(from) / 2)
			if !mid.After(from) || !mid.Before(to) {
				return fmt.Errorf("%w: mercado pago window holds %d payments and cannot be split further",
					ErrTooManyRecords, page.Total)
			}
			if err := f.fetchWindow(ctx, from, mid, depth+1, rangeField); err != nil {
				return err
			}
			return f.fetchWindow(ctx, mid, to, depth+1, rangeField)
		}

		f.appendPage(page)

		if page.PageSize == 0 {
			return nil
		}
		offset += page.PageSize
		if page.Total > 0 {
			if offset >= page.Total {
				return nil
			}
			if offset > mercadoPagoMaxOffset {
				return fmt.Errorf("%w: mercado pago offset limit %d reached",
					ErrTooManyRecords, mercadoPagoMaxOffset)
			}
		} else if page.PageSize < mercadoPagoPageLimit {
			return nil
		} else if offset > mercadoPagoMaxOffset {
			return fmt.Errorf("%w: mercado pago offset limit %d reached",
				ErrTooManyRecords, mercadoPagoMaxOffset)
		}
	}
}

func (f *mercadoPagoFetcher) fetchPage(ctx context.Context, from, to time.Time, offset int, rangeField string) (MercadoPagoPage, error) {
	target := mercadoPagoPaymentsURLAtRange(f.base, from, to, offset, rangeField)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return MercadoPagoPage{}, fmt.Errorf("build request: %w", err)
	}
	applyProviderHeaders(req, f.src)

	resp, err := f.client.Do(req)
	if err != nil {
		return MercadoPagoPage{}, fmt.Errorf("%w: fetch %s: %w", ErrProviderUnreachable, mercadoPagoHost, err)
	}
	if err := checkProviderStatus(resp); err != nil {
		return MercadoPagoPage{}, err
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, mercadoPagoMaxPageBytes+1))
	_ = resp.Body.Close()
	if readErr != nil {
		return MercadoPagoPage{}, fmt.Errorf("read %s response: %w", mercadoPagoHost, readErr)
	}
	if len(data) > mercadoPagoMaxPageBytes {
		return MercadoPagoPage{}, fmt.Errorf("%w: mercado pago page exceeds %d bytes",
			ErrTooManyRecords, mercadoPagoMaxPageBytes)
	}
	page, perr := ParseMercadoPagoPayments(bytes.NewReader(data), f.opts)
	if perr != nil {
		return MercadoPagoPage{}, perr
	}
	return page, nil
}

func (f *mercadoPagoFetcher) appendPage(page MercadoPagoPage) {
	f.rowErrs = append(f.rowErrs, page.RowErrs...)
	for _, rec := range page.Records {
		if rec == nil || f.seen[rec.ExternalID] {
			continue
		}
		f.seen[rec.ExternalID] = true
		f.records = append(f.records, rec)
	}
}
