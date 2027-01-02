package reconciliation

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// LocalFile is one file handed to the offline reconcile: the name (used for
// format detection and error messages), the bytes, and an optional column map
// for headers the aliases do not cover.
//
// It is bytes rather than a path on purpose: the CLI reads the file and the
// browser build gets the bytes from a FileReader, and both then call the same
// function. Two entry points, one implementation of "bytes in, report out".
type LocalFile struct {
	Name        string
	Data        []byte
	FieldMap    map[string]string
	RecordsPath string
}

// ReconcileLocalFiles parses two files and runs the same pure-domain matcher
// and exception detector as the server, so a report produced in the browser
// cannot disagree with one produced by the CLI.
func ReconcileLocalFiles(statement, ledger LocalFile, opts LocalOptions, amountFormat string) (*LocalReport, error) {
	// Resolve the defaults before parsing: parseLocalFile needs the precision
	// and currency, and the zero value of LocalOptions promises the same
	// defaults the server uses.
	opts = opts.withDefaults()
	var statementKept, ledgerKept deductions
	statementRecords, statementErrs, err := parseLocalFile(statement, "extrato", "local_statement", opts, amountFormat, false, &statementKept)
	if err != nil {
		return nil, err
	}
	if len(statementRecords) == 0 {
		return nil, fmt.Errorf(opts.Language.T("extrato %s não tem nenhum registro utilizável"), statement.Name)
	}
	ledgerRecords, ledgerErrs, err := parseLocalFile(ledger, "livro", "local_ledger", opts, amountFormat, true, &ledgerKept)
	if err != nil {
		return nil, err
	}
	return ReconcileLocal(LocalInput{
		StatementName:   statement.Name,
		LedgerName:      ledger.Name,
		Statement:       statementRecords,
		Ledger:          ledgerRecords,
		StatementErrors: statementErrs,
		LedgerErrors:    ledgerErrs,
		StatementNote:   statementKept.note(opts.Precision, opts.Currency, opts.Language),
		LedgerNote:      ledgerKept.note(opts.Precision, opts.Currency, opts.Language),
		Options:         opts,
	})
}

// ReadStatement reads a bank statement in reais, in any format ReconcileLocalFiles takes. The
// errors are of the rows it could not read; err is of a file with nothing to read.
func ReadStatement(file LocalFile) (records []*Record, rows []error, err error) {
	return parseLocalFile(file, "extrato", "statement", LocalOptions{Currency: "BRL", Precision: 100}.withDefaults(), "", false, nil)
}

// parseLocalFile reads a file, and reads it again when its dates turn out to have the month
// first. label is "extrato" or "livro".
func parseLocalFile(file LocalFile, label, sourceID string, opts LocalOptions, amountFormat string, isLedger bool, kept *deductions) ([]*Record, []error, error) {
	label = opts.Language.T(label)
	if opts.Language != English && opts.Dates == DatesAuto {
		return readLocalFile(file, label, sourceID, opts, amountFormat, isLedger, kept, nil)
	}
	dates := &slashDates{monthFirst: opts.Dates == DatesMonthFirst}
	records, rows, err := readLocalFile(file, label, sourceID, opts, amountFormat, isLedger, kept, dates)
	if opts.Dates != DatesAuto {
		return records, rows, err
	}
	again, clear := dates.settle()
	if !clear {
		return nil, nil, dates.explain(opts.Language, label, file.Name)
	}
	if again {
		if kept != nil {
			*kept = deductions{}
		}
		return readLocalFile(file, label, sourceID, opts, amountFormat, isLedger, kept, &slashDates{monthFirst: true})
	}
	return records, rows, err
}

func readLocalFile(file LocalFile, label, sourceID string, opts LocalOptions, amountFormat string, isLedger bool, kept *deductions, dates *slashDates) ([]*Record, []error, error) {
	l := opts.Language
	format := detectLocalFormat(file.Name, file.Data)
	declared := amountFormat != "" && amountFormat != "auto"
	parseOpts := ParseOptions{
		SourceID:    sourceID,
		IngestID:    "local",
		Currency:    opts.Currency,
		Precision:   opts.Precision,
		FieldMap:    file.FieldMap,
		RecordsPath: file.RecordsPath,
		ledger:      isLedger,
		file:        true,
		deductions:  kept,
		dates:       dates,
	}

	var (
		records []*Record
		errs    []error
	)
	switch format {
	case "pdf":
		records, errs = ParsePDF(bytes.NewReader(file.Data), parseOpts)
		var refused *PDFError
		if len(errs) == 1 && errors.As(errs[0], &refused) {
			return nil, nil, fmt.Errorf("%s %s: %s", label, file.Name, refused.explain(l))
		}
	case "xls", "xlsx":
		var (
			csvData []byte
			chosen  string
			xerr    error
		)
		if format == "xls" {
			csvData, chosen, xerr = xlsLocalCSV(file.Data, parseOpts, amountFormat)
		} else {
			csvData, chosen, xerr = xlsxLocalCSV(file.Data, parseOpts, amountFormat)
		}
		if xerr != nil {
			if errors.Is(xerr, ErrAmountFormatAmbiguous) {
				return nil, nil, fmt.Errorf(l.T("%s %s (%s): não foi possível decidir o separador dos valores na precisão %d "+
					"(um separador seguido de 3 dígitos pode ser milhar ou casa decimal); informe --amount-format (plain, br ou us)"),
					label, file.Name, format, parseOpts.Precision)
			}
			return nil, nil, fmt.Errorf("%s %s (%s): %w", label, file.Name, format, xerr)
		}
		parseOpts.AmountFormat = chosen
		records, errs = ParseCSV(bytes.NewReader(csvData), parseOpts)
	default:
		if amountFormat == "" || amountFormat == "auto" {
			detected, derr := DetectAmountFormat(format, file.Data, parseOpts)
			if derr != nil {
				return nil, nil, fmt.Errorf(l.T("%s %s (%s): não foi possível decidir o separador dos valores na precisão %d "+
					"(um separador seguido de 3 dígitos pode ser milhar ou casa decimal); informe --amount-format (plain, br ou us)"),
					label, file.Name, format, parseOpts.Precision)
			}
			amountFormat = detected
		}
		parseOpts.AmountFormat = amountFormat

		switch format {
		case "json":
			records, errs = ParseJSON(bytes.NewReader(file.Data), parseOpts)
		case "ofx":
			records, errs = ParseOFX(bytes.NewReader(file.Data), parseOpts)
		default:
			records, errs = ParseCSV(bytes.NewReader(file.Data), parseOpts)
		}
	}

	if len(errs) == 1 && errors.Is(errs[0], ErrLedgerDebitCredit) {
		return nil, nil, fmt.Errorf(l.T("%s %s (%s): as colunas Débito e Crédito não dizem se o dinheiro entrou ou saiu, "+
			"porque na contabilidade um débito na conta do banco é entrada e no extrato é saída; "+
			"use uma coluna de valor com sinal (negativo para saída) ou as colunas Entrada e Saída, "+
			"ou, no comando, indique a coluna de valor com --ledger-map amount=NOME_DA_COLUNA"),
			label, file.Name, format)
	}
	if len(errs) == 1 && errors.Is(errs[0], ErrLedgerIndicator) {
		return nil, nil, fmt.Errorf(l.T("%s %s (%s): a indicação D/C (débito ou crédito) não diz se o dinheiro entrou ou saiu, "+
			"porque na contabilidade um débito na conta do banco é entrada e no extrato é saída; "+
			"use uma coluna de valor com sinal (negativo para saída) e retire a indicação, ou troque D e C por Entrada ou Saída, "+
			"ou, no comando, se no seu arquivo débito for saída, confirme com --ledger-map direction=NOME_DA_COLUNA"),
			label, file.Name, format)
	}
	var missing *missingColumnError
	if len(errs) == 1 && errors.As(errs[0], &missing) {
		return nil, nil, missing.explain(l, label, file.Name, isLedger)
	}
	for _, rowErr := range errs {
		var mismatch *AmountFormatError
		if !errors.As(rowErr, &mismatch) {
			continue
		}
		origin := l.T("detectado no arquivo; informe --amount-format se ele estiver errado")
		if declared {
			origin = l.T("declarado")
		}
		return nil, nil, fmt.Errorf(l.T("%s %s (%s): arquivo recusado por inteiro, porque o valor %q contradiz o formato %s (%s): %w"),
			label, file.Name, format, mismatch.Value, mismatch.Format, origin, rowErr)
	}
	if len(errs) > 0 && len(records) == 0 {
		return nil, nil, fmt.Errorf(l.T("%s %s (%s): nenhum registro utilizável (%d erro(s) de leitura): %s"),
			label, file.Name, format, len(errs), summarizeLocalErrors(l, errs))
	}
	return records, errs, nil
}

func detectLocalFormat(name string, data []byte) string {
	if bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) || strings.EqualFold(filepath.Ext(name), ".pdf") {
		return "pdf"
	}
	// ZIP and OLE containers are binary: check before decoding as text, so an
	// .xlsx renamed to .bin or a .bin renamed to .xlsx still lands right.
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return "xlsx"
	}
	if bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		return "xls"
	}
	text := sniffLocalText(data)
	if text != "" {
		switch text[0] {
		case '{', '[':
			return "json"
		}
	}
	head := text
	if len(head) > 2048 {
		head = head[:2048]
	}
	upper := strings.ToUpper(head)
	if strings.Contains(upper, "OFXHEADER") || strings.Contains(upper, "<OFX") {
		return "ofx"
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ofx", ".qfx":
		return "ofx"
	case ".json":
		return "json"
	case ".xlsx":
		return "xlsx"
	case ".xls":
		return "xls"
	case ".csv", ".tsv", ".txt":
		return "csv"
	}
	return "csv"
}

// sniffLocalText returns a leading UTF-8 view of the file for format
// detection. UTF-16 exports are decoded here because their BOM bytes otherwise
// hide the first character from every content check.
func sniffLocalText(data []byte) string {
	if len(data) >= 2 {
		switch {
		case data[0] == 0xFF && data[1] == 0xFE:
			return strings.TrimSpace(decodeUTF16Prefix(data[2:], binary.LittleEndian))
		case data[0] == 0xFE && data[1] == 0xFF:
			return strings.TrimSpace(decodeUTF16Prefix(data[2:], binary.BigEndian))
		}
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	// Format detection only needs the opening bytes; copying a 50 MB export into
	// a string to look at its first character is waste, and in wasm it doubles
	// the heap footprint for nothing.
	if len(data) > sniffLimit {
		data = data[:sniffLimit]
	}
	return strings.TrimSpace(string(data))
}

const sniffLimit = 4096

func decodeUTF16Prefix(data []byte, order binary.ByteOrder) string {
	const maxBytes = 4096
	if len(data) > maxBytes {
		data = data[:maxBytes]
	}
	if len(data)%2 != 0 {
		data = data[:len(data)-1]
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[i*2:])
	}
	return string(utf16.Decode(units))
}

func summarizeLocalErrors(l Language, errs []error) string {
	const max = 3
	parts := make([]string, 0, max+1)
	for i, err := range errs {
		if i >= max {
			break
		}
		parts = append(parts, err.Error())
	}
	if len(errs) > max {
		parts = append(parts, fmt.Sprintf(l.T("e mais %d"), len(errs)-max))
	}
	return strings.Join(parts, "; ")
}

// explain is the same news for whoever chose the file.
func (e *missingColumnError) explain(l Language, label, name string, isLedger bool) error {
	column, flag := "valor", "--statement-map"
	if e.field == FieldDate {
		column = "data"
	}
	if isLedger {
		flag = "--ledger-map"
	}
	return fmt.Errorf(l.T("%s %s: não achei a coluna de %s. O arquivo precisa de uma coluna de data e uma de valor; "+
		"se ela tem outro nome, mude o cabeçalho ou, no comando, use %s %s=NOME_DA_COLUNA"), label, name, l.T(column), flag, e.field)
}
