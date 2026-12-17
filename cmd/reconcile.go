package main

// Local reconciliation from the command line.
//
// `tract reconcile extrato.csv ledger.csv` is the two-minute first try: two
// files in, one self-contained HTML report out, no PostgreSQL, no Redis, no
// account to create. It uses the same pure-domain matcher and exception
// detector as the server, so the local report cannot disagree with the product
// about whether a pair matches or why a line is missing.
//
// Like `tract dsl`, the command overrides the root's persistent pre-run so the
// configuration file and database are never loaded.

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/spf13/cobra"
)

const defaultReconcileReportPath = "reconciliation-report.html"

type reconcileOptions struct {
	currency             string
	precision            int
	amountFormat         string
	window               time.Duration
	tolerance            string
	minScore             int
	autoScore            int
	groups               bool
	maxGroupSize         int
	outPath              string
	jsonPath             string
	failOn               string
	statementMap         map[string]string
	ledgerMap            map[string]string
	statementRecordsPath string
	ledgerRecordsPath    string
	now                  func() time.Time
}

func reconcileCommand() *cobra.Command {
	opts := reconcileOptions{}
	cmd := &cobra.Command{
		Use:   "reconcile <statement> <ledger>",
		Short: "Reconcile a statement and a ledger file locally and write an HTML report",
		Long: `Reconcile a bank or provider statement against a ledger export without a database.

The file formats (CSV, TSV, JSON, OFX) and the amount separator convention are
detected from the files themselves. Portuguese headers such as "Data da venda",
"Valor (R$)" and "Descrição" are understood without a field map; use
--statement-map and --ledger-map (canonical=column) for anything else.`,
		Args: cobra.ExactArgs(2),
		// Offline: no config file, database or Redis from the root command.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		SilenceUsage:      true,
		SilenceErrors:     true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runReconcile(cmd, args[0], args[1], opts)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&opts.currency, "currency", "BRL", "Currency used when a file has no currency column")
	flags.IntVar(&opts.precision, "precision", 100, "Minor-unit precision, a power of ten (1, 100, 1000, ...)")
	flags.StringVar(&opts.amountFormat, "amount-format", "auto", "Amount separator convention: auto, plain, br or us")
	flags.DurationVar(&opts.window, "window", 168*time.Hour, "Maximum date distance for a match")
	flags.StringVar(&opts.tolerance, "tolerance", "0", "Accepted absolute amount difference, in major units (plain format)")
	flags.IntVar(&opts.minScore, "min-score", reconciliation.DefaultMinScore, "Minimum score for a proposed match")
	flags.IntVar(&opts.autoScore, "auto-score", reconciliation.DefaultAutoScore, "Score at which a match is accepted automatically")
	flags.BoolVar(&opts.groups, "groups", false, "Allow one statement line to match a group of ledger entries")
	flags.IntVar(&opts.maxGroupSize, "max-group-size", reconciliation.DefaultMaxGroup, "Maximum ledger entries in a grouped match")
	flags.StringVarP(&opts.outPath, "out", "o", defaultReconcileReportPath, "HTML report path, or - for stdout")
	flags.StringVar(&opts.jsonPath, "json", "", "Also write the report as JSON to this path, or - for stdout")
	flags.StringVar(&opts.failOn, "fail-on", "none", "Exit non-zero when findings reach this severity: none, high, medium or low")
	flags.StringToStringVar(&opts.statementMap, "statement-map", nil, "Map statement columns to canonical fields (canonical=column)")
	flags.StringToStringVar(&opts.ledgerMap, "ledger-map", nil, "Map ledger columns to canonical fields (canonical=column)")
	flags.StringVar(&opts.statementRecordsPath, "statement-records-path", "", "Path to the records array inside a JSON statement")
	flags.StringVar(&opts.ledgerRecordsPath, "ledger-records-path", "", "Path to the records array inside a JSON ledger")

	return cmd
}

type parsedReconcileFile struct {
	format       string
	amountFormat string
	records      []*reconciliation.Record
	rowErrors    []error
}

func runReconcile(cmd *cobra.Command, statementPath, ledgerPath string, opts reconcileOptions) error {
	if err := normalizeReconcileOptions(&opts); err != nil {
		return err
	}

	tolerance, err := reconciliation.ParseAmount(opts.tolerance, opts.precision, reconciliation.FormatPlain)
	if err != nil {
		return fmt.Errorf("--tolerance inválido: %w", err)
	}
	if tolerance.Sign() < 0 {
		return errors.New("--tolerance não pode ser negativo")
	}

	statementData, err := os.ReadFile(statementPath)
	if err != nil {
		return fmt.Errorf("ler extrato %s: %w", statementPath, err)
	}
	ledgerData, err := os.ReadFile(ledgerPath)
	if err != nil {
		return fmt.Errorf("ler livro %s: %w", ledgerPath, err)
	}

	statementFile, err := parseReconcileInput(statementPath, "extrato", "local_statement", statementData, opts, opts.statementMap, opts.statementRecordsPath)
	if err != nil {
		return err
	}
	ledgerFile, err := parseReconcileInput(ledgerPath, "livro", "local_ledger", ledgerData, opts, opts.ledgerMap, opts.ledgerRecordsPath)
	if err != nil {
		return err
	}
	if len(statementFile.records) == 0 {
		return fmt.Errorf("extrato %s não tem nenhum registro utilizável", statementPath)
	}

	now := time.Now
	if opts.now != nil {
		now = opts.now
	}
	report, err := reconciliation.ReconcileLocal(reconciliation.LocalInput{
		StatementName:   statementPath,
		LedgerName:      ledgerPath,
		Statement:       statementFile.records,
		Ledger:          ledgerFile.records,
		StatementErrors: statementFile.rowErrors,
		LedgerErrors:    ledgerFile.rowErrors,
		Options: reconciliation.LocalOptions{
			Currency:     opts.currency,
			Precision:    opts.precision,
			Tolerance:    tolerance,
			Window:       opts.window,
			MinScore:     opts.minScore,
			AutoScore:    opts.autoScore,
			AllowGroups:  opts.groups,
			MaxGroupSize: opts.maxGroupSize,
			Now:          now().UTC(),
		},
	})
	if err != nil {
		return err
	}

	htmlBytes, err := reconciliation.RenderLocalReportHTML(report)
	if err != nil {
		return fmt.Errorf("gerar relatório HTML: %w", err)
	}
	jsonBytes, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("gerar relatório JSON: %w", err)
	}
	jsonBytes = append(jsonBytes, '\n')

	stdout := cmd.OutOrStdout()
	stderr := cmd.ErrOrStderr()
	usesStdout := opts.outPath == "-" || opts.jsonPath == "-"

	if opts.outPath == "-" {
		if _, err := stdout.Write(htmlBytes); err != nil {
			return fmt.Errorf("escrever HTML na saída padrão: %w", err)
		}
	} else if err := os.WriteFile(opts.outPath, htmlBytes, 0o644); err != nil {
		return fmt.Errorf("escrever relatório HTML %s: %w", opts.outPath, err)
	}

	if opts.jsonPath == "-" {
		if _, err := stdout.Write(jsonBytes); err != nil {
			return fmt.Errorf("escrever JSON na saída padrão: %w", err)
		}
	} else if opts.jsonPath != "" {
		if err := os.WriteFile(opts.jsonPath, jsonBytes, 0o644); err != nil {
			return fmt.Errorf("escrever relatório JSON %s: %w", opts.jsonPath, err)
		}
	}

	summaryOut := stdout
	if usesStdout {
		// stdout carries the artifact; the summary moves to stderr so pipes
		// stay clean.
		summaryOut = stderr
	}
	if err := writeReconcileSummary(summaryOut, report, opts); err != nil {
		return err
	}
	return reconcileFailOnError(report, opts.failOn)
}

func normalizeReconcileOptions(opts *reconcileOptions) error {
	opts.currency = strings.ToUpper(strings.TrimSpace(opts.currency))
	if opts.currency == "" {
		return errors.New("--currency não pode ser vazio")
	}
	if !isDecimalPowerOfTen(opts.precision) {
		return fmt.Errorf("--precision deve ser uma potência de 10 (1, 100, 1000, ...); recebido %d", opts.precision)
	}
	opts.amountFormat = strings.ToLower(strings.TrimSpace(opts.amountFormat))
	switch opts.amountFormat {
	case "auto", reconciliation.FormatPlain, reconciliation.FormatBR, reconciliation.FormatUS:
	default:
		return fmt.Errorf("--amount-format deve ser auto, plain, br ou us; recebido %q", opts.amountFormat)
	}
	if opts.window <= 0 {
		return errors.New("--window deve ser maior que zero")
	}
	if opts.minScore < 1 || opts.minScore > 100 {
		return fmt.Errorf("--min-score deve estar entre 1 e 100; recebido %d", opts.minScore)
	}
	if opts.autoScore < 1 || opts.autoScore > 100 {
		return fmt.Errorf("--auto-score deve estar entre 1 e 100; recebido %d", opts.autoScore)
	}
	if opts.autoScore < opts.minScore {
		return fmt.Errorf("--auto-score (%d) não pode ser menor que --min-score (%d)", opts.autoScore, opts.minScore)
	}
	if opts.maxGroupSize < 1 {
		return fmt.Errorf("--max-group-size deve ser pelo menos 1; recebido %d", opts.maxGroupSize)
	}
	if opts.groups && opts.maxGroupSize < 2 {
		return errors.New("com --groups, --max-group-size deve ser pelo menos 2")
	}
	opts.failOn = strings.ToLower(strings.TrimSpace(opts.failOn))
	switch opts.failOn {
	case "none", "high", "medium", "low":
	default:
		return fmt.Errorf("--fail-on deve ser none, high, medium ou low; recebido %q", opts.failOn)
	}
	if strings.TrimSpace(opts.outPath) == "" {
		return errors.New("--out não pode ser vazio")
	}
	if opts.jsonPath != "" && strings.TrimSpace(opts.jsonPath) == "" {
		return errors.New("--json não pode ser vazio")
	}
	if opts.outPath == "-" && opts.jsonPath == "-" {
		return errors.New("--out - e --json - não podem escrever ambos na saída padrão")
	}
	if opts.outPath != "-" && opts.jsonPath != "" && opts.jsonPath != "-" && sameReconcilePath(opts.outPath, opts.jsonPath) {
		return errors.New("--out e --json apontam para o mesmo arquivo")
	}

	statementMap, err := validateReconcileFieldMap("--statement-map", opts.statementMap)
	if err != nil {
		return err
	}
	ledgerMap, err := validateReconcileFieldMap("--ledger-map", opts.ledgerMap)
	if err != nil {
		return err
	}
	opts.statementMap = statementMap
	opts.ledgerMap = ledgerMap
	return nil
}

func isDecimalPowerOfTen(p int) bool {
	if p < 1 || p > 1_000_000_000 {
		return false
	}
	for p > 1 {
		if p%10 != 0 {
			return false
		}
		p /= 10
	}
	return true
}

func validateReconcileFieldMap(flag string, fields map[string]string) (map[string]string, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	valid := map[string]bool{
		reconciliation.FieldExternalID:  true,
		reconciliation.FieldReference:   true,
		reconciliation.FieldAmount:      true,
		reconciliation.FieldCurrency:    true,
		reconciliation.FieldDescription: true,
		reconciliation.FieldDate:        true,
		reconciliation.FieldDirection:   true,
	}
	out := make(map[string]string, len(fields))
	for rawKey, value := range fields {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		if !valid[key] {
			return nil, fmt.Errorf("%s: campo canônico desconhecido %q (válidos: external_id, reference, amount, currency, description, date, direction)", flag, rawKey)
		}
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("%s: o campo %q precisa de um nome de coluna", flag, key)
		}
		out[key] = value
	}
	return out, nil
}

func sameReconcilePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	absA, absB = filepath.Clean(absA), filepath.Clean(absB)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(absA, absB)
	}
	return absA == absB
}

// detectReconcileFormat looks at the content first and the extension second.
// Content matters because a bank routinely sends OFX as .txt and an export tool
// names JSON .txt; the extension is only a tie-breaker.
func detectReconcileFormat(path string, data []byte) string {
	text := sniffReconcileText(data)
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
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ofx", ".qfx":
		return "ofx"
	case ".json":
		return "json"
	case ".csv", ".tsv", ".txt":
		return "csv"
	}
	return "csv"
}

// sniffReconcileText returns a leading UTF-8 view of the file for format
// detection. UTF-16 exports are decoded here because their BOM bytes otherwise
// hide the first character from every content check.
func sniffReconcileText(data []byte) string {
	if len(data) >= 2 {
		switch {
		case data[0] == 0xFF && data[1] == 0xFE:
			return strings.TrimSpace(decodeUTF16Prefix(data[2:], binary.LittleEndian))
		case data[0] == 0xFE && data[1] == 0xFF:
			return strings.TrimSpace(decodeUTF16Prefix(data[2:], binary.BigEndian))
		}
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	return strings.TrimSpace(string(data))
}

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

func parseReconcileInput(path, label, sourceID string, data []byte, opts reconcileOptions, fieldMap map[string]string, recordsPath string) (*parsedReconcileFile, error) {
	format := detectReconcileFormat(path, data)
	parseOpts := reconciliation.ParseOptions{
		SourceID:    sourceID,
		IngestID:    "local",
		Currency:    opts.currency,
		Precision:   opts.precision,
		FieldMap:    fieldMap,
		RecordsPath: recordsPath,
	}

	amountFormat := opts.amountFormat
	if amountFormat == "auto" {
		amountFormat = reconciliation.DetectAmountFormat(format, data, parseOpts)
	}
	parseOpts.AmountFormat = amountFormat

	var (
		records []*reconciliation.Record
		errs    []error
	)
	switch format {
	case "json":
		records, errs = reconciliation.ParseJSON(bytes.NewReader(data), parseOpts)
	case "ofx":
		records, errs = reconciliation.ParseOFX(bytes.NewReader(data), parseOpts)
	default:
		records, errs = reconciliation.ParseCSV(bytes.NewReader(data), parseOpts)
	}

	if len(errs) > 0 && len(records) == 0 {
		return nil, fmt.Errorf("%s %s (%s): nenhum registro utilizável (%d erro(s) de leitura): %s",
			label, path, format, len(errs), summarizeReconcileErrors(errs))
	}
	return &parsedReconcileFile{
		format:       format,
		amountFormat: amountFormat,
		records:      records,
		rowErrors:    errs,
	}, nil
}

func summarizeReconcileErrors(errs []error) string {
	const max = 3
	parts := make([]string, 0, max+1)
	for i, err := range errs {
		if i >= max {
			break
		}
		parts = append(parts, err.Error())
	}
	if len(errs) > max {
		parts = append(parts, fmt.Sprintf("e mais %d", len(errs)-max))
	}
	return strings.Join(parts, "; ")
}

func writeReconcileSummary(w io.Writer, report *reconciliation.LocalReport, opts reconcileOptions) error {
	currency := report.Config.Currency
	outLabel := opts.outPath
	if outLabel == "-" {
		outLabel = "saída padrão"
	}
	lines := []string{
		"Conciliação local concluída",
		fmt.Sprintf("  extrato: %d linha(s), %d rejeitada(s), total %s",
			report.Statement.Records, report.Statement.Rejected, reconciliation.FormatLocalMoney(report.Statement.Total, currency)),
		fmt.Sprintf("  livro: %d lançamento(s), %d rejeitado(s), total %s",
			report.Ledger.Records, report.Ledger.Rejected, reconciliation.FormatLocalMoney(report.Ledger.Total, currency)),
		fmt.Sprintf("  conciliados: %d · revisar: %d · ambíguos: %d · sem par no extrato: %d · sem extrato no livro: %d",
			report.Stats.Matched, report.Stats.Review, report.Stats.Ambiguous, report.Stats.Unmatched, report.Stats.Orphans),
		fmt.Sprintf("  divergências: %d (alta %d · média %d · baixa %d)",
			report.Stats.Findings, report.Stats.FindingsHigh, report.Stats.FindingsMedium, report.Stats.FindingsLow),
		fmt.Sprintf("  relatório HTML: %s", outLabel),
	}
	if opts.jsonPath != "" {
		jsonLabel := opts.jsonPath
		if jsonLabel == "-" {
			jsonLabel = "saída padrão"
		}
		lines = append(lines, fmt.Sprintf("  relatório JSON: %s", jsonLabel))
	}
	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))
	return err
}

func reconcileFailOnError(report *reconciliation.LocalReport, failOn string) error {
	if failOn == "none" {
		return nil
	}
	threshold := reconcileSeverityRank(failOn)
	count := 0
	for _, finding := range report.Findings {
		if reconcileSeverityRank(finding.Severity) >= threshold {
			count++
		}
	}
	if count == 0 {
		return nil
	}
	return fmt.Errorf("conciliação falhou: %d divergência(s) com gravidade %s ou superior", count, failOn)
}

func reconcileSeverityRank(severity string) int {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case reconciliation.SeverityHigh:
		return 3
	case reconciliation.SeverityMedium:
		return 2
	case reconciliation.SeverityLow:
		return 1
	default:
		return 0
	}
}
