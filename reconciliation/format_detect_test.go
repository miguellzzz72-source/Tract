package reconciliation

import "testing"

func TestInferAmountFormat(t *testing.T) {
	cases := []struct {
		name    string
		samples []string
		want    string
	}{
		{"brazilian decimal comma", []string{"-150,00", "1.250,50"}, FormatBR},
		{"brazilian thousands only", []string{"1.500", "2.000"}, FormatBR},
		{"brazilian comma simple", []string{"10,50", "0,05"}, FormatBR},
		{"us grouping", []string{"1,234.56", "-42.50"}, FormatUS},
		{"us thousands no decimals", []string{"1,234", "12,345,678"}, FormatUS},
		{"plain with decimals", []string{"1500.00", "-42.50"}, FormatPlain},
		{"plain tokens", []string{"1500", "42"}, FormatPlain},
		{"empty", nil, FormatPlain},
	}
	for _, tc := range cases {
		if got := inferAmountFormat(tc.samples, 100); got != tc.want {
			t.Fatalf("%s: inferAmountFormat(%v) = %q, want %q", tc.name, tc.samples, got, tc.want)
		}
	}
}

func TestDetectAmountFormatFromCSV(t *testing.T) {
	br := []byte("Data;Valor;Descrição\n05/01/2026;1.234,56;Venda\n")
	if got := DetectAmountFormat("csv", br, ParseOptions{Precision: 100}); got != FormatBR {
		t.Fatalf("BR csv detected as %q", got)
	}
	us := []byte("date,amount,description\n2026-01-05,\"1,234.56\",Sale\n")
	if got := DetectAmountFormat("csv", us, ParseOptions{Precision: 100}); got != FormatUS {
		t.Fatalf("US csv detected as %q", got)
	}
}

func TestDetectAmountFormatFromJSON(t *testing.T) {
	body := []byte(`[{"date":"2026-01-05","amount":"1.234,56","description":"Venda"}]`)
	if got := DetectAmountFormat("json", body, ParseOptions{Precision: 100}); got != FormatBR {
		t.Fatalf("BR json detected as %q", got)
	}
}

func TestDetectAmountFormatFromOFX(t *testing.T) {
	body := []byte(`<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>1.234,56<FITID>X<MEMO>Venda</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`)
	if got := DetectAmountFormat("ofx", body, ParseOptions{Precision: 100}); got != FormatBR {
		t.Fatalf("OFX comma decimal detected as %q", got)
	}
}
