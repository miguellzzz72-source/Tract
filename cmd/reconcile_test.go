package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

func executeReconcile(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	cmd := reconcileCommand()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func writeReconcileTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readReconcileJSONReport(t *testing.T, path string) reconciliation.LocalReport {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report reconciliation.LocalReport
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("parse JSON report: %v\n%s", err, data)
	}
	return report
}

func reconcileFindingKinds(report reconciliation.LocalReport) map[string]int {
	out := map[string]int{}
	for _, finding := range report.Findings {
		out[finding.Kind]++
	}
	return out
}

func TestReconcileReadsCreditAndDebitColumns(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv",
		"Extrato de Conta Corrente\n"+
			"Data;Histórico;Documento;Crédito (R$);Débito (R$);Saldo (R$)\n"+
			"04/01/2026;SALDO ANTERIOR;;;;1.000,00\n"+
			"05/01/2026;Recebimento;DOC-1;1.234,56;;2.234,56\n"+
			"06/01/2026;Tarifa;DOC-2;;1,99;2.232,57\n")
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"Data;Valor;Descrição;Documento\n"+
			"05/01/2026;1.234,56;Recebimento;DOC-1\n"+
			"06/01/2026;-R$ 1,99;Tarifa;DOC-2\n")
	jsonPath := filepath.Join(dir, "report.json")
	if _, _, err := executeReconcile(t, statement, ledger, "--out", filepath.Join(dir, "report.html"), "--json", jsonPath); err != nil {
		t.Fatalf("reconcile failed: %v", err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Stats.StatementLines != 2 || report.Stats.Matched != 2 ||
		report.Stats.RejectedStatement+report.Stats.RejectedLedger != 0 {
		t.Fatalf("stats = %+v, want both lines paired", report.Stats)
	}
}

func TestReconcileRefusesDebitAndCreditInTheLedger(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv", "Data;Valor;Saldo\n05/01/2026;10,00;10,00\n")
	ledger := writeReconcileTestFile(t, dir, "razao.csv", "Data;Débito;Crédito;Movimento\n05/01/2026;10,00;;10,00\n")
	reportPath := filepath.Join(dir, "report.html")
	_, _, err := executeReconcile(t, statement, ledger, "--out", reportPath)
	if err == nil || !strings.Contains(err.Error(), "--ledger-map amount=") {
		t.Fatalf("err = %v, want the refusal with the way out", err)
	}
	if _, serr := os.Stat(reportPath); !os.IsNotExist(serr) {
		t.Fatalf("a report was written (stat err %v)", serr)
	}
	if _, _, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--ledger-map", "amount=Movimento"); err != nil {
		t.Fatalf("mapped amount: %v", err)
	}
}

func TestReconcileRefusesADebitCreditIndicatorInTheLedger(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv", "Data;Valor;Tipo\n05/01/2026;10,00;D\n")
	ledger := writeReconcileTestFile(t, dir, "razao.csv", "Data;Valor;D/C\n05/01/2026;10,00;D\n")
	reportPath := filepath.Join(dir, "report.html")
	_, _, err := executeReconcile(t, statement, ledger, "--out", reportPath)
	if err == nil || !strings.Contains(err.Error(), "--ledger-map direction=") {
		t.Fatalf("err = %v, want the refusal with the way out", err)
	}
	if _, serr := os.Stat(reportPath); !os.IsNotExist(serr) {
		t.Fatalf("a report was written (stat err %v)", serr)
	}
	if _, _, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--ledger-map", "direction=D/C"); err != nil {
		t.Fatalf("mapped direction: %v", err)
	}
}

func TestReconcileCSVEndToEnd(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv",
		"Extrato de Conta Corrente\n"+
			"Conta;12345-6\n"+
			"\n"+
			"Data;Valor (R$);Descrição;Documento\n"+
			"05/01/2026;1.234,56;Recebimento cliente;DOC-1\n"+
			"06/01/2026;50,00;Pagamento sem par;DOC-2\n")
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"Data;Valor;Descrição;Documento\n"+
			"05/01/2026;1.234,56;Recebimento cliente;DOC-1\n"+
			"06/01/2026;80,00;Lançamento órfão;DOC-9\n")
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	stdout, stderr, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--json", jsonPath)
	if err != nil {
		t.Fatalf("reconcile failed: %v", err)
	}
	if stderr != "" {
		t.Fatalf("unexpected stderr: %q", stderr)
	}
	if !strings.Contains(stdout, "Conciliação local concluída") {
		t.Fatalf("summary missing from stdout: %q", stdout)
	}
	if !strings.Contains(stdout, "relatório HTML: "+reportPath) {
		t.Fatalf("summary does not name HTML report: %q", stdout)
	}

	htmlBytes, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(htmlBytes)
	for _, want := range []string{
		"Relatório de conciliação",
		"Relatório gerado localmente",
		"R$ 1.234,56",
		"Divergências",
		"Sem lançamento no livro",
		"Lançamento sem extrato",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("HTML report is missing %q", want)
		}
	}

	report := readReconcileJSONReport(t, jsonPath)
	if report.Statement.Records != 2 || report.Ledger.Records != 2 {
		t.Fatalf("record counts = %d / %d", report.Statement.Records, report.Ledger.Records)
	}
	if report.Statement.Rejected != 0 || report.Ledger.Rejected != 0 {
		t.Fatalf("unexpected rejected rows: %+v", report.Rejected)
	}
	if report.Stats.Matched != 1 {
		t.Fatalf("matched = %d, want 1 (pairs=%+v findings=%+v)", report.Stats.Matched, report.Pairs, report.Findings)
	}
	if report.Stats.Unmatched != 1 || report.Stats.Orphans != 1 {
		t.Fatalf("unmatched/orphans = %d/%d, want 1/1", report.Stats.Unmatched, report.Stats.Orphans)
	}
	kinds := reconcileFindingKinds(report)
	if kinds[reconciliation.ExcMissingInLedger] != 1 || kinds[reconciliation.ExcOrphanInLedger] != 1 {
		t.Fatalf("finding kinds = %v", kinds)
	}
	if report.Statement.Total != "1284.56" || report.Ledger.Total != "1314.56" {
		t.Fatalf("unexpected totals: statement %s, ledger %s", report.Statement.Total, report.Ledger.Total)
	}
}

// TestReconcileDefaultsCoverNetLedgerAndCardD30 is the two-minute first try on
// the two fee shapes a Brazilian ledger actually produces: a sale booked net of
// the acquiring fee, and a card sale that settles thirty days later. The
// defaults must pair both, and the D+30 pair is auto-confirmed so it must not
// leave a date_mismatch finding behind.
func TestReconcileDefaultsCoverNetLedgerAndCardD30(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv",
		"data;valor;descricao;documento\n"+
			"05/01/2026;100,00;Venda;PED-1\n"+
			"05/01/2026;129,90;Venda cartao;PED-2\n")
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"data;valor;descricao;documento\n"+
			// 100.00 less 3.99% + 0.39 of card fee, booked the same day.
			"05/01/2026;95,62;Venda;PED-1\n"+
			// Same sale amount, posted thirty days later (2026-02-04).
			"04/02/2026;129,90;Venda cartao;PED-2\n")
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	if _, _, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--json", jsonPath); err != nil {
		t.Fatal(err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Config.Tolerance != "0.50" || report.Config.TolerancePercent != "4.00" || report.Config.Window != "1080h0m0s" {
		t.Fatalf("config = %+v, want tolerance 0.50 + 4.00%% and window 1080h0m0s", report.Config)
	}
	if report.Stats.Matched != 2 || report.Stats.Unmatched != 0 {
		t.Fatalf("stats = %+v, pairs = %+v", report.Stats, report.Pairs)
	}
	kinds := reconcileFindingKinds(report)
	if kinds[reconciliation.ExcAmountMismatch] != 1 || kinds[reconciliation.ExcDateMismatch] != 0 {
		t.Fatalf("finding kinds = %v, want one amount_mismatch and no date_mismatch", kinds)
	}
	if len(report.Pairs) != 2 || report.Pairs[0].AmountDiff != "4.38" {
		t.Fatalf("pairs = %+v", report.Pairs)
	}
	html, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "R$ 0,50 + 4.00%") {
		t.Fatalf("HTML report does not show the effective tolerance preset")
	}
}

func TestReconcileFailsOnFindingSeverity(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv",
		"data;valor;descricao\n05/01/2026;50,00;Sem par\n")
	// A header-only ledger leaves the statement line without a match, which is a
	// high-severity finding.
	ledger := writeReconcileTestFile(t, dir, "livro.csv", "data;valor;descricao\n")

	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")
	_, _, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--json", jsonPath, "--fail-on", "high")
	if err == nil {
		t.Fatal("expected failure when a high finding is present")
	}
	if !strings.Contains(err.Error(), "conciliação falhou") {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(reportPath); err != nil {
		t.Fatalf("HTML report should be written even when --fail-on triggers: %v", err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Stats.FindingsHigh == 0 {
		t.Fatalf("expected high findings, got %+v", report.Stats)
	}

	if _, _, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--json", jsonPath, "--fail-on", "none"); err != nil {
		t.Fatalf("--fail-on none should not fail: %v", err)
	}
}

func TestReconcileWritesHTMLToStdoutAndSummaryToStderr(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv",
		"data;valor;descricao;documento\n05/01/2026;100,00;Recebimento;DOC-1\n")
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"data;valor;descricao;documento\n05/01/2026;100,00;Recebimento;DOC-1\n")

	stdout, stderr, err := executeReconcile(t, statement, ledger, "--out", "-")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stdout, "<!DOCTYPE html>") {
		t.Fatalf("stdout is not the HTML document: %q", stdout[:min(len(stdout), 80)])
	}
	if !strings.Contains(stdout, "Relatório de conciliação") {
		t.Fatal("HTML report missing from stdout")
	}
	if strings.Contains(stdout, "Conciliação local concluída") {
		t.Fatal("summary leaked into HTML stdout")
	}
	if !strings.Contains(stderr, "Conciliação local concluída") || !strings.Contains(stderr, "saída padrão") {
		t.Fatalf("summary missing from stderr: %q", stderr)
	}

	if _, _, err := executeReconcile(t, statement, ledger, "--out", "-", "--json", "-"); err == nil {
		t.Fatal("both outputs on stdout must be rejected")
	}

	htmlPath := filepath.Join(dir, "report.html")
	stdout, stderr, err = executeReconcile(t, statement, ledger, "--out", htmlPath, "--json", "-")
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}
	if !strings.Contains(stderr, "relatório JSON: saída padrão") {
		t.Fatalf("summary missing JSON label on stderr: %q", stderr)
	}
}

func TestReconcileRejectsInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"amount format", []string{"--amount-format", "euro"}, "--amount-format"},
		{"precision", []string{"--precision", "15"}, "potência de 10"},
		{"auto below min", []string{"--min-score", "90", "--auto-score", "80"}, "--auto-score"},
		{"fail-on", []string{"--fail-on", "sometimes"}, "--fail-on"},
		{"field map", []string{"--statement-map", "foo=Valor"}, "campo canônico desconhecido"},
		{"groups size", []string{"--groups", "--max-group-size", "1"}, "--max-group-size"},
		{"same output path", []string{"--out", "same.html", "--json", "same.html"}, "mesmo arquivo"},
		{"tolerance text", []string{"--tolerance", "abc"}, "--tolerance"},
		{"tolerance comma", []string{"--tolerance", "2,90"}, "--tolerance"},
		{"tolerance percent text", []string{"--tolerance-percent", "abc"}, "--tolerance-percent"},
		{"tolerance percent negative", []string{"--tolerance-percent", "-1"}, "--tolerance-percent"},
		{"tolerance percent above 100", []string{"--tolerance-percent", "101"}, "--tolerance-percent"},
		{"zero window", []string{"--window", "0s"}, "--window"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"missing-statement.csv", "missing-ledger.csv"}, tc.args...)
			_, _, err := executeReconcile(t, args...)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestReconcileJSONWithRecordsPath(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.json",
		`{"data":{"items":[{"date":"2026-01-05","amount":"1.234,56","description":"Recebimento cliente","reference":"DOC-1"}]}}`)
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"data;valor;descricao;documento\n05/01/2026;1.234,56;Recebimento cliente;DOC-1\n")
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	if _, _, err := executeReconcile(t, statement, ledger,
		"--statement-records-path", "data.items",
		"--out", reportPath, "--json", jsonPath); err != nil {
		t.Fatal(err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Stats.Matched != 1 || report.Stats.Findings != 0 {
		t.Fatalf("stats = %+v findings = %+v", report.Stats, report.Findings)
	}
}

func TestReconcileOFXStatement(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.ofx",
		"OFXHEADER:100\r\nDATA:OFXSGML\r\nVERSION:102\r\n\r\n"+
			"<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>\n"+
			"<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260105120000[-3:BRT]<TRNAMT>1234.56<FITID>FIT-1<REFNUM>DOC-1<MEMO>Recebimento cliente</STMTTRN>\n"+
			"</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>\n")
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"data;valor;descricao;documento\n05/01/2026;1.234,56;Recebimento cliente;DOC-1\n")
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	if _, _, err := executeReconcile(t, statement, ledger,
		"--out", reportPath, "--json", jsonPath, "--fail-on", "high"); err != nil {
		t.Fatal(err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Stats.StatementLines != 1 || report.Stats.LedgerEntries != 1 {
		t.Fatalf("counts = %+v", report.Stats)
	}
	if report.Stats.Matched != 1 || report.Stats.Findings != 0 {
		t.Fatalf("stats = %+v findings = %+v", report.Stats, report.Findings)
	}
}

func TestReconcileUsesFieldMaps(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv",
		"Quando;Quanto;Historico;Doc\n05/01/2026;1.234,56;Recebimento cliente;DOC-1\n")
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"data;valor;descricao;documento\n05/01/2026;1.234,56;Recebimento cliente;DOC-1\n")
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	if _, _, err := executeReconcile(t, statement, ledger,
		"--statement-map", "date=Quando",
		"--statement-map", "amount=Quanto",
		"--statement-map", "description=Historico",
		"--statement-map", "reference=Doc",
		"--out", reportPath, "--json", jsonPath); err != nil {
		t.Fatal(err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Stats.Matched != 1 || report.Stats.Findings != 0 {
		t.Fatalf("stats = %+v findings = %+v", report.Stats, report.Findings)
	}
}

func TestReconcileAutoDetectsUSCSV(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "statement.csv",
		"date,amount,description,reference\n2026-01-05,\"1,234.56\",Sale,DOC-1\n")
	ledger := writeReconcileTestFile(t, dir, "ledger.csv",
		"date,amount,description,reference\n2026-01-05,\"1,234.56\",Sale,DOC-1\n")
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	if _, _, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--json", jsonPath); err != nil {
		t.Fatal(err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Stats.Matched != 1 || report.Stats.Findings != 0 {
		t.Fatalf("stats = %+v findings = %+v", report.Stats, report.Findings)
	}
	if report.Statement.Total != "1234.56" {
		t.Fatalf("statement total = %s, want 1234.56", report.Statement.Total)
	}
}

func TestReconcileRejectsFilesWithoutUsableRecords(t *testing.T) {
	dir := t.TempDir()
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"data;valor;descricao\n05/01/2026;10,00;ok\n")

	malformed := writeReconcileTestFile(t, dir, "malformed.csv", "a;b\n1;2\n")
	if _, _, err := executeReconcile(t, malformed, ledger, "--out", filepath.Join(dir, "r.html")); err == nil {
		t.Fatal("expected an error for a statement with no recognizable columns")
	} else if !strings.Contains(err.Error(), "não achei a coluna de valor") {
		t.Fatalf("error = %v", err)
	}

	headerOnly := writeReconcileTestFile(t, dir, "vazio.csv", "data;valor;descricao\n")
	if _, _, err := executeReconcile(t, headerOnly, ledger, "--out", filepath.Join(dir, "r.html")); err == nil {
		t.Fatal("expected an error for a statement with zero records")
	} else if !strings.Contains(err.Error(), "não tem nenhum registro utilizável") {
		t.Fatalf("error = %v", err)
	}
}

func TestReconcileRefusesToOverwriteAnInputFile(t *testing.T) {
	dir := t.TempDir()
	statementContent := "data;valor;descricao\n05/01/2026;50,00;Sem par\n"
	statement := writeReconcileTestFile(t, dir, "extrato.csv", statementContent)
	ledger := writeReconcileTestFile(t, dir, "livro.csv", "data;valor;descricao\n05/01/2026;50,00;Sem par\n")

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"html over statement", []string{statement, ledger, "--out", statement}},
		{"json over ledger", []string{statement, ledger, "--out", filepath.Join(dir, "r.html"), "--json", ledger}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := executeReconcile(t, tc.args...); err == nil || !strings.Contains(err.Error(), "não pode apontar para um arquivo de entrada") {
				t.Fatalf("err = %v, want input-overwrite refusal", err)
			}
		})
	}
	got, err := os.ReadFile(statement)
	if err != nil || string(got) != statementContent {
		t.Fatalf("statement was modified: %q (%v)", got, err)
	}
}

func TestReconcileReportNamesFilesByBaseName(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv",
		"data;valor;descricao\n05/01/2026;50,00;Sem par\n")
	ledger := writeReconcileTestFile(t, dir, "livro.csv",
		"data;valor;descricao\n05/01/2026;50,00;Sem par\n")
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	if _, _, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--json", jsonPath); err != nil {
		t.Fatalf("reconcile failed: %v", err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Statement.File != "extrato.csv" || report.Ledger.File != "livro.csv" {
		t.Fatalf("report files = %q / %q, want base names only", report.Statement.File, report.Ledger.File)
	}
	html, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), dir) {
		t.Fatalf("HTML report leaked the local directory path %q", dir)
	}
}

func TestReconcileRejectsAFileThatContradictsTheAmountFormat(t *testing.T) {
	dir := t.TempDir()
	statement := writeReconcileTestFile(t, dir, "extrato.csv", "data;valor\n05/01/2026;1.500,00\n05/01/2026;150.00\n")
	ledger := writeReconcileTestFile(t, dir, "livro.csv", "data;valor\n05/01/2026;1.500,00\n")
	reportPath := filepath.Join(dir, "report.html")

	_, _, err := executeReconcile(t, statement, ledger, "--out", reportPath, "--amount-format", "br")
	if err == nil {
		t.Fatal("a value that contradicts --amount-format must fail the command")
	}
	for _, want := range []string{"extrato.csv", "150.00", "br"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
	if _, statErr := os.Stat(reportPath); !os.IsNotExist(statErr) {
		t.Fatalf("no report may be written, stat = %v", statErr)
	}
}

// A hard link is the input under another name, which no path comparison shows.
func TestReconcileRefusesToOverwriteAHardLinkedInput(t *testing.T) {
	dir := t.TempDir()
	content := "data;valor;descricao\n05/01/2026;50,00;Sem par\n"
	statement := writeReconcileTestFile(t, dir, "extrato.csv", content)
	ledger := writeReconcileTestFile(t, dir, "livro.csv", content)
	link := filepath.Join(dir, "relatorio.html")
	if err := os.Link(statement, link); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	for _, args := range [][]string{
		{"--out", link},
		{"--out", filepath.Join(dir, "r.html"), "--json", link},
	} {
		_, _, err := executeReconcile(t, append([]string{statement, ledger}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "não pode apontar para um arquivo de entrada") {
			t.Fatalf("%v: err = %v, want input-overwrite refusal", args, err)
		}
	}
	got, err := os.ReadFile(statement)
	if err != nil || string(got) != content {
		t.Fatalf("statement was modified: %q (%v)", got, err)
	}
}

func TestReconcileInEnglish(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	statement := write("bank.csv", "Date,Description,Amount,Reference\n01/14/2026,Order 1,1250.00,ORD-1\n")
	ledger := write("ledger.csv", "Date,Description,Amount,Reference\n01/14/2026,Order 1,1205.00,ORD-1\n")
	out := filepath.Join(dir, "report.html")

	run := func(args ...string) (string, error) {
		cmd := reconcileCommand()
		var printed bytes.Buffer
		cmd.SetOut(&printed)
		cmd.SetErr(&printed)
		cmd.SetArgs(append([]string{statement, ledger, "-o", out}, args...))
		err := cmd.Execute()
		return printed.String(), err
	}

	printed, err := run("--lang", "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Local reconciliation done", "total $1,250.00", "cases to look into: 1", "HTML report: "} {
		if !strings.Contains(printed, want) {
			t.Fatalf("summary is missing %q:\n%s", want, printed)
		}
	}
	page, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `<html lang="en">`) {
		t.Fatal("the report is not in English")
	}
	if printed, err = run("--lang", "en", "--currency", "EUR"); err != nil || !strings.Contains(printed, "€1,250.00") {
		t.Fatalf("a currency that was asked for has to win: %v\n%s", err, printed)
	}
	if _, err = run("--lang", "fr"); err == nil {
		t.Fatal("an unknown language has to be refused")
	}
}
