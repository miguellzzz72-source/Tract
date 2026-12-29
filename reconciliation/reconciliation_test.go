package reconciliation

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"net/url"
	"strings"
	"testing"
	"time"
)

// --- money -----------------------------------------------------------------

// The whole reason amounts are integers: a float in the path turns a real
// divergence into a rounding artifact nobody can explain.
func TestParseAmountIsExact(t *testing.T) {
	cases := []struct {
		raw       string
		precision int
		format    string
		want      string
	}{
		{"1500.00", 100, FormatPlain, "150000"},
		{"-42.50", 100, FormatPlain, "-4250"},
		{"+42.50", 100, FormatPlain, "4250"},
		{"0.01", 100, FormatPlain, "1"},
		{"1.500,00", 100, FormatBR, "150000"},
		{"1,500.00", 100, FormatUS, "150000"},
		{"1500", 1, FormatPlain, "1500"},
		{"0.001", 1000, FormatPlain, "1"},
	}
	for _, tc := range cases {
		got, err := ParseAmount(tc.raw, tc.precision, tc.format)
		if err != nil {
			t.Fatalf("ParseAmount(%q, %d, %q): %v", tc.raw, tc.precision, tc.format, err)
		}
		if got.String() != tc.want {
			t.Fatalf("ParseAmount(%q) = %s, want %s", tc.raw, got, tc.want)
		}
	}
}

// 0.1 + 0.2 == 0.3 must hold. In float64 it does not, and a reconciler that
// compares sums would report a one-cent divergence forever.
func TestAmountsSumExactly(t *testing.T) {
	a, err := ParseAmount("0.10", 100, FormatPlain)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseAmount("0.20", 100, FormatPlain)
	if err != nil {
		t.Fatal(err)
	}
	sum := new(big.Int).Add(a, b)
	if got := FormatAmount(sum, 100); got != "0.30" {
		t.Fatalf("0.10 + 0.20 = %s, want 0.30", got)
	}
}

// More decimals than the precision allows is a data problem, and rounding it
// away would invent a divergence that no later step could attribute.
func TestParseAmountRejectsSubPrecisionValue(t *testing.T) {
	if _, err := ParseAmount("1500.001", 100, FormatPlain); !errors.Is(err, ErrAmountPrecision) {
		t.Fatalf("expected ErrAmountPrecision, got %v", err)
	}
}

// An undeclared comma is refused instead of guessed: 1,500 is fifteen hundred
// in one locale and one and a half in another.
func TestParseAmountRefusesAmbiguousSeparator(t *testing.T) {
	if _, err := ParseAmount("1,500", 100, FormatPlain); !errors.Is(err, ErrInvalidFormat) {
		t.Fatalf("expected ErrInvalidFormat, got %v", err)
	}
}

func TestParseAmountRejectsGarbage(t *testing.T) {
	for _, raw := range []string{"", "  ", "abc", "R$ 10,00", "--1"} {
		if _, err := ParseAmount(raw, 100, FormatPlain); err == nil {
			t.Fatalf("ParseAmount(%q) should have failed", raw)
		}
	}
}

func TestParseAmountRejectsOutOfRange(t *testing.T) {
	if _, err := ParseAmount("999999999999999999999", 100, FormatPlain); !errors.Is(err, ErrAmountRange) {
		t.Fatalf("expected ErrAmountRange, got %v", err)
	}
}

// TestParseAmountReadsPresentationNoise covers the characters real exports
// carry. Each of these used to make a whole row unparseable, which in a
// reconciler means a money row is silently dropped — the exact failure mode
// that makes a close wrong without anyone noticing.
func TestParseAmountReadsPresentationNoise(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		format    string
		wantMinor string
	}{
		// Excel and Word substitute U+2212 for the hyphen.
		{"typographic minus", "\u22120,10", FormatBR, "-10"},
		// pt-BR reports group thousands with a no-break space.
		{"no-break space group", "1\u00a0234,56", FormatBR, "123456"},
		{"narrow no-break space group", "1\u202f234,56", FormatBR, "123456"},
		{"plain space group", "1 234,56", FormatBR, "123456"},
		// Accounting convention for negatives.
		{"parentheses", "(1.234,56)", FormatBR, "-123456"},
		{"parentheses with padding", " ( 99,90 ) ", FormatBR, "-9990"},
		// Currency symbols are not part of the number.
		{"real sign", "R$ 1.234,56", FormatBR, "123456"},
		{"dollar sign", "$1,234.56", FormatUS, "123456"},
		{"euro sign", "€99,90", FormatBR, "9990"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			minor, err := ParseAmount(tc.raw, 100, tc.format)
			if err != nil {
				t.Fatalf("ParseAmount(%q) failed: %v", tc.raw, err)
			}
			if got := minor.String(); got != tc.wantMinor {
				t.Fatalf("ParseAmount(%q) = %s, want %s", tc.raw, got, tc.wantMinor)
			}
		})
	}
}

// TestParseAmountRejectsDoubleSign covers the two ways a value can carry a sign
// twice. Accepting either would flip the direction of money.
func TestParseAmountRejectsDoubleSign(t *testing.T) {
	for _, raw := range []string{"(-10,00)", "(- 10,00)", "-(10,00)"} {
		if _, err := ParseAmount(raw, 100, FormatBR); err == nil {
			t.Fatalf("ParseAmount(%q) should have failed as ambiguous", raw)
		}
	}
}

// A bank writes the sign on either side of the currency symbol. Both are one
// sign, so both are read; the grouping rules of the format still apply.
func TestParseAmountReadsTheSignAroundTheCurrencySymbol(t *testing.T) {
	cases := []struct{ raw, format, want string }{
		{"-R$ 1,99", FormatBR, "-199"},
		{"-R$1,99", FormatBR, "-199"},
		{"- R$ 1,99", FormatBR, "-199"},
		{"R$ -1,99", FormatBR, "-199"},
		{"R$ - 1,99", FormatBR, "-199"},
		{"R$-1.234,56", FormatBR, "-123456"},
		{"+R$ 1,00", FormatBR, "100"},
		{"+ R$ 1,00", FormatBR, "100"},
		{"R$ +1,00", FormatBR, "100"},
		{"(R$ 450,00)", FormatBR, "-45000"},
		{"( R$ 1.450,00 )", FormatBR, "-145000"},
		{"R$ (450,00)", FormatBR, "-45000"},
		{"\u2212R$ 1,99", FormatBR, "-199"},
		{"\u2212 R$ 1.234,56", FormatBR, "-123456"},
		{"R$ \u22121,99", FormatBR, "-199"},
		{"-\u00a0R$\u00a01.234,56", FormatBR, "-123456"},
		{"-R$ 1.99", FormatPlain, "-199"},
		{"-$1,234.56", FormatUS, "-123456"},
		{"-US$ 1,234.56", FormatUS, "-123456"},
		{"-€ 9,90", FormatBR, "-990"},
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
}

func TestParseAmountRejectsAnAmbiguousSignAroundTheCurrencySymbol(t *testing.T) {
	for _, raw := range []string{
		"--1", "--R$ 1,00", "-R$ -1,00", "+R$ -1,00", "-R$ +1,00", "+-R$ 1,00", "\u2212R$ \u22121,00",
		"(-1,00)", "(-R$ 1,00)", "(R$ -1,00)", "-(R$ 1,00)", "-R$ (1,00)", "((R$ 1,00))",
		"(R$ 1,00", "R$ 1,00)", "R$ 1-", "R$ 1,00-", "-R$ 1,00-", "R$ R$ 1,00", "-R$ R$ 1,00",
		"R$-", "-R$", "(R$)", "1,00 -R$",
	} {
		if got, err := ParseAmount(raw, 100, FormatBR); err == nil {
			t.Errorf("ParseAmount(%q) = %s, want an error", raw, got)
		}
	}
	// A symbol after the sign does not loosen the convention.
	for raw, format := range map[string]string{
		"-R$ 150.00": FormatBR, "-R$ 1,234.56": FormatBR, "(R$ 1.23.456)": FormatBR,
		"-$150,00": FormatUS, "-R$ 1,99": FormatPlain,
	} {
		var mismatch *AmountFormatError
		if got, err := ParseAmount(raw, 100, format); !errors.As(err, &mismatch) {
			t.Errorf("ParseAmount(%q, %s) = (%v, %v), want AmountFormatError", raw, format, got, err)
		}
	}
}

// TestParseAmountRejectsUnbalancedParenthesis checks we do not guess which half
// of the pair the exporter meant.
func TestParseAmountRejectsUnbalancedParenthesis(t *testing.T) {
	for _, raw := range []string{"(10,00", "10,00)", "(10,00))"} {
		if _, err := ParseAmount(raw, 100, FormatBR); !errors.Is(err, ErrInvalidFormat) {
			t.Fatalf("ParseAmount(%q) = %v, want ErrInvalidFormat", raw, err)
		}
	}
}

// TestParseAmountErrorsSayWhatIsWrong covers the message an operator actually
// reads. "empty amount" on a cell containing "abc" sends them looking for a
// blank cell that is not there.
func TestParseAmountErrorsSayWhatIsWrong(t *testing.T) {
	cases := []struct {
		raw  string
		want error
	}{
		{"", ErrEmptyValue},
		{"   ", ErrEmptyValue},
		{"abc", ErrNotANumber},
		{"1.234,5x", ErrNotANumber},
		{"--1", ErrAmountSign},
		{"(-1,00)", ErrAmountSign},
	}
	for _, tc := range cases {
		_, err := ParseAmount(tc.raw, 100, FormatBR)
		if !errors.Is(err, tc.want) {
			t.Fatalf("ParseAmount(%q) = %v, want %v", tc.raw, err, tc.want)
		}
		if tc.want == ErrNotANumber && !strings.Contains(err.Error(), tc.raw) {
			t.Fatalf("error %q does not quote the offending value", err)
		}
	}
}

func TestFormatAmountRoundTrips(t *testing.T) {
	minor, err := ParseAmount("-1234.56", 100, FormatPlain)
	if err != nil {
		t.Fatal(err)
	}
	if got := FormatAmount(minor, 100); got != "-1234.56" {
		t.Fatalf("FormatAmount = %q", got)
	}
}

// --- CSV -------------------------------------------------------------------

func TestParseCSVWithBrazilianHeaders(t *testing.T) {
	body := "Data;Valor;Descrição;Documento;ID\n" +
		"02/01/2026;-150,00;PIX enviado;DOC-1;TX-1\n" +
		"03/01/2026;1.250,50;Recebimento;DOC-2;TX-2\n"

	// Semicolon is what Excel in pt-BR produces, so the parser must not assume
	// a comma.
	records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
		SourceID:     "src_1",
		IngestID:     "ing_1",
		Currency:     "BRL",
		Precision:    100,
		AmountFormat: FormatBR,
		FieldMap: map[string]string{
			FieldDate:        "Data",
			FieldAmount:      "Valor",
			FieldDescription: "Descrição",
			FieldReference:   "Documento",
			FieldExternalID:  "ID",
		},
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected row errors: %v", errs)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}

	if got := records[0].Amount.String(); got != "-15000" {
		t.Fatalf("first amount = %s, want -15000", got)
	}
	if got := records[1].Amount.String(); got != "125050" {
		t.Fatalf("second amount = %s, want 125050", got)
	}
	if records[0].ExternalID != "TX-1" || records[0].Reference != "DOC-1" {
		t.Fatalf("identity was not mapped: %+v", records[0])
	}
	if records[0].Currency != "BRL" {
		t.Fatalf("currency should default from the source, got %q", records[0].Currency)
	}
	// Day-first parsing: 02/01/2026 is 2 January, not 1 February.
	if records[0].OccurredAt.Month() != time.January || records[0].OccurredAt.Day() != 2 {
		t.Fatalf("date parsed as %s", records[0].OccurredAt.Format(time.RFC3339))
	}
}

// A bad row must not cost the operator the good ones.
func TestParseCSVKeepsGoodRowsAndReportsBadOnes(t *testing.T) {
	body := "id,amount,date\n" +
		"A,10.00,2026-01-02\n" +
		"B,not-a-number,2026-01-02\n" +
		"C,30.00,2026-01-02\n"

	records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
		SourceID: "src_1", IngestID: "ing_1",
		Currency: "BRL", Precision: 100, AmountFormat: FormatPlain,
	})
	if len(records) != 2 {
		t.Fatalf("expected the 2 valid rows, got %d", len(records))
	}
	if len(errs) != 1 {
		t.Fatalf("expected 1 row error, got %d: %v", len(errs), errs)
	}
	if !strings.Contains(errs[0].Error(), "row 3") {
		t.Fatalf("the error should name the row: %v", errs[0])
	}
}

func TestParseCSVRequiresAmountAndDateColumns(t *testing.T) {
	_, errs := ParseCSV(strings.NewReader("foo,bar\n1,2\n"), ParseOptions{
		SourceID: "s", IngestID: "i", Precision: 100,
	})
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "amount") {
		t.Fatalf("expected a missing-column error, got %v", errs)
	}
}

// Spreadsheet exports prepend a BOM; without stripping it the first header is
// "\ufeffid" and every lookup misses.
func TestParseCSVStripsBOM(t *testing.T) {
	body := "\xEF\xBB\xBFid,amount,date\nA,10.00,2026-01-02\n"
	records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 || records[0].ExternalID != "A" {
		t.Fatalf("BOM was not stripped: %+v", records)
	}
}

// A direction column overrides the sign the provider happened to send.
func TestParseCSVAppliesDirection(t *testing.T) {
	body := "id,amount,date,direction\nA,150.00,2026-01-02,debit\nB,150.00,2026-01-02,crédito\n"
	records, errs := ParseCSV(strings.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if records[0].Amount.String() != "-15000" {
		t.Fatalf("debit was not negated: %s", records[0].Amount)
	}
	if records[1].Amount.String() != "15000" {
		t.Fatalf("credit was not made positive: %s", records[1].Amount)
	}
}

// --- JSON ------------------------------------------------------------------

func TestParseJSONWithNestedPath(t *testing.T) {
	body := `{"data":{"items":[
		{"txid":"T1","gross_amount":"1.500,25","created_at":"2026-01-02T10:00:00Z","descricao":"venda"}
	]}}`

	records, errs := ParseJSON(strings.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100,
		AmountFormat: FormatBR,
		RecordsPath:  "data.items",
		FieldMap: map[string]string{
			FieldExternalID:  "txid",
			FieldAmount:      "gross_amount",
			FieldDate:        "created_at",
			FieldDescription: "descricao",
		},
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Amount.String() != "150025" {
		t.Fatalf("amount = %s, want 150025", records[0].Amount)
	}
}

// A JSON number must never be decoded through float64: 0.1 becomes
// 0.1000000000000000055511151231257827 on the way back out.
func TestParseJSONKeepsDecimalPrecision(t *testing.T) {
	body := `[{"id":"A","amount":0.1,"date":"2026-01-02"},{"id":"B","amount":0.2,"date":"2026-01-02"}]`
	records, errs := ParseJSON(strings.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	sum := new(big.Int).Add(records[0].Amount, records[1].Amount)
	if got := FormatAmount(sum, 100); got != "0.30" {
		t.Fatalf("0.1 + 0.2 = %s, want 0.30", got)
	}
}

func TestParseJSONAcceptsSingleObject(t *testing.T) {
	body := `{"id":"A","amount":"10.00","date":"2026-01-02"}`
	records, errs := ParseJSON(strings.NewReader(body), ParseOptions{
		SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100,
	})
	if len(errs) > 0 || len(records) != 1 {
		t.Fatalf("a single-object payload is one record, got %d records, %v", len(records), errs)
	}
}

// --- identity and idempotency ---------------------------------------------

func TestDeriveExternalIDIsStable(t *testing.T) {
	at := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	amount := big.NewInt(-15000)

	first := DeriveExternalID("DOC-1", amount, at, "pix")
	second := DeriveExternalID("DOC-1", amount, at, "pix")
	if first != second {
		t.Fatal("the derived identity must be stable across runs")
	}
	if other := DeriveExternalID("DOC-2", amount, at, "pix"); other == first {
		t.Fatal("different records must not collide")
	}
}

// Re-uploading the same statement must not double it. This is the property that
// makes an ingest safe to retry.
func TestAppendRecordsIsIdempotent(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	rec := func(id string) *Record {
		return &Record{
			IngestID: "ing_1", SourceID: "src_1", ExternalID: id,
			Amount: big.NewInt(100), Precision: 100, Currency: "BRL",
			OccurredAt: time.Now(),
		}
	}

	stored, skipped, err := store.AppendRecords(ctx, []*Record{rec("A"), rec("B")})
	if err != nil || stored != 2 || skipped != 0 {
		t.Fatalf("first append: stored=%d skipped=%d err=%v", stored, skipped, err)
	}

	stored, skipped, err = store.AppendRecords(ctx, []*Record{rec("A"), rec("B"), rec("C")})
	if err != nil {
		t.Fatal(err)
	}
	if stored != 1 || skipped != 2 {
		t.Fatalf("second append: stored=%d skipped=%d, want 1 and 2", stored, skipped)
	}
}

// A single file can contain the same transaction twice; the batch must not
// insert both.
func TestAppendRecordsDedupesWithinBatch(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	rec := &Record{
		IngestID: "ing_1", SourceID: "src_1", ExternalID: "A",
		Amount: big.NewInt(100), Precision: 100, Currency: "BRL", OccurredAt: time.Now(),
	}
	stored, skipped, err := store.AppendRecords(ctx, []*Record{rec, rec})
	if err != nil {
		t.Fatal(err)
	}
	if stored != 1 || skipped != 1 {
		t.Fatalf("stored=%d skipped=%d, want 1 and 1", stored, skipped)
	}
}

// --- service ---------------------------------------------------------------

func TestServiceRecordsFailedIngest(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	svc := &Service{Store: store}

	src := &Source{
		ID: "src_1", Name: "bank", Kind: KindFile,
		Currency: "BRL", Precision: 100, Active: true,
	}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatal(err)
	}

	// A header with no amount column cannot be ingested at all.
	_, err := svc.IngestFile(ctx, src, strings.NewReader("foo,bar\n1,2\n"), "csv")
	if err == nil {
		t.Fatal("expected the ingest to fail")
	}

	ingests, err := store.Ingests(ctx, src.ID, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ingests) != 1 {
		t.Fatalf("the failed ingest must be recorded, found %d", len(ingests))
	}
	if ingests[0].Status != IngestFailed {
		t.Fatalf("a file with no usable columns must be a failed ingest, got %q", ingests[0].Status)
	}
	if !strings.Contains(ingests[0].Error, "amount") {
		t.Fatalf("the failure should name the missing column: %q", ingests[0].Error)
	}
}

func TestServiceIngestsFileAndCountsSkipped(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	svc := &Service{Store: store}

	src := &Source{ID: "src_1", Name: "bank", Kind: KindFile, Currency: "BRL", Precision: 100, Active: true}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatal(err)
	}

	body := "id,amount,date\nA,10.00,2026-01-02\nB,20.00,2026-01-02\n"
	ing, err := svc.IngestFile(ctx, src, strings.NewReader(body), "csv")
	if err != nil {
		t.Fatal(err)
	}
	if ing.RecordCount != 2 || ing.SkippedCount != 0 {
		t.Fatalf("first ingest: %+v", ing)
	}

	ing2, err := svc.IngestFile(ctx, src, strings.NewReader(body), "csv")
	if err != nil {
		t.Fatal(err)
	}
	if ing2.RecordCount != 0 || ing2.SkippedCount != 2 {
		t.Fatalf("re-ingest should skip everything, got %+v", ing2)
	}

	count, err := store.CountRecords(ctx, ing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("expected 2 stored records, got %d", count)
	}
}

// --- source validation and SSRF -------------------------------------------

func TestSourceValidate(t *testing.T) {
	base := Source{Name: "n", Kind: KindFile, Currency: "BRL", Precision: 100}
	if err := base.Validate(); err != nil {
		t.Fatalf("a minimal file source must be valid: %v", err)
	}

	bad := []Source{
		{Name: "", Kind: KindFile, Currency: "BRL", Precision: 100},
		{Name: "n", Kind: "carrier-pigeon", Currency: "BRL", Precision: 100},
		{Name: "n", Kind: KindFile, Currency: "", Precision: 100},
		{Name: "n", Kind: KindFile, Currency: "BRL", Precision: 33},
		{Name: "n", Kind: KindHTTP, Currency: "BRL", Precision: 100}, // no url, no hosts
	}
	for _, s := range bad {
		if err := s.Validate(); err == nil {
			t.Fatalf("source %+v should have been rejected", s)
		}
	}
}

// A reconciliation source is a URL an operator types once and the server calls
// forever, which is exactly the shape of an SSRF bug.
func TestGuardURLBlocksInternalHosts(t *testing.T) {
	cases := []string{
		"http://127.0.0.1/records",
		"http://10.0.0.5/records",
		"http://192.168.1.1/records",
		"http://169.254.169.254/latest/meta-data",
		"ftp://example.com/records",
	}
	for _, raw := range cases {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse %s: %v", raw, err)
		}
		if err := guardURL(u, []string{"example.com"}); err == nil {
			t.Fatalf("%s should have been refused", raw)
		}
	}

	u, err := url.Parse("https://api.provider.com/v1/transactions")
	if err != nil {
		t.Fatal(err)
	}
	if err := guardURL(u, []string{"api.provider.com"}); err != nil {
		t.Fatalf("an allowlisted public host must be accepted: %v", err)
	}
	if err := guardURL(u, []string{"other.com"}); err == nil {
		t.Fatal("a host outside the allowlist must be refused")
	}
}

// --- helpers ---------------------------------------------------------------

func TestFormatAmountJSONIsAString(t *testing.T) {
	// The API exposes money as a string on purpose; a number would be rounded
	// by any JavaScript client above 2^53.
	payload, err := json.Marshal(struct {
		Amount string `json:"amount"`
	}{Amount: FormatAmount(big.NewInt(150025), 100)})
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != `{"amount":"1500.25"}` {
		t.Fatalf("unexpected payload %s", payload)
	}
}

// TestNormalizeMinorConvertsPrecision covers the unit bridge between two systems
// that both say "minor units" and mean different things.
func TestNormalizeMinorConvertsPrecision(t *testing.T) {
	cases := []struct {
		name     string
		minor    string
		from, to int
		want     string
	}{
		{"same precision is a copy", "123456", 100, 100, "123456"},
		{"cents to hundredths of a cent", "123456", 100, 10000, "12345600"},
		{"hundredths of a cent to cents", "12345600", 10000, 100, "123456"},
		{"whole units to cents", "42", 1, 100, "4200"},
		{"negative amounts keep their sign", "-1050", 100, 10000, "-105000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			minor, err := ParseAmount(tc.minor, 1, FormatPlain)
			if err != nil {
				t.Fatal(err)
			}
			// ParseAmount at precision 1 keeps the integer as-is.
			got, ok := NormalizeMinor(minor, tc.from, tc.to)
			if !ok {
				t.Fatalf("NormalizeMinor(%s, %d, %d) refused", tc.minor, tc.from, tc.to)
			}
			if got.String() != tc.want {
				t.Fatalf("NormalizeMinor(%s, %d, %d) = %s, want %s",
					tc.minor, tc.from, tc.to, got.String(), tc.want)
			}
		})
	}
}

// TestNormalizeMinorRefusesToRound checks the conversion is exact or nothing. A
// rounded amount would be a number the ledger never held.
func TestNormalizeMinorRefusesToRound(t *testing.T) {
	minor := big.NewInt(12345) // 123.45 at precision 100
	if _, ok := NormalizeMinor(minor, 100, 10000); !ok {
		t.Fatalf("cents to hundredths of a cent is always exact")
	}
	// 100 -> 1 cannot represent 123.45.
	if _, ok := NormalizeMinor(minor, 100, 1); ok {
		t.Fatalf("NormalizeMinor rounded 123.45 to whole units")
	}
	// A precision that is not a power of ten is not a precision.
	if _, ok := NormalizeMinor(minor, 100, 7); ok {
		t.Fatalf("NormalizeMinor accepted a non power-of-ten precision")
	}
}
