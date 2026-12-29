package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testContract = `{
  "termos_taxa": ["taxa"],
  "meios": [
    {"nome": "Pix", "reconhecer": ["pix recebido"], "percentual": "0.99", "minimo": "0.49", "prazo_dias": 1, "dias": "corridos"}
  ]
}`

// contractFixture is a Pix sale of R$ 99,00 charged R$ 0,52 above the contract
// and paid out six days late, with a ledger that records both lines as they
// happened, so the contract check is the only thing that complains.
func contractFixture(t *testing.T, contract string) (dir, statement, ledger, contractPath string) {
	t.Helper()
	dir = t.TempDir()
	statement = writeReconcileTestFile(t, dir, "extrato.csv",
		"data;valor;descricao;documento\n"+
			"10/11/2026;99,00;Pix recebido - Pedido 1;PED-1\n"+
			"10/11/2026;-1,50;Taxa Pix;PED-1\n")
	ledger = writeReconcileTestFile(t, dir, "livro.csv",
		"data;valor;descricao;documento\n"+
			"03/11/2026;99,00;Venda Pix pedido 1;PED-1\n"+
			"03/11/2026;-1,50;Taxa Pix pedido 1;PED-1\n")
	contractPath = writeReconcileTestFile(t, dir, "contrato.json", contract)
	return dir, statement, ledger, contractPath
}

func TestReconcileContractFlag(t *testing.T) {
	dir, statement, ledger, contract := contractFixture(t, testContract)
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	stdout, _, err := executeReconcile(t, statement, ledger, "--contract", contract, "--out", reportPath, "--json", jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"1 venda(s) com taxa conferida",
		"cobrado a mais: R$ 0,52",
		"repasses atrasados: 1",
		"pelo menos R$ 99,00",
		"prazos conferidos: 1 · não conferidas: 0 (taxa 0 · prazo 0)",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("summary is missing %q:\n%s", want, stdout)
		}
	}
	html, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "Taxas e prazos") {
		t.Fatal("HTML report has no contract section")
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Contract == nil || report.Contract.Overcharged != "0.52" || len(report.Contract.Late) != 1 {
		t.Fatalf("contract = %+v", report.Contract)
	}

	stdout, _, err = executeReconcile(t, statement, ledger, "--out", reportPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout, "cobrado a mais") || strings.Contains(stdout, "repasses atrasados") {
		t.Fatalf("summary without a contract mentions it:\n%s", stdout)
	}
}

func TestReconcileInvalidContract(t *testing.T) {
	dir, statement, ledger, contract := contractFixture(t, strings.Replace(testContract, `"0.99"`, `"0,99"`, 1))
	reportPath := filepath.Join(dir, "report.html")
	jsonPath := filepath.Join(dir, "report.json")

	for _, tc := range []struct{ path, want string }{
		{contract, "percentual"},
		{filepath.Join(dir, "nao-existe.json"), "ler contrato"},
	} {
		_, _, err := executeReconcile(t, statement, ledger, "--contract", tc.path, "--out", reportPath, "--json", jsonPath)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("err = %v, want it to mention %q", err, tc.want)
		}
		for _, path := range []string{reportPath, jsonPath} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("%s was created despite the bad contract (%v)", path, err)
			}
		}
	}
}

func TestReconcileOutputOverContract(t *testing.T) {
	dir, statement, ledger, contract := contractFixture(t, testContract)
	for _, args := range [][]string{
		{"--out", contract},
		{"--out", filepath.Join(dir, "r.html"), "--json", contract},
	} {
		_, _, err := executeReconcile(t, append([]string{statement, ledger, "--contract", contract}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "não pode apontar para um arquivo de entrada") {
			t.Fatalf("%v: err = %v, want input-overwrite refusal", args, err)
		}
	}
	got, err := os.ReadFile(contract)
	if err != nil || string(got) != testContract {
		t.Fatalf("contract was modified: %q (%v)", got, err)
	}
}

func TestReconcileContractDoesNotAffectFailOn(t *testing.T) {
	dir, statement, ledger, contract := contractFixture(t, testContract)
	jsonPath := filepath.Join(dir, "report.json")

	if _, _, err := executeReconcile(t, statement, ledger, "--contract", contract,
		"--out", filepath.Join(dir, "report.html"), "--json", jsonPath, "--fail-on", "low"); err != nil {
		t.Fatalf("contract results must not trigger --fail-on: %v", err)
	}
	report := readReconcileJSONReport(t, jsonPath)
	if report.Stats.Findings != 0 || report.Contract == nil || len(report.Contract.Over) != 1 {
		t.Fatalf("stats = %+v, contract = %+v", report.Stats, report.Contract)
	}
}
