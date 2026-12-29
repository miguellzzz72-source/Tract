package reconciliation

// A Brazilian company statement as the bank exports it: composite headers, a balance
// line without an amount and two identical movements that both happened.

import (
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"os"
	"strings"
	"testing"
)

const companyStatement = `Data;Histórico / Descrição;Documento / ID;Valor;Saldo
01/11/2026;SALDO ANTERIOR;-;-;R$ 42.500,00
01/11/2026;PIX RECEBIDO - CLIENTE ALFA LTDA;E60701190202611011022001;R$ 3.200,00;R$ 45.700,00
03/11/2026;TARIFA MANUTENCAO CONTA PJ;TAR-00112;-R$ 65,00;R$ 45.635,00
06/11/2026;PIX RECEBIDO - ASSINATURA SAAS #409;E60701190202611060915003;R$ 890,00;R$ 46.525,00
06/11/2026;PIX RECEBIDO - ASSINATURA SAAS #409;E60701190202611060915003;R$ 890,00;R$ 47.415,00
06/11/2026;PIX RECEBIDO - ASSINATURA SAAS #410;E60701190202611061130004;R$ 890,00;R$ 48.305,00
08/11/2026;ESTORNO PIX DUPLICADO #409;EST-20261108-01;-R$ 890,00;R$ 47.415,00
`

// companyTotal is the closing balance less the opening one.
const companyTotal = "4915.00"

var brOptions = ParseOptions{SourceID: "src_1", Currency: "BRL", Precision: 100, AmountFormat: FormatBR}

func parsedClean(t *testing.T, body string, opts ParseOptions) []*Record {
	t.Helper()
	records, errs := ParseCSV(strings.NewReader(body), opts)
	if len(errs) != 0 {
		t.Fatalf("errors = %v, want none", errs)
	}
	return records
}

func distinctIDs(records []*Record) int {
	ids := map[string]bool{}
	for _, r := range records {
		ids[r.ExternalID] = true
	}
	return len(ids)
}

func TestParseCSVReadsCompositeHeaders(t *testing.T) {
	records := parsedClean(t, companyStatement, brOptions)
	if len(records) != 6 {
		t.Fatalf("records = %d, want 6 (the balance line is not one)", len(records))
	}
	first := records[0]
	if first.Description != "PIX RECEBIDO - CLIENTE ALFA LTDA" || first.Reference != "E60701190202611011022001" {
		t.Fatalf("description = %q, reference = %q", first.Description, first.Reference)
	}
	if first.ExternalID == first.Reference {
		t.Fatal("a document number was taken for the transaction id")
	}
	if got := FormatAmount(sumRecordAmounts(records), 100); got != companyTotal {
		t.Fatalf("sum = %s, want %s", got, companyTotal)
	}
}

func TestCompositeHeaderMapping(t *testing.T) {
	cases := []struct {
		name     string
		header   string
		fieldMap map[string]string
		want     map[string]int
	}{
		{"no spaces", "Data;Histórico/Descrição;Documento/ID;Valor", nil,
			map[string]int{FieldDate: 0, FieldDescription: 1, FieldReference: 2, FieldAmount: 3}},
		{"id first", "Data;ID / Documento;Valor", nil,
			map[string]int{FieldDate: 0, FieldReference: 1, FieldAmount: 2}},
		{"slash inside a qualifier", "Data (dd/mm/aaaa);Histórico (texto/obs);Valor (R$)", nil,
			map[string]int{FieldDate: 0, FieldDescription: 1, FieldAmount: 2}},
		{"one unknown part", "Data;Histórico / Complemento;Valor", nil,
			map[string]int{FieldDate: 0, FieldDescription: 1, FieldAmount: 2}},
		{"exact name wins", "Data;Histórico / Descrição;Memo;Valor", nil,
			map[string]int{FieldDate: 0, FieldDescription: 2, FieldAmount: 3}},
		{"leftmost composite wins", "Data;Histórico / Detalhe;Descrição / Obs;Valor", nil,
			map[string]int{FieldDate: 0, FieldDescription: 1, FieldAmount: 3}},
		{"a column feeds one field", "Data;Histórico / Documento;Valor", nil,
			map[string]int{FieldDate: 0, FieldDescription: 1, FieldAmount: 2}},
		{"date and time", "Data / Hora;Histórico;Valor", nil,
			map[string]int{FieldDate: 0, FieldDescription: 1, FieldAmount: 2}},
		{"date with something else", "Data;Data / Histórico;Valor", nil,
			map[string]int{FieldDate: 0, FieldAmount: 2}},
		{"map wins", "Data;Histórico / Descrição;Outra;Valor", map[string]string{FieldDescription: "Outra"},
			map[string]int{FieldDate: 0, FieldDescription: 2, FieldAmount: 3}},
		{"mapped column is taken", "Data;Histórico / Descrição;Valor", map[string]string{FieldReference: "Histórico / Descrição"},
			map[string]int{FieldDate: 0, FieldReference: 1, FieldAmount: 2}},
		{"mapped column is missing", "Data;Histórico / Descrição;Valor", map[string]string{FieldDescription: "Outra"},
			map[string]int{FieldDate: 0, FieldAmount: 2}},
		// Everything about money is left alone, whatever it is written next to.
		{"direction", "Data;D/C;Débito/Crédito;Tipo / Descrição;Valor", nil,
			map[string]int{FieldDate: 0, FieldDirection: 1, FieldAmount: 4}},
		{"amount", "Data;Descrição / Valor;Documento / Débito;Valor", nil,
			map[string]int{FieldDate: 0, FieldAmount: 3}},
		{"currency and id", "Data;Moeda / Descrição;ID / NSU;Valor", nil,
			map[string]int{FieldDate: 0, FieldAmount: 3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := resolveCSVHeader(strings.Split(tc.header, ";"), tc.fieldMap)
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("mapping = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCompositeAmountIsStillRefused(t *testing.T) {
	for _, header := range []string{"Data;Descrição;Valor / Saldo", "Data;Descrição;Débito/Crédito"} {
		records, errs := ParseCSV(strings.NewReader(header+"\n01/11/2026;Pix;10,00\n"), brOptions)
		if len(records) != 0 || len(errs) != 1 || !strings.Contains(errs[0].Error(), `"amount" not found`) {
			t.Fatalf("%s: records = %d, errors = %v", header, len(records), errs)
		}
	}
}

// Files read before composite names existed keep the header line they had.
func TestCompositeHeaderDoesNotMoveTheHeaderLine(t *testing.T) {
	body := "Data / Hora;Histórico / Descrição;Documento / ID;Valor\n" +
		"01/11/2026;resumo;1;1,00\n" +
		"Data;Descrição;Valor\n" +
		"02/11/2026;Pix;10,00\n"
	records := parsedClean(t, body, brOptions)
	if len(records) != 1 || records[0].Description != "Pix" {
		t.Fatalf("records = %+v, want only the one under the plain header", records)
	}
}

func TestLedgerRefusalsSurviveCompositeHeaders(t *testing.T) {
	opts := brOptions
	opts.ledger = true
	for _, header := range []string{"D/C", "Débito/Crédito", "Tipo"} {
		body := "Data;Histórico / Descrição;Documento / ID;" + header + ";Valor\n01/11/2026;Pix;1;D;10,00\n"
		_, errs := ParseCSV(strings.NewReader(body), opts)
		if len(errs) != 1 || errs[0] != ErrLedgerIndicator {
			t.Fatalf("%s: errors = %v, want ErrLedgerIndicator", header, errs)
		}
	}
	_, errs := ParseCSV(strings.NewReader("Data;Histórico / Descrição;Débito;Crédito\n01/11/2026;Pix;10,00;\n"), opts)
	if len(errs) != 1 || errs[0] != ErrLedgerDebitCredit {
		t.Fatalf("errors = %v, want ErrLedgerDebitCredit", errs)
	}
}

func TestIdenticalLinesGetTheirOwnID(t *testing.T) {
	records := parsedClean(t, companyStatement, brOptions)
	if n := distinctIDs(records); n != len(records) {
		t.Fatalf("%d ids for %d movements", n, len(records))
	}
	first := records[2]
	if want := DeriveExternalID(first.Reference, first.Amount, first.OccurredAt, first.Description); first.ExternalID != want {
		t.Fatalf("the first of a repeated line changed id: %s, want %s", first.ExternalID, want)
	}
	for i, again := range parsedClean(t, companyStatement, brOptions) {
		if again.ExternalID != records[i].ExternalID {
			t.Fatalf("row %d: id changed between two reads of one file", i)
		}
	}
}

// Every format an upload accepts, into both sides, twice.
func TestIdenticalLinesAreStoredOnce(t *testing.T) {
	const row = `{"amount":"890.00","date":"2026-11-06","description":"Pix"}`
	const trn = `<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20261106<TRNAMT>890.00<MEMO>Pix</STMTTRN>`
	files := map[string]string{
		"csv":  "date,amount,description\n2026-11-06,890.00,Pix\n2026-11-06,890.00,Pix\n2026-11-06,890.00,Pix\n",
		"tsv":  "date\tamount\tdescription\n2026-11-06\t890.00\tPix\n2026-11-06\t890.00\tPix\n2026-11-06\t890.00\tPix\n",
		"json": "[" + row + "," + row + "," + row + "]",
		"ofx":  "<OFX><BANKTRANLIST>" + trn + trn + trn + "</BANKTRANLIST></OFX>",
	}
	for name, body := range files {
		format := strings.Replace(name, "tsv", "csv", 1)
		t.Run(name, func(t *testing.T) {
			svc, src := fileService(t, NewMemoryStore())
			src.Config.AmountFormat = FormatPlain
			for i, want := range [][2]int{{3, 0}, {0, 3}} {
				ing, err := svc.IngestFile(context.Background(), src, strings.NewReader(body), format)
				if err != nil {
					t.Fatal(err)
				}
				if ing.RecordCount != want[0] || ing.SkippedCount != want[1] {
					t.Fatalf("upload %d: stored %d, skipped %d, want %v", i+1, ing.RecordCount, ing.SkippedCount, want)
				}
				res, err := svc.ImportLedgerEntries(context.Background(), strings.NewReader(body), format,
					ImportOptions{Currency: "BRL", Precision: 100})
				if err != nil {
					t.Fatal(err)
				}
				if res.Imported != want[0] || res.Skipped != want[1] {
					t.Fatalf("import %d: stored %d, skipped %d, want %v", i+1, res.Imported, res.Skipped, want)
				}
			}
		})
	}
}

func TestExplicitIDsStillDedupe(t *testing.T) {
	records := parsedClean(t, "id,date,amount\nA,2026-11-06,1.00\nA,2026-11-06,1.00\n", ParseOptions{Currency: "BRL", Precision: 100})
	if len(records) != 2 || records[0].ExternalID != "A" || records[1].ExternalID != "A" {
		t.Fatalf("records = %+v, want the id of the file on both", records)
	}
	const trn = `<STMTTRN><TRNTYPE>CREDIT<DTPOSTED>20261106<TRNAMT>1.00<FITID>F1<MEMO>Pix</STMTTRN>`
	records, errs := ParseOFX(strings.NewReader("<OFX>"+trn+trn+"</OFX>"), ParseOptions{Currency: "BRL", Precision: 100})
	if len(errs) != 0 || len(records) != 2 || distinctIDs(records) != 1 {
		t.Fatalf("records = %+v, errors = %v, want FITID on both", records, errs)
	}
}

// A push is retried by whoever sends it, so a repeat there is not a second movement.
func TestPushKeepsCollapsingIdenticalRecords(t *testing.T) {
	svc, src := fileService(t, NewMemoryStore())
	src.Config.AmountFormat = FormatPlain
	const row = `{"amount":"890.00","date":"2026-11-06"}`
	ing, err := svc.IngestPush(context.Background(), src, []byte("["+row+","+row+"]"))
	if err != nil {
		t.Fatal(err)
	}
	if ing.RecordCount != 1 || ing.SkippedCount != 1 {
		t.Fatalf("stored %d, skipped %d, want 1 and 1", ing.RecordCount, ing.SkippedCount)
	}
}

func TestLocalReconcileCountsIdenticalLines(t *testing.T) {
	report, err := ReconcileLocalFiles(
		LocalFile{Name: "extrato.csv", Data: []byte(companyStatement)},
		LocalFile{Name: "livro.csv", Data: []byte(companyStatement)},
		LocalOptions{}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if s := report.Stats; s.StatementLines != 6 || s.LedgerEntries != 6 || s.RejectedStatement != 0 || s.RejectedLedger != 0 {
		t.Fatalf("stats = %+v, want 6 lines on each side and none rejected", s)
	}
}

func TestBalanceLinesWithoutAmountAreSkipped(t *testing.T) {
	const pix = "02/11/2026;Pix;10,00\n"
	for _, amount := range []string{"", "-", " - ", "–", "R$ -"} {
		for _, desc := range []string{"SALDO ANTERIOR", "Saldo do dia", "Saldo parcial", "(=) Saldo do período", "Saldos"} {
			records := parsedClean(t, "Data;Histórico;Valor\n01/11/2026;"+desc+";"+amount+"\n"+pix, brOptions)
			if len(records) != 1 {
				t.Fatalf("%q with %q: records = %d, want 1", desc, amount, len(records))
			}
		}
	}

	// Credit and debit columns.
	records := parsedClean(t, "Data;Histórico;Crédito;Débito\n01/11/2026;Saldo parcial;;-\n02/11/2026;Pix;10,00;\n", brOptions)
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}

	// A movement about a balance is a movement, and one without an amount is an error.
	records, errs := ParseCSV(strings.NewReader("Data;Histórico;Valor\n"+
		"01/11/2026;Saldo de salário;100,00\n"+
		"01/11/2026;Pagamento saldo fornecedor;-50,00\n"+
		"01/11/2026;Pagamento saldo fornecedor;-\n"+
		"01/11/2026;Saldo parcial;n/d\n"), brOptions)
	if len(records) != 2 || len(errs) != 2 {
		t.Fatalf("records = %d, errors = %v, want 2 and 2", len(records), errs)
	}
}

func TestBalanceLinesWithoutAmountInJSONAndOFX(t *testing.T) {
	svc, src := fileService(t, NewMemoryStore())
	files := map[string]string{
		"json": `[{"date":"2026-11-01","description":"Saldo parcial","amount":null},{"date":"2026-11-02","description":"Pix","amount":"10,00"}]`,
		"ofx": `<OFX><STMTTRN><DTPOSTED>20261101<TRNAMT>-<MEMO>Saldo parcial</STMTTRN>` +
			`<STMTTRN><DTPOSTED>20261102<TRNAMT>20.00<MEMO>Pix</STMTTRN></OFX>`,
	}
	for format, body := range files {
		ing, err := svc.IngestFile(context.Background(), src, strings.NewReader(body), format)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if ing.RecordCount != 1 || ing.RejectedCount != 0 {
			t.Fatalf("%s: stored %d, rejected %v", format, ing.RecordCount, ing.Rejected)
		}
	}
}

// --- rows stored before composite headers were read --------------------------

func fileService(t *testing.T, store Store) (*Service, *Source) {
	t.Helper()
	src := &Source{ID: newID("src_"), Name: "banco", Kind: KindFile, Currency: "BRL", Precision: 100,
		Active: true, Config: SourceConfig{AmountFormat: FormatBR}}
	if err := store.SaveSource(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	return &Service{Store: store}, src
}

// storeAsBefore stores a file the way it was before: no description, no reference, and
// an id made of the date and the amount alone.
func storeAsBefore(t *testing.T, svc *Service, src *Source, body string) {
	t.Helper()
	ctx := context.Background()
	old := strings.NewReplacer("Histórico / Descrição", "Coluna A", "Documento / ID", "Coluna B").Replace(body)
	if _, err := svc.IngestFile(ctx, src, strings.NewReader(old), "csv"); err != nil {
		t.Fatal(err)
	}
	// The identical ids of that time, which this version no longer produces, collapsed.
	records := storedRecords(t, svc, src)
	seen := map[string]bool{}
	for _, r := range records {
		seen[DeriveExternalID("", r.Amount, r.OccurredAt, "")] = true
	}
	if len(seen) != len(records) {
		t.Fatalf("the seed holds %d rows for %d old ids", len(records), len(seen))
	}
}

func storedRecords(t *testing.T, svc *Service, src *Source) []*Record {
	t.Helper()
	ctx := context.Background()
	ingests, err := svc.Store.Ingests(ctx, src.ID, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []*Record
	for _, ing := range ingests {
		records, err := svc.Store.Records(ctx, ing.ID, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, records...)
	}
	return out
}

func line(day, desc, ref, amount string) string {
	return day + "/11/2026;" + desc + ";" + ref + ";" + amount + ";\n"
}

const compositeHeader = "Data;Histórico / Descrição;Documento / ID;Valor;Saldo\n"

func testReuploadOfOldRows(t *testing.T, store Store) {
	a, b, c := line("06", "Pix A", "1", "890,00"), line("06", "Pix B", "2", "890,00"), line("06", "Pix C", "3", "890,00")
	other := line("07", "Tarifa", "4", "-65,00")

	steps := func(t *testing.T, before string, files []string, want []string) {
		t.Helper()
		svc, src := fileService(t, store)
		storeAsBefore(t, svc, src, compositeHeader+before)
		for i, body := range files {
			if _, err := svc.IngestFile(context.Background(), src, strings.NewReader(compositeHeader+body), "csv"); err != nil {
				t.Fatal(err)
			}
			if got := FormatAmount(sumRecordAmounts(storedRecords(t, svc, src)), 100); got != want[i] {
				t.Fatalf("after file %d the source sums %s, want %s", i+1, got, want[i])
			}
		}
	}

	t.Run("nothing new", func(t *testing.T) {
		steps(t, a+other, []string{a + other, a + other}, []string{"825.00", "825.00"})
	})
	t.Run("recovers what had collapsed", func(t *testing.T) {
		// Only one of the three was stored back then.
		steps(t, a+other, []string{a + b + c + other, a + b + c + other}, []string{"2605.00", "2605.00"})
	})
	t.Run("identical lines", func(t *testing.T) {
		steps(t, a, []string{a + a, a + a}, []string{"1780.00", "1780.00"})
	})
	t.Run("another order", func(t *testing.T) {
		steps(t, a, []string{a + b, b + a, b + c + a}, []string{"1780.00", "1780.00", "2670.00"})
	})
	t.Run("a shorter file first", func(t *testing.T) {
		steps(t, a, []string{b, a + b}, []string{"890.00", "1780.00"})
	})
	t.Run("a line that is still anonymous", func(t *testing.T) {
		blank := line("06", "", "", "890,00")
		steps(t, blank, []string{blank + a, a + blank}, []string{"1780.00", "1780.00"})
	})
}

func TestReuploadOfRowsStoredWithoutDescription(t *testing.T) {
	testReuploadOfOldRows(t, NewMemoryStore())
}

func testReimportOfOldEntries(t *testing.T, store Store) {
	ctx := context.Background()
	svc := &Service{Store: store}
	at, err := ParseTime("06/11/2026")
	if err != nil {
		t.Fatal(err)
	}
	amount := big.NewInt(89000)
	id := DeriveExternalID("", amount, at, "")
	if _, _, err := store.AppendCandidates(ctx, []*StoredCandidate{{ID: newID("cand_"), ExternalID: id,
		Amount: amount, Currency: "BRL", Precision: 100, OccurredAt: at}}); err != nil {
		t.Fatal(err)
	}
	body := compositeHeader + line("06", "Pix A", "1", "890,00") + line("06", "Pix A", "1", "890,00")
	for i, want := range [][2]int{{1, 1}, {0, 2}} {
		res, err := svc.ImportLedgerEntries(ctx, strings.NewReader(body), "csv",
			ImportOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR})
		if err != nil {
			t.Fatal(err)
		}
		if res.Imported != want[0] || res.Skipped != want[1] {
			t.Fatalf("import %d: stored %d, skipped %d, want %v", i+1, res.Imported, res.Skipped, want)
		}
	}
}

func TestReimportOfEntriesStoredWithoutDescription(t *testing.T) {
	testReimportOfOldEntries(t, NewMemoryStore())
}

func TestPostgresReuploadOfOldRows(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	owner := newID("acct_")
	t.Cleanup(func() {
		defer func() { _ = db.Close() }()
		for _, table := range []string{"sources", "candidates"} {
			if _, err := db.Exec(`DELETE FROM tract.reconciliation_`+table+` WHERE owner_id = $1`, owner); err != nil {
				t.Errorf("clean %s: %v", table, err)
			}
		}
	})
	store := NewPostgresStores(db).For(owner)
	testReuploadOfOldRows(t, store)
	testReimportOfOldEntries(t, store)
}
