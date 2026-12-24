package reconciliation

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func ofxOptions() ParseOptions {
	return ParseOptions{
		SourceID:  "src_ofx",
		IngestID:  "ing_ofx",
		Currency:  "BRL",
		Precision: 100,
	}
}

const ofxSGML = `OFXHEADER:100
DATA:OFXSGML
VERSION:102
SECURITY:NONE
ENCODING:USASCII
CHARSET:1252
COMPRESSION:NONE
OLDFILEUID:NONE
NEWFILEUID:NONE

<OFX>
<SIGNONMSGSRSV1><SONRS><STATUS><CODE>0<SEVERITY>INFO</STATUS><DTSERVER>20260102120000[-3:BRT]<LANGUAGE>POR</SONRS></SIGNONMSGSRSV1>
<BANKMSGSRSV1><STMTTRNRS><TRNUID>1<STMTRS><CURDEF>BRL<BANKACCTFROM><BANKID>001<ACCTID>12345<ACCTTYPE>CHECKING</BANKACCTFROM>
<BANKTRANLIST><DTSTART>20260101<DTEND>20260131
<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20260102120000[-3:BRT]<TRNAMT>-150.00<FITID>TX-1<MEMO>PIX enviado</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260103<TRNAMT>1250.50<FITID>TX-2<NAME>Maria Silva<MEMO>Recebimento</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1>
</OFX>
`

func TestParseOFXSGML(t *testing.T) {
	records, errs := ParseOFX(strings.NewReader(ofxSGML), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}

	first := records[0]
	if first.Amount.String() != "-15000" {
		t.Fatalf("first amount = %s, want -15000", first.Amount)
	}
	if first.ExternalID != "TX-1" || first.Reference != "" {
		t.Fatalf("first identity = %+v", first)
	}
	if first.Currency != "BRL" {
		t.Fatalf("currency = %q, want BRL from CURDEF", first.Currency)
	}
	// 12:00 in UTC-3 is 15:00 UTC. The zone is part of the file and must not
	// be replaced by the server's local zone.
	want := time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC)
	if !first.OccurredAt.Equal(want) {
		t.Fatalf("first date = %s, want %s", first.OccurredAt, want)
	}
	if !strings.Contains(first.Description, "PIX enviado") {
		t.Fatalf("first description = %q", first.Description)
	}

	second := records[1]
	if second.Amount.String() != "125050" {
		t.Fatalf("second amount = %s, want 125050", second.Amount)
	}
	if !strings.Contains(second.Description, "Recebimento") ||
		!strings.Contains(second.Description, "Maria Silva") {
		t.Fatalf("second description = %q", second.Description)
	}
}

func TestParseOFX2XML(t *testing.T) {
	body := `<?xml version="1.0" encoding="UTF-8"?>
<?OFX OFXHEADER="200" VERSION="211" SECURITY="NONE" OLDFILEUID="NONE" NEWFILEUID="NONE"?>
<OFX>
  <BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
    <STMTTRN>
      <TRNTYPE>DEBIT</TRNTYPE>
      <DTPOSTED>20260102120000.000[-3:BRT]</DTPOSTED>
      <TRNAMT>-10.00</TRNAMT>
      <FITID>X1</FITID>
      <MEMO>Tarifa</MEMO>
    </STMTTRN>
  </BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1>
</OFX>`

	records, errs := ParseOFX(strings.NewReader(body), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	if got := records[0].Amount.String(); got != "-1000" {
		t.Fatalf("amount = %s, want -1000", got)
	}
	if got := records[0].ExternalID; got != "X1" {
		t.Fatalf("external id = %q", got)
	}
	if !records[0].OccurredAt.Equal(time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC)) {
		t.Fatalf("date = %s", records[0].OccurredAt)
	}
}

func TestParseOFXPositiveDebitBecomesNegative(t *testing.T) {
	body := `<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20260102<TRNAMT>150.00<FITID>D1<MEMO>Compra</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>150.00<FITID>C1<MEMO>Venda</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

	records, errs := ParseOFX(strings.NewReader(body), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if records[0].Amount.String() != "-15000" {
		t.Fatalf("positive debit = %s, want -15000", records[0].Amount)
	}
	if records[1].Amount.String() != "15000" {
		t.Fatalf("positive credit = %s, want 15000", records[1].Amount)
	}
}

func TestParseOFXDoesNotFlipAnAlreadySignedAmount(t *testing.T) {
	body := `<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20260102<TRNAMT>-42.00<FITID>D1<MEMO>Compra</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>-7.00<FITID>C1<MEMO>Estorno</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

	records, errs := ParseOFX(strings.NewReader(body), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if records[0].Amount.String() != "-4200" {
		t.Fatalf("debit = %s, want -4200", records[0].Amount)
	}
	// A contradictory credit with a negative amount keeps the amount's sign:
	// flipping it would turn money out into money in.
	if records[1].Amount.String() != "-700" {
		t.Fatalf("credit = %s, want -700", records[1].Amount)
	}
}

func TestParseOFXMissingFITIDDerivesStableIdentity(t *testing.T) {
	body := `<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>10.00<MEMO>Sem id</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

	first, errs := ParseOFX(strings.NewReader(body), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	second, errs := ParseOFX(strings.NewReader(body), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if first[0].ExternalID == "" {
		t.Fatal("derived external id is empty")
	}
	if first[0].ExternalID != second[0].ExternalID {
		t.Fatalf("derived id is not stable: %q vs %q", first[0].ExternalID, second[0].ExternalID)
	}
}

func TestParseOFXKeepsGoodRowsAndReportsBadOnes(t *testing.T) {
	body := `<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>10.00<FITID>OK</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<FITID>NOAMOUNT</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<TRNAMT>5.00<FITID>NODATE</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

	records, errs := ParseOFX(strings.NewReader(body), ofxOptions())
	if len(records) != 1 || records[0].ExternalID != "OK" {
		t.Fatalf("records = %+v, want only OK", records)
	}
	if len(errs) != 2 {
		t.Fatalf("errors = %v, want 2", errs)
	}
	if !strings.Contains(errs[0].Error(), "NOAMOUNT") || !strings.Contains(errs[1].Error(), "NODATE") {
		t.Fatalf("errors do not name the broken transactions: %v", errs)
	}
}

func TestParseOFXRejectsANonOFXDocument(t *testing.T) {
	_, errs := ParseOFX(strings.NewReader("id,amount,date\nA,1.00,2026-01-02\n"), ofxOptions())
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "not an OFX") {
		t.Fatalf("errors = %v", errs)
	}
}

func TestParseOFXDateForms(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Time
	}{
		{"20260102", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"20260102120000", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)},
		{"20260102120000.000", time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)},
		{"20260102120000[-3:BRT]", time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC)},
		{"20260102120000[+5:EST]", time.Date(2026, 1, 2, 7, 0, 0, 0, time.UTC)},
		{"20260102120000[-3.5:BRT]", time.Date(2026, 1, 2, 15, 30, 0, 0, time.UTC)},
		{"20260102120000[-0300:BRT]", time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, err := parseOFXDate(tc.raw)
		if err != nil {
			t.Fatalf("parseOFXDate(%q): %v", tc.raw, err)
		}
		if !got.Equal(tc.want) {
			t.Fatalf("parseOFXDate(%q) = %s, want %s", tc.raw, got, tc.want)
		}
	}
}

func TestParseOFXDecodesWindows1252(t *testing.T) {
	// "Descrição" with ç=0xE7 and ã=0xE3, which is what a Windows-1252 bank
	// export contains and what UTF-8 would reject.
	body := []byte(`<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>10.00<FITID>X<MEMO>Descri`)
	body = append(body, 0xE7)
	body = append(body, 0xE3)
	body = append(body, []byte(`o</STMTTRN></BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`)...)

	records, errs := ParseOFX(bytes.NewReader(body), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 || !strings.Contains(records[0].Description, "Descrição") {
		t.Fatalf("description = %q", records[0].Description)
	}
}

func TestParseOFXAcceptsCommaDecimalFromABrokenExport(t *testing.T) {
	body := `<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>1.234,56<FITID>X<MEMO>Venda</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

	records, errs := ParseOFX(strings.NewReader(body), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if records[0].Amount.String() != "123456" {
		t.Fatalf("amount = %s, want 123456", records[0].Amount)
	}
}

func TestParseOFXPlainDotDecimalsWinOverADeclaredBRFormat(t *testing.T) {
	body := `<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>10.00<FITID>A<MEMO>Padrão OFX</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>1.234,56<FITID>B<MEMO>Export quebrado</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

	opts := ofxOptions()
	opts.AmountFormat = FormatBR
	records, errs := ParseOFX(strings.NewReader(body), opts)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if records[0].Amount.String() != "1000" {
		t.Fatalf("10.00 under amount_format br = %s, want 1000 cents", records[0].Amount)
	}
	if records[1].Amount.String() != "123456" {
		t.Fatalf("1.234,56 under amount_format br = %s, want 123456 cents", records[1].Amount)
	}
}

func TestServiceIngestsOFXFile(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	svc := &Service{Store: store}

	src := &Source{ID: "src_ofx", Name: "bank", Kind: KindFile, Currency: "BRL", Precision: 100, Active: true}
	if err := store.SaveSource(ctx, src); err != nil {
		t.Fatal(err)
	}

	ing, err := svc.IngestFile(ctx, src, strings.NewReader(ofxSGML), "ofx")
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if ing.RecordCount != 2 || ing.SkippedCount != 0 {
		t.Fatalf("first ingest: %+v", ing)
	}
	if ing.Status != IngestCompleted {
		t.Fatalf("status = %q, want completed", ing.Status)
	}

	again, err := svc.IngestFile(ctx, src, strings.NewReader(ofxSGML), "ofx")
	if err != nil {
		t.Fatalf("re-ingest: %v", err)
	}
	if again.RecordCount != 0 || again.SkippedCount != 2 {
		t.Fatalf("re-ingest should skip everything, got %+v", again)
	}

	count, err := store.CountRecords(ctx, ing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("stored records = %d, want 2", count)
	}
}

func TestImportLedgerEntriesAcceptsOFX(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{Store: store, Now: func() time.Time { return day0 }}

	first, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader(ofxSGML), "ofx", importOptions())
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if first.Imported != 2 || first.Skipped != 0 {
		t.Fatalf("imported/skipped = %d/%d, want 2/0 (rejected: %v)",
			first.Imported, first.Skipped, first.Rejected)
	}

	second, err := svc.ImportLedgerEntries(context.Background(),
		strings.NewReader(ofxSGML), "ofx", importOptions())
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if second.Imported != 0 || second.Skipped != 2 {
		t.Fatalf("imported/skipped = %d/%d, want 0/2", second.Imported, second.Skipped)
	}
}

func TestParseOFXUnclosedSTMTTRNDoesNotSkipTheNextTransaction(t *testing.T) {
	// Real SGML exports omit optional closing tags. An unclosed aggregate must
	// not make the parser skip the transaction that follows it.
	body := `<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>BRL</CURDEF><BANKTRANLIST>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260102<TRNAMT>10.00<FITID>A<MEMO>Um</STMTTRN>
<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20260103<TRNAMT>20.00<FITID>B<MEMO>Dois
<STMTTRN><TRNTYPE>DEBIT<DTPOSTED>20260104<TRNAMT>30.00<FITID>C<MEMO>Tres
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

	records, errs := ParseOFX(strings.NewReader(body), ofxOptions())
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	var ids []string
	for _, rec := range records {
		ids = append(ids, rec.ExternalID)
	}
	if len(records) != 3 || ids[0] != "A" || ids[1] != "B" || ids[2] != "C" {
		t.Fatalf("records = %d ids = %v, want A B C", len(records), ids)
	}
	if records[1].Amount.String() != "2000" || records[2].Amount.String() != "-3000" {
		t.Fatalf("amounts = %s, %s", records[1].Amount, records[2].Amount)
	}
}
