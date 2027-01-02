package reconciliation

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/pdftext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The statements in testdata/pdf have invented data, laid out in the ways different banks do:
// one amount with a sign, credit and debit apart, C and D after the number, a balance on each
// line or for each day, the newest first, dates without a year, and no names on the columns.

type pdfRow struct {
	Day   string
	Cents int64
}

func (r *pdfRow) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &[]any{&r.Day, &r.Cents}) }

func expectedPDF(t *testing.T) map[string][]pdfRow {
	t.Helper()
	raw, err := os.ReadFile("testdata/pdf/expected.json")
	require.NoError(t, err)
	var want map[string][]pdfRow
	require.NoError(t, json.Unmarshal(raw, &want))
	require.NotEmpty(t, want)
	return want
}

func pdfLines(t *testing.T, name string) ([]pdftext.Line, []pdftext.Page) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata/pdf", name))
	require.NoError(t, err)
	lines, pages, err := pdftext.Read(data)
	require.NoError(t, err)
	return lines, pages
}

func rowsOf(moves []pdfMove) []pdfRow {
	out := make([]pdfRow, len(moves))
	for i, m := range moves {
		out[i] = pdfRow{m.date.Format("2006-01-02"), m.cents}
	}
	return sortedRows(out)
}

func sortedRows(rows []pdfRow) []pdfRow {
	rows = slices.Clone(rows)
	slices.SortFunc(rows, func(a, b pdfRow) int {
		if c := strings.Compare(a.Day, b.Day); c != 0 {
			return c
		}
		return int(a.Cents - b.Cents)
	})
	return rows
}

func amountsOf(rows []pdfRow) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.Cents
	}
	slices.Sort(out)
	return out
}

func TestPDFStatementsOfEachKind(t *testing.T) {
	for name, want := range expectedPDF(t) {
		t.Run(name, func(t *testing.T) {
			moves, err := readPDFStatement(pdfLines(t, name))
			require.NoError(t, err)
			assert.Equal(t, sortedRows(want), rowsOf(moves))
			for _, m := range moves {
				assert.NotEmpty(t, m.text)
			}
		})
	}
}

func TestPDFGoesInLikeAnyOtherFile(t *testing.T) {
	data, err := os.ReadFile("testdata/pdf/b-bradesco.pdf")
	require.NoError(t, err)
	records, errs := ParsePDF(bytes.NewReader(data), ParseOptions{SourceID: "s", IngestID: "i", Currency: "BRL", Precision: 100, file: true})
	require.Empty(t, errs)
	require.Len(t, records, 70)
	assert.Equal(t, int64(-245134), records[0].Amount.Int64())
	assert.Equal(t, "2026-12-01", records[0].OccurredAt.Format("2006-01-02"))
	assert.Equal(t, "TED RECEBIDA LOJA SÃO JOÃO REM: EMPRESA FICTICIA 02/12", records[0].Description)
	seen := map[string]bool{}
	for _, r := range records {
		assert.False(t, seen[r.ExternalID], "two movements with one name")
		seen[r.ExternalID] = true
	}

	local, rows, err := ReadStatement(LocalFile{Name: "extrato.bin", Data: data})
	require.NoError(t, err)
	assert.Empty(t, rows)
	assert.Len(t, local, 70)
}

func TestPDFRefusals(t *testing.T) {
	for name, want := range map[string]PDFReason{
		"r-valor.pdf": PDFMismatch, "r-falta.pdf": PDFMismatch, "r-sem-saldo.pdf": PDFNoBalance, "r-sem-final.pdf": PDFNoBalance,
		"r-sem-inicial.pdf": PDFNoBalance, "r-sem-ano.pdf": PDFNoYear,
	} {
		_, err := readPDFStatement(pdfLines(t, name))
		var refused *PDFError
		if assert.ErrorAs(t, err, &refused, name) {
			assert.Equal(t, want, refused.Reason, name)
			assert.NotEmpty(t, refused.explain(Portuguese))
			assert.Contains(t, err.Error(), string(want))
		}
	}
	_, err := readPDFStatement(pdfLines(t, "r-falta.pdf"))
	assert.EqualError(t, err, "pdf balance_mismatch: page 1, 2026-12-05: off by 1714.22; the file was refused whole")

	data, err := os.ReadFile("testdata/pdf/b-bb.pdf")
	require.NoError(t, err)
	_, err = pdfCSV(data, true)
	assert.True(t, isPDFReason(err, PDFLedger))
	_, err = pdfCSV([]byte("%PDF-1.4 and nothing else"), false)
	assert.True(t, isPDFReason(err, PDFInvalid))
	_, _, err = ReadStatement(LocalFile{Name: "x.pdf", Data: []byte("not one")})
	assert.Error(t, err)
}

// TestNoMisreadPDFGoesIn is what the proof is for. It spoils each line of each statement in
// every way a bad reading could, and asks for one of two things: the right movements, when the
// line said nothing about them, or a refusal.
//
// Two lines may vanish from a file with nothing left in it to tell: the last movement, when the
// only balances are beside each one, and the heading of a day, whose movements then go to the
// day printed before it. Their amounts are right even so.
func TestNoMisreadPDFGoesIn(t *testing.T) {
	number := regexp.MustCompile(`\d,\d\d`)
	spoil := map[string]func(l *pdftext.Line) bool{
		"a line is missing": func(l *pdftext.Line) bool { l.Words = nil; return true },
		"another digit": func(l *pdftext.Line) bool {
			for i := range l.Words {
				if at := number.FindStringIndex(l.Words[i].Text); at != nil {
					b := []byte(l.Words[i].Text)
					b[at[0]] = '0' + (b[at[0]]-'0'+1)%10
					l.Words[i].Text = string(b)
					return true
				}
			}
			return false
		},
		"another sign": func(l *pdftext.Line) bool {
			for i := range l.Words {
				w := &l.Words[i]
				switch {
				case w.Text == "C" || w.Text == "D":
					w.Text = map[string]string{"C": "D", "D": "C"}[w.Text]
					return true
				case number.MatchString(w.Text) && strings.Contains(w.Text, "-"):
					w.Text = strings.ReplaceAll(w.Text, "-", "")
					return true
				}
			}
			return false
		},
		"an amount under the other column": func(l *pdftext.Line) bool {
			for i := range l.Words {
				if w := &l.Words[i]; number.MatchString(w.Text) {
					w.Left, w.Right = w.Left+70, w.Right+70
					return true
				}
			}
			return false
		},
	}
	refused, same := 0, 0
	for name, want := range expectedPDF(t) {
		want := sortedRows(want)
		good, pages := pdfLines(t, name)
		apart := pdfWords(good)
		for how, change := range spoil {
			for i := range good {
				line := good[i]
				line.Words = slices.Clone(good[i].Words)
				if !change(&line) {
					continue
				}
				lines := slices.Clone(apart)
				lines[i] = takeApart(line)
				moves, err := readPDFLines(lines, pages)
				var why *PDFError
				switch {
				case err != nil && errors.As(err, &why):
					refused++
				case err != nil:
					t.Fatalf("%s: %v", name, err)
				case how == "a line is missing" && name == "b-caixa.pdf" && i == len(good)-1:
				case how == "a line is missing" && strings.Contains(good[i].Text(), "Saldo do dia"):
					assert.Equal(t, amountsOf(want), amountsOf(rowsOf(moves)), "%s, line %d", name, i)
				case !slices.Equal(want, rowsOf(moves)):
					t.Errorf("%s, line %d %q: %s, and it went in", name, i, good[i].Text(), how)
				default:
					same++
				}
			}
		}
	}
	t.Logf("%d refused, %d read right all the same", refused, same)
	assert.Greater(t, refused, 1000)
}
