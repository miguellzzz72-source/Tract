package reconciliation

// Pagar.me transfers: bank withdrawals are the second half of the retired
// balance-operations statement.

import (
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type pagarMeTransfer struct {
	Object               string         `json:"object"`
	ID                   providerScalar `json:"id"`
	Amount               providerScalar `json:"amount"`
	Type                 string         `json:"type"`
	Status               string         `json:"status"`
	SourceType           string         `json:"source_type"`
	SourceID             providerScalar `json:"source_id"`
	TargetType           string         `json:"target_type"`
	TargetID             providerScalar `json:"target_id"`
	Fee                  providerScalar `json:"fee"`
	FundingDate          string         `json:"funding_date"`
	FundingEstimatedDate string         `json:"funding_estimated_date"`
	TransactionID        providerScalar `json:"transaction_id"`
	DateCreated          string         `json:"date_created"`
}

// PagarMeTransfersURL builds one transfers page request.
func PagarMeTransfersURL(status, cursor string) string {
	return PagarMeTransfersURLAt(pagarMeDefaultBase, status, cursor)
}

// PagarMeTransfersURLAt builds one transfers page request against an endpoint.
func PagarMeTransfersURLAt(base, status, cursor string) string {
	base = pagarMeBase(base)
	q := url.Values{}
	q.Set("count", strconv.Itoa(pagarMePageSize))
	if status = strings.ToLower(strings.TrimSpace(status)); status != "" {
		q.Set("status", status)
	}
	if cursor = strings.TrimSpace(cursor); cursor != "" {
		q.Set("cursor", cursor)
	}
	return base + pagarMeTransfersPath + "?" + q.Encode()
}

// ParsePagarMeTransfers turns one transfers page into records. A successful
// transfer emits #gross and, when non-zero, #fee, both negated: the money and
// the transfer cost leave the Pagar.me account.
func ParsePagarMeTransfers(body io.Reader, opts ParseOptions) (PagarMePage, error) {
	transfers, cursor, err := decodePagarMeTransfers(body)
	if err != nil {
		return PagarMePage{}, err
	}
	precision, currency := pagarMeParseDefaults(opts)
	page := PagarMePage{PageSize: len(transfers), Cursor: cursor}

	for _, t := range transfers {
		id := t.ID.String()
		if id == "" {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("transfer without id"))
			continue
		}
		status := strings.ToLower(strings.TrimSpace(t.Status))
		if status != "" && status != "transferred" {
			continue
		}
		occurredAt, derr := pagarMeTransferOccurredAt(t)
		if derr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("transfer %s: %w", id, derr))
			continue
		}
		amount, aerr := providerIntegerMinorAmount(t.Amount.String(), pagarMePrecision, precision)
		if aerr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("transfer %s amount: %w", id, aerr))
			continue
		}
		description := pagarMeDescription("transfer", t.Type)
		externalID := "transfer:" + id

		page.Records = append(page.Records, &Record{
			IngestID:    opts.IngestID,
			SourceID:    opts.SourceID,
			ExternalID:  externalID + "#gross",
			Reference:   id,
			Amount:      new(big.Int).Neg(amount),
			Precision:   precision,
			Currency:    currency,
			Description: description,
			OccurredAt:  occurredAt.UTC(),
			Movement:    MovementPayout,
		})

		feeRaw := t.Fee.String()
		if feeRaw == "" {
			continue
		}
		fee, ferr := providerIntegerMinorAmount(feeRaw, pagarMePrecision, precision)
		if ferr != nil {
			page.RowErrs = append(page.RowErrs, fmt.Errorf("transfer %s fee: %w", id, ferr))
			continue
		}
		if fee.Sign() == 0 {
			continue
		}
		page.Records = append(page.Records, &Record{
			IngestID:    opts.IngestID,
			SourceID:    opts.SourceID,
			ExternalID:  externalID + "#fee",
			Reference:   id,
			Amount:      new(big.Int).Neg(fee),
			Precision:   precision,
			Currency:    currency,
			Description: description + " · fee",
			OccurredAt:  occurredAt.UTC(),
			Movement:    MovementFee,
		})
	}
	return page, nil
}

func pagarMeTransferOccurredAt(t pagarMeTransfer) (time.Time, error) {
	for _, raw := range []string{t.FundingDate, t.DateCreated} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		return ParseTime(raw)
	}
	return time.Time{}, fmt.Errorf("%w: date is empty", ErrEmptyValue)
}

func decodePagarMeTransfers(body io.Reader) ([]pagarMeTransfer, string, error) {
	trimmed, err := readPagarMeBody(body)
	if err != nil {
		return nil, "", err
	}
	if trimmed[0] == '[' {
		var transfers []pagarMeTransfer
		if err := json.Unmarshal(trimmed, &transfers); err != nil {
			return nil, "", fmt.Errorf("%w: %v", ErrNotANumber, err)
		}
		return transfers, "", nil
	}
	var envelope struct {
		Data   []pagarMeTransfer `json:"data"`
		Paging struct {
			ForwardCursor providerScalar `json:"forward_cursor"`
		} `json:"paging"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrNotANumber, err)
	}
	return envelope.Data, envelope.Paging.ForwardCursor.String(), nil
}
