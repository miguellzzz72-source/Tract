package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// reconcileEnglish is the summary of a report in English, by the line in Portuguese.
var reconcileEnglish = map[string]string{
	"saída padrão":                                         "standard output",
	"Conciliação local concluída":                          "Local reconciliation done",
	"  extrato: %d linha(s), %d rejeitada(s), total %s":    "  statement: %d line(s), %d rejected, total %s",
	"  livro: %d lançamento(s), %d rejeitado(s), total %s": "  ledger: %d entry(ies), %d rejected, total %s",
	"  conciliados: %d · revisar: %d · ambíguos: %d · sem par no extrato: %d · sem extrato no livro: %d": "  matched: %d · review: %d · ambiguous: %d · statement lines without a pair: %d · entries without a line: %d",
	"  divergências: %d (alta %d · média %d · baixa %d)":                                                 "  findings: %d (high %d · medium %d · low %d)",
	"  casos para resolver: %d":                                            "  cases to look into: %d",
	"    %s: %s em %d caso(s)":                                             "    %s: %s in %d case(s)",
	"  taxas: %d venda(s) com taxa conferida · cobrado a mais: %s":         "  fees: %d sale(s) checked · overcharged: %s",
	"  repasses atrasados: %d · valor repassado com atraso: pelo menos %s": "  late payouts: %d · amount paid out late: at least %s",
	"  prazos conferidos: %d · não conferidas: %d (taxa %d · prazo %d)":    "  terms checked: %d · not checked: %d (fee %d · term %d)",
	"  relatório HTML: %s":                                                 "  HTML report: %s",
	"  relatório JSON: %s":                                                 "  JSON report: %s",
}

// writeReconcileSummary says in the terminal what the report says in the page.
func writeReconcileSummary(w io.Writer, report *reconciliation.LocalReport, opts reconcileOptions) error {
	l := report.Config.Language
	say := func(text string) string {
		if english, ok := reconcileEnglish[text]; ok && l == reconciliation.English {
			return english
		}
		return text
	}
	currency := report.Config.Currency
	outLabel := opts.outPath
	if outLabel == "-" {
		outLabel = say("saída padrão")
	}
	lines := []string{
		say("Conciliação local concluída"),
		fmt.Sprintf(say("  extrato: %d linha(s), %d rejeitada(s), total %s"),
			report.Statement.Records, report.Statement.Rejected, l.Money(report.Statement.Total, currency)),
		fmt.Sprintf(say("  livro: %d lançamento(s), %d rejeitado(s), total %s"),
			report.Ledger.Records, report.Ledger.Rejected, l.Money(report.Ledger.Total, currency)),
		fmt.Sprintf(say("  conciliados: %d · revisar: %d · ambíguos: %d · sem par no extrato: %d · sem extrato no livro: %d"),
			report.Stats.Matched, report.Stats.Review, report.Stats.Ambiguous, report.Stats.Unmatched, report.Stats.Orphans),
		fmt.Sprintf(say("  divergências: %d (alta %d · média %d · baixa %d)"),
			report.Stats.Findings, report.Stats.FindingsHigh, report.Stats.FindingsMedium, report.Stats.FindingsLow),
	}
	if len(report.Cases) > 0 {
		lines = append(lines, fmt.Sprintf(say("  casos para resolver: %d"), len(report.Cases)))
		for _, total := range report.CaseTotals {
			lines = append(lines, fmt.Sprintf(say("    %s: %s em %d caso(s)"),
				strings.ToLower(total.Label), l.Money(total.Amount, total.Currency), total.Cases))
		}
	}
	if c := report.Contract; c != nil {
		lines = append(lines,
			fmt.Sprintf(say("  taxas: %d venda(s) com taxa conferida · cobrado a mais: %s"),
				c.SalesChecked, l.Money(c.Overcharged, currency)),
			fmt.Sprintf(say("  repasses atrasados: %d · valor repassado com atraso: pelo menos %s"),
				len(c.Late), l.Money(c.LateTotal, currency)),
			fmt.Sprintf(say("  prazos conferidos: %d · não conferidas: %d (taxa %d · prazo %d)"),
				c.TermsChecked, len(c.Unchecked), c.UncheckedFees(), c.UncheckedTerms()))
	}
	lines = append(lines, fmt.Sprintf(say("  relatório HTML: %s"), outLabel))
	if opts.jsonPath != "" {
		jsonLabel := opts.jsonPath
		if jsonLabel == "-" {
			jsonLabel = say("saída padrão")
		}
		lines = append(lines, fmt.Sprintf(say("  relatório JSON: %s"), jsonLabel))
	}
	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))
	return err
}
