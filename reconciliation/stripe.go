package reconciliation

// The Stripe connector.
//
// It pulls GET /v1/balance_transactions, the movements that changed the Stripe
// balance. Three properties of that API are why a field map cannot express it:
//
//   - amount is already signed and in the currency's smallest unit. Unlike
//     AbacatePay there is no separate direction field, so the connector must
//     preserve the sign instead of inferring one.
//   - fee is a separate positive number and net = amount - fee. The ledger books
//     the gross and the processor fee as separate entries, so the connector emits
//     two records (#gross and #fee) instead of collapsing them into net.
//   - a Stripe account can hold several currencies; the source filters by its own
//     currency or the precision conversion would mix units.
//
// Everything is taken from Stripe's published documentation for
// GET /v1/balance_transactions.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	stripeHost        = "api.stripe.com"
	stripeDefaultBase = "https://" + stripeHost
	stripeBalancePath = "/v1/balance_transactions"
	// stripePageLimit is the maximum the API accepts.
	stripePageLimit = 100
	// stripeMaxPages bounds one ingest; a connector that loops on a broken cursor
	// is worse than one that stops and says so.
	stripeMaxPages = 200
)

// stripeZeroDecimal / stripeThreeDecimal mirror Stripe's currency exponent
// rules. The connector needs them to interpret amount/fee, which are already in
// the smallest unit of the transaction's currency.
var stripeZeroDecimal = map[string]bool{
	"BIF": true, "CLP": true, "DJF": true, "GNF": true, "JPY": true,
	"KMF": true, "KRW": true, "MGA": true, "PYG": true, "RWF": true,
	"UGX": true, "VND": true, "VUV": true, "XAF": true, "XOF": true, "XPF": true,
}

var stripeThreeDecimal = map[string]bool{
	"BHD": true, "JOD": true, "KWD": true, "OMR": true, "TND": true,
}

func stripeCurrencyPrecision(currency string) int {
	upper := strings.ToUpper(strings.TrimSpace(currency))
	if stripeZeroDecimal[upper] {
		return 1
	}
	if stripeThreeDecimal[upper] {
		return 1000
	}
	return 100
}

// StripeBalanceURL builds one page request for a window.
func StripeBalanceURL(currency string, from, to time.Time, cursor string) string {
	return StripeBalanceURLAt(stripeDefaultBase, currency, from, to, cursor)
}

// StripeBalanceURLAt builds one page request against a given endpoint.
//
// The endpoint is operator-owned (sandbox or stub), never reachable from a
// source; only the operator configures it at start-up.
func StripeBalanceURLAt(base, currency string, from, to time.Time, cursor string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = stripeDefaultBase
	}
	q := url.Values{}
	q.Set("limit", fmt.Sprint(stripePageLimit))
	if c := strings.ToLower(strings.TrimSpace(currency)); c != "" {
		q.Set("currency", c)
	}
	if !from.IsZero() {
		q.Set("created[gte]", fmt.Sprint(from.Unix()))
	}
	if !to.IsZero() {
		q.Set("created[lt]", fmt.Sprint(to.Unix()))
	}
	if cursor != "" {
		q.Set("starting_after", cursor)
	}
	return base + stripeBalancePath + "?" + q.Encode()
}

type stripeBalanceList struct {
	Data    []stripeBalanceTransaction `json:"data"`
	HasMore bool                       `json:"has_more"`
}

type stripeBalanceTransaction struct {
	ID          string          `json:"id"`
	Amount      json.Number     `json:"amount"`
	Fee         json.Number     `json:"fee"`
	Currency    string          `json:"currency"`
	Created     json.Number     `json:"created"`
	Type        string          `json:"type"`
	Source      json.RawMessage `json:"source"`
	Description string          `json:"description"`
}

// ParseStripeBalanceTransactions turns one balance-transactions page into records.
//
// One record for the gross amount and, when the fee is not zero, a second record
// for the negated fee. record.Reference is corroborative only: for payments the
// balance transaction's source is the charge (ch_...), not the PaymentIntent, so
// the matcher still decides by amount, date and currency.
func ParseStripeBalanceTransactions(body io.Reader, opts ParseOptions) ([]*Record, []error, string, error) {
	dec := json.NewDecoder(body)
	dec.UseNumber()
	var payload stripeBalanceList
	if err := dec.Decode(&payload); err != nil {
		return nil, nil, "", fmt.Errorf("%w: %v", ErrNotANumber, err)
	}

	precision := opts.Precision
	if precision <= 0 {
		precision = 100
	}

	var (
		records []*Record
		rowErrs []error
	)
	for _, txn := range payload.Data {
		created, err := stripeUnixSeconds(txn.Created)
		if err != nil {
			rowErrs = append(rowErrs, fmt.Errorf("transaction %s: unparseable created %q", txn.ID, txn.Created.String()))
			continue
		}
		occurredAt := time.Unix(created, 0).UTC()

		currency := strings.ToUpper(strings.TrimSpace(txn.Currency))
		if currency == "" {
			currency = strings.ToUpper(strings.TrimSpace(opts.Currency))
		}
		providerPrecision := stripeCurrencyPrecision(currency)

		source := stripeSourceOf(txn.Source)
		movement := stripeMovement(txn.Type, source.Object)
		paymentID, method := source.payment(movement)
		reference := source.ID
		if reference == "" {
			reference = txn.ID
		}
		description := stripeDescription(txn)

		amount, err := stripeSignedAmount(txn.Amount, providerPrecision, precision)
		if err != nil {
			rowErrs = append(rowErrs, fmt.Errorf("transaction %s amount: %w", txn.ID, err))
		} else {
			records = append(records, &Record{
				IngestID:    opts.IngestID,
				SourceID:    opts.SourceID,
				ExternalID:  txn.ID + "#gross",
				Reference:   reference,
				Amount:      amount,
				Precision:   precision,
				Currency:    currency,
				Description: description,
				OccurredAt:  occurredAt,
				PaymentID:   paymentID,
				Movement:    movement,
				Method:      method,
			})
		}

		fee, err := stripeSignedAmount(txn.Fee, providerPrecision, precision)
		if err != nil {
			rowErrs = append(rowErrs, fmt.Errorf("transaction %s fee: %w", txn.ID, err))
		} else if fee.Sign() != 0 {
			// A negative fee (fee reversal) becomes a credit, so the sign is flipped
			// rather than refused.
			records = append(records, &Record{
				IngestID:    opts.IngestID,
				SourceID:    opts.SourceID,
				ExternalID:  txn.ID + "#fee",
				Reference:   reference,
				Amount:      new(big.Int).Neg(fee),
				Precision:   precision,
				Currency:    currency,
				Description: description + " · fee",
				OccurredAt:  occurredAt,
				PaymentID:   paymentID,
				Movement:    MovementFee,
				Method:      method,
			})
		}
	}

	next := ""
	if payload.HasMore && len(payload.Data) > 0 {
		next = payload.Data[len(payload.Data)-1].ID
	}
	return records, rowErrs, next, nil
}

// stripeSignedAmount keeps the provider's sign and rescales exact minor units.
func stripeSignedAmount(raw json.Number, providerPrecision, precision int) (*big.Int, error) {
	text := strings.TrimSpace(raw.String())
	if text == "" {
		return nil, ErrEmptyValue
	}
	value, ok := new(big.Int).SetString(text, 10)
	if !ok {
		return nil, fmt.Errorf("%w: %q is not an integer minor-unit amount", ErrNotANumber, text)
	}
	normalized, ok := NormalizeMinor(value, providerPrecision, precision)
	if !ok {
		return nil, fmt.Errorf("%w: %q at precision %d cannot be expressed at precision %d",
			ErrAmountPrecision, text, providerPrecision, precision)
	}
	if new(big.Int).Abs(normalized).Cmp(MaxMinorAmount) > 0 {
		return nil, fmt.Errorf("%w: %q", ErrAmountRange, text)
	}
	return normalized, nil
}

func stripeUnixSeconds(raw json.Number) (int64, error) {
	text := strings.TrimSpace(raw.String())
	if text == "" {
		return 0, ErrEmptyValue
	}
	value, ok := new(big.Int).SetString(text, 10)
	if !ok || !value.IsInt64() {
		return 0, fmt.Errorf("%w: %q is not a unix timestamp", ErrNotANumber, text)
	}
	return value.Int64(), nil
}

// stripeSource is what a balance transaction is about: only its identifier, or the whole
// object when the request asked for it.
type stripeSource struct {
	ID     string         `json:"id"`
	Object string         `json:"object"`
	Charge providerScalar `json:"charge"`
	Method struct {
		Type string `json:"type"`
	} `json:"payment_method_details"`
}

func stripeSourceOf(raw json.RawMessage) stripeSource {
	var source stripeSource
	if id := stripeString(raw); id != "" {
		return stripeSource{ID: id}
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return stripeSource{}
	}
	return source
}

// payment is the charge behind a movement. A refund and a dispute name it only when
// their object came along; without it they stay out of the payment instead of making one.
func (s stripeSource) payment(movement string) (id, method string) {
	switch movement {
	case MovementPayment:
		return s.ID, PaymentMethod(s.Method.Type)
	case MovementRefund, MovementDispute:
		return s.Charge.String(), ""
	}
	return "", ""
}

func stripeString(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) == nil {
		return strings.TrimSpace(value)
	}
	return ""
}

func stripeDescription(txn stripeBalanceTransaction) string {
	parts := make([]string, 0, 2)
	if value := strings.TrimSpace(txn.Type); value != "" {
		parts = append(parts, value)
	}
	if value := strings.TrimSpace(txn.Description); value != "" {
		parts = append(parts, value)
	}
	if len(parts) == 0 {
		return "Stripe"
	}
	return strings.Join(parts, " · ")
}

// fetchStripe walks the balance-transaction pages for a window.
func (p *HTTPProvider) fetchStripe(ctx context.Context, src *Source, from, to time.Time) ([]*Record, []error, error) {
	base := strings.TrimSpace(p.StripeBaseURL)
	if base == "" {
		base = stripeDefaultBase
	}
	// The request carries a Stripe secret key; an http:// endpoint would put it on
	// the wire in cleartext.
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme != "https" {
		return nil, nil, fmt.Errorf("stripe base URL must use HTTPS")
	}

	client := p.Client
	if client == nil {
		timeout := time.Duration(src.Config.TimeoutSec) * time.Second
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		client = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return fmt.Errorf("%w: the provider redirected the statement request", ErrProviderUnreachable)
			},
		}
	}

	opts := ParseOptions{
		SourceID:  src.ID,
		Currency:  src.Currency,
		Precision: src.Precision,
	}

	var (
		all     []*Record
		rowErrs []error
		cursor  string
		// The charge behind each refund and dispute, and how it was paid.
		detailed = true
	)
	for page := 0; page < stripeMaxPages; page++ {
		target := StripeBalanceURLAt(base, src.Currency, from, to, cursor)
		if detailed {
			target += "&" + url.Values{"expand[]": {"data.source"}}.Encode()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		for k, v := range src.Config.Headers {
			req.Header.Set(k, v)
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: fetch %s: %w", ErrProviderUnreachable, stripeHost, err)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			_, _ = io.CopyN(io.Discard, resp.Body, 4096)
			_ = resp.Body.Close()
			if detailed && resp.StatusCode == http.StatusForbidden {
				// A restricted key may read the balance and not the charges.
				detailed = false
				page--
				continue
			}
			return nil, nil, fmt.Errorf("%w (status %d)", ErrProviderRejected, resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.CopyN(io.Discard, resp.Body, 4096)
			_ = resp.Body.Close()
			return nil, nil, fmt.Errorf("%w: unexpected status %d", ErrProviderUnreachable, resp.StatusCode)
		}

		data, rerr := readProviderBody(stripeHost, resp.Body)
		_ = resp.Body.Close()
		if rerr != nil {
			return nil, nil, rerr
		}
		records, errs, next, perr := ParseStripeBalanceTransactions(bytes.NewReader(data), opts)
		if perr != nil {
			return nil, nil, perr
		}

		all = append(all, records...)
		rowErrs = append(rowErrs, errs...)

		if next == "" || next == cursor {
			return all, rowErrs, nil
		}
		cursor = next
	}

	return nil, nil, fmt.Errorf("%w: stripe statement did not finish after %d pages",
		ErrTooManyRecords, stripeMaxPages)
}
