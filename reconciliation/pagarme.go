package reconciliation

// The Pagar.me connector.
//
// It pulls GET /core/v5/balance/operations, the movements that changed the
// Pagar.me account balance. Four properties of that API are why a field map
// cannot express it:
//
//   - An operation is not one movement. The gross amount and the fee are
//     separate lines in a ledger, so the connector emits #gross and #fee records
//     instead of collapsing them into a net amount.
//   - amount is already signed and in centavos: a sale arrives positive and a
//     refund negative. Reading it as a decimal major-unit string would multiply
//     it by the precision a second time.
//   - Only available and transferred operations have settled. waiting_funds is
//     money the provider still holds, so the connector asks for those two
//     statuses explicitly and skips any waiting_funds row a response contains.
//   - Authentication is HTTP Basic with the secret key as the username and an
//     empty password, not a bearer token.
//
// The /balance/operations endpoint is officially deprecated by Pagar.me in
// favour of the newer financial endpoints (/payables, /settlements and
// /transfers). It remains the one endpoint that returns the complete balance
// ledger in a single stream, so it is what this connector reads until that API
// is retired.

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
	pagarMeHost           = "api.pagar.me"
	pagarMeDefaultBase    = "https://" + pagarMeHost
	pagarMeOperationsPath = "/core/v5/balance/operations"
	// pagarMePageSize is the maximum the API accepts.
	pagarMePageSize = 1000
	// pagarMeMaxPages bounds one ingest across both status queries; a connector
	// that loops forever on a broken provider is worse than one that stops and
	// says so.
	pagarMeMaxPages = 200
	// pagarMePrecision is centavos.
	pagarMePrecision = 100
	// pagarMeMaxPageBytes caps the response body read for one page.
	pagarMeMaxPageBytes = 16 << 20
)

// pagarMeStatuses are the settled balance states. waiting_funds is money the
// provider has not released yet and is deliberately excluded.
var pagarMeStatuses = []string{"available", "transferred"}

type pagarMeOperation struct {
	ID             providerScalar  `json:"id"`
	Status         string          `json:"status"`
	BalanceAmount  providerScalar  `json:"balance_amount"`
	Type           string          `json:"type"`
	Amount         providerScalar  `json:"amount"`
	Fee            providerScalar  `json:"fee"`
	CreatedAt      string          `json:"created_at"`
	DateCreated    string          `json:"date_created"`
	MovementObject pagarMeMovement `json:"movement_object"`
}

type pagarMeMovement struct {
	ID                providerScalar `json:"id"`
	Type              string         `json:"type"`
	Object            string         `json:"object"`
	Status            string         `json:"status"`
	OriginatorModel   string         `json:"originator_model"`
	OriginatorModelID providerScalar `json:"originator_model_id"`
	PaymentMethod     string         `json:"payment_method"`
	CreatedAt         string         `json:"created_at"`
	Amount            providerScalar `json:"amount"`
	Fee               providerScalar `json:"fee"`
	AnticipationFee   providerScalar `json:"anticipation_fee"`
	FraudCoverageFee  providerScalar `json:"fraud_coverage_fee"`
	GatewayID         providerScalar `json:"gateway_id"`
	RecipientID       string         `json:"recipient_id"`
}

// PagarMePage is one parsed page and the facts the fetcher needs.
type PagarMePage struct {
	Records []*Record
	RowErrs []error
	// PageSize is the number of raw operations, which decides whether another
	// page exists.
	PageSize int
	// OperationIDs lists every operation id seen on the page, including ones
	// skipped for status, so a caller can deduplicate across pages and statuses.
	OperationIDs []string
}

// PagarMeOperationsURL builds one page request for a window and status.
func PagarMeOperationsURL(status string, from, to time.Time, page int) string {
	return PagarMeOperationsURLAt(pagarMeDefaultBase, status, from, to, page)
}

// PagarMeOperationsURLAt builds one page request against a given endpoint. The
// endpoint is operator-owned (sandbox or stub), never reachable from a source.
func PagarMeOperationsURLAt(base, status string, from, to time.Time, page int) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = pagarMeDefaultBase
	}
	if page < 1 {
		page = 1
	}
	q := url.Values{}
	q.Set("size", strconv.Itoa(pagarMePageSize))
	q.Set("page", strconv.Itoa(page))
	if status = strings.ToLower(strings.TrimSpace(status)); status != "" {
		q.Set("status", status)
	}
	if !from.IsZero() {
		q.Set("created_since", from.UTC().Format(time.RFC3339))
	}
	if !to.IsZero() {
		q.Set("created_until", to.UTC().Format(time.RFC3339))
	}
	return base + pagarMeOperationsPath + "?" + q.Encode()
}

// ParsePagarMeOperations turns one balance-operations page into records.
//
// One operation produces a #gross record (signed, as the provider sent it) and,
// when the fee is non-zero, a #fee record with the fee negated. The v5 response
// wraps operations in a data array with a paging object (often empty); an older
// bare array is tolerated as well.
func ParsePagarMeOperations(body io.Reader, opts ParseOptions) (PagarMePage, error) {
	ops, err := decodePagarMeOperations(body)
	if err != nil {
		return PagarMePage{}, err
	}

	precision := opts.Precision
	if precision <= 0 {
		precision = pagarMePrecision
	}
	currency := strings.ToUpper(strings.TrimSpace(opts.Currency))
	if currency == "" {
		currency = "BRL"
	}

	page := PagarMePage{PageSize: len(ops)}
	for _, op := range ops {
		opID := op.ID.String()
		if opID == "" {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("balance operation without id"))
			continue
		}
		page.OperationIDs = append(page.OperationIDs, opID)

		if strings.EqualFold(strings.TrimSpace(op.Status), "waiting_funds") {
			continue
		}

		occurredAt, derr := pagarMeOccurredAt(op)
		if derr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("operation %s: %w", opID, derr))
			continue
		}

		amount, aerr := providerIntegerMinorAmount(op.Amount.String(), pagarMePrecision, precision)
		if aerr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("operation %s amount: %w", opID, aerr))
			continue
		}

		reference := op.MovementObject.OriginatorModelID.String()
		if reference == "" {
			reference = op.MovementObject.ID.String()
		}
		if reference == "" {
			reference = opID
		}
		description := pagarMeDescription(op)

		page.Records = append(page.Records, &Record{
			IngestID:    opts.IngestID,
			SourceID:    opts.SourceID,
			ExternalID:  opID + "#gross",
			Reference:   reference,
			Amount:      amount,
			Precision:   precision,
			Currency:    currency,
			Description: description,
			OccurredAt:  occurredAt.UTC(),
		})

		feeRaw := op.Fee.String()
		if feeRaw == "" {
			continue
		}
		fee, ferr := providerIntegerMinorAmount(feeRaw, pagarMePrecision, precision)
		if ferr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("operation %s fee: %w", opID, ferr))
			continue
		}
		if fee.Sign() == 0 {
			continue
		}
		// The documented fee is a positive cost; negate it so the ledger sees
		// money leaving the account. A provider-sent negative fee becomes a
		// credit by the same rule.
		page.Records = append(page.Records, &Record{
			IngestID:    opts.IngestID,
			SourceID:    opts.SourceID,
			ExternalID:  opID + "#fee",
			Reference:   reference,
			Amount:      new(big.Int).Neg(fee),
			Precision:   precision,
			Currency:    currency,
			Description: description + " · fee",
			OccurredAt:  occurredAt.UTC(),
		})
	}

	return page, nil
}

func decodePagarMeOperations(body io.Reader) ([]pagarMeOperation, error) {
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

	if trimmed[0] == '[' {
		var ops []pagarMeOperation
		if err := json.Unmarshal(trimmed, &ops); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrNotANumber, err)
		}
		return ops, nil
	}

	var envelope struct {
		Data []pagarMeOperation `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotANumber, err)
	}
	return envelope.Data, nil
}

// pagarMeOccurredAt prefers created_at and falls back to date_created when an
// export omits the newer field.
func pagarMeOccurredAt(op pagarMeOperation) (time.Time, error) {
	for _, raw := range []string{op.CreatedAt, op.DateCreated, op.MovementObject.CreatedAt} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		return ParseTime(raw)
	}
	return time.Time{}, fmt.Errorf("%w: date is empty", ErrEmptyValue)
}

func pagarMeDescription(op pagarMeOperation) string {
	parts := make([]string, 0, 4)
	seen := map[string]bool{}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[strings.ToLower(value)] {
			return
		}
		seen[strings.ToLower(value)] = true
		parts = append(parts, value)
	}
	add(op.Type)
	add(op.MovementObject.Type)
	add(op.MovementObject.PaymentMethod)
	add(op.MovementObject.OriginatorModel)
	if len(parts) == 0 {
		return "Pagar.me"
	}
	return strings.Join(parts, " · ")
}

// fetchPagarMe walks available and transferred operations for a window,
// deduplicating operations that appear in both status queries.
func (p *HTTPProvider) fetchPagarMe(ctx context.Context, src *Source, from, to time.Time) ([]*Record, []error, error) {
	base, err := providerBaseURL("pagarme", p.PagarMeBaseURL, pagarMeDefaultBase)
	if err != nil {
		return nil, nil, err
	}
	f := &pagarMeFetcher{
		client: p.providerClient(src),
		src:    src,
		base:   base,
		opts: ParseOptions{
			SourceID:  src.ID,
			Currency:  src.Currency,
			Precision: src.Precision,
		},
		seenOps:     map[string]bool{},
		seenRecords: map[string]bool{},
	}
	for _, status := range pagarMeStatuses {
		if err := f.fetchStatus(ctx, status, from, to); err != nil {
			return nil, nil, err
		}
	}
	return f.records, f.rowErrs, nil
}

type pagarMeFetcher struct {
	client      *http.Client
	src         *Source
	base        string
	opts        ParseOptions
	pages       int
	seenOps     map[string]bool
	seenRecords map[string]bool
	records     []*Record
	rowErrs     []error
}

func (f *pagarMeFetcher) fetchStatus(ctx context.Context, status string, from, to time.Time) error {
	for page := 1; ; page++ {
		if f.pages >= pagarMeMaxPages {
			return fmt.Errorf("%w: pagar.me statement did not finish after %d pages",
				ErrTooManyRecords, pagarMeMaxPages)
		}
		parsed, err := f.fetchPage(ctx, status, from, to, page)
		if err != nil {
			return err
		}
		f.pages++
		f.appendPage(parsed)
		if parsed.PageSize < pagarMePageSize {
			return nil
		}
	}
}

func (f *pagarMeFetcher) fetchPage(ctx context.Context, status string, from, to time.Time, page int) (PagarMePage, error) {
	target := PagarMeOperationsURLAt(f.base, status, from, to, page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return PagarMePage{}, fmt.Errorf("build request: %w", err)
	}
	applyProviderHeaders(req, f.src)

	resp, err := f.client.Do(req)
	if err != nil {
		return PagarMePage{}, fmt.Errorf("%w: fetch %s: %w", ErrProviderUnreachable, pagarMeHost, err)
	}
	if err := checkProviderStatus(resp); err != nil {
		return PagarMePage{}, err
	}
	parsed, perr := ParsePagarMeOperations(resp.Body, f.opts)
	_ = resp.Body.Close()
	if perr != nil {
		return PagarMePage{}, perr
	}
	return parsed, nil
}

func (f *pagarMeFetcher) appendPage(page PagarMePage) {
	f.rowErrs = append(f.rowErrs, page.RowErrs...)

	listed := make(map[string]bool, len(page.OperationIDs))
	fresh := make(map[string]bool, len(page.OperationIDs))
	for _, id := range page.OperationIDs {
		listed[id] = true
		if !f.seenOps[id] {
			f.seenOps[id] = true
			fresh[id] = true
		}
	}

	for _, rec := range page.Records {
		if rec == nil {
			continue
		}
		opID, _, _ := strings.Cut(rec.ExternalID, "#")
		if listed[opID] && !fresh[opID] {
			continue
		}
		if f.seenRecords[rec.ExternalID] {
			continue
		}
		f.seenRecords[rec.ExternalID] = true
		f.records = append(f.records, rec)
	}
}
