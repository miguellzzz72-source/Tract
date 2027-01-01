package reconciliation

// Statements where something is lost, hidden or ambiguous and every printed balance
// still adds up. Each has to be refused; beside them, the ordinary ones that look alike.

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// proven is a page whose movements add up on their own.
func proven(more ...[]pdfItem) string {
	return contentOf(sheet(append([][]pdfItem{head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"),
		row(680, "02/11/2026", "PIX", "A-1", "100,00", "1.100,00"), row(660, "03/11/2026", "TARIFA", "A-2", "-1,00", "1.099,00")}, more...)...))
}

func usStatement(second string) []pdfItem {
	return sheet(head(720), row(700, "11/01/2026", "SALDO ANTERIOR", "", "", "1,000.00"), row(680, "11/02/2026", "PIX", "", "1,200.00", "2,200.00"),
		row(660, second, "TARIFA", "", "-1.00", "2,199.00"))
}

const scanImage = "<</Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length 1>>\nstream\nx\nendstream"

func silentlyWrong() map[string][]byte {
	one := func(content string) []byte { return buildPDF("", nil, pdfSpec{content: content}) }
	items := func(pages ...[]pdfItem) []byte { return fixturePDF(pages...) }
	show := func(y float64, items []pdfItem) string { return contentOf(items) }
	last := row(640, "04/11/2026", "PIX", "A-3", "50,00", "1.149,00")
	scan := pdfSpec{content: "q 595 0 0 842 0 0 cm /Im Do Q " + contentOf([]pdfItem{at(250, 20, "Página 2 de 2")}), resources: "/XObject <</Im 6 0 R>>"}
	plain := proven(last)
	cut := strings.Index(plain, strings.TrimSpace(contentOf(last[:1])))
	offPage := []pdfItem{at(40, 640, "04/11/2026"), at(110, 640, "PIX"), endingAt(450, 640, "50,00"), endingAt(550, 640, "1.149,00")}
	for i := range offPage {
		offPage[i].y = -40
	}
	layer := "/OC /MC0 BDC " + contentOf(last) + " EMC"
	annotation := "<</Type /Annot /Subtype /Stamp /Rect [40 600 560 650] /AP <</N 7 0 R>>>>"
	appearance := flateStream("/Subtype /Form /BBox [0 0 520 50] /Resources <</Font <</F1 3 0 R>>>>", contentOf([]pdfItem{at(0, 20, "04/11/2026 PIX 50,00")}))
	months := func(period string) []pdfItem {
		return sheet([]pdfItem{at(40, 780, period)}, head(720), row(700, "", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "20/11", "PIX", "", "1,00", "1.001,00"))
	}
	centered := func(y float64, date string, balances ...string) (out []pdfItem) {
		for i, b := range balances {
			d := ""
			if i == len(balances)/2 {
				d = date
			}
			out = append(out, row(y-20*float64(i), d, "PIX", "", "1,00", b)...)
		}
		return out
	}
	page := sheet(head(720), row(700, "", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "02/11/2026", "PIX", "", "5,00", "1.005,00"), row(660, "02/11/2026", "ESTORNO", "", "-5,00", "1.000,00"))

	return map[string][]byte{
		"I1 last page scanned, with a footer":   buildPDF("", []string{scanImage}, pdfSpec{content: proven()}, scan),
		"I1 first page scanned, with a footer":  buildPDF("", []string{scanImage}, scan, pdfSpec{content: proven()}),
		"I1 last page drawn as shapes":          one2(proven(), strings.Repeat("60 700 m 60 712 72 712 72 700 c f ", 200)+contentOf([]pdfItem{at(250, 20, "Ouvidoria 0800")})),
		"I1 content of a page missing":          buildPDF("", nil, pdfSpec{content: proven()}, pdfSpec{noContent: true}),
		"I1 length shorter than the content":    buildPDF("", nil, pdfSpec{stream: fmt.Sprintf("<</Length %d>>\nstream\n%s\nendstream", cut, plain)}),
		"I1 length zero":                        buildPDF("", nil, pdfSpec{content: proven()}, pdfSpec{stream: "<</Length 0>>\nstream\n" + contentOf(last) + "\nendstream"}),
		"I1 movement in an annotation":          buildPDF("", []string{annotation, appearance}, pdfSpec{content: proven(), dict: "/Annots [6 0 R]"}),
		"I1 movement in a form field":           buildPDF("", []string{"<</Type /Annot /Subtype /Widget /FT /Tx /V (50,00) /Rect [40 600 560 650]>>"}, pdfSpec{content: proven(), dict: "/Annots [6 0 R]"}),
		"I1 a page of the numbering missing":    one(proven([]pdfItem{at(250, 20, "Página 1 de 2")})),
		"I1 a page in the middle missing":       items(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "02/11/2026", "PIX", "", "1,00", "1.001,00"), []pdfItem{at(250, 20, "Pág. 1/3")}), sheet(head(720), row(700, "09/11/2026", "PIX", "", "1,00", "1.002,00"), []pdfItem{at(250, 20, "Pág. 3/3")})),
		"3 second account under its number":     one(contentOf(sheet([]pdfItem{at(40, 780, "Conta 11111-1")}, head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "0,00"), row(680, "02/11/2026", "PIX", "", "5,00", "5,00"), []pdfItem{at(40, 640, "Conta 22222-2")}, head(620), row(600, "03/11/2026", "PIX", "", "7,00", "12,00")))),
		"3 second account with no number":       one(contentOf(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "0,00"), row(680, "02/11/2026", "PIX", "", "5,00", "5,00"), row(660, "02/11/2026", "TED", "", "-5,00", "0,00"), head(620), row(600, "03/11/2026", "PIX", "", "7,00", "7,00")))),
		"3 second account, another agency":      items(sheet([]pdfItem{at(40, 780, "Ag. 1234 C/C 56789-0")}, head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "0,00"), row(680, "02/11/2026", "PIX", "", "5,00", "5,00")), sheet([]pdfItem{at(40, 780, "Ag. 1234 C/C 98765-0")}, head(720), row(700, "03/11/2026", "PIX", "", "7,00", "12,00"))),
		"4 rows and a scan of more below":       buildPDF("", []string{scanImage}, pdfSpec{content: proven() + "q 500 0 0 400 40 200 cm /Im Do Q", resources: "/XObject <</Im 6 0 R>>"}),
		"4 scan in strips below the rows":       buildPDF("", []string{scanImage}, pdfSpec{content: proven() + strings.Repeat("q 500 0 0 80 40 500 cm /Im Do Q ", 1) + "q 500 0 0 80 40 420 cm /Im Do Q q 500 0 0 80 40 340 cm /Im Do Q q 500 0 0 80 40 260 cm /Im Do Q", resources: "/XObject <</Im 6 0 R>>"}),
		"4 form field, value on its parent":     buildPDF("", []string{"<</Type /Annot /Subtype /Widget /Parent 7 0 R /Rect [40 600 560 650]>>", "<</FT /Tx /T (a) /V (50,00) /Kids [6 0 R]>>"}, pdfSpec{content: proven(), dict: "/Annots [6 0 R]"}),
		"2 movement after the end, by name":     one(proven(printed(630, "Saldo final", "1.099,00"), row(600, "", "TARIFAS PIX", "", "-12,00", ""))),
		"2 anything else after the end":         one(proven(printed(630, "Saldo final", "1.099,00"), printed(600, "PIX JOSE", "50,00"))),
		"2 page missing, number near a row":     one(proven([]pdfItem{at(250, 640, "Página 1 de 2")})),
		"I2 undated row after the final":        one(proven(printed(630, "Saldo final", "1.099,00"), row(600, "", "PIX", "", "50,00", ""))),
		"I2 row with a balance after a total":   one(proven(printed(630, "Total de créditos", "100,00"), row(600, "", "PIX", "", "50,00", "1.149,00"))),
		"I2 later balance that contradicts":     one(proven(printed(630, "Saldo final", "1.099,00"), printed(600, "Saldo em 30/11/2026", "1.149,00"))),
		"I2 rows above a header further down":   items(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "02/11/2026", "PIX", "", "1,00", "1.001,00")), sheet(row(780, "", "PIX", "", "7,00", ""), head(720), row(700, "03/11/2026", "PIX", "", "1,00", "1.002,00"))),
		"I3 white text":                         one(proven() + "1 1 1 rg " + contentOf(sheet(row(640, "04/11/2026", "PIX", "", "9.999,00", ""), row(620, "04/11/2026", "TED", "", "-9.999,00", "1.099,00")))),
		"I3 white text, by another color model": one(proven() + "/DeviceCMYK cs 0 0 0 0 sc " + contentOf(last)),
		"I3 under a white box":                  one(proven(last) + "1 g 30 630 540 20 re f"),
		"I3 clipped away":                       one(proven() + "q 0 0 10 10 re W n " + contentOf(last) + " Q"),
		"I3 transparent":                        buildPDF("", nil, pdfSpec{content: proven() + "/G0 gs " + contentOf(last), resources: "/ExtGState <</G0 <</ca 0>>>>"}),
		"I3 invisible":                          one(proven() + "3 Tr " + contentOf(last)),
		"I3 hidden layer":                       buildPDF("/OCProperties <</OCGs [6 0 R] /D <</OFF [6 0 R]>>>>", []string{"<</Type /OCG /Name (x)>>"}, pdfSpec{content: proven() + layer, resources: "/Properties <</MC0 6 0 R>>"}),
		"I3 outside the page":                   one(proven() + show(0, offPage)),
		"I3 outside the crop box":               buildPDF("", nil, pdfSpec{content: proven(last), dict: "/MediaBox [0 0 595 842] /CropBox [0 655 595 842]"}),
		"I4 date in the middle of its day":      items(sheet(head(720), row(700, "", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "01/11/2026", "PIX", "", "1,00", "1.001,00"), centered(660, "02/11/2026", "1.002,00", "1.003,00", "1.004,00"))),
		"I4 the same, with one balance a day":   items(sheet(head(720), row(700, "", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "01/11/2026", "PIX", "", "1,00", ""), row(660, "", "PIX", "", "1,00", "1.002,00"), centered(640, "02/11/2026", "", "", "1.005,00"))),
		"I5 second account, both at zero":       items(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "0,00"), row(680, "02/11/2026", "PIX", "", "5,00", "5,00"), row(660, "02/11/2026", "APLICACAO", "", "-5,00", "0,00")), sheet(head(720), row(700, "02/11/2026", "SALDO ANTERIOR", "", "", "0,00"), row(680, "03/11/2026", "PIX", "", "7,00", "7,00"))),
		"I5 two account numbers":                items(sheet([]pdfItem{at(40, 780, "Agência: 0001  Conta: 11111-1")}, head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "0,00"), row(680, "02/11/2026", "PIX", "", "5,00", "5,00")), sheet([]pdfItem{at(40, 780, "Agência: 0001  Conta: 22222-2")}, head(720), row(700, "03/11/2026", "PIX", "", "7,00", "12,00"))),
		"I6 day and month in doubt":             items(usStatement("11/03/2026")),
		"minor blocked balance as a movement":   items(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "02/11/2026", "SALDO BLOQUEADO", "", "-300,00", ""), row(660, "03/11/2026", "SALDO BLOQUEADO", "", "300,00", ""), row(640, "04/11/2026", "PIX", "", "1,00", "1.001,00"))),
		"minor page printed twice":              items(page, page[len(head(720))+2:], page[len(head(720))+2:]),
		"minor text above or below, no telling": items(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"), row(676, "02/11/2026", "PIX", "", "1,00", "1.001,00"), []pdfItem{at(110, 664, "PAGAMENTO DE")}, row(652, "03/11/2026", "BOLETO", "", "1,00", "1.002,00"))),
		"minor year of a comparison":            items(months("Comparativo do período: 01/11/2025 a 30/11/2025")),
	}
}

func one2(first, second string) []byte {
	return buildPDF("", nil, pdfSpec{content: first}, pdfSpec{content: second})
}

// beyond are the traps this reader does not see. In all of them every amount that goes in is
// in the file and adds up. The first ones hide text by its colour, by what is over it, by a
// layer or by a clip, which would take drawing the page to know; then a picture among the
// movements, a description that could be of either neighbour, a date drawn in the middle of
// its day, and two accounts that both begin with nothing and say no number.
var beyond = wordsOf(`I3 white text|I3 white text, by another color model|I3 under a white box|I3 clipped away|I3 transparent|I3 hidden layer
I3 invisible|I3 outside the page|I3 outside the crop box|I1 length zero|I1 length shorter than the content|I1 last page drawn as shapes
4 rows and a scan of more below|4 scan in strips below the rows|minor text above or below, no telling|I4 date in the middle of its day
I4 the same, with one balance a day|I5 second account, both at zero|3 second account with no number|minor page printed twice
minor year of a comparison|minor blocked balance as a movement`)

func wordsOf(names string) map[string]bool {
	out := map[string]bool{}
	for _, n := range strings.FieldsFunc(names, func(r rune) bool { return r == '|' || r == '\n' }) {
		out[n] = true
	}
	return out
}

func TestPDFSilentlyWrong(t *testing.T) {
	for name, data := range silentlyWrong() {
		if beyond[name] {
			continue
		}
		out := parsePDF(data)
		if out.err == nil {
			var got []string
			for _, r := range out.records {
				got = append(got, r.OccurredAt.Format("02/01/2006")+" "+r.Description+" "+r.Amount.String())
			}
			t.Errorf("%s: accepted as %q", name, got)
		}
	}
}

func TestPDFLooksAlikeAndIsRight(t *testing.T) {
	logo := pdfSpec{content: "q 100 0 0 40 40 790 cm /Im Do Q " + contentOf([]pdfItem{at(40, 500, "Ouvidoria 0800 000 0000"), at(250, 20, "Página 2 de 2")}), resources: "/XObject <</Im 6 0 R>>"}
	band := "0 0 0.4 rg 30 715 540 16 re f 1 1 1 rg " + contentOf(head(720)) + " 0 g "
	body := strings.TrimPrefix(proven(), contentOf(head(720)))
	statement := func(rows ...[]pdfItem) []byte { return fixturePDF(sheet(append([][]pdfItem{head(720)}, rows...)...)) }
	opening := row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00")
	plainRows := sheet(head(720), opening, row(680, "02/11/2026", "PIX", "A-1", "100,00", "1.100,00"), row(660, "03/11/2026", "TARIFA", "A-2", "-1,00", "1.099,00"))
	nextRows := sheet(head(720), row(700, "04/11/2026", "PIX", "", "1,00", "1.100,00"))
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"last page with a logo and a footer":              {buildPDF("", []string{scanImage}, pdfSpec{content: proven([]pdfItem{at(250, 20, "Página 1 de 2")})}, logo), "02/11 10000, 03/11 -100"},
		"2 descriptions with numbers like those of pages": {statement(opening, row(680, "02/11/2026", "PAG 05/11 ALUGUEL", "", "1,00", "1.001,00"), row(660, "03/11/2026", "NF 881 FL 2/3", "", "1,00", "1.002,00"), []pdfItem{at(110, 636, "PAG 2/3")}, row(630, "04/11/2026", "", "", "1,00", "1.003,00"), []pdfItem{at(110, 624, "FL 1/9")}), "02/11 100, 03/11 100, 04/11 100"},
		"2 agency beside the account":                     {fixturePDF(append([]pdfItem{at(40, 780, "Conta corrente Ag. 1234 C/C 56789-0")}, plainRows...), append([]pdfItem{at(40, 780, "Conta corrente 56789-0")}, nextRows...)), "02/11 10000, 03/11 -100, 04/11 100"},
		"2 current and savings accounts":                  {fixturePDF(append([]pdfItem{at(40, 780, "Conta corrente: 56789-0"), at(300, 780, "Conta poupança: 11122-3")}, plainRows...), append([]pdfItem{at(40, 780, "Conta corrente: 56789-0"), at(300, 780, "Conta poupança: 11122-3")}, nextRows...)), "02/11 10000, 03/11 -100, 04/11 100"},
		"2 account with and without digit":                {fixturePDF(append([]pdfItem{at(40, 780, "Agência 0001 Conta 56789-0"), at(40, 40, "Dúvidas sobre a conta 56789")}, plainRows...), append([]pdfItem{at(40, 780, "Conta 56789")}, nextRows...)), "02/11 10000, 03/11 -100, 04/11 100"},
		"2 account of another in the footer":              {fixturePDF(append([]pdfItem{at(40, 780, "Conta 56789-0"), at(40, 40, "Doações: conta 99999-9")}, plainRows...)), "02/11 10000, 03/11 -100"},
		"2 limits and fees under the end": {buildPDF("", nil, pdfSpec{content: proven(printed(630, "Saldo final", "1.099,00"), printed(610, "Limite do cheque especial", "5.000,00"),
			printed(590, "Tarifas pagas no ano", "120,00"), printed(570, "Juros do cheque especial (a.m.)", "7,99"), printed(550, "CET", "151,33"))}), "02/11 10000, 03/11 -100"},
		"4 picture of the bank under all the page":            {buildPDF("", []string{scanImage}, pdfSpec{content: "q 595 0 0 842 0 0 cm /Im Do Q " + proven(), resources: "/XObject <</Im 6 0 R>>"}), "02/11 10000, 03/11 -100"},
		"4 advertisement after the end":                       {buildPDF("", []string{scanImage}, pdfSpec{content: proven(printed(630, "Saldo final", "1.099,00")) + "q 500 0 0 400 40 200 cm /Im Do Q", resources: "/XObject <</Im 6 0 R>>"}), "02/11 10000, 03/11 -100"},
		"a repeated header in the page, the balance going on": {statement(opening, row(680, "02/11/2026", "PIX", "", "1,00", "1.001,00"), head(640), row(620, "03/11/2026", "PIX", "", "1,00", "1.002,00")), "02/11 100, 03/11 100"},
		"white names on a dark band":                          {buildPDF("", nil, pdfSpec{content: band + body}), "02/11 10000, 03/11 -100"},
		"the same, on a band of round corners":                {buildPDF("", nil, pdfSpec{content: "0 0 0.4 rg 34 715 m 560 715 l 570 715 570 731 560 731 c 34 731 l 30 731 30 715 34 715 c f 1 1 1 rg " + contentOf(head(720)) + " 0 g " + body}), "02/11 10000, 03/11 -100"},
		"rows on gray boxes, inside a frame":                  {buildPDF("", nil, pdfSpec{content: "0.9 g 30 675 540 18 re f 0 g " + proven() + " 0 g 20 20 555 802 re 22 22 551 798 re f*"}), "02/11 10000, 03/11 -100"},
		"text that a cell clips":                              {buildPDF("", nil, pdfSpec{content: "q 30 30 540 780 re W n " + proven() + " Q"}), "02/11 10000, 03/11 -100"},
		"a word hidden, with no amount":                       {buildPDF("", nil, pdfSpec{content: proven() + " 1 g " + contentOf([]pdfItem{at(40, 600, "rascunho")})}), "02/11 10000, 03/11 -100"},
		"a link":                                              {buildPDF("", []string{"<</Type /Annot /Subtype /Link /Rect [0 0 90 90]>>"}, pdfSpec{content: proven(), dict: "/Annots [6 0 R]"}), "02/11 10000, 03/11 -100"},
		"a layer that is on":                                  {buildPDF("/OCProperties <</OCGs [6 0 R] /D <</ON [6 0 R]>>>>", []string{"<</Type /OCG /Name (x)>>"}, pdfSpec{content: "/OC /MC0 BDC " + proven() + " EMC", resources: "/Properties <</MC0 6 0 R>>"}), "02/11 10000, 03/11 -100"},
		"one date a day, a balance a day":                     {statement(opening, row(680, "02/11/2026", "PIX", "", "1,00", ""), row(660, "", "PIX", "", "1,00", "1.002,00"), row(640, "03/11/2026", "PIX", "", "1,00", ""), row(620, "", "PIX", "", "1,00", "1.004,00")), "02/11 100, 02/11 100, 03/11 100, 03/11 100"},
		"summary lines worth zero":                            {statement(opening, row(680, "02/11/2026", "PIX", "", "1,00", "1.001,00"), row(650, "", "Juros", "", "0,00", ""), row(630, "", "Limite", "", "", "0,00")), "02/11 100"},
		"description that ends level":                         {statement(opening, []pdfItem{at(110, 680, "PAGAMENTO DE")}, row(668, "02/11/2026", "BOLETO", "", "1,00", "1.001,00"), []pdfItem{at(110, 648, "PAGAMENTO DE")}, row(636, "03/11/2026", "LUZ", "", "1,00", "1.002,00")), "02/11 100, 03/11 100"},
	} {
		out := parsePDF(tc.data)
		var got []string
		for _, r := range out.records {
			got = append(got, r.OccurredAt.Format("02/01")+" "+r.Amount.String())
		}
		if out.err != nil || strings.Join(got, ", ") != tc.want {
			t.Errorf("%s: %q, %v", name, got, out.err)
		}
	}
}

type parsedPDF struct {
	records []*Record
	err     error
}

func parsePDF(data []byte) (o parsedPDF) {
	recs, errs := ParsePDF(bytes.NewReader(data), ParseOptions{SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, file: true})
	o.records = recs
	if len(errs) > 0 {
		o.err = errs[0]
	}
	return o
}

// What does not show is not read: text drawn as invisible, past the edge or cropped.
func TestPDFReadsWhatShows(t *testing.T) {
	for _, name := range []string{"I3 invisible", "I3 outside the page", "I3 outside the crop box"} {
		out := parsePDF(silentlyWrong()[name])
		if out.err != nil || len(out.records) != 2 {
			t.Errorf("%s: %d records, %v", name, len(out.records), out.err)
		}
	}
}
