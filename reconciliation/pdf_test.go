package reconciliation

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

var pdfOpts = ParseOptions{SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100}

// threeLayouts are the same movements in the three shapes a bank prints them.
func threeLayouts() map[string][]byte {
	pix := "PIX RECEBIDO - LOJA 7"
	return map[string][]byte{
		"one amount": fixturePDF(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "-", "-", "R$ 1.000,00"),
			row(680, "02/11/2026", pix, "E-1", "R$ 890,00", "R$ 1.890,00"), row(660, "02/11/2026", pix, "E-1", "R$ 890,00", "R$ 2.780,00"),
			row(640, "03/11/2026", "TARIFA; \"PJ\"", "", "-R$ 1,50", "R$ 2.778,50"))),
		"credit and debit": fixturePDF(sheet(
			[]pdfItem{at(40, 720, "Data"), at(110, 720, "Histórico"), at(290, 720, "Docto"), endingAt(400, 720, "Crédito"), endingAt(480, 720, "Débito"), endingAt(560, 720, "Saldo")},
			[]pdfItem{at(40, 700, "01/11/2026"), at(110, 700, "SALDO ANTERIOR"), endingAt(560, 700, "1.000,00")},
			[]pdfItem{at(40, 680, "02/11/2026"), at(110, 680, pix), at(290, 680, "E-1"), endingAt(400, 680, "890,00"), endingAt(560, 680, "1.890,00")},
			[]pdfItem{at(40, 660, "02/11/2026"), at(110, 660, pix), at(290, 660, "E-1"), endingAt(400, 660, "890,00"), endingAt(560, 660, "2.780,00")},
			[]pdfItem{at(40, 640, "03/11/2026"), at(110, 640, "TARIFA; \"PJ\""), endingAt(480, 640, "1,50"), endingAt(560, 640, "2.778,50")})),
		"balance by day": fixturePDF(sheet(head(720), row(700, "", "SALDO ANTERIOR", "", "", "1.000,00 C"),
			row(680, "02/11/2026", pix, "E-1", "890,00 C", ""), row(660, "", pix, "E-1", "890,00 C", ""), row(640, "", "SALDO DO DIA", "", "", "2.780,00 C"),
			row(620, "03/11/2026", "TARIFA; \"PJ\"", "", "1,50 D", ""), row(600, "", "SALDO DO DIA", "", "", "2.778,50 C"))),
	}
}

func TestParsePDFThreeLayouts(t *testing.T) {
	ids := map[string]string{}
	for name, data := range threeLayouts() {
		records, errs := ParsePDF(context.Background(), bytes.NewReader(data), pdfOpts)
		if len(errs) != 0 || len(records) != 3 {
			t.Fatalf("%s: %d record(s), %v", name, len(records), errs)
		}
		var got, id []string
		for _, r := range records {
			got = append(got, r.OccurredAt.Format("2006-01-02")+"|"+r.Description+"|"+r.Reference+"|"+r.Amount.String()+"|"+r.Currency)
			id = append(id, r.ExternalID)
		}
		want := `2026-11-02|PIX RECEBIDO - LOJA 7|E-1|89000|BRL 2026-11-02|PIX RECEBIDO - LOJA 7|E-1|89000|BRL 2026-11-03|TARIFA; "PJ"||-150|BRL`
		if strings.Join(got, " ") != want {
			t.Errorf("%s:\n got %s\nwant %s", name, strings.Join(got, " "), want)
		}
		if id[0] == id[1] {
			t.Errorf("%s: two identical movements share an id", name)
		}
		ids[strings.Join(id, ",")] = name
	}
	if len(ids) != 1 {
		t.Errorf("the same movements have other ids in another layout: %v", ids)
	}
}

// testdata/extrato.pdf is made by hand and fictitious: plain Helvetica, with no widths
// and nothing compressed. The API and the command line are tested with it too.
func TestParsePDFSampleFile(t *testing.T) {
	data, err := os.ReadFile("testdata/extrato.pdf")
	if err != nil {
		t.Fatal(err)
	}
	records, errs := ParsePDF(context.Background(), bytes.NewReader(data), pdfOpts)
	if len(errs) != 0 || len(records) != 2 || records[0].Amount.String() != "123456" || records[1].Amount.String() != "-450" || records[1].Description != "TARIFA DE MANUTENÇÃO" {
		t.Errorf("%+v, %v", records, errs)
	}
}

// The format declared for the source is about files that leave a doubt. Here two
// decimals and the balance settle it.
func TestParsePDFIgnoresTheDeclaredFormat(t *testing.T) {
	for _, format := range []string{"", FormatPlain, FormatBR, FormatUS} {
		opts := pdfOpts
		opts.AmountFormat = format
		if records, errs := ParsePDF(context.Background(), bytes.NewReader(threeLayouts()["one amount"]), opts); len(errs) != 0 || len(records) != 3 || records[0].Amount.String() != "89000" {
			t.Errorf("%q: %v %v", format, records, errs)
		}
	}
	opts := pdfOpts
	opts.FieldMap = map[string]string{FieldDescription: "Favorecido", FieldDate: "Dia"}
	mapped := fixturePDF(sheet([]pdfItem{at(40, 720, "Dia"), at(110, 720, "Favorecido"), endingAt(450, 720, "Valor"), endingAt(550, 720, "Saldo")},
		row(700, "", "SALDO ANTERIOR", "", "", "1,00"), row(680, "02/11/2026", "LOJA", "", "1,00", "2,00")))
	if records, errs := ParsePDF(context.Background(), bytes.NewReader(mapped), opts); len(errs) != 0 || len(records) != 1 || records[0].Description != "LOJA" {
		t.Errorf("field map: %v %v", records, errs)
	}
	opts = pdfOpts
	opts.Precision = 1
	if records, errs := ParsePDF(context.Background(), bytes.NewReader(threeLayouts()["one amount"]), opts); len(errs) != 1 || records != nil {
		t.Errorf("precision without cents: %v %v", records, errs)
	}
}

func TestIngestPDF(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	svc := &Service{Store: store}
	src := &Source{ID: "s", Name: "banco", Kind: KindFile, Currency: "BRL", Precision: 100, Active: true}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatal(err)
	}
	data := threeLayouts()["one amount"]
	ing, err := svc.IngestFile(ctx, src, bytes.NewReader(data), "pdf")
	if err != nil || ing.RecordCount != 3 || ing.RejectedCount != 0 {
		t.Fatalf("ingest = %+v, %v", ing, err)
	}
	if ing, err = svc.IngestFile(ctx, src, bytes.NewReader(data), "pdf"); err != nil || ing.RecordCount != 0 || ing.SkippedCount != 3 {
		t.Errorf("again = %+v, %v", ing, err)
	}

	// Nothing of a refused file is stored, not even the movements before the error.
	wrong := fixturePDF(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"),
		row(680, "20/11/2026", "NOVO", "", "1,00", "1.001,00"), row(660, "21/11/2026", "OUTRO", "", "1,00", "1.003,00")))
	ing, err = svc.IngestFile(ctx, src, bytes.NewReader(wrong), "pdf")
	if err == nil || ing.Status != IngestFailed || ing.RecordCount != 0 || len(ing.Rejected) != 1 || !strings.Contains(ing.Rejected[0].Reason, "does not add up") {
		t.Errorf("refused = %+v, %v", ing, err)
	}

	_, err = svc.ImportLedgerEntries(ctx, bytes.NewReader(data), "pdf", ImportOptions{Currency: "BRL", Precision: 100})
	if !errors.Is(err, ErrLedgerPDF) {
		t.Errorf("ledger: %v", err)
	}
}

func TestReconcileLocalPDF(t *testing.T) {
	data := threeLayouts()["credit and debit"]
	book := []byte("data;descricao;documento;valor\n02/11/2026;PIX RECEBIDO - LOJA 7;E-1;890,00\n02/11/2026;PIX RECEBIDO - LOJA 7;E-1;890,00\n03/11/2026;TARIFA;;-1,50\n")
	// By its content, whatever its name.
	for _, name := range []string{"extrato.pdf", "extrato.txt"} {
		report, err := ReconcileLocalFiles(LocalFile{Name: name, Data: data}, LocalFile{Name: "livro.csv", Data: book}, LocalOptions{}, "auto")
		if err != nil || report.Statement.Records != 3 || report.Statement.Total != "1778.50" {
			t.Errorf("%s: %+v, %v", name, report, err)
		}
	}

	fail := func(statement, ledger LocalFile) string {
		_, err := ReconcileLocalFiles(statement, ledger, LocalOptions{}, "auto")
		if err == nil {
			t.Fatalf("%s and %s were accepted", statement.Name, ledger.Name)
		}
		return err.Error()
	}
	csv := LocalFile{Name: "livro.csv", Data: book}
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"password": {writePDF([]string{"<</Type /Catalog>>"}, "/Encrypt <<>>"), "protegido por senha"},
		"scan":     {pdfWithContents(""), "não tem texto"},
		"damaged":  {[]byte("%PDF-1.7\n"), "danificado"},
		"large":    {fixturePDF(make([][]pdfItem, pdfMaxPages+1)...), "no máximo 200 páginas"},
		"no table": {fixturePDF([]pdfItem{at(40, 700, "Prezado cliente")}), "tabela de lançamentos do PDF não foi reconhecida"},
		"page of the table": {fixturePDF(sheet(head(720), row(700, "", "SALDO ANTERIOR", "", "", "1,00"), row(680, "02/11/2026", "PIX", "", "", "2,00"))),
			"não foi reconhecida na página 1"},
		"hidden amounts": {pdfWithContents("1 g " + contentOf([]pdfItem{at(40, 700, "1,00")}) + "0 g " + contentOf([]pdfItem{at(40, 600, "texto")})), "na página 1 valores ou datas que não aparecem"},
		"no balance":     {fixturePDF(sheet(head(720), row(680, "02/11/2026", "PIX", "", "1,00", "2,00"))), "saldo anterior e um saldo depois do último lançamento"},
		"does not add up": {fixturePDF(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "02/11/2026", "PIX", "", "80,00", "1.008,00"))),
			"não fecha: na página 1, em 02/11/2026, o saldo impresso é 1.008,00, mas os lançamentos lidos dão 1.080,00, uma diferença de -72,00"},
		"total": {fixturePDF(sheet(head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "0,00"), row(680, "02/11/2026", "PIX", "", "8,00", "8,00"), printed(650, "Total de créditos", "9,00"))),
			"o total de créditos impresso é 9,00"},
	} {
		if got := fail(LocalFile{Name: "extrato.pdf", Data: tc.data}, csv); !strings.HasPrefix(got, "extrato extrato.pdf (pdf): ") || !strings.Contains(got, tc.want) || strings.Contains(got, "reconciliation:") {
			t.Errorf("%s: %s", name, got)
		}
	}
	if got := fail(csv, LocalFile{Name: "livro.pdf", Data: data}); !strings.Contains(got, "livro livro.pdf (pdf): o livro não pode ser um PDF") {
		t.Errorf("ledger: %s", got)
	}
}
