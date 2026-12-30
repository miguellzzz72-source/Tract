package reconciliation

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const versionedContract = `{"termos_taxa":["taxa"],"meios":[
 {"nome":"Cartão","reconhecer":["cartao"],"percentual":"3.00","parcelas_de":1,"parcelas_ate":1,"vigencia_fim":"2026-05-31"},
 {"nome":"Cartão","reconhecer":["cartao"],"percentual":"2.00","parcelas_de":1,"parcelas_ate":1,"vigencia_inicio":"2026-06-01"},
 {"nome":"Cartão","reconhecer":["cartao"],"percentual":"4.00","parcelas_de":2,"parcelas_ate":12}]}`

func TestContractVersionsPickByDateAndInstallments(t *testing.T) {
	cases := []struct {
		name, statement, book string
		over                  []string // differences reported
		unchecked             string
	}{
		{name: "old rate before the change",
			statement: "r1,2026-05-10,100.00,Venda cartao 1x\nr1,2026-05-10,-3.00,taxa\n",
			book:      "r1,2026-05-10,100.00,Venda 1x\n"},
		{name: "new rate after it",
			statement: "r1,2026-06-10,100.00,Venda cartao 1x\nr1,2026-06-10,-3.00,taxa\n",
			book:      "r1,2026-06-10,100.00,Venda 1x\n", over: []string{"1.00"}},
		{name: "installment range",
			statement: "r1,2026-06-10,100.00,Venda cartao 6x\nr1,2026-06-10,-4.00,taxa\n",
			book:      "r1,2026-06-10,100.00,Venda\n"},
		{name: "one part of a sale, rate only",
			statement: "r1,2026-06-10,50.00,Venda cartao parcela 1/2\nr1,2026-06-10,-2.00,taxa\n",
			book:      "r1,2026-06-10,50.00,Venda\n"},
		{name: "installments not stated",
			statement: "r1,2026-06-10,100.00,Venda cartao\nr1,2026-06-10,-9.00,taxa\n",
			book:      "r1,2026-06-10,100.00,Venda\n", unchecked: reasonNoInstallments},
		{name: "no sale in the book",
			statement: "r1,2026-06-10,100.00,Venda cartao 1x\nr1,2026-06-10,-9.00,taxa\n",
			book:      "zz,2026-01-01,7.00,outra\n", unchecked: reasonNoSaleDate},
	}
	contract, err := ParseContract([]byte(versionedContract), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := checkFiles(t, contract, tc.statement, tc.book)
			var over []string
			for _, f := range report.Over {
				over = append(over, f.Difference)
			}
			if strings.Join(over, " ") != strings.Join(tc.over, " ") || len(report.Under) != 0 {
				t.Errorf("over = %v, under = %v, want over %v", over, report.Under, tc.over)
			}
			reason := ""
			for _, u := range report.Unchecked {
				if u.Check == checkFee {
					reason = u.Reason
				}
			}
			if reason != tc.unchecked {
				t.Errorf("unchecked = %q, want %q", reason, tc.unchecked)
			}
		})
	}
}

func TestContractRejectsOverlappingLines(t *testing.T) {
	overlap := `{"termos_taxa":["taxa"],"meios":[
	 {"nome":"Pix","reconhecer":["pix"],"percentual":"1","vigencia_inicio":"2026-01-01"},
	 {"nome":"Pix","reconhecer":["pix"],"percentual":"2","vigencia_inicio":"2026-06-01"}]}`
	if _, err := ParseContract([]byte(overlap), 100); err == nil || !strings.Contains(err.Error(), "mesmas datas") {
		t.Fatalf("err = %v", err)
	}
}

// checkFiles builds records from "reference,date,amount,description" rows.
func checkFiles(t *testing.T, contract *Contract, statement, book string) *ContractReport {
	t.Helper()
	read := func(rows string) []*Record {
		var out []*Record
		for i, row := range strings.Split(strings.TrimSpace(rows), "\n") {
			f := strings.SplitN(row, ",", 4)
			day, err := time.Parse("2006-01-02", f[1])
			if err != nil {
				t.Fatal(err)
			}
			amount, err := ParseAmount(f[2], 100, FormatPlain)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, &Record{ExternalID: fmt.Sprintf("%d", i), Reference: f[0], OccurredAt: day,
				Amount: amount, Currency: "BRL", Description: f[3]})
		}
		return out
	}
	report, err := ReconcileLocal(LocalInput{
		Statement: read(statement),
		Ledger:    read(book),
		Options:   LocalOptions{Contract: contract, AllowGroups: true, Now: localNow()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return report.Contract
}
