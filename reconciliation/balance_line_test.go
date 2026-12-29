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
		// What banks append to the label.
		"SALDO ANTERIOR 31/10/2026",
		"Saldo em 31/10/2026",
		"Saldo em 31/10/2026 23:59",
		"Saldo em 2026-10-31:",
		"Saldo em 31 de outubro de 2026",
		"Saldo em 1º de março",
		"Saldo final - outubro/2026",
		"Saldo final do período",
		"Saldo inicial do mês (10/2026)",
		"Saldo anterior ao período",
		"Saldo em C/C",
		"SALDO EM CONTA CORRENTE",
		"Saldo final da conta corrente 12345-6",
		"Saldo atual - Ag. 0001 Conta: 12.345-X",
		"SALDO TOTAL DISPONÍVEL DIA",
		"Saldo do dia · SALDO DO DIA",
		"Saldo final (R$)",
	}
	for _, desc := range yes {
		if !isBalanceSummary(desc) {
			t.Errorf("isBalanceSummary(%q) = false, want true", desc)
		}
	}
	no := []string{
		"",
		"Pagamento saldo fornecedor",
		"Pix recebido - Pedido #00123",
		"Transferência saldo",
		"Salário",
		// A label with anything else is a movement about a balance.
		"SALDO EM ATRASO CLIENTE X",
		"Saldo em aberto",
		"Saldo em 31/10/2026 - Cliente X",
		"Saldo final do contrato 12 - pagamento",
		"Saldo final 12",
		"Saldo final NF 1020",
		"Saldo final 45/99",
		"Saldo total da rescisão",
		"Saldo total conta de luz",
		"Saldo anterior renegociado",
		"Saldo atual transferido para conta 12345-6",
		"Saldo de abertura empresa Maio Ltda",
		"Saldo disponível resgatado",
		"Saldo finalizado",
		"Saldo iniciais",
	}
	for _, desc := range no {
		if isBalanceSummary(desc) {
			t.Errorf("isBalanceSummary(%q) = true, want false", desc)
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

// The rule is the same whatever the column is called, and in the ledger too.
func TestMovementsAboutABalanceAreKept(t *testing.T) {
	rows := "06/11/2026;SALDO ANTERIOR 05/11/2026;1;500,00\n" +
		"06/11/2026;SALDO EM ATRASO CLIENTE X;2;890,00\n" +
		"07/11/2026;Saldo final do contrato 12 - pagamento;3;-120,00\n" +
		"30/11/2026;SALDO FINAL;4;1.270,00\n"
	for _, header := range []string{"Data;Histórico;Documento;Valor\n", "Data;Histórico / Descrição;Documento / ID;Valor\n"} {
		for _, ledger := range []bool{false, true} {
			opts := ParseOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR, ledger: ledger}
			records, errs := ParseCSV(strings.NewReader(header+rows), opts)
			if len(errs) != 0 {
				t.Fatalf("errors = %v, want none", errs)
			}
			if got := FormatAmount(sumRecordAmounts(records), 100); len(records) != 2 || got != "770.00" {
				t.Fatalf("records = %d summing %s, want the 2 movements, 770.00", len(records), got)
			}
		}
	}
	body := `<OFX><STMTTRN><DTPOSTED>20261106<TRNAMT>890.00<FITID>t1<MEMO>SALDO EM ATRASO CLIENTE X</STMTTRN></OFX>`
	if records, errs := ParseOFX(strings.NewReader(body), ParseOptions{Currency: "BRL", Precision: 100}); len(records) != 1 || len(errs) != 0 {
		t.Fatalf("ofx: records = %d, errors = %v, want the movement", len(records), errs)
	}
}
