
package reconciliation

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Canonical field names. A source maps its own vocabulary onto these, and
// nothing downstream ever sees a provider's naming again.
const (
	FieldExternalID  = "external_id"
	FieldReference   = "reference"
	FieldAmount      = "amount"
	FieldCurrency    = "currency"
	FieldDescription = "description"
	FieldDate        = "date"
	FieldDirection   = "direction"
)

// fieldAliases are the header names accepted without configuration. They cover
// the conventions of the providers and banks this is aimed at, including the
// Brazilian ones, so the common case needs no field map at all.
var fieldAliases = map[string][]string{
	FieldExternalID:  {"external_id", "id", "transaction_id", "txid", "fitid", "end_to_end_id", "e2e_id", "nsu"},
	FieldReference:   {"reference", "ref", "referencia", "referência", "document", "documento", "our_number"},
	FieldAmount:      {"amount", "valor", "value", "gross_amount", "net_amount"},
	FieldCurrency:    {"currency", "moeda", "ccy"},
	FieldDescription: {"description", "descricao", "descrição", "memo", "details", "historico", "histórico", "narrative"},
	FieldDate:        {"date", "data", "occurred_at", "timestamp", "created_at", "booking_date", "posted_at", "value_date"},
	FieldDirection:   {"direction", "type", "tipo", "credit_debit", "dc", "debit_credit", "natureza"},
}

// debitMarkers and creditMarkers normalize the sign convention. Providers say
// the same thing in many ways, and a reconciler that only understands "debit"
// will silently invert half a bank statement.
var (
	debitMarkers  = map[string]bool{"debit": true, "d": true, "dr": true, "out": true, "outflow": true, "saida": true, "saída": true, "debito": true, "débito": true, "-": true, "expense": true}
	creditMarkers = map[string]bool{"credit": true, "c": true, "cr": true, "in": true, "inflow": true, "entrada": true, "credito": true, "crédito": true, "+": true, "income": true}
)

// dateLayouts are tried in order. ISO first because it is unambiguous; the
// day-first layouts follow because the banks this targets write 02/01/2026 for
// 2 January, and a month-first guess would move a third of the records into
// the wrong month.
var dateLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02",
	"02/01/2006 15:04:05",
	"02/01/2006",
	"02-01-2006",
	"20060102",
}

// ParseOptions is what a parser needs from the source it is filling.
type ParseOptions struct {
	SourceID     string
	IngestID     string
	Currency     string
	Precision    int
	AmountFormat string
	// FieldMap maps a canonical field to the provider's own name or path.
	FieldMap map[string]string
	// RecordsPath locates the array inside a JSON body, e.g. "data.items".
	RecordsPath string
}

// ParseCSV reads a delimited file into records.
//
// It returns the records it could build plus one error per row it could not,
// instead of failing the whole file: a statement with 4000 rows and three
// unparseable ones is a normal month, and the operator needs the 3997.
func ParseCSV(r io.Reader, opts ParseOptions) ([]*Record, []error) {
	br := stripBOM(r)

	delimiter, err := detectDelimiter(br)
	if err != nil {
		return nil, []error{fmt.Errorf("read header: %w", err)}
	}

	reader := csv.NewReader(br)
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1 // validate per row so one ragged line does not abort the file
	reader.LazyQuotes = true    // bank exports quote inconsistently
	reader.TrimLeadingSpace = true

	header, err := reader.Read()
	if err != nil {
		return nil, []error{fmt.Errorf("read header: %w", err)}
	}

	index := mapCSVHeader(header, opts.FieldMap)
	if _, ok := index[FieldAmount]; !ok {
		return nil, []error{fmt.Errorf("required column %q not found", FieldAmount)}
	}
	if _, ok := index[FieldDate]; !ok {
		return nil, []error{fmt.Errorf("required column %q not found", FieldDate)}
	}

	var (
		records []*Record
		errs    []error
	)
	for row := 2; ; row++ {
		line, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("row %d: %w", row, err))
			continue
		}

		rec, err := buildRecord(func(field string) (string, bool) {
			i, ok := index[field]
			if !ok || i >= len(line) {
				return "", false
			}
			return line[i], true
		}, opts)
		if err != nil {
			errs = append(errs, fmt.Errorf("row %d: %w", row, err))
			continue
		}
		records = append(records, rec)
	}
	return records, errs
}

// ParseJSON reads a JSON payload into records. It accepts either a bare array
// or an object whose RecordsPath holds the array, which covers the shape most
// payment APIs return.
func ParseJSON(r io.Reader, opts ParseOptions) ([]*Record, []error) {
	decoder := json.NewDecoder(bufio.NewReader(r))
	// UseNumber keeps 1500.00 a string of digits instead of a float64 that has
	// already lost the exact value before any validation can see it.
	decoder.UseNumber()

	var payload any
	if err := decoder.Decode(&payload); err != nil {
		return nil, []error{fmt.Errorf("decode json: %w", err)}
	}

	items, err := locateRecords(payload, opts.RecordsPath)
	if err != nil {
		return nil, []error{err}
	}

	var (
		records []*Record
		errs    []error
	)
	for i, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			errs = append(errs, fmt.Errorf("item %d: not an object", i))
			continue
		}

		rec, err := buildRecord(func(field string) (string, bool) {
			return lookupJSON(obj, fieldPath(field, opts.FieldMap))
		}, opts)
		if err != nil {
			errs = append(errs, fmt.Errorf("item %d: %w", i, err))
			continue
		}
		records = append(records, rec)
	}
	return records, errs
}

// buildRecord turns field access into a normalized record.
//
// The accessor indirection is what lets CSV and JSON share every rule below:
// the sign convention, the amount format, the date layouts and the identity
// fallback must not diverge between two formats that describe the same money.
func buildRecord(get func(field string) (string, bool), opts ParseOptions) (*Record, error) {
	rawAmount, ok := get(FieldAmount)
	if !ok || strings.TrimSpace(rawAmount) == "" {
		return nil, fmt.Errorf("%w: %s is required", ErrEmptyValue, FieldAmount)
	}

	rawDate, ok := get(FieldDate)
	if !ok || strings.TrimSpace(rawDate) == "" {
		return nil, fmt.Errorf("%w: %s is required", ErrEmptyValue, FieldDate)
	}
	occurredAt, err := ParseTime(rawDate)
	if err != nil {
		return nil, err
	}

	amount, err := ParseAmount(rawAmount, opts.Precision, opts.AmountFormat)
	if err != nil {
		return nil, err
	}

	// A declared direction overrides the sign the provider happened to send.
	if rawDir, ok := get(FieldDirection); ok {
		if applied, err := applyDirection(amount, rawDir); err != nil {
			return nil, err
		} else if applied != nil {
			amount = applied
		}
	}

	currency := strings.ToUpper(strings.TrimSpace(opts.Currency))
	if raw, ok := get(FieldCurrency); ok {
		if v := strings.ToUpper(strings.TrimSpace(raw)); v != "" {
			currency = v
		}
	}

	reference, _ := get(FieldReference)
	reference = strings.TrimSpace(reference)
	description, _ := get(FieldDescription)
	description = strings.TrimSpace(description)
	externalID, _ := get(FieldExternalID)
	externalID = strings.TrimSpace(externalID)

	if externalID == "" {
		externalID = DeriveExternalID(reference, amount, occurredAt, description)
	}

	return &Record{
		IngestID:    opts.IngestID,
		SourceID:    opts.SourceID,
		ExternalID:  externalID,
		Reference:   reference,
		Amount:      amount,
		Precision:   opts.Precision,
		Currency:    currency,
		Description: description,
		OccurredAt:  occurredAt,
	}, nil
}

// applyDirection forces the sign when the provider states it separately.
// A nil result means "the value already carries its sign".
func applyDirection(amount *big.Int, raw string) (*big.Int, error) {
	marker := strings.ToLower(strings.TrimSpace(raw))
	if marker == "" {
		return nil, nil
	}

	switch {
	case debitMarkers[marker]:
		return new(big.Int).Neg(new(big.Int).Abs(amount)), nil
	case creditMarkers[marker]:
		return new(big.Int).Abs(amount), nil
	default:
		// An unknown marker is not a reason to drop the row: many banks put
		// "PIX"/"TED"/"CARD" in the type column, which says nothing about the
		// sign. The amount's own sign stays authoritative.
		return nil, nil
	}
}

// ParseTime tries every known layout and reports the value it could not read.
func ParseTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("%w: %s is empty", ErrEmptyValue, FieldDate)
	}

	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}

	// Unix seconds and milliseconds show up in JSON APIs.
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n > 1e12 {
			return time.UnixMilli(n).UTC(), nil
		}
		if n > 1e9 {
			return time.Unix(n, 0).UTC(), nil
		}
	}

	return time.Time{}, fmt.Errorf("%w: %q is not a recognised date", ErrEmptyValue, raw)
}

// mapCSVHeader resolves canonical fields to column positions.
func mapCSVHeader(header []string, fieldMap map[string]string) map[string]int {
	normalized := make(map[string]int, len(header))
	for i, h := range header {
		normalized[normalizeHeader(h)] = i
	}

	index := make(map[string]int, 8)
	for _, field := range []string{
		FieldExternalID, FieldReference, FieldAmount,
		FieldCurrency, FieldDescription, FieldDate, FieldDirection,
	} {
		// An explicit mapping wins over any alias.
		if mapped, ok := fieldMap[field]; ok {
			if i, ok := normalized[normalizeHeader(mapped)]; ok {
				index[field] = i
			}
			continue
		}
		for _, alias := range fieldAliases[field] {
			if i, ok := normalized[alias]; ok {
				index[field] = i
				break
			}
		}
	}
	return index
}

// normalizeHeader folds case, spaces, accents and punctuation so "Valor (R$)"
// and "valor" are the same column.
func normalizeHeader(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.NewReplacer(
		"á", "a", "à", "a", "ã", "a", "â", "a",
		"é", "e", "ê", "e", "í", "i", "ó", "o",
		"ô", "o", "õ", "o", "ú", "u", "ç", "c",
	).Replace(h)
	var b strings.Builder
	for _, r := range h {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '.':
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

// fieldPath resolves the provider's name for a canonical field.
func fieldPath(field string, fieldMap map[string]string) string {
	if mapped, ok := fieldMap[field]; ok && mapped != "" {
		return mapped
	}
	return field
}

// lookupJSON reads a dot path from a decoded object and renders it as a string.
func lookupJSON(obj map[string]any, path string) (string, bool) {
	var current any = obj
	for _, segment := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return "", false
		}
		current, ok = m[segment]
		if !ok {
			return "", false
		}
	}

	switch v := current.(type) {
	case nil:
		return "", false
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	default:
		return "", false
	}
}

// locateRecords finds the array inside a decoded JSON payload.
func locateRecords(payload any, path string) ([]any, error) {
	current := payload
	if path != "" {
		obj, ok := payload.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("records_path %q needs a JSON object at the top level", path)
		}
		var found bool
		if s, ok := lookupAny(obj, path); ok {
			current, found = s, true
		}
		if !found {
			return nil, fmt.Errorf("records_path %q not found", path)
		}
	}

	switch v := current.(type) {
	case []any:
		return v, nil
	case map[string]any:
		// A single object is a valid one-record payload: webhooks send one.
		return []any{v}, nil
	default:
		return nil, fmt.Errorf("expected a JSON array of records")
	}
}

// lookupAny is lookupJSON without the string rendering.
func lookupAny(obj map[string]any, path string) (any, bool) {
	var current any = obj
	for _, segment := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = m[segment]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

// stripBOM removes the UTF-8 byte order mark that spreadsheet exports prepend.
// Without this the first header becomes "\ufeffid" and every lookup misses.
func stripBOM(r io.Reader) *bufio.Reader {
	br := bufio.NewReader(r)
	if prefix, err := br.Peek(3); err == nil && bytes.Equal(prefix, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}
	return br
}

// detectDelimiter picks the separator from the header line.
//
// It has to be detected rather than assumed: Excel configured for Portuguese
// writes semicolons, a US export writes commas, and a tab-separated export is
// common from ERPs. Assuming a comma makes every one of those a single-column
// file with no recognisable fields, which reads to the operator as "the file is
// broken" rather than "the separator is different".
func detectDelimiter(br *bufio.Reader) (rune, error) {
	peek, err := br.Peek(8192)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return ',', err
	}
	if i := bytes.IndexByte(peek, '\n'); i >= 0 {
		peek = peek[:i]
	}
	line := string(peek)

	best, bestCount := ',', strings.Count(line, ",")
	for _, candidate := range []rune{';', '\t', '|'} {
		if n := strings.Count(line, string(candidate)); n > bestCount {
			best, bestCount = candidate, n
		}
	}
	return best, nil
}

// ---------------------------------------------------------------------------
// Pull sources
// ---------------------------------------------------------------------------

// HTTPProvider fetches records from a configured URL.
//
// It is the generic connector: a provider-specific adapter is a matter of
// field mapping and a path, not new code. That is deliberate — the expensive
// part of supporting a new provider is learning its shape, not writing a
// client, and a mapping covers the shape.
type HTTPProvider struct {
	// AbacatePayBaseURL overrides the provider endpoint. Empty means production.
	// It exists so a test or a sandbox can point the connector at a stub without
	// changing the code that decides what to ask for — and it is set by the
	// operator, never by a source, which keeps it out of reach of a client.
	AbacatePayBaseURL string
	// Client is injectable so tests do not need a network.
	Client *http.Client
}

// Fetch retrieves and normalizes the records for one window.
func (p *HTTPProvider) Fetch(ctx context.Context, src *Source, from, to time.Time) ([]*Record, []error, error) {
	if err := src.Validate(); err != nil {
		return nil, nil, err
	}
	// A provider connector knows its own endpoint, authentication and payload
	// shape, so it does not go through the generic URL path at all.
	if src.Kind == KindAbacatePay {
		return p.fetchAbacatePay(ctx, src, from, to)
	}
	if src.Kind != KindHTTP {
		return nil, nil, fmt.Errorf("%w: source %s is %s, not http", ErrInvalidSource, src.ID, src.Kind)
	}

	target, err := url.Parse(src.Config.URL)
	if err != nil {
		return nil, nil, fmt.Errorf("parse url: %w", err)
	}
	if err := guardURL(target, src.Config.AllowedHosts); err != nil {
		return nil, nil, err
	}

	timeout := time.Duration(src.Config.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	client := p.Client
	if client == nil {
		// guardURL checks the URL the operator configured. Without CheckRedirect it
		// checked only that one: a 302 to 127.0.0.1 or to the cloud metadata address
		// was followed by the default policy, which is exactly the request the guard
		// exists to stop. Every hop is checked, and the chain is bounded.
		client = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return fmt.Errorf("stopped after %d redirects", len(via))
				}
				if err := guardURL(req.URL, src.Config.AllowedHosts); err != nil {
					return fmt.Errorf("redirect to %s refused: %w", req.URL.Hostname(), err)
				}
				return nil
			},
		}
	}

	method := strings.ToUpper(strings.TrimSpace(src.Config.Method))
	if method == "" {
		method = http.MethodGet
	}

	req, err := http.NewRequestWithContext(ctx, method, target.String(), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range src.Config.Headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch %s: %w", target.Host, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Drain a little so the connection can be reused, but never the whole
		// body: an error response from a misconfigured URL can be enormous.
		_, _ = io.CopyN(io.Discard, resp.Body, 4096)
		return nil, nil, fmt.Errorf("fetch %s: unexpected status %d", target.Host, resp.StatusCode)
	}

	records, rowErrs := ParseJSON(resp.Body, ParseOptions{
		SourceID:     src.ID,
		Currency:     src.Currency,
		Precision:    src.Precision,
		AmountFormat: src.Config.AmountFormat,
		FieldMap:     src.Config.FieldMap,
		RecordsPath:  src.Config.RecordsPath,
	})
	return records, rowErrs, nil
}

// guardURL refuses to fetch anything that is not an explicitly allowed public
// host.
//
// The allowlist is required rather than optional. A reconciliation source is a
// URL an operator types once and the server calls forever, which makes it a
// standing request from inside the network — exactly the shape of an SSRF bug.
func guardURL(target *url.URL, allowed []string) error {
	if target.Scheme != "http" && target.Scheme != "https" {
		return fmt.Errorf("unsupported scheme %q", target.Scheme)
	}

	host := strings.ToLower(target.Hostname())
	if host == "" {
		return fmt.Errorf("url has no host")
	}

	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return fmt.Errorf("host %s is not a public address", host)
		}
	}

	for _, candidate := range allowed {
		if strings.EqualFold(strings.TrimSpace(candidate), host) {
			return nil
		}
	}
	return fmt.Errorf("host %s is not in allowed_hosts", host)
}
