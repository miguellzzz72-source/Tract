package reconciliation

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/miguellzzz72-source/tract/internal/netguard"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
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
//
// Aliases are compared after normalizeHeader: case, accents, punctuation and
// parenthetical qualifiers such as "(R$)" or "(dd/mm/aaaa)" are folded away.
var fieldAliases = map[string][]string{
	FieldExternalID: {
		"external_id", "id", "transaction_id", "transactionid", "id_transacao", "id_da_transacao",
		"txid", "fitid", "end_to_end_id", "endtoendid", "e2e_id", "e2eid", "e2e", "nsu",
		"codigo_transacao", "numero_sequencial",
	},
	FieldReference: {
		"reference", "ref", "referencia", "referência", "document", "documento", "doc",
		"num_doc", "num_documento", "numero_documento", "numero_do_documento", "our_number",
		// "Nº doc" e "Nº documento" são o cabeçalho que banco brasileiro exporta; o
		// normalizador descarta o "º" e produz "n_doc"/"n_documento". Sem estes
		// aliases o sinal de referência não dispara e um par limpo cai para "revisar".
		"n_doc", "n_documento", "nro_doc", "nro_documento", "numero_doc", "doc_numero",
		"autenticacao", "codigo_barras", "linha_digitavel",
		"external_reference", "id_da_operacao",
		// A shop's own sales report calls it the order. Last, so that a file with both
		// keeps the document column.
		"pedido", "n_do_pedido", "numero_do_pedido", "numero_pedido", "num_pedido", "n_pedido", "nro_pedido",
		"id_do_pedido", "id_pedido", "codigo_do_pedido", "cod_pedido",
		"order", "order_id", "order_number",
	},
	FieldAmount: {
		"amount", "valor", "value", "gross_amount", "net_amount", "valor_bruto",
		"valor_liquido", "valor_r", "valor_brl", "montante", "total",
	},
	FieldCurrency: {"currency", "moeda", "ccy"},
	FieldDescription: {
		"description", "descricao", "descrição", "memo", "details", "detail", "detalhe",
		"detalhes", "historico", "histórico", "narrative", "lancamento", "lançamento",
		"estabelecimento", "contraparte", "observacao", "obs", "descricao_da_operacao",
	},
	FieldDate: {
		"date", "data", "occurred_at", "timestamp", "created_at", "booking_date",
		"posted_at", "value_date", "dt", "data_da_venda", "data_venda", "data_compra",
		"data_movimento", "data_do_movimento", "data_lancamento", "data_pagamento",
		"data_transacao", "data_operacao", "data_da_operacao", "data_hora",
	},
	FieldDirection: {
		"direction", "type", "tipo", "credit_debit", "dc", "debit_credit", "natureza",
		"tipo_movimento", "tipo_lancamento", "tipo_transacao",
	},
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

	// creditDebit is set by ParseCSV for a file whose amount is split in a credit
	// and a debit column.
	creditDebit bool
	// deductions, when set, collects what a provider file says was kept in fees.
	deductions *deductions
	// ledger marks a file from the client's books rather than from a bank, where
	// debit and credit mean the opposite. See ErrLedgerDebitCredit and
	// ErrLedgerIndicator.
	ledger bool
	// file marks a JSON payload that is a whole file, not a push or a pull. The other
	// formats only come as files.
	file bool
	// dates, when set, reads the dates with slashes. Without it the day comes first.
	dates *slashDates
}

// csvDelimiters are the separators tried while looking for the header row.
// Semicolon comes first because that is what Excel configured for pt-BR writes.
var csvDelimiters = []rune{';', ',', '\t', '|'}

// maxCSVHeaderLines is how many non-empty leading lines are inspected for the
// header. Bank exports routinely put the account number, the period and a blank
// line before the column names; stopping at line one turns those files into a
// single-column error that reads as if the file were broken.
const maxCSVHeaderLines = 20

// csvHeaderChoice is the winning header line and delimiter found by scanning.
type csvHeaderChoice struct {
	offset    int
	line      int
	delimiter rune
	header    []string
	fields    int
	score     int
}

// ParseCSV reads a delimited file into records.
//
// It returns the records it could build plus one error per row it could not,
// instead of failing the whole file: a statement with 4000 rows and three
// unparseable ones is a normal month, and the operator needs the 3997.
//
// The parser scans the first lines for the real header (skipping account and
// period preambles), detects the delimiter rather than assuming a comma, and
// decodes Latin-1/Windows-1252 and UTF-16 exports before reading. None of those
// are edge cases for a Brazilian bank statement; they are the default shape of
// one.
func ParseCSV(r io.Reader, opts ParseOptions) ([]*Record, []error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, []error{fmt.Errorf("read csv: %w", err)}
	}
	raw = decodeStatementText(raw)

	choice, err := findCSVHeader(raw, opts.FieldMap)
	if err != nil {
		return nil, []error{fmt.Errorf("read header: %w", err)}
	}

	index, composite := resolveCSVHeader(choice.header, opts.FieldMap)
	if _, ok := index[FieldAmount]; !ok {
		credit, debit, ok := creditDebitColumns(choice.header, opts.FieldMap)
		if !ok {
			return nil, []error{&missingColumnError{FieldAmount}}
		}
		if opts.ledger && isAccountingCredit(choice.header[credit]) {
			return nil, []error{ErrLedgerDebitCredit}
		}
		index[columnCredit], index[columnDebit] = credit, debit
		opts.creditDebit = true
	}
	if _, ok := index[FieldDate]; !ok {
		return nil, []error{&missingColumnError{FieldDate}}
	}

	var indicator ledgerIndicator
	if opts.ledger && !opts.creditDebit {
		indicator = newLedgerIndicator(choice.header, index, opts.FieldMap)
	}

	export := newProviderExport(choice.header, index)

	reader := csv.NewReader(bytes.NewReader(raw[choice.offset:]))
	reader.Comma = choice.delimiter
	reader.FieldsPerRecord = -1 // validate per row so one ragged line does not abort the file
	reader.LazyQuotes = true    // bank exports quote inconsistently
	reader.TrimLeadingSpace = true

	header, err := reader.Read()
	if err != nil {
		return nil, []error{fmt.Errorf("read header: %w", err)}
	}

	var (
		records []*Record
		errs    []error
		// Line breaks inside cells so far. A spreadsheet shows such a row as one, so
		// they do not count towards the number the operator looks for.
		inside = breaksInside(header)
	)
	for {
		line, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			row := choice.line
			var parse *csv.ParseError
			if errors.As(err, &parse) {
				row = choice.line - 1 + parse.StartLine - inside
			}
			errs = append(errs, &RowError{Row: row, Err: err})
			continue
		}
		// The reader skips blank lines, so its position is the only one to trust.
		at, _ := reader.FieldPos(0)
		row := choice.line - 1 + at - inside
		inside += breaksInside(line)
		if allCellsEmpty(line) {
			continue
		}
		// A repeated header is a page break in the export, not a transaction.
		if sameHeaderRow(line, choice.header) {
			continue
		}
		// Opening/closing balance lines carry a date and an amount but are not
		// transactions. Matching them would let the proportional tolerance pair
		// a large balance with an unrelated entry.
		if descIdx, ok := index[FieldDescription]; ok && descIdx < len(line) && isBalanceSummary(line[descIdx]) {
			continue
		}
		if export.isBalance(line) {
			continue
		}
		// Ahead of anything else about the row: it condemns the file.
		if indicator.marks(line) {
			return nil, []error{ErrLedgerIndicator}
		}

		get := func(field string) (string, bool) {
			i, ok := index[field]
			if !ok || i >= len(line) {
				return "", false
			}
			if field == FieldDescription {
				return export.describe(line[i], line), true
			}
			return line[i], true
		}
		description, _ := get(FieldDescription)
		amount, _ := get(FieldAmount)
		credit, _ := get(columnCredit)
		debit, _ := get(columnDebit)
		if isEmptyBalance(description, amount, credit, debit) {
			continue
		}

		rec, err := buildRecord(get, opts)
		if err != nil {
			errs = append(errs, &RowError{Row: row, Err: err})
			continue
		}
		rec.anonymousID = anonymousID(rec, composite)
		opts.deductions.add(export, line, rec.Amount, opts)
		records = append(records, rec)
	}
	numberRepeats(records)
	return records, errs
}

func breaksInside(cells []string) int {
	n := 0
	for _, cell := range cells {
		n += strings.Count(cell, "\n")
	}
	return n
}

// findCSVHeader finds the header line. Composite names only count when no line will do
// without them, so they never move the header of a file that has a plain one.
func findCSVHeader(raw []byte, fieldMap map[string]string) (csvHeaderChoice, error) {
	choice, complete, err := scanCSVHeader(raw, fieldMap, mapCSVHeader)
	if err != nil || complete {
		return choice, err
	}
	withComposites := func(header []string, fieldMap map[string]string) map[string]int {
		index, _ := resolveCSVHeader(header, fieldMap)
		return index
	}
	if wider, complete, err := scanCSVHeader(raw, fieldMap, withComposites); err == nil && complete {
		return wider, nil
	}
	return choice, nil
}

// scanCSVHeader scans the leading lines for the first one that carries both the
// amount and date columns under any known alias or explicit field map. A line
// with the date and a credit and debit pair is the answer only when no line has a
// single amount: a statement may open with a summary of its credits and debits.
//
// Every candidate delimiter is tried for every candidate line: a preamble line
// can contain a comma while the table is semicolon-separated, so detecting the
// separator from the raw first line is not enough.
//
// complete says the line has what a statement needs; otherwise it is the closest.
func scanCSVHeader(raw []byte, fieldMap map[string]string, mapHeader func([]string, map[string]string) map[string]int) (choice csvHeaderChoice, complete bool, err error) {
	var best, split csvHeaderChoice
	found, foundSplit := false, false

	lineNo := 0
	scanned := 0
	for pos := 0; pos < len(raw) && scanned < maxCSVHeaderLines; {
		start := pos
		end := pos
		for end < len(raw) && raw[end] != '\n' && raw[end] != '\r' {
			end++
		}
		next := end
		if next < len(raw) && raw[next] == '\r' {
			next++
		}
		if next < len(raw) && raw[next] == '\n' {
			next++
		}
		lineNo++

		text := strings.TrimSpace(string(raw[start:end]))
		text = strings.TrimPrefix(text, "\uFEFF")
		if text != "" {
			scanned++
			for _, delimiter := range csvDelimiters {
				fields, ok := parseCSVHeaderLine(text, delimiter)
				if !ok || len(fields) == 0 {
					continue
				}
				index := mapHeader(fields, fieldMap)
				choice := csvHeaderChoice{
					offset:    start,
					line:      lineNo,
					delimiter: delimiter,
					header:    fields,
					fields:    len(fields),
					score:     len(index) * 10,
				}
				if _, ok := index[FieldAmount]; ok {
					choice.score += 5
				}
				if _, ok := index[FieldDate]; ok {
					choice.score += 5
				}
				if !found || choice.score > best.score ||
					(choice.score == best.score && choice.fields > best.fields) {
					best, found = choice, true
				}
				if _, hasDate := index[FieldDate]; hasDate && !foundSplit {
					if _, _, ok := creditDebitColumns(fields, fieldMap); ok {
						split, foundSplit = choice, true
					}
				}
			}
			if found {
				index := mapHeader(best.header, fieldMap)
				_, hasAmount := index[FieldAmount]
				_, hasDate := index[FieldDate]
				if hasAmount && hasDate {
					return best, true, nil
				}
			}
		}
		if next >= len(raw) {
			break
		}
		pos = next
	}
	if !found {
		return csvHeaderChoice{}, false, io.EOF
	}
	if foundSplit {
		return split, true, nil
	}
	return best, false, nil
}

// parseCSVHeaderLine parses a single physical line without failing the scan
// over malformed quoting; the real csv.Reader reports that later with a row.
func parseCSVHeaderLine(line string, delimiter rune) ([]string, bool) {
	reader := csv.NewReader(strings.NewReader(line))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	fields, err := reader.Read()
	if err != nil {
		return nil, false
	}
	return fields, true
}

func allCellsEmpty(line []string) bool {
	for _, cell := range line {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func sameHeaderRow(line, header []string) bool {
	if len(line) != len(header) {
		return false
	}
	for i := range line {
		if normalizeHeader(line[i]) != normalizeHeader(header[i]) {
			return false
		}
	}
	return true
}

// ParseJSON reads a JSON payload into records. It accepts either a bare array
// or an object whose RecordsPath holds the array, which covers the shape most
// payment APIs return.
func ParseJSON(r io.Reader, opts ParseOptions) ([]*Record, []error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, []error{fmt.Errorf("read json: %w", err)}
	}
	// JSON exports carry the same BOM and Windows-1252/UTF-16 encodings CSV
	// exports do; decode once on entry so the decoder sees UTF-8.
	decoder := json.NewDecoder(bytes.NewReader(decodeStatementText(raw)))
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

		if opts.ledger && opts.FieldMap[FieldDirection] == "" {
			if direction, ok := lookupJSON(obj, FieldDirection); ok && isDebitCredit(direction) {
				return nil, []error{ErrLedgerIndicator}
			}
		}

		get := func(field string) (string, bool) {
			return lookupJSON(obj, fieldPath(field, opts.FieldMap))
		}
		if opts.file {
			description, _ := get(FieldDescription)
			amount, _ := get(FieldAmount)
			if isEmptyBalance(description, amount) {
				continue
			}
		}

		rec, err := buildRecord(get, opts)
		if err != nil {
			errs = append(errs, fmt.Errorf("item %d: %w", i, err))
			continue
		}
		if !opts.file && !opts.ledger {
			if err := readPayment(obj, rec); err != nil {
				errs = append(errs, fmt.Errorf("item %d: %w", i, err))
				continue
			}
		}
		records = append(records, rec)
	}
	if opts.file {
		numberRepeats(records)
	}
	return records, errs
}

// readPayment reads which payment a pushed line is part of. Only a line that says what
// it is of the payment has one: payment_id alone has always been an identifier.
func readPayment(obj map[string]any, rec *Record) error {
	movement, _ := lookupJSON(obj, "movement")
	if movement = strings.ToLower(strings.TrimSpace(movement)); movement == "" {
		return nil
	}
	payment, _ := lookupJSON(obj, "payment_id")
	if !movementKinds[movement] {
		if strings.TrimSpace(payment) == "" {
			return nil // A field of the sender's own, with another meaning.
		}
		return fmt.Errorf("movement %q must be payment, fee, refund, dispute, payout or other", movement)
	}
	method, _ := lookupJSON(obj, "method")
	rec.Movement, rec.PaymentID, rec.Method = movement, strings.TrimSpace(payment), PaymentMethod(method)
	return nil
}

// buildRecord turns field access into a normalized record.
//
// The accessor indirection is what lets CSV and JSON share every rule below:
// the sign convention, the amount format, the date layouts and the identity
// fallback must not diverge between two formats that describe the same money.
func buildRecord(get func(field string) (string, bool), opts ParseOptions) (*Record, error) {
	var (
		amount    *big.Int
		amountErr error
	)
	if opts.creditDebit {
		amount, amountErr = parseCreditDebit(get, opts)
	} else {
		rawAmount, ok := get(FieldAmount)
		if !ok || strings.TrimSpace(rawAmount) == "" {
			return nil, fmt.Errorf("%w: %s is required", ErrEmptyValue, FieldAmount)
		}
		amount, amountErr = ParseAmount(rawAmount, opts.Precision, opts.AmountFormat)
	}
	var mismatch *AmountFormatError
	if errors.As(amountErr, &mismatch) {
		// Reported ahead of a bad date: this one condemns the file, and a row
		// error about the date would hide it.
		return nil, amountErr
	}

	rawDate, ok := get(FieldDate)
	if !ok || strings.TrimSpace(rawDate) == "" {
		return nil, fmt.Errorf("%w: %s is required", ErrEmptyValue, FieldDate)
	}
	readDate := ParseTime
	if opts.dates != nil {
		readDate = opts.dates.parse
	}
	occurredAt, err := readDate(rawDate)
	if err != nil {
		return nil, err
	}

	if amountErr != nil {
		return nil, amountErr
	}

	// A declared direction overrides the sign the provider happened to send, but not
	// the column the money was written in: when those two disagree, neither is safe.
	if rawDir, ok := get(FieldDirection); ok {
		if applied, err := applyDirection(amount, rawDir); err != nil {
			return nil, err
		} else if applied != nil && opts.creditDebit && applied.Cmp(amount) != 0 {
			return nil, fmt.Errorf("%w: direction %q contradicts the credit or debit column", ErrAmountSign, strings.TrimSpace(rawDir))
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

	derived := externalID == ""
	if derived {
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
		derivedID:   derived,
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

	// A date-only export (the common case) used to try six layouts before
	// reaching dd/mm/yyyy, allocating a ParseError per miss. Shape-match the
	// common layouts first; the full loop below still handles everything else.
	switch len(s) {
	case 10:
		switch {
		case s[2] == '/' && s[5] == '/':
			if t, err := time.Parse("02/01/2006", s); err == nil {
				return t, nil
			}
		case s[4] == '-' && s[7] == '-':
			if t, err := time.Parse("2006-01-02", s); err == nil {
				return t, nil
			}
		case s[2] == '-' && s[5] == '-':
			if t, err := time.Parse("02-01-2006", s); err == nil {
				return t, nil
			}
		}
	case 19:
		switch {
		case s[2] == '/' && s[5] == '/' && s[10] == ' ':
			if t, err := time.Parse("02/01/2006 15:04:05", s); err == nil {
				return t, nil
			}
		case s[4] == '-' && s[7] == '-' && s[10] == ' ':
			if t, err := time.Parse("2006-01-02 15:04:05", s); err == nil {
				return t, nil
			}
		case s[4] == '-' && s[7] == '-' && s[10] == 'T':
			if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
				return t, nil
			}
		}
	case 8:
		digits := true
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				digits = false
				break
			}
		}
		if digits {
			if t, err := time.Parse("20060102", s); err == nil {
				return t, nil
			}
		}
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

// missingColumnError says a table has no column for a field it cannot do without.
type missingColumnError struct{ field string }

func (e *missingColumnError) Error() string {
	return fmt.Sprintf("required column %q not found", e.field)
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

// headerAccents is compiled once. normalizeHeader runs for every cell of
// every row to skip repeated header lines; building a Replacer per call was
// hundreds of megabytes of garbage on a 10k-line statement.
var headerAccents = strings.NewReplacer(
	"á", "a", "à", "a", "ã", "a", "â", "a",
	"é", "e", "ê", "e", "í", "i", "ó", "o",
	"ô", "o", "õ", "o", "ú", "u", "ç", "c",
)

// normalizeHeader folds case, spaces, accents and punctuation so "Valor (R$)"
// and "valor" are the same column.
func normalizeHeader(h string) string {
	h = withoutQualifiers(strings.ToLower(strings.TrimSpace(h)))
	h = headerAccents.Replace(h)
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

// withoutQualifiers drops what is in parentheses. Qualifiers such as "(R$)", "(BRL)" or
// "(dd/mm/aaaa)" name the format of the column, not a different column. Dropping them
// keeps "Valor (R$)" and "Valor" identical instead of inventing a "valor_r" field
// nobody aliases.
func withoutQualifiers(h string) string {
	for {
		open := strings.IndexByte(h, '(')
		if open < 0 {
			return h
		}
		relative := strings.IndexByte(h[open:], ')')
		if relative < 0 {
			return h
		}
		h = h[:open] + h[open+relative+1:]
	}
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

// decodeStatementText turns a statement file into UTF-8.
//
// Spreadsheet and bank exports in Brazil are routinely Windows-1252 (the
// "Latin-1" option in Excel) or UTF-16 (what Excel's Unicode text export
// writes). The bytes stay readable until something tries to validate them as
// UTF-8 or put them in JSON — and then every accented description silently
// becomes a replacement character. Decoding once, on entry, keeps the rest of
// the pipeline on a single encoding.
func decodeStatementText(data []byte) []byte {
	// A UTF-8 BOM is valid UTF-8 but would become part of the first header.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(data) {
		return data
	}
	// BOMOverride recognises UTF-16 LE/BE and UTF-8 BOMs and otherwise falls
	// back to Windows-1252, which covers both Latin-1 and cp1252 exports.
	decoded, _, err := transform.Bytes(unicode.BOMOverride(charmap.Windows1252.NewDecoder()), data)
	if err != nil {
		return data
	}
	return bytes.TrimPrefix(decoded, []byte{0xEF, 0xBB, 0xBF})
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
	// StripeBaseURL overrides the balance-transactions endpoint for a sandbox or
	// stub. Operator-owned, never reachable from a source.
	StripeBaseURL string
	// MercadoPagoBaseURL overrides the Mercado Pago API endpoint for a sandbox
	// or stub. Operator-owned, never reachable from a source.
	MercadoPagoBaseURL string
	// PagarMeBaseURL overrides the Pagar.me API endpoint for a sandbox or stub.
	// Operator-owned, never reachable from a source.
	PagarMeBaseURL string
	// AsaasBaseURL overrides the Asaas API endpoint for a sandbox or stub.
	// Operator-owned, never reachable from a source.
	AsaasBaseURL string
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
	if src.Kind == KindStripe {
		return p.fetchStripe(ctx, src, from, to)
	}
	if src.Kind == KindMercadoPago {
		return p.fetchMercadoPago(ctx, src, from, to)
	}
	if src.Kind == KindPagarMe {
		return p.fetchPagarMe(ctx, src, from, to)
	}
	if src.Kind == KindAsaas {
		return p.fetchAsaas(ctx, src, from, to)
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
		// The guard runs twice: on the URL the operator configured and on the
		// address the connection is actually made to, after DNS resolution. The
		// second check is what stops a public-looking name that resolves to
		// loopback, and it re-runs on every redirect hop.
		client = netguard.NewClient(netguard.Options{
			Timeout:      timeout,
			AllowedHosts: src.Config.AllowedHosts,
			MaxRedirects: 3,
		})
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

	data, err := readProviderBody(target.Host, resp.Body)
	if err != nil {
		return nil, nil, err
	}
	records, rowErrs := ParseJSON(bytes.NewReader(data), ParseOptions{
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
	_, err := netguard.ValidateURL(target.String(), allowed, false)
	return err
}
