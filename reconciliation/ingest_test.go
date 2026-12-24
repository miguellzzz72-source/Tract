package reconciliation

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseCSVScansPreambleAndBrazilianHeaders(t *testing.T) {
	body := "Extrato de Conta Corrente\n" +
		"Conta;12345-6\n" +
		"Período;01/01/2026 a 31/01/2026\n" +
		"\n" +
		"Data da venda;Valor (R$);Descrição;Histórico;Tipo;Documento;NSU;E2E;TXID\n" +
		"05/01/2026;1.234,56;Recebimento;Venda cartão;Crédito;DOC-1;8881;E2E-1;TX-1\n" +
		"06/01/2026;50,00;Pagamento;Conta de luz;Débito;DOC-2;8882;E2E-2;TX-2\n"

	records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
		SourceID: "src", IngestID: "ing",
		Currency: "BRL", Precision: 100, AmountFormat: FormatBR,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}

	first := records[0]
	if first.Amount.String() != "123456" {
		t.Fatalf("first amount = %s, want 123456", first.Amount)
	}
	if first.ExternalID != "TX-1" || first.Reference != "DOC-1" {
		t.Fatalf("identity = external %q reference %q", first.ExternalID, first.Reference)
	}
	if first.Description != "Recebimento" {
		t.Fatalf("description = %q", first.Description)
	}
	if first.OccurredAt.Day() != 5 || first.OccurredAt.Month() != 1 {
		t.Fatalf("date = %s", first.OccurredAt)
	}
	if records[1].Amount.String() != "-5000" {
		t.Fatalf("debit amount = %s, want -5000", records[1].Amount)
	}
}

func TestParseCSVRowNumbersAccountForPreamble(t *testing.T) {
	body := "Extrato\n" +
		"Conta;1\n" +
		"Data;Valor\n" +
		"02/01/2026;10,00\n" +
		"03/01/2026;quebrado\n"

	records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, AmountFormat: FormatBR,
	})
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "row 5") {
		t.Fatalf("errors = %v, want one naming row 5", errs)
	}
}

func TestParseCSVDecodesWindows1252(t *testing.T) {
	// "Descrição" with ç and ã in Windows-1252, a format Excel in pt-BR writes.
	body := append([]byte("Data;Valor;Descri"), 0xE7, 0xE3, 'o', '\n')
	body = append(body, []byte("02/01/2026;10,00;Compra\n")...)

	records, errs := ParseCSV(bytes.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, AmountFormat: FormatBR,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 || records[0].Description != "Compra" {
		t.Fatalf("records = %+v", records)
	}
}

func TestParseCSVDecodesUTF16(t *testing.T) {
	text := "Data;Valor;Descrição\n02/01/2026;10,00;Compra\n"
	// Encode as UTF-16 LE with a BOM, like Excel's "Unicode Text" export.
	body := []byte{0xFF, 0xFE}
	for _, r := range text {
		body = append(body, byte(r), byte(r>>8))
	}

	records, errs := ParseCSV(bytes.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, AmountFormat: FormatBR,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 || records[0].Amount.String() != "1000" {
		t.Fatalf("records = %+v", records)
	}
}

func TestParseCSVSkipsBlankRowsAndRepeatedHeaders(t *testing.T) {
	body := "data;valor;descricao\n" +
		"02/01/2026;10,00;primeira\n" +
		"\n" +
		"data;valor;descricao\n" +
		"03/01/2026;20,00;segunda\n"

	records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, AmountFormat: FormatBR,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
}

func TestParseCSVDetectsTabAndPipeDelimiters(t *testing.T) {
	for name, body := range map[string]string{
		"tab":  "Data\tValor\tDescrição\n02/01/2026\t10,00\tCompra\n",
		"pipe": "Data|Valor|Descrição\n02/01/2026|10,00|Compra\n",
	} {
		records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
			SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, AmountFormat: FormatBR,
		})
		if len(errs) > 0 {
			t.Fatalf("%s: unexpected errors: %v", name, errs)
		}
		if len(records) != 1 || records[0].Amount.String() != "1000" {
			t.Fatalf("%s: records = %+v", name, records)
		}
	}
}

func TestParseJSONDecodesBOMAndLegacyEncodings(t *testing.T) {
	plain := `[{"date":"2026-01-05","amount":"149.90","description":"Venda","external_id":"E1"}]`
	bom := append([]byte{0xEF, 0xBB, 0xBF}, []byte(plain)...)

	utf16LE := []byte{0xFF, 0xFE}
	for _, r := range plain {
		utf16LE = append(utf16LE, byte(r), byte(r>>8))
	}

	win1252 := []byte(`[{"date":"2026-01-05","amount":"149.90","description":"Descrio","external_id":"E1"}]`)
	win1252 = bytes.Replace(win1252, []byte("Descrio"), []byte{'D', 'e', 's', 'c', 'r', 'i', 0xE7, 0xE3, 'o'}, 1)

	for name, body := range map[string][]byte{"utf8 bom": bom, "utf16le": utf16LE, "windows-1252": win1252} {
		records, errs := ParseJSON(bytes.NewReader(body), ParseOptions{
			SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, AmountFormat: FormatPlain,
		})
		if len(errs) > 0 {
			t.Fatalf("%s: unexpected errors: %v", name, errs)
		}
		if len(records) != 1 || records[0].Amount.String() != "14990" {
			t.Fatalf("%s: records = %+v", name, records)
		}
		want := "Venda"
		if name == "windows-1252" {
			want = "Descrição"
		}
		if records[0].Description != want {
			t.Errorf("%s: description = %q, want %q", name, records[0].Description, want)
		}
	}
}
