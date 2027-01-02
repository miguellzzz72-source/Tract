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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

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
	tolerancePercent     string
	minScore             int
	autoScore            int
	groups               bool
	requireReference     bool
	maxGroupSize         int
	outPath              string
	jsonPath             string
	failOn               string
	statementMap         map[string]string
	ledgerMap            map[string]string
	statementRecordsPath string
	ledgerRecordsPath    string
	contractPath         string
	lang                 string
	dates                string
	now                  func() time.Time
}

func reconcileCommand() *cobra.Command {
	opts := reconcileOptions{}
	cmd := &cobra.Command{
		Use:   "reconcile <statement> <ledger>",
		Short: "Reconcile a statement and a ledger file locally and write an HTML report",
		Long: `Reconcile a bank or provider statement against a ledger export without a database.

The file formats (CSV, TSV, JSON, OFX, XLSX, XLS) and the amount separator convention are
detected from the files themselves. Portuguese headers such as "Data da venda",
"Valor (R$)" and "Descrição" are understood without a field map; use
--statement-map and --ledger-map (canonical=column) for anything else.

With --lang en the report is in English, the default currency is USD and the order of a
date such as 01/04/2026 is found in the file itself.`,
		Args: cobra.ExactArgs(2),
		// Offline: no config file, database or Redis from the root command.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		SilenceUsage:      true,
		SilenceErrors:     true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.lang == string(reconciliation.English) && !cmd.Flags().Changed("currency") {
				opts.currency = "USD"
			}
			return runReconcile(cmd, args[0], args[1], opts)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&opts.currency, "currency", "BRL", "Currency used when a file has no currency column (USD with --lang en)")
	flags.IntVar(&opts.precision, "precision", 100, "Minor-unit precision, a power of ten (1, 100, 1000, ...)")
	flags.StringVar(&opts.amountFormat, "amount-format", "auto", "Amount separator convention: auto, plain, br or us")
	flags.DurationVar(&opts.window, "window", reconciliation.DefaultWindow, "Maximum date distance for a match (default 45 days, enough for card D+30)")
	flags.StringVar(&opts.tolerance, "tolerance", "0.50", "Accepted absolute amount difference, in major units (plain format)")
	flags.StringVar(&opts.tolerancePercent, "tolerance-percent", "4", "Accepted proportional difference, in percent of the statement amount; added to --tolerance and covers typical Pix/card fees")
	flags.IntVar(&opts.minScore, "min-score", reconciliation.DefaultMinScore, "Minimum score for a proposed match")
	flags.IntVar(&opts.autoScore, "auto-score", reconciliation.DefaultAutoScore, "Score at which a match is accepted automatically")
	flags.BoolVar(&opts.requireReference, "require-reference", false, "Keep for review what only the amount and the day tie together, even when nothing else could be the pair")
	flags.BoolVar(&opts.groups, "groups", false, "Allow one statement line to match a group of ledger entries")
	flags.IntVar(&opts.maxGroupSize, "max-group-size", reconciliation.DefaultMaxGroup, "Maximum ledger entries in a grouped match")
	flags.StringVarP(&opts.outPath, "out", "o", defaultReconcileReportPath, "HTML report path, or - for stdout")
	flags.StringVar(&opts.jsonPath, "json", "", "Also write the report as JSON to this path, or - for stdout")
	flags.StringVar(&opts.failOn, "fail-on", "none", "Exit non-zero when findings reach this severity: none, high, medium or low")
	flags.StringToStringVar(&opts.statementMap, "statement-map", nil, "Map statement columns to canonical fields (canonical=column)")
	flags.StringToStringVar(&opts.ledgerMap, "ledger-map", nil, "Map ledger columns to canonical fields (canonical=column)")
	flags.StringVar(&opts.statementRecordsPath, "statement-records-path", "", "Path to the records array inside a JSON statement")
	flags.StringVar(&opts.ledgerRecordsPath, "ledger-records-path", "", "Path to the records array inside a JSON ledger")
	flags.StringVar(&opts.contractPath, "contract", "", "PSP contract (JSON) to check fees and payout terms against")

	flags.StringVar(&opts.lang, "lang", "pt", "Language of the report and of the summary: pt or en")
	flags.StringVar(&opts.dates, "dates", "auto", "Order of dates with slashes: auto, dmy (31/01) or mdy (01/31). auto reads dmy with --lang pt")

	return cmd
}

func runReconcile(cmd *cobra.Command, statementPath, ledgerPath string, opts reconcileOptions) error {
	if err := normalizeReconcileOptions(&opts); err != nil {
		return err
	}

	// A report must never overwrite one of its own inputs: the statement or
	// ledger would be replaced by the HTML/JSON that describes it.
	for _, out := range []struct{ flag, path string }{
		{"--out", opts.outPath},
		{"--json", opts.jsonPath},
	} {
		if out.path == "" || out.path == "-" {
			continue
		}
		if sameReconcilePath(out.path, statementPath) || sameReconcilePath(out.path, ledgerPath) ||
			opts.contractPath != "" && sameReconcilePath(out.path, opts.contractPath) {
			return fmt.Errorf("%s não pode apontar para um arquivo de entrada (%s)", out.flag, out.path)
		}
	}

	language, _ := reconciliation.ParseLanguage(opts.lang)
	dates, _ := reconciliation.ParseDateOrder(opts.dates)

	tolerance, err := reconciliation.ParseAmount(opts.tolerance, opts.precision, reconciliation.FormatPlain)
	if err != nil {
		return fmt.Errorf("--tolerance inválido: %w", err)
	}
	if tolerance.Sign() < 0 {
		return errors.New("--tolerance não pode ser negativo")
	}
	toleranceBps, err := reconciliation.ParseTolerancePercent(opts.tolerancePercent)
	if err != nil {
		return fmt.Errorf("--tolerance-percent inválido: %w", err)
	}

	statementData, err := os.ReadFile(statementPath)
	if err != nil {
		return fmt.Errorf("ler extrato %s: %w", statementPath, err)
	}
	ledgerData, err := os.ReadFile(ledgerPath)
	if err != nil {
		return fmt.Errorf("ler livro %s: %w", ledgerPath, err)
	}
	var contract *reconciliation.Contract
	if opts.contractPath != "" {
		data, err := os.ReadFile(opts.contractPath)
		if err != nil {
			return fmt.Errorf("ler contrato %s: %w", opts.contractPath, err)
		}
		if contract, err = reconciliation.ParseContract(data, opts.precision); err != nil {
			return err
		}
	}

	now := time.Now
	if opts.now != nil {
		now = opts.now
	}
	// The report is meant to be shared and attached to an email; the base name
	// identifies the file without embedding the operator's home directory.
	report, err := reconciliation.ReconcileLocalFiles(
		reconciliation.LocalFile{
			Name:        filepath.Base(statementPath),
			Data:        statementData,
			FieldMap:    opts.statementMap,
			RecordsPath: opts.statementRecordsPath,
		},
		reconciliation.LocalFile{
			Name:        filepath.Base(ledgerPath),
			Data:        ledgerData,
			FieldMap:    opts.ledgerMap,
			RecordsPath: opts.ledgerRecordsPath,
		},
		reconciliation.LocalOptions{
			Currency:     opts.currency,
			Precision:    opts.precision,
			Tolerance:    tolerance,
			ToleranceBps: toleranceBps,
			Window:       opts.window,
			MinScore:     opts.minScore,
			AutoScore:    opts.autoScore,
			AllowGroups:  opts.groups,

			RequireReference: opts.requireReference,
			MaxGroupSize:     opts.maxGroupSize,
			Now:              now().UTC(),
			Contract:         contract,
			Language:         language,
			Dates:            dates,
		},
		opts.amountFormat,
	)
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
	if _, ok := reconciliation.ParseLanguage(opts.lang); !ok {
		return fmt.Errorf("--lang must be pt or en; got %q", opts.lang)
	}
	if _, ok := reconciliation.ParseDateOrder(opts.dates); !ok {
		return fmt.Errorf("--dates deve ser auto, dmy ou mdy; recebido %q", opts.dates)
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

// sameReconcilePath reports whether two paths are one file: by name, which also
// covers files not yet written, or by identity, which covers hard links.
func sameReconcilePath(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	if errA == nil && errB == nil && os.SameFile(infoA, infoB) {
		return true
	}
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
	if report.Config.Language == reconciliation.English {
		return fmt.Errorf("reconciliation failed: %d finding(s) of %s severity or above", count, failOn)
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
