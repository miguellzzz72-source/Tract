package reconciliation

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func englishOptions() LocalOptions {
	return LocalOptions{Language: English, Currency: "USD", Now: localNow()}
}

func TestReportInEnglish(t *testing.T) {
	report, err := ReconcileLocalFiles(
		LocalFile{Name: "bank.csv", Data: []byte("Date,Description,Amount,Reference\n01/14/2026,Order 1,1250.00,ORD-1\n01/15/2026,Refund,-30.00,RF-9\n01/16/2026,Order 2,89.90,ORD-2\n")},
		LocalFile{Name: "ledger.csv", Data: []byte("Date,Description,Amount,Reference\n01/14/2026,Order 1,1250.00,ORD-1\n01/16/2026,Order 2,899.00,ORD-2\n01/16/2026,Order 3,75.00,ORD-3\n")},
		englishOptions(), "auto")
	require.NoError(t, err)
	page, err := RenderLocalReportHTML(report)
	require.NoError(t, err)
	body := string(page)
	for _, want := range []string{
		`<html lang="en">`, "Reconciliation report", "$1,309.90", "Amounts differ",
		"The ledger says $899.00 and the statement shows $89.90 with reference ORD-2.",
		"Recorded, but never came in", "Went out with no entry", "14 Jan 2026", "Period from 14 Jan 2026 to 16 Jan 2026",
		`content: "Statement"`,
	} {
		assert.Contains(t, body, want)
	}
	visible := regexp.MustCompile(`(?s)<style>.*?</style>`).ReplaceAllString(body, "")
	assert.NotRegexp(t, `[ãçõáéíóúâêô]`, visible)
	assert.NotContains(t, body, "ZgotmplZ")
}

// The Portuguese report is what was there before the language: same words, same numbers.
func TestReportInPortugueseByDefault(t *testing.T) {
	report, err := ReconcileLocalFiles(
		LocalFile{Name: "extrato.csv", Data: []byte("Data;Descrição;Valor;Referência\n04/01/2026;Venda;1.250,00;PED-1\n")},
		LocalFile{Name: "livro.csv", Data: []byte("Data;Descrição;Valor;Referência\n04/01/2026;Venda;1.205,00;PED-1\n")},
		LocalOptions{Now: localNow()}, "auto")
	require.NoError(t, err)
	page, err := RenderLocalReportHTML(report)
	require.NoError(t, err)
	for _, want := range []string{`<html lang="pt-BR">`, "R$ 1.250,00", "04/01/2026", "Valor diferente", `content: "Extrato"`} {
		assert.Contains(t, string(page), want)
	}
}

func TestDateOrderComesFromTheFile(t *testing.T) {
	read := func(l Language, order DateOrder, dates ...string) ([]string, error) {
		rows := "Date,Amount,Reference\n"
		for i, d := range dates {
			rows += d + ",10.0" + string(rune('0'+i)) + ",R" + string(rune('0'+i)) + "\n"
		}
		records, _, err := parseLocalFile(LocalFile{Name: "f.csv", Data: []byte(rows)}, "extrato", "s",
			LocalOptions{Language: l, Dates: order}.withDefaults(), "auto", false, nil)
		var out []string
		for _, r := range records {
			out = append(out, r.OccurredAt.Format("2006-01-02 15:04"))
		}
		return out, err
	}
	for _, tc := range []struct {
		name  string
		l     Language
		order DateOrder
		dates []string
		want  string
	}{
		{"a month first file", English, DatesAuto, []string{"01/04/2026", "01/31/2026"}, "2026-01-04 00:00 2026-01-31 00:00"},
		{"a day first file", English, DatesAuto, []string{"04/01/2026", "31/01/2026"}, "2026-01-04 00:00 2026-01-31 00:00"},
		{"without zeros, two digits of year", English, DatesAuto, []string{"1/4/26", "1/31/26"}, "2026-01-04 00:00 2026-01-31 00:00"},
		{"with the time", English, DatesAuto, []string{"1/31/2026 3:04 PM"}, "2026-01-31 15:04"},
		{"ISO needs no answer", English, DatesAuto, []string{"2026-01-04"}, "2026-01-04 00:00"},
		{"the same day both ways", English, DatesAuto, []string{"05/05/2026"}, "2026-05-05 00:00"},
		{"chosen month first", English, DatesMonthFirst, []string{"01/04/2026"}, "2026-01-04 00:00"},
		{"chosen day first", English, DatesDayFirst, []string{"01/04/2026"}, "2026-04-01 00:00"},
		{"Portuguese reads the day first", Portuguese, DatesAuto, []string{"01/04/2026"}, "2026-04-01 00:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := read(tc.l, tc.order, tc.dates...)
			require.NoError(t, err)
			assert.Equal(t, tc.want, strings.Join(got, " "))
		})
	}

	_, err := read(English, DatesAuto, "01/04/2026", "02/03/2026")
	require.ErrorIs(t, err, ErrDateOrder)
	assert.Contains(t, err.Error(), `the date "01/04/2026" can be two different days`)
	_, err = read(English, DatesAuto, "31/01/2026", "01/31/2026")
	require.ErrorIs(t, err, ErrDateOrder)
}
