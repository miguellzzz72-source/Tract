package reconciliation

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// proofPages are statements of every shape, as the items they are drawn with.
func proofPages() map[string][][]pdfItem {
	days := sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"),
		row(680, "02/11/2026", "PIX LOJA", "E-1", "890,00", ""), row(660, "02/11/2026", "TARIFA", "E-2", "-2,50", ""), row(640, "02/11/2026", "SALDO DO DIA", "", "", "1.887,50"),
		row(620, "04/11/2026", "BOLETO", "E-3", "-87,50", ""), row(600, "04/11/2026", "SALDO DO DIA", "", "", "1.800,00"))
	return map[string][][]pdfItem{
		"by line, centered, two pages": {
			sheet([]pdfItem{at(40, 800, "BANCO FICTÍCIO S.A."), at(40, 780, "Período: 01/11/2026 a 30/11/2026")}, head(720),
				row(700, "01/11/2026", "SALDO ANTERIOR", "-", "-", "R$ 1.000,00"),
				[]pdfItem{at(110, 676, "PIX RECEBIDO"), at(110, 664, "LOJA 7")}, row(670, "02/11/2026", "", "E-1", "R$ 890,00", "R$ 1.890,00"),
				[]pdfItem{at(110, 646, "PIX RECEBIDO"), at(110, 634, "LOJA 7")}, row(640, "02/11/2026", "", "E-1", "R$ 890,00", "R$ 2.780,00")),
			sheet(head(720), row(700, "03/11/2026", "TARIFA", "E-2", "-R$ 2,50", "R$ 2.777,50"), row(680, "05/11/2026", "BOLETO", "E-3", "-R$ 77,50", "R$ 2.700,00"),
				printed(640, "Saldo Anterior (01/11/2026)", "R$ 1.000,00"), printed(620, "Total de Créditos (+)", "R$ 1.780,00"),
				printed(600, "Total de Débitos (-)", "-R$ 80,00"), printed(580, "Saldo Final (30/11/2026)", "R$ 2.700,00")),
		},
		"by day": {days},
		"D and C": {sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00 C"), row(680, "02/11/2026", "PIX", "E-1", "890,00 C", "1.890,00 C"),
			row(660, "03/11/2026", "TARIFA", "E-2", "2.000,00 D", "110,00 D"))},
		"credit and debit, newest first": {sheet(
			[]pdfItem{at(40, 720, "Data"), at(110, 720, "Histórico"), endingAt(400, 720, "Crédito"), endingAt(480, 720, "Débito"), endingAt(560, 720, "Saldo")},
			[]pdfItem{at(40, 700, "03/11/2026"), at(110, 700, "TARIFA"), endingAt(480, 700, "1,50"), endingAt(560, 700, "1.888,50")},
			[]pdfItem{at(40, 680, "02/11/2026"), at(110, 680, "PIX"), endingAt(400, 680, "890,00"), endingAt(560, 680, "1.890,00")},
			[]pdfItem{at(40, 660, "01/11/2026"), at(110, 660, "SALDO ANTERIOR"), endingAt(560, 660, "1.000,00")})},
	}
}

// Damage any one piece of a statement, as a reading error would: the file is refused, or
// what comes out has the same amounts and signs, and the same dates wherever the file
// repeats them.
func TestPDFDamageIsNeverSilent(t *testing.T) {
	read := func(pages [][]pdfItem) (string, error) {
		records, errs := ParsePDF(bytes.NewReader(fixturePDF(pages...)), ParseOptions{SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, file: true})
		if len(errs) > 0 {
			return "", errs[0]
		}
		var out []string
		for _, r := range records {
			out = append(out, r.OccurredAt.Format("02/01/2006")+" "+r.Amount.String())
		}
		return strings.Join(out, ", "), nil
	}
	isAmount := func(s string) bool { return pdfLikeAmount.MatchString(s) }
	damages := map[string]func(pdfItem) []pdfItem{
		"lost":        func(pdfItem) []pdfItem { return nil },
		"drawn twice": func(it pdfItem) []pdfItem { return []pdfItem{it, it} },
		"half a line lower": func(it pdfItem) []pdfItem {
			it.y -= 5
			return []pdfItem{it}
		},
		"one row lower": func(it pdfItem) []pdfItem {
			it.y -= 20
			return []pdfItem{it}
		},
		"off the page": func(it pdfItem) []pdfItem {
			it.x += 700
			return []pdfItem{it}
		},
		"too small to read": func(it pdfItem) []pdfItem {
			it.size = 0.5
			return []pdfItem{it}
		},
		"in the next column": func(it pdfItem) []pdfItem {
			it.x += 100
			return []pdfItem{it}
		},
	}
	for i := 0; i < 12; i++ {
		damages[fmt.Sprintf("character %d misread", i)] = func(it pdfItem) []pdfItem {
			runes := []rune(it.text)
			if i < len(runes) && (isAmount(it.text) || !unicode.IsDigit(runes[i])) {
				switch c := runes[i]; {
				case unicode.IsDigit(c):
					runes[i] = '0' + (c-'0'+1)%10
				case strings.ContainsRune(",.-", c):
					runes[i] = ' '
				}
			}
			it.text = string(runes)
			return []pdfItem{it}
		}
	}
	refused, same := 0, 0
	for name, pages := range proofPages() {
		want, err := read(pages)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for p := range pages {
			for i, item := range pages[p] {
				for kind, damage := range damages {
					changed := slices.Clone(pages)
					changed[p] = slices.Concat(pages[p][:i], damage(item), pages[p][i+1:])
					got, err := read(changed)
					switch {
					case err != nil:
						refused++
					case got == want:
						same++
					case pdfFull.MatchString(item.text) && !strings.Contains(name, "by "):
						// The limit of the proof. Where no date is ever repeated, a row
						// without one looks like the second of its day.
					default:
						t.Errorf("%s: %q %s\n got %s\nwant %s", name, item.text, kind, got, want)
					}
				}
			}
		}
	}
	t.Logf("%d refused, %d read the same", refused, same)
}
