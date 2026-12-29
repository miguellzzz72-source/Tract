package reconciliation

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The fixture table: date, description, document, value and balance, the amounts
// aligned to the right.
func head(y float64) []pdfItem {
	return []pdfItem{at(40, y, "Data"), at(110, y, "Histórico"), at(290, y, "Documento"), endingAt(450, y, "Valor (R$)"), endingAt(550, y, "Saldo (R$)")}
}

func row(y float64, date, description, document, value, balance string) []pdfItem {
	var out []pdfItem
	for _, it := range []pdfItem{at(40, y, date), at(110, y, description), at(290, y, document), endingAt(450, y, value), endingAt(550, y, balance)} {
		if it.text != "" {
			out = append(out, it)
		}
	}
	return out
}

func printed(y float64, text, amount string) []pdfItem {
	return []pdfItem{at(110, y, text), endingAt(550, y, amount)}
}

func sheet(parts ...[]pdfItem) []pdfItem { return slices.Concat(parts...) }

// movementsOf is what a file says, one movement per string, or its refusal.
func movementsOf(t *testing.T, data []byte) ([]string, error) {
	t.Helper()
	pages, err := readPDFText(testClock(), data)
	if err != nil {
		t.Fatalf("readPDFText: %v", err)
	}
	statement, err := readPDFTable(testClock(), pages, nil)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range statement.entries {
		if e.kind == pdfMovement {
			out = append(out, fmt.Sprintf("p%d %s|%s|%s|%s", e.page, e.date.Format("2006-01-02"), e.description, e.document, plainCents(e.amount)))
		}
	}
	return out, nil
}

func TestPDFTable(t *testing.T) {
	opening := row(700, "01/11/2026", "SALDO ANTERIOR", "-", "-", "1.000,00")
	for name, tc := range map[string]struct {
		pages [][]pdfItem
		want  []string
	}{
		"one line each": {[][]pdfItem{sheet(
			[]pdfItem{at(40, 800, "BANCO FICTÍCIO S.A."), at(40, 780, "Período: 01/11/2026 a 30/11/2026"), at(300, 780, "Limite: R$ 5.000,00")},
			head(720), opening,
			row(680, "02/11/2026", "PIX RECEBIDO - LOJA 7", "DOC-1", "R$ 1.234,56", "R$ 2.234,56"),
			row(660, "03/11/2026", "TARIFA 12,50 NO MÊS", "", "-R$ 12,50", "R$ 2.222,06"),
			[]pdfItem{at(290, 620, "Total de Créditos (+)"), endingAt(545, 620, "R$ 1.234,56"), at(40, 580, "Página 1 de 1 - Documento sem valor fiscal, emitido para teste de leitura e nada mais")},
		)}, []string{"p1 2026-11-02|PIX RECEBIDO - LOJA 7|DOC-1|1234.56", "p1 2026-11-03|TARIFA 12,50 NO MÊS||-12.50"}},

		"date and amounts centered on two lines": {[][]pdfItem{sheet(head(720), opening,
			[]pdfItem{at(110, 676, "PAGTO FORNECEDOR"), at(110, 664, "DE PAPEL")}, row(670, "02/11/2026", "", "B-1", "-100,00", "900,00"),
			[]pdfItem{at(110, 646, "PIX RECEBIDO"), at(110, 634, "LOJA 7")}, row(640, "03/11/2026", "", "B-2", "50,00", "950,00"),
			row(610, "04/11/2026", "TARIFA", "B-3", "-1,00", "949,00"),
		)}, []string{"p1 2026-11-02|PAGTO FORNECEDOR DE PAPEL|B-1|-100.00", "p1 2026-11-03|PIX RECEBIDO LOJA 7|B-2|50.00", "p1 2026-11-04|TARIFA|B-3|-1.00"}},

		"text below the first line, rows touching": {[][]pdfItem{sheet(head(720), opening,
			row(688, "02/11/2026", "PAGTO FORNECEDOR", "B-1", "-100,00", "900,00"), []pdfItem{at(110, 676, "DE PAPEL"), at(110, 664, "E TINTA")},
			row(652, "03/11/2026", "PIX RECEBIDO", "B-2", "50,00", "950,00"), []pdfItem{at(110, 640, "LOJA 7")},
			row(628, "04/11/2026", "TARIFA", "B-3", "-1,00", "949,00"), []pdfItem{at(110, 616, "DO MÊS")},
		)}, []string{"p1 2026-11-02|PAGTO FORNECEDOR DE PAPEL E TINTA|B-1|-100.00", "p1 2026-11-03|PIX RECEBIDO LOJA 7|B-2|50.00", "p1 2026-11-04|TARIFA DO MÊS|B-3|-1.00"}},

		// As a browser prints it: the names of narrow columns wrap, the others are centered.
		"header on three lines": {[][]pdfItem{sheet([]pdfItem{at(40, 737, "Extrato"), at(200, 737, "de novembro")},
			[]pdfItem{endingAt(450, 725, "Valor do"), endingAt(550, 725, "Saldo")}, []pdfItem{at(40, 719, "Data"), at(110, 719, "Histórico"), at(290, 719, "Documento")},
			[]pdfItem{endingAt(450, 713, "lançamento"), endingAt(550, 713, "(R$)")}, opening, row(680, "02/11/2026", "PIX", "B-1", "100,00", "1.100,00")),
			sheet([]pdfItem{endingAt(450, 725, "Valor do"), endingAt(550, 725, "Saldo")}, []pdfItem{at(40, 719, "Data"), at(110, 719, "Histórico"), at(290, 719, "Documento")},
				[]pdfItem{endingAt(450, 713, "lançamento"), endingAt(550, 713, "(R$)")}, row(690, "03/11/2026", "TARIFA", "B-2", "-1,00", "1.099,00")),
		}, []string{"p1 2026-11-02|PIX|B-1|100.00", "p2 2026-11-03|TARIFA|B-2|-1.00"}},

		"header repeated and text carried to the next page": {[][]pdfItem{
			sheet(head(720), opening, row(60, "02/11/2026", "PAGTO FORNECEDOR", "B-1", "-100,00", "900,00"), []pdfItem{at(250, 20, "Página 1 de 2")}),
			sheet([]pdfItem{at(40, 800, "BANCO FICTÍCIO S.A.")}, head(720), []pdfItem{at(110, 700, "DE PAPEL")}, row(680, "03/11/2026", "PIX", "B-2", "50,00", "950,00")),
		}, []string{"p1 2026-11-02|PAGTO FORNECEDOR DE PAPEL|B-1|-100.00", "p2 2026-11-03|PIX|B-2|50.00"}},

		"no header on the second page": {[][]pdfItem{
			sheet(head(720), opening, row(680, "02/11/2026", "PAGTO", "B-1", "-100,00", "900,00")),
			sheet([]pdfItem{at(40, 800, "BANCO FICTÍCIO S.A."), at(40, 780, "Conta: 0001 / 12345-6")}, row(740, "03/11/2026", "PIX", "B-2", "50,00", "950,00")),
		}, []string{"p1 2026-11-02|PAGTO|B-1|-100.00", "p2 2026-11-03|PIX|B-2|50.00"}},

		"date only on the first of the day": {[][]pdfItem{sheet(head(720), opening,
			row(680, "02/11/2026", "PIX", "B-1", "100,00", ""), row(660, "", "TARIFA", "B-2", "-1,00", "1.099,00"),
		)}, []string{"p1 2026-11-02|PIX|B-1|100.00", "p1 2026-11-02|TARIFA|B-2|-1.00"}},

		"day and month, with the year in the period": {[][]pdfItem{sheet(
			[]pdfItem{at(40, 780, "Período: 15/12/2026 a 14/01/2027")}, head(720), row(700, "14/12", "SALDO ANTERIOR", "", "", "1.000,00"),
			row(680, "20/12", "PIX", "", "1,00", "1.001,00"), row(660, "02/01", "TARIFA", "", "-1,00", "1.000,00"),
		)}, []string{"p1 2026-12-20|PIX||1.00", "p1 2027-01-02|TARIFA||-1.00"}},

		"year of two digits": {[][]pdfItem{sheet(head(720), row(700, "", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "20/12/26", "PIX", "", "1,00", "1.001,00"))},
			[]string{"p1 2026-12-20|PIX||1.00"}},

		"D and C after the amount": {[][]pdfItem{sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00 C"),
			row(680, "02/11/2026", "PIX", "", "100,00 C", "1.100,00 C"), row(660, "03/11/2026", "TARIFA", "", "1.200,00 D", "100,00 D"),
		)}, []string{"p1 2026-11-02|PIX||100.00", "p1 2026-11-03|TARIFA||-1200.00"}},

		"minus after, in parentheses, and the typographic one": {[][]pdfItem{sheet(head(720), opening,
			row(680, "02/11/2026", "A", "", "100,00-", "900,00"), row(660, "03/11/2026", "B", "", "(100,00)", "800,00"), row(640, "04/11/2026", "C", "", "\u2212100,00", "700,00"),
		)}, []string{"p1 2026-11-02|A||-100.00", "p1 2026-11-03|B||-100.00", "p1 2026-11-04|C||-100.00"}},

		"subtotals and limits between the rows": {[][]pdfItem{sheet(head(720), opening, row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"),
			printed(660, "Saldo disponível", "6.100,00"), printed(640, "Total do dia", "100,00"), row(620, "02/11/2026", "TARIFA", "", "-1,00", "1.099,00"),
			row(600, "03/11/2026", "SALDO BLOQUEADO", "", "", "5,00"), row(580, "04/11/2026", "PIX", "", "1,00", "1.100,00"),
		)}, []string{"p1 2026-11-02|PIX||100.00", "p1 2026-11-02|TARIFA||-1.00", "p1 2026-11-04|PIX||1.00"}},

		// Bold made by drawing the text twice, a hair to the side.
		"drawn twice": {[][]pdfItem{sheet(head(720), opening, row(680, "02/11/2026", "PIX 1100", "D11", "1.100,00", "2.100,00"),
			[]pdfItem{at(40.3, 680, "02/11/2026"), at(110.3, 680, "PIX 1100"), at(290.3, 680, "D11"), endingAt(450.3, 680, "1.100,00"), endingAt(550.3, 680, "2.100,00")},
		)}, []string{"p1 2026-11-02|PIX 1100|D11|1100.00"}},

		"dollar style": {[][]pdfItem{sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1,000.00"), row(680, "13/11/2026", "PIX", "", "1,234.56", "2,234.56"))},
			[]string{"p1 2026-11-13|PIX||1234.56"}},
	} {
		got, err := movementsOf(t, fixturePDF(tc.pages...))
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: err %v\n got %s\nwant %s", name, err, strings.Join(got, "\n     "), strings.Join(tc.want, "\n     "))
		}
	}
}

func TestPDFTableCreditAndDebit(t *testing.T) {
	columns := func(credit, debit string) []pdfItem {
		return []pdfItem{at(40, 720, "Data"), at(110, 720, "Lançamentos"), endingAt(350, 720, credit), endingAt(450, 720, debit), endingAt(550, 720, "Saldo")}
	}
	entry := func(y float64, date, description, credit, debit, balance string) []pdfItem {
		return []pdfItem{at(40, y, date), at(110, y, description), endingAt(350, y, credit), endingAt(450, y, debit), endingAt(550, y, balance)}
	}
	want := []string{"p1 2026-11-02|PIX||100.00", "p1 2026-11-03|TARIFA||-1.50"}
	for _, names := range [][2]string{{"Crédito", "Débito"}, {"Entradas (R$)", "Saídas (R$)"}} {
		for debit, zero := range map[string]string{"1,50": "", "-1,50": "0,00"} {
			got, err := movementsOf(t, fixturePDF(sheet(columns(names[0], names[1]), entry(700, "01/11/2026", "SALDO ANTERIOR", "", "", "10,00"),
				entry(680, "02/11/2026", "PIX", "100,00", zero, "110,00"), entry(660, "03/11/2026", "TARIFA", zero, debit, "108,50"))))
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%v, debit %q: %q, %v", names, debit, got, err)
			}
		}
	}
	for name, cells := range map[string][2]string{"both filled": {"100,00", "1,00"}, "negative credit": {"-100,00", ""}, "neither": {"", ""}} {
		got, err := movementsOf(t, fixturePDF(sheet(columns("Crédito", "Débito"), entry(700, "01/11/2026", "SALDO ANTERIOR", "", "", "10,00"),
			entry(680, "02/11/2026", "PIX", "7,00", "", "17,00"), entry(660, "03/11/2026", "X", cells[0], cells[1], "110,00"))))
		if !errors.Is(err, ErrPDFNoTable) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

// Whatever could hide a movement refuses the file.
func TestPDFTableRefusals(t *testing.T) {
	opening := row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00")
	pix := row(680, "02/11/2026", "PIX", "B-1", "100,00", "1.100,00")
	for name, pages := range map[string][][]pdfItem{
		"no table":                 {{at(40, 700, "Prezado cliente, segue o extrato."), at(40, 680, "Saldo anterior: R$ 10,00")}},
		"header and nothing else":  {head(720)},
		"no description column":    {sheet([]pdfItem{at(40, 720, "Data"), endingAt(450, 720, "Valor"), endingAt(550, 720, "Saldo")}, row(700, "02/11/2026", "", "", "1,00", "2,00"))},
		"row without its amount":   {sheet(head(720), opening, pix, row(660, "03/11/2026", "TARIFA", "", "", "1.099,00"))},
		"row without any number":   {sheet(head(720), opening, pix, row(660, "03/11/2026", "TARIFA", "", "", ""), row(640, "04/11/2026", "PIX", "", "1,00", "1.101,00"))},
		"row without description":  {sheet(head(720), opening, pix, row(660, "03/11/2026", "", "", "-1,00", "1.099,00"))},
		"no date to carry":         {sheet(head(720), row(700, "", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "", "PIX", "", "1,00", "1.001,00"))},
		"date that does not exist": {sheet(head(720), opening, row(680, "31/02/2026", "PIX", "", "100,00", "1.100,00"))},
		"day and month, no period": {sheet(head(720), row(700, "01/11", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "02/11", "PIX", "", "1,00", "1.001,00"))},
		"row split between pages": {
			sheet(head(720), opening, pix, []pdfItem{at(40, 60, "03/11/2026"), at(110, 60, "PAGTO FORNECEDOR")}),
			sheet(head(720), row(700, "", "DE PAPEL", "", "-100,00", "1.000,00")),
		},
		"opening date is not of the movement": {sheet(head(720), opening, row(680, "", "PIX", "", "100,00", "1.100,00"))},
		"undated rows after the totals of a page": {
			sheet(head(720), opening, pix, printed(640, "Total de créditos", "100,00")),
			sheet(head(720), row(700, "", "PIX", "", "5,00", "1.105,00")),
		},
		"the same, with no header on the next page": {
			sheet(head(720), opening, pix, printed(640, "Total de créditos", "100,00")),
			row(700, "", "PIX", "", "5,00", "1.105,00"),
		},
		"last row with amounts nobody can place": {sheet(head(720), opening, pix, []pdfItem{at(100, 660, "03/11/2026TARIFA 1,00 1.099,00")})},
		"line too long":                          {sheet(head(720), opening, pix, []pdfItem{{x: 0, y: 660, size: 1.1, text: strings.Repeat("a ", 400)}})},
		"D and C on some amounts only":           {sheet(head(720), opening, row(680, "02/11/2026", "PIX", "", "100,00 C", "1.100,00"), row(660, "03/11/2026", "PIX", "", "50,00", "1.150,00"))},
		"minus and C":                            {sheet(head(720), opening, row(680, "02/11/2026", "PIX", "", "-100,00 C", "1.100,00"))},
		"two conventions":                        {sheet(head(720), opening, row(680, "02/11/2026", "PIX", "", "100.00", "1.100,00"))},
		"no cents":                               {sheet(head(720), opening, row(680, "02/11/2026", "PIX", "", "100", "1.100,00"))},
		"two amounts in one column":              {sheet(head(720), opening, pix, []pdfItem{endingAt(450, 660, "1,00"), endingAt(415, 660, "2,00")}, row(660, "03/11/2026", "PIX", "", "", "1.103,00"))},
		"unreadable character":                   {sheet(head(720), opening, row(680, "02/11/2026", "PIX L\u03A9JA", "", "100,00", "1.100,00"))},
		"another table after": {
			sheet(head(720), opening, pix),
			sheet([]pdfItem{at(40, 720, "Data"), at(110, 720, "Descrição"), endingAt(550, 720, "Valor")}, row(700, "05/12/2026", "BOLETO AGENDADO", "", "", "30,00")),
		},
		"movements after the closing": {sheet(head(720), opening, pix, []pdfItem{at(110, 640, "Saldo final"), endingAt(550, 640, "1.100,00")},
			row(600, "03/11/2026", "PIX", "", "50,00", "1.150,00"))},
		"movements before the table": {sheet([]pdfItem{at(40, 780, "05/12/2026 BOLETO AGENDADO"), at(400, 780, "R$ 30,00")}, head(720), opening, pix)},
		"second account, its balances in the rows": {sheet(head(720), opening, pix, row(660, "30/11/2026", "SALDO FINAL", "", "", "1.100,00"),
			row(640, "30/11/2026", "SALDO ANTERIOR", "", "", "1.100,00"), row(620, "30/11/2026", "PIX", "", "1,00", "1.101,00"))},
		"second account": {
			sheet(head(720), opening, pix, []pdfItem{at(110, 640, "Saldo final"), endingAt(550, 640, "1.100,00")}),
			sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.100,00"), row(680, "05/11/2026", "PIX", "", "1,00", "1.101,00")),
		},
	} {
		if got, err := movementsOf(t, fixturePDF(pages...)); !errors.Is(err, ErrPDFNoTable) {
			t.Errorf("%s: %q, err %v", name, got, err)
		}
	}
}

func TestPDFAmount(t *testing.T) {
	for text, want := range map[string]string{
		"1.234,56": "1234.56 br", "1234,56": "1234.56 br", "R$1.234,56": "1234.56 br", "-R$1.234,56": "-1234.56 br", "R$-1.234,56": "-1234.56 br",
		"1.234,56-": "-1234.56 br", "(1.234,56)": "-1234.56 br", "1.234,56D": "-1234.56 br", "1.234,56C": "1234.56 br", "+0,05": "0.05 br", "1.234,56(-)": "-1234.56 br",
		"1,234.56": "1234.56 us", "1234.56": "1234.56 us", "0,00": "0.00 br", "-1,00D": "-1.00 br",
		// None of these is an amount.
		"1.234": "", "1,234": "", "12.34,56": "", "1.2345,67": "", "--1,00": "", "-1,00-": "", "-1,00C": "", "+1,00D": "", "(1,00": "", "1,00)": "",
		"1,5": "", "12,50%": "", "01/11/2026": "", "10,00,00": "", "99999999999999,99": "", "R$": "", "-": "", "": "",
	} {
		got := ""
		if a, ok := parsePDFAmount(text); ok {
			got = plainCents(a.cents) + " " + a.style
		}
		if got != want {
			t.Errorf("%q = %q, want %q", text, got, want)
		}
	}
}
