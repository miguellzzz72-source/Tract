package reconciliation

import (
	"errors"
	"testing"
)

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
		got, err := inferAmountFormat(tc.samples, 100)
		if err != nil {
			t.Fatalf("%s: inferAmountFormat(%v) returned %v", tc.name, tc.samples, err)
		}
		if got != tc.want {
			t.Fatalf("%s: inferAmountFormat(%v) = %q, want %q", tc.name, tc.samples, got, tc.want)
		}
	}
}

func TestInferAmountFormatAtThreeDecimalPrecision(t *testing.T) {
	// At precision 1000 a single separator followed by three digits is both a
	// valid decimal and a valid thousands group. Alone, it cannot decide; with
	// decisive evidence from another sample, the file's convention wins.
	ambiguous := [][]string{
		{"1.234"},
		{"1.234", "2.345"},
		{"1,234"},
		{"1234.567", "1.234"}, // a plain decimal does not rule out BR reading the other as thousands
	}
	for _, samples := range ambiguous {
		if got, err := inferAmountFormat(samples, 1000); !errors.Is(err, ErrAmountFormatAmbiguous) {
			t.Errorf("inferAmountFormat(%v, 1000) = (%q, %v), want ErrAmountFormatAmbiguous", samples, got, err)
		}
	}

	decisive := []struct {
		name    string
		samples []string
		want    string
	}{
		{"decimal comma breaks the tie for BR", []string{"10,50", "1.234"}, FormatBR},
		{"double thousands group is decisive", []string{"1.234.567"}, FormatBR},
		{"both separators still decide", []string{"1.234,567"}, FormatBR},
		{"us with both separators", []string{"1,234.567"}, FormatUS},
		{"four integer digits cannot be a thousands group", []string{"1234.567"}, FormatPlain},
	}
	for _, tc := range decisive {
		got, err := inferAmountFormat(tc.samples, 1000)
		if err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: inferAmountFormat(%v, 1000) = %q, want %q", tc.name, tc.samples, got, tc.want)
		}
	}
}

func TestDetectAmountFormatFromCSV(t *testing.T) {
	br := []byte("Data;Valor;Descrição\n05/01/2026;1.234,56;Venda\n")
	if got, err := DetectAmountFormat("csv", br, ParseOptions{Precision: 100}); err != nil || got != FormatBR {
		t.Fatalf("BR csv detected as %q (%v)", got, err)
	}
	us := []byte("date,amount,description\n2026-01-05,\"1,234.56\",Sale\n")
	if got, err := DetectAmountFormat("csv", us, ParseOptions{Precision: 100}); err != nil || got != FormatUS {
		t.Fatalf("US csv detected as %q (%v)", got, err)
	}

	// The precision-1000 case that used to be silently classified as BR and
	// stored 1.234 as 1234.000.
	ambiguous := []byte("Data;Valor\n15/12/2026;1.234\n")
	if got, err := DetectAmountFormat("csv", ambiguous, ParseOptions{Precision: 1000}); !errors.Is(err, ErrAmountFormatAmbiguous) {
		t.Fatalf("precision-1000 csv = (%q, %v), want ErrAmountFormatAmbiguous", got, err)
	}
}

func TestDetectAmountFormatFromJSON(t *testing.T) {
	body := []byte(`[{"date":"2026-01-05","amount":"1.234,56","description":"Venda"}]`)
	if got, err := DetectAmountFormat("json", body, ParseOptions{Precision: 100}); err != nil || got != FormatBR {
		t.Fatalf("BR json detected as %q (%v)", got, err)
	}
	// A BOM-prefixed JSON export must be decoded before sampling, not only
	// sniffed for format detection.
	bom := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`[{"date":"2026-01-05","amount":"1.234,56"}]`)...)
	if got, err := DetectAmountFormat("json", bom, ParseOptions{Precision: 100}); err != nil || got != FormatBR {
		t.Fatalf("BOM json detected as %q (%v)", got, err)
	}
}

func TestDetectAmountFormatFromOFX(t *testing.T) {
	body := []byte(`<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>1.234,56<FITID>X<MEMO>Venda</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`)
	if got, err := DetectAmountFormat("ofx", body, ParseOptions{Precision: 100}); err != nil || got != FormatBR {
		t.Fatalf("OFX comma decimal detected as %q (%v)", got, err)
	}
	// OFX fixes the dot as its decimal mark, so a lone "1.234" at precision
	// 1000 is plain by specification instead of an ambiguity error.
	lone := []byte(`<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>1.234<FITID>X<MEMO>Venda</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`)
	if got, err := DetectAmountFormat("ofx", lone, ParseOptions{Precision: 1000}); err != nil || got != FormatPlain {
		t.Fatalf("OFX lone dot at precision 1000 = (%q, %v), want plain", got, err)
	}
}
