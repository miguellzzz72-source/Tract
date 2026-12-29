package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// The number of a rejected row is the one the operator sees when they open the file, so
// blank lines count and a cell with a line break inside is still one row.
func TestRejectedRowNumbersAreTheOnesInTheFile(t *testing.T) {
	inline := func(ref, text string) string {
		return fmt.Sprintf(`<c r=%q t="inlineStr"><is><t>%s</t></is></c>`, ref, text)
	}
	row := func(n int, cells string) string { return fmt.Sprintf(`<row r="%d">%s</row>`, n, cells) }
	xlsx := makeTestXLSX(t, row(1, inline("A1", "Extrato"))+
		row(4, inline("A4", "Data")+inline("B4", "Valor")+inline("C4", "Descricao"))+
		row(5, inline("A5", "02/01/2026")+inline("B5", "10,00")+inline("C5", "duas\nlinhas"))+
		row(9, inline("A9", "03/01/2026")+inline("B9", "quebrado")), nil, "", false)

	for name, tc := range map[string]struct {
		parse func() ([]*Record, []error)
		want  int
	}{
		"csv": {func() ([]*Record, []error) {
			return ParseCSV(strings.NewReader("Extrato\n\nData;Valor;Descricao\r\n\n02/01/2026;10,00;\"duas\nlinhas\"\n\n03/01/2026;quebrado;x\n"),
				ParseOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR})
		}, 7},
		"xlsx": {func() ([]*Record, []error) {
			return ParseXLSX(strings.NewReader(string(xlsx)), ParseOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR})
		}, 9},
	} {
		t.Run(name, func(t *testing.T) {
			records, errs := tc.parse()
			if len(records) != 1 || len(errs) != 1 {
				t.Fatalf("records = %d, errors = %v; want one of each", len(records), errs)
			}
			var at *RowError
			if !errors.As(errs[0], &at) || at.Row != tc.want {
				t.Fatalf("error = %v, want row %d", errs[0], tc.want)
			}
			if !errors.Is(errs[0], ErrNotANumber) || !strings.HasPrefix(errs[0].Error(), fmt.Sprintf("row %d: ", tc.want)) {
				t.Fatalf("error lost its text or its cause: %v", errs[0])
			}
		})
	}
}

// A sheet may claim a row far beyond what a spreadsheet can hold.
func TestXLSXRowNumberIsNotTrusted(t *testing.T) {
	sheet := `<row r="1"><c r="A1" t="inlineStr"><is><t>Data</t></is></c><c r="B1" t="inlineStr"><is><t>Valor</t></is></c></row>
<row r="2000000000"><c r="A2" t="inlineStr"><is><t>02/01/2026</t></is></c><c r="B2" t="inlineStr"><is><t>10,00</t></is></c></row>`
	records, errs := ParseXLSX(strings.NewReader(string(makeTestXLSX(t, sheet, nil, "", false))),
		ParseOptions{Currency: "BRL", Precision: 100, AmountFormat: FormatBR})
	if len(records) != 1 || len(errs) != 0 {
		t.Fatalf("records = %d, errors = %v", len(records), errs)
	}
}

func ingestCSV(t *testing.T, body string) (*Ingest, *Ingest, error) {
	t.Helper()
	store := NewMemoryStore()
	src := strictSource(t, store, KindFile, FormatBR)
	ing, err := (&Service{Store: store}).IngestFile(context.Background(), src, strings.NewReader(body), "csv")
	stored, serr := store.Ingest(context.Background(), ing.ID)
	if serr != nil {
		t.Fatal(serr)
	}
	return ing, stored, err
}

func TestIngestKeepsTheRejectedRows(t *testing.T) {
	const head = "id;valor;data\n"
	t.Run("completed", func(t *testing.T) {
		ing, stored, err := ingestCSV(t, head+"A;1,00;02/01/2026\nB;abc;02/01/2026\nC;2,00;\n")
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range []*Ingest{ing, stored} {
			if got.RecordCount != 1 || got.RejectedCount != 2 || len(got.Rejected) != 2 {
				t.Fatalf("ingest = %+v", got)
			}
			if got.Rejected[0].Row != 3 || !strings.Contains(got.Rejected[0].Reason, `"abc"`) || strings.Contains(got.Rejected[0].Reason, "row 3") {
				t.Errorf("first = %+v, want row 3 naming abc once", got.Rejected[0])
			}
			if got.Rejected[1].Row != 4 || !strings.Contains(got.Rejected[1].Reason, "date is required") {
				t.Errorf("second = %+v, want row 4 without a date", got.Rejected[1])
			}
		}
	})
	t.Run("failed", func(t *testing.T) {
		for what, body := range map[string]string{
			"nothing usable":     head + "A;abc;02/01/2026\n",
			"amount contradicts": head + "A;1,00;02/01/2026\nB;150.00;02/01/2026\n",
		} {
			_, stored, err := ingestCSV(t, body)
			if err == nil || stored.Status != IngestFailed || stored.RejectedCount != 1 || len(stored.Rejected) != 1 {
				t.Errorf("%s: err = %v, ingest = %+v", what, err, stored)
			}
		}
	})
	t.Run("bounded", func(t *testing.T) {
		long := strings.Repeat("ç", 2000)
		body := head + "A;1,00;02/01/2026\n" + strings.Repeat("B;"+long+";02/01/2026\n", maxRejectedLines+7)
		_, stored, err := ingestCSV(t, body)
		if err != nil {
			t.Fatal(err)
		}
		if stored.RejectedCount != maxRejectedLines+7 || len(stored.Rejected) != maxRejectedLines {
			t.Fatalf("count = %d, kept = %d", stored.RejectedCount, len(stored.Rejected))
		}
		if reason := stored.Rejected[0].Reason; utf8.RuneCountInString(reason) > maxRejectedReason+1 {
			t.Errorf("reason has %d characters", utf8.RuneCountInString(reason))
		}
		// PostgreSQL refuses text that is not UTF-8, and the ingest would stay "running".
		if !utf8.ValidString(stored.Error) || !utf8.ValidString(stored.Rejected[0].Reason) {
			t.Error("a character was cut in half")
		}
	})
	t.Run("clean", func(t *testing.T) {
		if ing, _, err := ingestCSV(t, head+"A;1,00;02/01/2026\n"); err != nil || ing.RejectedCount != 0 || ing.Rejected != nil {
			t.Fatalf("ingest = %+v, %v", ing, err)
		}
	})
}

// A provider names the movement instead of a row, and the reason keeps that name.
func TestRejectedLinesWithoutARow(t *testing.T) {
	got := rejectedLines([]error{fmt.Errorf("transaction F\x001: %w", ErrEmptyValue)})
	if len(got) != 1 || got[0].Row != 0 || got[0].Reason != "transaction F1: "+ErrEmptyValue.Error() {
		t.Fatalf("got %+v", got)
	}
}
