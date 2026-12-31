package reconciliation

import (
	"fmt"
	"math/big"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

var caseDay = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

func reconcileCases(t *testing.T, statement, ledger []*Record, opts LocalOptions) *LocalReport {
	t.Helper()
	opts.Now = localNow()
	report, err := ReconcileLocal(LocalInput{Statement: statement, Ledger: ledger, Options: opts})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestCasesNameWhatHappened(t *testing.T) {
	row := func(id, ref, amount string) *Record { return localRecord(id, ref, "Pix", amount, caseDay) }
	late := localRecord("L1", "PED-1", "Pix", "50.00", caseDay.AddDate(0, 0, -90))
	cases := []struct {
		name              string
		statement, ledger []*Record
		kind, title, says string
		unrecorded        string
		unconfirmed       string
		findings          int
	}{
		{"wrong amount joins both findings", []*Record{row("S1", "PED-1", "-899.00")}, []*Record{row("L1", "ped-1 ", "-89.90")},
			CaseAmountDiffers, "Valor diferente", "O livro registra R$ 89,90, e o extrato mostra R$ 899,00", "809.10", "0.00", 2},
		{"amount off inside the tolerance", []*Record{row("S1", "PED-1", "97.10")}, []*Record{row("L1", "PED-1", "100.00")},
			CaseAmountDiffers, "Valor diferente", "R$ 97,10", "0.00", "2.90", 1},
		{"refund sent twice", []*Record{row("S1", "PED-1", "-50.00"), row("S2", "PED-1", "-50.00")}, []*Record{row("L1", "PED-1", "-50.00")},
			CaseRepeatedInStatement, "Saiu mais de uma vez", "2 saídas de R$ 50,00 com a referência PED-1, e o livro explica 1", "50.00", "0.00", 1},
		{"refund sent three times is one case", []*Record{row("S1", "PED-1", "-50.00"), row("S2", "PED-1", "-50.00"), row("S3", "PED-1", "-50.00")},
			[]*Record{row("L1", "PED-1", "-50.00")},
			CaseRepeatedInStatement, "Saiu mais de uma vez", "3 saídas de R$ 50,00", "100.00", "0.00", 2},
		{"one Pix booked twice takes the ambiguity in", []*Record{row("S1", "PIX-1", "210.00")}, []*Record{row("L1", "PIX-1", "210.00"), row("L2", "PIX-1", "210.00")},
			CaseRepeatedInLedger, "Registrado mais de uma vez", "2 registros de R$ 210,00 com a referência PIX-1, e o extrato explica 1", "0.00", "210.00", 2},
		{"booked and never arrived", []*Record{row("S0", "PED-0", "1.00")}, []*Record{row("L0", "PED-0", "1.00"), row("L1", "PED-1", "480.00")},
			CaseNotInStatement, "Registrado, mas não entrou", "o extrato não tem essa movimentação", "0.00", "480.00", 1},
		{"arrived and never booked", []*Record{row("S1", "PED-1", "260.00")}, nil,
			CaseNotInLedger, "Entrou sem registro", "o livro não tem esse registro", "260.00", "0.00", 1},
		{"same amount too far apart", []*Record{row("S1", "PED-1", "50.00")}, []*Record{late},
			CaseDatesApart, "Datas distantes", "05/01/2026, e o livro registra em 07/10/2025", "0.00", "0.00", 1},
		{"tied entries of different references", []*Record{row("S1", "E123", "77.70")}, []*Record{row("L1", "PED-1", "77.70"), row("L2", "PED-2", "77.70")},
			CaseAmbiguous, "Mais de um registro possível", "2 registros do livro combinam igualmente bem", "0.00", "0.00", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := reconcileCases(t, tc.statement, tc.ledger, LocalOptions{ToleranceBps: 400})
			i := slices.IndexFunc(report.Cases, func(c LocalCase) bool { return c.Kind == tc.kind })
			if i < 0 {
				t.Fatalf("no %s case in %+v", tc.kind, report.Cases)
			}
			c := report.Cases[i]
			if c.Title != tc.title || !strings.Contains(c.Explanation, tc.says) || c.Suggestion == "" {
				t.Errorf("case reads %q: %q (%q)", c.Title, c.Explanation, c.Suggestion)
			}
			if c.Unrecorded != tc.unrecorded || c.Unconfirmed != tc.unconfirmed || len(c.Findings) != tc.findings {
				t.Errorf("money %s / %s with %d findings, want %s / %s with %d", c.Unrecorded, c.Unconfirmed, len(c.Findings), tc.unrecorded, tc.unconfirmed, tc.findings)
			}
		})
	}
}

// A reference that names several rows may be a customer. Joining any two would be a guess.
func TestCasesDoNotGuessBetweenRowsOfOneReference(t *testing.T) {
	row := func(id, amount string) *Record { return localRecord(id, "CLIENTE-7", "Pix", amount, caseDay) }
	report := reconcileCases(t, []*Record{row("S1", "10.00"), row("S2", "300.00")}, []*Record{row("L1", "80.00"), row("L2", "900.00")}, LocalOptions{})
	if len(report.Cases) != 4 {
		t.Fatalf("got %d cases, want each row on its own: %+v", len(report.Cases), report.Cases)
	}
	for _, c := range report.Cases {
		if c.Kind != CaseNotInLedger && c.Kind != CaseNotInStatement {
			t.Errorf("unexpected %s", c.Kind)
		}
	}
}

// A sale and its refund share the order number and nothing else.
func TestCasesKeepDirectionsApart(t *testing.T) {
	report := reconcileCases(t,
		[]*Record{localRecord("S1", "PED-1", "Venda", "100.00", caseDay), localRecord("S2", "PED-1", "Estorno", "-90.00", caseDay)},
		[]*Record{localRecord("L1", "PED-1", "Venda", "100.00", caseDay), localRecord("L2", "PED-1", "Estorno", "-30.00", caseDay)}, LocalOptions{})
	if len(report.Cases) != 1 || report.Cases[0].Kind != CaseAmountDiffers || report.Cases[0].Unrecorded != "60.00" {
		t.Fatalf("cases = %+v", report.Cases)
	}
	if len(report.CaseTotals) != 1 || report.CaseTotals[0].Label != "Saiu sem explicação no livro" {
		t.Fatalf("totals = %+v", report.CaseTotals)
	}
}

// Whatever the input, every finding is in exactly one case, and the money in the cases is
// the whole distance between the two files: nothing is lost and nothing counted twice.
func TestCasesAccountForEveryFindingAndCent(t *testing.T) {
	refs := []string{"PED-1", "PED-2", "PED-3", "PED-4", "ped-4", "PED-5", ""}
	amounts := []string{"0.10", "50.00", "50.30", "100.00", "97.00", "210.00", "899.00", "89.90"}
	for seed := int64(0); seed < 6000; seed++ {
		rng := rand.New(rand.NewSource(seed))
		side := func(prefix string, n int) []*Record {
			out := make([]*Record, 0, n)
			for i := range n {
				amount := amounts[rng.Intn(len(amounts))]
				if rng.Intn(2) == 0 {
					amount = "-" + amount
				}
				out = append(out, localRecord(fmt.Sprint(prefix, i), refs[rng.Intn(len(refs))], "Pix", amount, caseDay.AddDate(0, 0, rng.Intn(20))))
			}
			return out
		}
		// The first and last lines stretch the period over every entry.
		statement := append(side("S", rng.Intn(8)),
			localRecord("A", "ABRE", "x", "7.00", caseDay), localRecord("Z", "FECHA", "x", "7.00", caseDay.AddDate(0, 0, 20)))
		ledger := side("L", rng.Intn(8))
		opts := LocalOptions{AllowGroups: rng.Intn(2) == 0}
		if rng.Intn(2) == 0 {
			opts.Tolerance, opts.ToleranceBps = big.NewInt(50), 400
		}
		report := reconcileCases(t, statement, ledger, opts)

		seen := map[string]int{}
		money := new(big.Int)
		for _, c := range report.Cases {
			for _, id := range c.Findings {
				seen[id]++
			}
			unrecorded, _ := ParseAmount(c.Unrecorded, 100, FormatPlain)
			unconfirmed, _ := ParseAmount(c.Unconfirmed, 100, FormatPlain)
			if !c.MoneyIn {
				unrecorded.Neg(unrecorded)
			}
			if c.claimedIn {
				unconfirmed.Neg(unconfirmed)
			}
			money.Add(money, unrecorded.Add(unrecorded, unconfirmed))
		}
		for _, f := range report.Findings {
			if seen[f.ID] != 1 {
				t.Fatalf("seed %d: finding %s (%s) is in %d cases", seed, f.ID, f.Kind, seen[f.ID])
			}
		}
		if want := new(big.Int).Sub(sumRecordAmounts(statement), sumRecordAmounts(ledger)); money.Cmp(want) != 0 {
			t.Fatalf("seed %d: cases hold %s, the files differ by %s\n%+v", seed, money, want, report.Cases)
		}
	}
}

func TestReportLeadsWithCases(t *testing.T) {
	report := reconcileCases(t, []*Record{localRecord("S1", "PED-<1>", "Pix", "-899.00", caseDay)},
		[]*Record{localRecord("L1", "PED-<1>", "<b>IA</b>", "-89.90", caseDay)}, LocalOptions{})
	body, err := RenderLocalReportHTML(report)
	if err != nil {
		t.Fatal(err)
	}
	html := string(body)
	for _, want := range []string{"1 caso(s) para resolver", "Valor diferente", "R$ 809,10", "Saiu sem explicação no livro", "PED-&lt;1&gt;", "Achados linha a linha (2)"} {
		if !strings.Contains(html, want) {
			t.Errorf("report is missing %q", want)
		}
	}
	if strings.Contains(html, "<b>IA</b>") {
		t.Error("description was not escaped")
	}
	if strings.Index(html, "Valor diferente") > strings.Index(html, "Achados linha a linha") {
		t.Error("cases must come before the row by row findings")
	}
}

// Ten thousand rows of one reference must not turn the grouping quadratic.
func TestCasesStayFastOnOneReference(t *testing.T) {
	const n = 10000
	precision := 100
	var statement, ledger []*Record
	var exceptions []*Exception
	for i := range n {
		line := localRecord(fmt.Sprint("S", i), "LOTE", "Pix", "1.00", caseDay)
		line.ID = fmt.Sprint("s", i)
		entry := localRecord(fmt.Sprint("L", i), "LOTE", "Pix", "2.00", caseDay)
		entry.ID = fmt.Sprint("l", i)
		statement, ledger = append(statement, line), append(ledger, entry)
		exceptions = append(exceptions,
			&Exception{ID: "a" + line.ID, Kind: ExcMissingInLedger, Severity: SeverityHigh, RecordID: line.ID},
			&Exception{ID: "b" + entry.ID, Kind: ExcOrphanInLedger, Severity: SeverityHigh, InternalIDs: []string{entry.ID}})
	}
	start := time.Now()
	cases, _ := buildCases(statement, ledger, nil, exceptions, precision)
	if len(cases) != 2*n || time.Since(start) > 5*time.Second {
		t.Fatalf("%d cases in %s", len(cases), time.Since(start))
	}
}
