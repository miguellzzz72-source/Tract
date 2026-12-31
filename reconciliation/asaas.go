package reconciliation

// The Asaas connector.
//
// Asaas publishes GET /v3/financialTransactions as the account statement: each
// item is one financial entry, and one operation such as receiving a payment
// produces separate entries for the gross amount and its fee. That maps directly
// to one Record per item, which is what the ledger books and what the matcher
// expects; collapsing them into a net figure would hide the fee entry the
// ledger has to reconcile.
//
// Three properties of the API shape the code:
//
//   - Authentication is an `access_token` header, not Bearer. Putting the key in
//     Authorization produces a 401 that looks like a bad key.
//   - `value` is already signed (for example -5.99 for a fee) and is a JSON
//     number. It is parsed as a decimal string to minor units, never as float.
//   - Pagination is offset-based (offset plus limit, max 100) with hasMore.
//     Offset advances by the number of items returned, and a page that claims
//     hasMore with no items is an error rather than a silent truncation.
//
// Dates in the query are calendar days interpreted in Brazil (America/Sao_Paulo,
// fixed -03:00 since 2019), matching how the provider's statement buckets a
// Brazilian account's day.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	asaasHost             = "api.asaas.com"
	asaasDefaultBase      = "https://" + asaasHost
	asaasTransactionsPath = "/v3/financialTransactions"
	asaasPageLimit        = 100
	asaasMaxPages         = 200
	asaasPrecision        = 100
	asaasMaxPageBytes     = 16 << 20
)

var asaasZone = time.FixedZone("BRT", -3*60*60)

// AsaasPage is one parsed statement page.
type AsaasPage struct {
	Records []*Record
	RowErrs []error
	// PageSize is the number of raw items in the response, used to advance offset.
	PageSize int
	HasMore  bool
}

type asaasTransactionList struct {
	Object     string                      `json:"object"`
	HasMore    bool                        `json:"hasMore"`
	TotalCount int                         `json:"totalCount"`
	Limit      int                         `json:"limit"`
	Offset     int                         `json:"offset"`
	Data       []asaasFinancialTransaction `json:"data"`
	Errors     []struct {
		Code        string `json:"code"`
		Description string `json:"description"`
	} `json:"errors"`
}

type asaasFinancialTransaction struct {
	Object               string         `json:"object"`
	ID                   providerScalar `json:"id"`
	Value                providerScalar `json:"value"`
	Type                 string         `json:"type"`
	Date                 string         `json:"date"`
	Description          string         `json:"description"`
	PaymentID            providerScalar `json:"paymentId"`
	SplitID              providerScalar `json:"splitId"`
	TransferID           providerScalar `json:"transferId"`
	AnticipationID       providerScalar `json:"anticipationId"`
	BillID               providerScalar `json:"billId"`
	InvoiceID            providerScalar `json:"invoiceId"`
	PaymentDunningID     providerScalar `json:"paymentDunningId"`
	CreditBureauReportID providerScalar `json:"creditBureauReportId"`
}

// AsaasStatementURL builds one statement page request for a window.
func AsaasStatementURL(from, to time.Time, offset int) string {
	return AsaasStatementURLAt(asaasDefaultBase, from, to, offset)
}

// AsaasStatementURLAt builds one page request against an endpoint. The endpoint
// is operator-owned (sandbox or stub), never reachable from a source.
func AsaasStatementURLAt(base string, from, to time.Time, offset int) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = asaasDefaultBase
	}
	q := url.Values{}
	q.Set("limit", strconv.Itoa(asaasPageLimit))
	q.Set("offset", strconv.Itoa(offset))
	q.Set("order", "asc")
	if !from.IsZero() {
		q.Set("startDate", from.In(asaasZone).Format("2006-01-02"))
	}
	if !to.IsZero() {
		q.Set("finishDate", to.In(asaasZone).Format("2006-01-02"))
	}
	return base + asaasTransactionsPath + "?" + q.Encode()
}

// ParseAsaasTransactions turns one statement page into records.
func ParseAsaasTransactions(body io.Reader, opts ParseOptions) (AsaasPage, error) {
	data, err := io.ReadAll(io.LimitReader(body, asaasMaxPageBytes+1))
	if err != nil {
		return AsaasPage{}, fmt.Errorf("read asaas statement: %w", err)
	}
	if len(data) > asaasMaxPageBytes {
		return AsaasPage{}, fmt.Errorf("%w: asaas statement page exceeds %d bytes", ErrTooManyRecords, asaasMaxPageBytes)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return AsaasPage{}, fmt.Errorf("%w: asaas returned an empty body", ErrNotANumber)
	}

	var payload asaasTransactionList
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return AsaasPage{}, fmt.Errorf("%w: decode asaas statement: %v", ErrNotANumber, err)
	}
	if len(payload.Data) == 0 && len(payload.Errors) > 0 {
		first := payload.Errors[0]
		msg := strings.TrimSpace(first.Description)
		if msg == "" {
			msg = strings.TrimSpace(first.Code)
		}
		return AsaasPage{}, fmt.Errorf("%w: asaas: %s", ErrProviderRejected, msg)
	}

	precision := opts.Precision
	if precision <= 0 {
		precision = asaasPrecision
	}
	currency := strings.ToUpper(strings.TrimSpace(opts.Currency))
	if currency == "" {
		currency = "BRL"
	}

	page := AsaasPage{PageSize: len(payload.Data), HasMore: payload.HasMore}
	for i, txn := range payload.Data {
		id := txn.ID.String()
		if id == "" {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("asaas item %d: missing id", i))
			continue
		}
		occurredAt, err := ParseTime(txn.Date)
		if err != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("transaction %s: %w", id, err))
			continue
		}
		rawValue := txn.Value.String()
		if rawValue == "" {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("transaction %s: %w: value is empty", id, ErrEmptyValue))
			continue
		}
		amount, err := ParseAmount(rawValue, precision, FormatPlain)
		if err != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("transaction %s: %w", id, err))
			continue
		}
		page.Records = append(page.Records, &Record{
			IngestID:    opts.IngestID,
			SourceID:    opts.SourceID,
			ExternalID:  id,
			Reference:   asaasReference(txn, id),
			Amount:      amount,
			Precision:   precision,
			Currency:    currency,
			Description: asaasDescription(txn.Description, txn.Type),
			OccurredAt:  occurredAt.UTC(),
			PaymentID:   asaasPaymentID(txn, id),
			Movement:    asaasMovement(txn.Type),
		})
	}
	return page, nil
}

// asaasReference prefers the identifier of the resource that originated the
// entry (a payment for a sale and its fee, a transfer for a withdrawal), and
// falls back to the statement entry id so every record has a reference.
func asaasReference(txn asaasFinancialTransaction, id string) string {
	for _, candidate := range []string{
		txn.PaymentID.String(),
		txn.TransferID.String(),
		txn.AnticipationID.String(),
		txn.BillID.String(),
		txn.InvoiceID.String(),
		txn.SplitID.String(),
		txn.PaymentDunningID.String(),
		txn.CreditBureauReportID.String(),
	} {
		if candidate != "" {
			return candidate
		}
	}
	return id
}

// asaasPaymentID is the charge an entry belongs to. A Pix sent straight to the account
// has no charge, and is a payment of its own.
func asaasPaymentID(txn asaasFinancialTransaction, id string) string {
	if payment := txn.PaymentID.String(); payment != "" {
		return payment
	}
	if strings.EqualFold(strings.TrimSpace(txn.Type), "PIX_TRANSACTION_CREDIT") {
		return id
	}
	return ""
}

func asaasDescription(description, kind string) string {
	parts := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, value := range []string{description, kind} {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] {
			continue
		}
		seen[strings.ToLower(value)] = true
		parts = append(parts, value)
	}
	if len(parts) == 0 {
		return "Asaas"
	}
	return strings.Join(parts, " · ")
}

// fetchAsaas walks the statement pages for a window and returns every record.
func (p *HTTPProvider) fetchAsaas(ctx context.Context, src *Source, from, to time.Time) ([]*Record, []error, error) {
	base, err := providerBaseURL("asaas", p.AsaasBaseURL, asaasDefaultBase)
	if err != nil {
		return nil, nil, err
	}
	client := p.providerClient(src)
	opts := ParseOptions{
		SourceID:  src.ID,
		Currency:  src.Currency,
		Precision: src.Precision,
	}

	var (
		records []*Record
		rowErrs []error
		offset  int
	)
	for page := 0; page < asaasMaxPages; page++ {
		target := AsaasStatementURLAt(base, from, to, offset)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("build request: %w", err)
		}
		applyProviderHeaders(req, src)
		req.Header.Set("User-Agent", "Tract/1.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: fetch %s: %w", ErrProviderUnreachable, asaasHost, err)
		}
		if err := checkProviderStatus(resp); err != nil {
			return nil, nil, err
		}
		parsed, perr := ParseAsaasTransactions(resp.Body, opts)
		_ = resp.Body.Close()
		if perr != nil {
			return nil, nil, perr
		}
		records = append(records, parsed.Records...)
		rowErrs = append(rowErrs, parsed.RowErrs...)
		if !parsed.HasMore {
			return records, rowErrs, nil
		}
		if parsed.PageSize == 0 {
			return nil, nil, fmt.Errorf("%w: asaas reported more pages but returned no items at offset %d",
				ErrTooManyRecords, offset)
		}
		next := offset + parsed.PageSize
		if next <= offset {
			return nil, nil, fmt.Errorf("%w: asaas pagination did not advance", ErrTooManyRecords)
		}
		offset = next
	}
	return nil, nil, fmt.Errorf("%w: asaas statement did not finish after %d pages", ErrTooManyRecords, asaasMaxPages)
}
