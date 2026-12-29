package reconciliation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A value written in another convention used to be read by deleting the
// separators that did not fit: "150.00" under br became 15000.00.
func TestParseAmountRefusesAValueThatContradictsTheFormat(t *testing.T) {
	cases := map[string][]string{
		FormatBR: {
			"150.00", "-1234.56", "10.5", "1.2.3", "150.", ".500", "1.5000",
			"1234.567", "1.23.456", "1..500", "1,234.56", "1,000.00",
			"1,5,0", "1.500,00.000", "1e5", "1.5e3", "(150.00)", "R$ 150.00",
		},
		FormatUS: {
			"150,00", "-1234,56", "10,5", "1,2,3", "150,", ",500", "1,5000",
			"1234,567", "1,23,456", "1,,500", "1.234,56", "1.000,00",
			"1.5.0", "1,500.00,000", "1e5", "(150,00)", "$150,00",
		},
		FormatPlain: {"150,00", "1,500", "1.234,56", "1,234.56", "1.2.3", "1.234.567"},
		"":          {"150,00", "1.234.567"},
	}
	for format, values := range cases {
		for _, raw := range values {
			got, err := ParseAmount(raw, 100, format)
			var mismatch *AmountFormatError
			if !errors.As(err, &mismatch) {
				t.Errorf("ParseAmount(%q, %q) = (%v, %v), want AmountFormatError", raw, format, got, err)
				continue
			}
			if !errors.Is(err, ErrInvalidFormat) {
				t.Errorf("ParseAmount(%q, %q): %v is not ErrInvalidFormat", raw, format, err)
			}
			name := format
			if name == "" {
				name = FormatPlain
			}
			if !strings.Contains(err.Error(), raw) || !strings.Contains(err.Error(), "amount_format "+name) {
				t.Errorf("error %q must name %q and %q", err, raw, name)
			}
		}
	}
}

func TestParseAmountStrictGroupingKeepsValidValues(t *testing.T) {
	cases := []struct{ format, raw, want string }{
		{FormatBR, "1.500", "150000"},
		{FormatBR, "1.500,00", "150000"},
		{FormatBR, "1500,00", "150000"},
		{FormatBR, "1500", "150000"},
		{FormatBR, "12.345.678,90", "1234567890"},
		{FormatBR, "-0,5", "-50"},
		{FormatBR, ",50", "50"},
		{FormatBR, "0", "0"},
		{FormatUS, "1,500", "150000"},
		{FormatUS, "1,500.00", "150000"},
		{FormatUS, "1500.00", "150000"},
		{FormatUS, "12,345,678.90", "1234567890"},
		{FormatUS, ".50", "50"},
	}
	for _, tc := range cases {
		got, err := ParseAmount(tc.raw, 100, tc.format)
		if err != nil {
			t.Errorf("ParseAmount(%q, %s): %v", tc.raw, tc.format, err)
			continue
		}
		if got.String() != tc.want {
			t.Errorf("ParseAmount(%q, %s) = %s, want %s", tc.raw, tc.format, got, tc.want)
		}
	}
	// Too many decimals and plain garbage are not a contradicted convention.
	for raw, want := range map[string]error{"1.234,567": ErrAmountPrecision, "1.234,5x": ErrNotANumber, ",": ErrNotANumber} {
		_, err := ParseAmount(raw, 100, FormatBR)
		var mismatch *AmountFormatError
		if !errors.Is(err, want) || errors.As(err, &mismatch) {
			t.Errorf("ParseAmount(%q) = %v, want %v", raw, err, want)
		}
	}
}

func strictSource(t *testing.T, store *MemoryStore, kind, format string) *Source {
	t.Helper()
	src := &Source{ID: "src_strict", Name: "banco", Kind: kind, Currency: "BRL", Precision: 100,
		Active: true, Config: SourceConfig{AmountFormat: format}}
	if kind == KindHTTP {
		return src // the caller fills the URL before saving
	}
	if err := store.SaveSource(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	return src
}

func assertNothingStored(t *testing.T, store *MemoryStore, ing *Ingest, err error, value, format string) {
	t.Helper()
	var mismatch *AmountFormatError
	if !errors.As(err, &mismatch) {
		t.Fatalf("err = %v, want AmountFormatError", err)
	}
	if ing == nil || ing.Status != IngestFailed || ing.RecordCount != 0 {
		t.Fatalf("ingest = %+v, want failed with no records", ing)
	}
	for _, want := range []string{value, "amount_format " + format} {
		if !strings.Contains(ing.Error, want) {
			t.Fatalf("ingest error %q does not contain %q", ing.Error, want)
		}
	}
	records, rerr := store.Records(context.Background(), ing.ID, 0, 0)
	if rerr != nil || len(records) != 0 {
		t.Fatalf("stored %d record(s) (err %v), want none", len(records), rerr)
	}
}

func TestIngestFileRejectsTheWholeFileOnAContradictingAmount(t *testing.T) {
	const ofxHead = "<OFX><CURDEF>BRL<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>10.00<FITID>A</STMTTRN>"
	xlsx := makeTestXLSX(t, `
<row r="1"><c r="A1" t="inlineStr"><is><t>Data</t></is></c><c r="B1" t="inlineStr"><is><t>Valor</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>15/12/2026</t></is></c><c r="B2"><v>10.5</v></c></row>
<row r="3"><c r="A3" t="inlineStr"><is><t>15/12/2026</t></is></c><c r="B3" t="inlineStr"><is><t>150.00</t></is></c></row>`, nil, "", false)

	cases := []struct{ name, kind, format, body, value string }{
		{"csv br", "csv", FormatBR, "id;valor;data\nA;1.500,00;02/01/2026\nB;150.00;02/01/2026\n", "150.00"},
		{"csv us", "csv", FormatUS, "id;amount;date\nA;1,500.00;2026-01-02\nB;150,00;2026-01-02\n", "150,00"},
		{"csv plain", "csv", FormatPlain, "id;amount;date\nA;1500.00;2026-01-02\nB;150,00;2026-01-02\n", "150,00"},
		{"unreadable date does not hide it", "csv", FormatBR, "id;valor;data\nA;1.500,00;02/01/2026\nB;150.00;x\n", "150.00"},
		{"missing date does not hide it", "csv", FormatBR, "id;valor;data\nA;1.500,00;02/01/2026\nB;150.00;\n", "150.00"},
		{"json string", "json", FormatBR, `[{"external_id":"A","amount":"1,50","date":"2026-01-02"},{"external_id":"B","amount":"150.00","date":"2026-01-02"}]`, "150.00"},
		{"json number", "json", FormatBR, `[{"external_id":"A","amount":"1,50","date":"2026-01-02"},{"external_id":"B","amount":10.5,"date":"2026-01-02"}]`, "10.5"},
		{"ofx us", "ofx", FormatUS, ofxHead + "<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>150,00<FITID>B</STMTTRN></OFX>", "150,00"},
		{"ofx br", "ofx", FormatBR, ofxHead + "<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>x<TRNAMT>1,234.56<FITID>B</STMTTRN></OFX>", "1,234.56"},
		{"xlsx text cell", "xlsx", FormatBR, string(xlsx), "150.00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMemoryStore()
			svc := &Service{Store: store}
			src := strictSource(t, store, KindFile, tc.format)
			ing, err := svc.IngestFile(context.Background(), src, strings.NewReader(tc.body), tc.kind)
			assertNothingStored(t, store, ing, err, tc.value, tc.format)
		})
	}
}

// Rows that are merely broken still cost only themselves.
func TestIngestFileStillKeepsGoodRowsNextToGarbage(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store}
	src := strictSource(t, store, KindFile, FormatBR)
	ing, err := svc.IngestFile(context.Background(), src,
		strings.NewReader("id;valor;data\nA;1.500,00;02/01/2026\nB;abc;02/01/2026\n"), "csv")
	if err != nil || ing.RecordCount != 1 || !strings.Contains(ing.Error, "abc") {
		t.Fatalf("ingest = %+v, err = %v", ing, err)
	}
}

func TestOFXDotDecimalIsNotAContradictionUnderBR(t *testing.T) {
	// Too many decimals under the OFX convention: a row error, never 1500001.00.
	if got, err := parseOFXAmount("1500.001", 100, FormatBR); !errors.Is(err, ErrAmountPrecision) {
		t.Fatalf("parseOFXAmount = (%v, %v), want ErrAmountPrecision", got, err)
	}
	if got, err := parseOFXAmount("150.00", 100, FormatBR); err != nil || got.String() != "15000" {
		t.Fatalf("parseOFXAmount = (%v, %v), want 15000", got, err)
	}
}

func TestIngestPushRejectsTheWholePayload(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store}
	src := strictSource(t, store, KindPush, FormatBR)
	ing, err := svc.IngestPush(context.Background(), src, []byte(
		`[{"external_id":"A","amount":"1.500,00","date":"2026-01-02"},{"external_id":"B","amount":"-1234.56","date":"2026-01-02"}]`))
	assertNothingStored(t, store, ing, err, "-1234.56", FormatBR)
}

func TestIngestHTTPRejectsTheWholePull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"external_id":"A","amount":"1,500.00","date":"2026-01-02"},{"external_id":"B","amount":"150,00","date":"2026-01-02"}]`))
	}))
	defer server.Close()

	store := NewMemoryStore()
	svc := &Service{Store: store, HTTP: &HTTPProvider{Client: &http.Client{Transport: rewriteHost{base: server.URL}}}}
	src := strictSource(t, store, KindHTTP, FormatUS)
	src.Config.URL = "https://api.example.com/extrato"
	src.Config.AllowedHosts = []string{"api.example.com"}
	if err := store.SaveSource(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	ing, err := svc.IngestHTTP(context.Background(), src)
	assertNothingStored(t, store, ing, err, "150,00", FormatUS)
}

func assertNoCandidates(t *testing.T, store *MemoryStore, result *ImportResult, err error, value, format string) {
	t.Helper()
	var mismatch *AmountFormatError
	if !errors.As(err, &mismatch) || result != nil {
		t.Fatalf("result = %+v, err = %v, want AmountFormatError", result, err)
	}
	if !strings.Contains(err.Error(), value) || !strings.Contains(err.Error(), "amount_format "+format) {
		t.Fatalf("error %q does not name %q and %q", err, value, format)
	}
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	got, cerr := store.CandidatesInWindow(context.Background(), "BRL", 100, day.AddDate(0, 0, -5), day.AddDate(0, 0, 5))
	if cerr != nil || len(got) != 0 {
		t.Fatalf("stored %d candidate(s) (err %v), want none", len(got), cerr)
	}
}

func TestLedgerImportRejectsTheWholeFile(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store}
	result, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader("id;valor;data\nA;1.500,00;02/01/2026\nB;10.5;02/01/2026\n"), "csv",
		ImportOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR})
	assertNoCandidates(t, store, result, err, "10.5", FormatBR)
}

func TestLedgerPushRejectsTheWholeBatch(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for name, bad := range map[string]LedgerEntryInput{
		"identified entry":       {ExternalID: "B", Amount: "150,00", OccurredAt: day},
		"without an external id": {Amount: "150,00", OccurredAt: day},
	} {
		t.Run(name, func(t *testing.T) {
			store := NewMemoryStore()
			svc := &Service{Store: store}
			result, err := svc.PushLedgerEntries(context.Background(),
				[]LedgerEntryInput{{ExternalID: "A", Amount: "1500.00", OccurredAt: day}, bad},
				ImportOptions{Currency: "BRL", Precision: 100})
			assertNoCandidates(t, store, result, err, "150,00", FormatPlain)
		})
	}
}

func TestReconcileLocalRejectsAContradictingFile(t *testing.T) {
	good := LocalFile{Name: "bom.csv", Data: []byte("Data;Valor\n15/12/2026;1.500,00\n15/12/2026;150,00\n")}
	bad := LocalFile{Name: "ruim.csv", Data: []byte("Data;Valor\n15/12/2026;1.500,00\n15/12/2026;150.00\n")}
	opts := LocalOptions{Currency: "BRL", Precision: 100, Now: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)}

	for name, tc := range map[string]struct {
		statement, ledger LocalFile
		format, value     string
	}{
		"statement declared br": {bad, good, FormatBR, "150.00"},
		"ledger declared br":    {good, bad, FormatBR, "150.00"},
		// One vote each: detection settles on plain, which the other row contradicts.
		"statement auto": {bad, good, "auto", "1.500,00"},
	} {
		t.Run(name, func(t *testing.T) {
			report, err := ReconcileLocalFiles(tc.statement, tc.ledger, opts, tc.format)
			var mismatch *AmountFormatError
			if !errors.As(err, &mismatch) || report != nil {
				t.Fatalf("report = %v, err = %v, want AmountFormatError", report, err)
			}
			if !strings.Contains(err.Error(), "ruim.csv") || !strings.Contains(err.Error(), tc.value) {
				t.Fatalf("error %q must name the file and %q", err, tc.value)
			}
		})
	}

	// Detection still reads each file in its own convention.
	us := LocalFile{Name: "us.csv", Data: []byte("Date;Amount\n2026-12-15;1,500.00\n2026-12-15;1,150.00\n")}
	br := LocalFile{Name: "br.csv", Data: []byte("Data;Valor\n15/12/2026;1.500,00\n15/12/2026;1150,00\n")}
	report, err := ReconcileLocalFiles(br, us, opts, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if report.Stats.Unmatched != 0 || report.Stats.RejectedStatement+report.Stats.RejectedLedger != 0 {
		t.Fatalf("stats = %+v, want both lines paired", report.Stats)
	}
}

// Two thousands-looking values next to a plain decimal used to be voted br,
// because br "parsed" 10.50 as 1050.00 without an error.
func TestInferAmountFormatIsNotFooledByLenientParsing(t *testing.T) {
	got, err := inferAmountFormat([]string{"1.500", "2.500", "10.50"}, 100)
	if err != nil || got != FormatPlain {
		t.Fatalf("inferAmountFormat = (%q, %v), want plain", got, err)
	}
}
