package reconciliation

import (
	"strings"
	"testing"
)

func TestIsBalanceSummary(t *testing.T) {
	yes := []string{
		"Saldo anterior",
		"SALDO ANTERIOR",
		"Saldo final",
		"Saldo disponível",
		"saldo do dia 31/10",
		"  Saldo em conta  ",
		"Saldo",
		"*SALDO ANTERIOR*",
		"Saldo de abertura",
	}
	for _, desc := range yes {
		if !isBalanceSummary(desc) {
			t.Fatalf("isBalanceSummary(%q) = false, want true", desc)
		}
	}
	no := []string{
		"",
		"Pagamento saldo fornecedor",
		"Pix recebido - Pedido #00123",
		"Transferência saldo",
		"Salário",
	}
	for _, desc := range no {
		if isBalanceSummary(desc) {
			t.Fatalf("isBalanceSummary(%q) = true, want false", desc)
		}
	}
}

func TestParseCSVSkipsBalanceSummaryLines(t *testing.T) {
	body := "Data;Histórico;Nº documento;Valor (R$)\n" +
		"31/10/2026;SALDO ANTERIOR;;R$ 12.345,67\n" +
		"01/11/2026;Pix recebido - Pedido #00001;E123;100,00\n" +
		"01/11/2026;Saldo disponível;;R$ 13.000,00\n" +
		"02/11/2026;Pagamento saldo fornecedor;PED-9;50,00\n" +
		"30/11/2026;SALDO FINAL;;R$ 13.050,00\n"
	records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
		Currency: "BRL", Precision: 100, AmountFormat: FormatBR,
	})
	if len(errs) != 0 {
		t.Fatalf("errors = %v, want none", errs)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2 (balance rows skipped)", len(records))
	}
	if records[0].Description != "Pix recebido - Pedido #00001" || records[1].Description != "Pagamento saldo fornecedor" {
		t.Fatalf("descriptions = %q, %q", records[0].Description, records[1].Description)
	}
}

func TestParseOFXSkipsBalanceSummaryLine(t *testing.T) {
	body := `OFXHEADER:100
DATA:OFXSGML
VERSION:102

<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL<BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20261031000000<TRNAMT>12345.67<FITID>b1<MEMO>SALDO ANTERIOR</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20261101000000<TRNAMT>100.00<FITID>t1<MEMO>Pix recebido</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`
	records, errs := ParseOFX(strings.NewReader(body), ParseOptions{Currency: "BRL", Precision: 100})
	if len(errs) != 0 {
		t.Fatalf("errors = %v, want none", errs)
	}
	if len(records) != 1 || records[0].ExternalID != "t1" {
		t.Fatalf("records = %+v, want only the real transaction", records)
	}
}
