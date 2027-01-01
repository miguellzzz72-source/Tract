package reconciliation

// The ledger side, when the ledger is somebody else's.
//
// The matcher needs a CandidateSource and does not care where it comes from. Until
// now the only implementation read Tract's own transaction ledger, which serves a
// client who keeps the books here — and not the much larger group who keeps them in
// an ERP.
//
// This is the generic side of the seam: any ERP that can export entries to CSV, or
// call an HTTP endpoint with them, becomes a candidate source without a line of
// provider-specific code. It is also the strategically interesting half, because a
// payment provider has the statement and only the client has the ledger.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ImportOptions describes one import of ledger entries.
type ImportOptions struct {
	// Currency and Precision must match the statement source being reconciled.
	// They are not inferred from the file: a file with no currency column would
	// otherwise silently import under whatever default, and every comparison after
	// that would be between two different units.
	Currency  string
	Precision int
	// Label records which import produced a row, for the day somebody has to work
	// out where a number came from.
	Label string
	// FieldMap maps canonical field names to the file's own columns, exactly as it
	// does for a statement. Same machinery, different side of the reconciliation.
	FieldMap map[string]string
	// AmountFormat is the separator convention of the file: plain, br or us.
	AmountFormat string
}

// ImportResult is what one import did.
type ImportResult struct {
	// Imported is how many entries were stored.
	Imported int `json:"imported"`
	// Skipped is how many were already known. A file that covers two months gets
	// sent every month, so a high number here is the normal case, not a problem.
	Skipped int `json:"skipped"`
	// Rejected is how many rows could not be read, with the reasons.
	Rejected []string `json:"rejected,omitempty"`
	// Currency and Precision are echoed so a caller can see what it imported
	// under, which is the first thing to check when the numbers look wrong.
	Currency  string `json:"currency"`
	Precision int    `json:"precision"`
	// Warning says the entries were stored but this server will not use them.
	Warning string `json:"warning,omitempty"`
}

// ImportLedgerEntries reads ledger entries and stores them as match candidates.
//
// It reuses the statement parser rather than writing a second one. The canonical
// fields are the same — identity, amount, date, reference, description — because a
// ledger entry and a statement line are the same shape of fact seen from two sides.
// A second parser would be a second place for the amount convention to be got
// wrong.
func (s *Service) ImportLedgerEntries(ctx context.Context, r io.Reader, format string, opts ImportOptions) (*ImportResult, error) {
	if strings.TrimSpace(opts.Currency) == "" {
		return nil, fmt.Errorf("%w: currency is required", ErrInvalidSource)
	}
	if opts.Precision <= 0 {
		return nil, fmt.Errorf("%w: precision is required", ErrInvalidSource)
	}

	parseOpts := ParseOptions{
		SourceID:     "ledger-import",
		Currency:     opts.Currency,
		Precision:    opts.Precision,
		FieldMap:     opts.FieldMap,
		AmountFormat: opts.AmountFormat,
		ledger:       true,
		file:         true,
	}

	var (
		records []*Record
		rowErrs []error
	)
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "csv", "":
		records, rowErrs = ParseCSV(r, parseOpts)
	case "json":
		records, rowErrs = ParseJSON(r, parseOpts)
	case "ofx":
		records, rowErrs = ParseOFX(r, parseOpts)
	case "xlsx":
		records, rowErrs = ParseXLSX(r, parseOpts)
	case "xls":
		records, rowErrs = ParseXLS(r, parseOpts)
	case "pdf":
		return nil, fmt.Errorf("%w: %w", ErrInvalidSource, &PDFError{Reason: PDFLedger})
	default:
		return nil, fmt.Errorf("%w: format must be csv, json, ofx, xlsx or xls", ErrInvalidSource)
	}

	if len(rowErrs) == 1 && errors.Is(rowErrs[0], ErrLedgerDebitCredit) {
		return nil, ErrLedgerDebitCredit
	}
	if len(rowErrs) == 1 && errors.Is(rowErrs[0], ErrLedgerIndicator) {
		return nil, ErrLedgerIndicator
	}
	if err := amountFormatConflict(rowErrs); err != nil {
		return nil, err
	}

	result := &ImportResult{
		Currency:  opts.Currency,
		Precision: opts.Precision,
	}
	for _, e := range rowErrs {
		result.Rejected = append(result.Rejected, e.Error())
	}

	candidates := make([]*StoredCandidate, 0, len(records))
	for _, rec := range records {
		if rec == nil || rec.Amount == nil {
			continue
		}
		candidates = append(candidates, &StoredCandidate{
			ID:          candidateID(rec, opts.Label),
			ExternalID:  candidateExternalID(rec),
			Amount:      rec.Amount,
			Currency:    rec.Currency,
			Precision:   opts.Precision,
			OccurredAt:  rec.OccurredAt,
			Reference:   rec.Reference,
			Description: rec.Description,
			ImportLabel: opts.Label,
			anonymousID: rec.anonymousID,
		})
	}

	stored, skipped, err := s.Store.AppendCandidates(ctx, candidates)
	if err != nil {
		return nil, err
	}
	result.Imported = stored
	result.Skipped = skipped
	return result, nil
}

// candidateExternalID is the ERP's own identifier for the entry.
//
// When the file has none, one is derived from the entry itself, deterministically:
// importing the same file twice must not double the ledger, and a random id would
// make every row new on every import. The parser already does this, and gives identical
// entries of one file an id each (see numberRepeats).
func candidateExternalID(rec *Record) string {
	if id := strings.TrimSpace(rec.ExternalID); id != "" {
		return id
	}
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s|%s|%s|%s",
		rec.OccurredAt.UTC().Format(time.RFC3339Nano),
		rec.Amount.String(),
		rec.Currency,
		strings.TrimSpace(rec.Reference+"|"+rec.Description),
	)
	return "derived_" + hex.EncodeToString(h.Sum(nil))[:32]
}

// candidateID is the row's own key, namespaced by import label.
func candidateID(rec *Record, label string) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s|%s", strings.TrimSpace(label), candidateExternalID(rec))
	return "cand_" + hex.EncodeToString(h.Sum(nil))[:32]
}

// ERPCandidates reads the ledger side from imported entries.
//
// It implements CandidateSource, so the matcher cannot tell whether the ledger
// lives here or in the client's ERP — which is the point.
type ERPCandidates struct {
	Store Store
}

// Candidates returns the imported entries in a window.
func (e ERPCandidates) Candidates(ctx context.Context, currency string, precision int, from, to time.Time) ([]*Candidate, error) {
	if e.Store == nil {
		return nil, fmt.Errorf("%w: no store for imported ledger entries", ErrInvalidSource)
	}
	return e.Store.CandidatesInWindow(ctx, currency, precision, from, to)
}

// LedgerEntryInput is one entry an ERP pushes over HTTP.
//
// It is the real-time sibling of the file import: the same five facts, delivered as
// they happen instead of in a monthly export. Amount is a signed decimal because a
// ledger entry carries its direction in its sign — unlike a statement line, where
// the direction is a separate column and the amount is a magnitude.
type LedgerEntryInput struct {
	ExternalID  string
	Amount      string
	Currency    string
	OccurredAt  time.Time
	Reference   string
	Description string
}

// PushLedgerEntries stores entries an ERP sent over HTTP.
//
// external_id is required here, and that is stricter than the file import, which
// derives one when the file has none. A monthly file is a closed set that gets
// re-sent whole; a push is an unbounded stream where a repeated entry is
// indistinguishable from a new one unless it carries an identity. Deriving an id
// from the fields would silently merge two identical charges on the same day.
func (s *Service) PushLedgerEntries(ctx context.Context, entries []LedgerEntryInput, opts ImportOptions) (*ImportResult, error) {
	if strings.TrimSpace(opts.Currency) == "" {
		return nil, fmt.Errorf("%w: currency is required", ErrInvalidSource)
	}
	if opts.Precision <= 0 {
		return nil, fmt.Errorf("%w: precision is required", ErrInvalidSource)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: no entries to import", ErrInvalidSource)
	}

	result := &ImportResult{Currency: opts.Currency, Precision: opts.Precision}
	candidates := make([]*StoredCandidate, 0, len(entries))

	// Checked before anything else about the entries, so that a batch written in
	// another convention is refused even when the offending entry has a second
	// problem that would only have dropped its own row.
	var amountErrs []error
	for i, e := range entries {
		if _, err := ParseAmount(e.Amount, opts.Precision, opts.AmountFormat); err != nil {
			amountErrs = append(amountErrs, fmt.Errorf("entry %d: %w", i, err))
		}
	}
	if err := amountFormatConflict(amountErrs); err != nil {
		return nil, err
	}

	for i, e := range entries {
		externalID := strings.TrimSpace(e.ExternalID)
		if externalID == "" {
			result.Rejected = append(result.Rejected,
				fmt.Sprintf("entry %d: external_id is required to make a push idempotent", i))
			continue
		}

		currency := strings.ToUpper(strings.TrimSpace(e.Currency))
		if currency == "" {
			currency = opts.Currency
		}
		if currency != opts.Currency {
			// Mixing currencies in one push would import rows the matcher can never
			// pair, because it queries a single currency per run.
			result.Rejected = append(result.Rejected,
				fmt.Sprintf("entry %s: currency %s does not match the import currency %s",
					externalID, currency, opts.Currency))
			continue
		}

		amount, err := ParseAmount(e.Amount, opts.Precision, opts.AmountFormat)
		if err != nil {
			result.Rejected = append(result.Rejected,
				fmt.Sprintf("entry %s: %v", externalID, err))
			continue
		}
		if e.OccurredAt.IsZero() {
			result.Rejected = append(result.Rejected,
				fmt.Sprintf("entry %s: occurred_at is required", externalID))
			continue
		}

		candidates = append(candidates, &StoredCandidate{
			ID:          "cand_" + hashCandidateID(opts.Label, externalID),
			ExternalID:  externalID,
			Amount:      amount,
			Currency:    currency,
			Precision:   opts.Precision,
			OccurredAt:  e.OccurredAt,
			Reference:   e.Reference,
			Description: e.Description,
			ImportLabel: opts.Label,
		})
	}

	stored, skipped, err := s.Store.AppendCandidates(ctx, candidates)
	if err != nil {
		return nil, err
	}
	result.Imported = stored
	result.Skipped = skipped
	return result, nil
}

// hashCandidateID builds the row key from the import label and the external id.
func hashCandidateID(label, externalID string) string {
	h := sha256.New()
	// Hash.Write never returns an error; the assignment says so at the call site
	// instead of disabling the check for the project.
	_, _ = fmt.Fprintf(h, "%s|%s", strings.TrimSpace(label), externalID)
	return hex.EncodeToString(h.Sum(nil))[:32]
}
