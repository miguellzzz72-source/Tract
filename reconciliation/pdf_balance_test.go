package reconciliation

import (
	"errors"
	"testing"
)

func pdfErr(t *testing.T, items ...[]pdfItem) error {
	t.Helper()
	pages, err := readPDFText(testClock(), fixturePDF(items...))
	if err != nil {
		t.Fatal(err)
	}
	statement, err := readPDFTable(testClock(), pages, nil)
	if err != nil {
		t.Fatalf("readPDFTable: %v", err)
	}
	return statement.check()
}

func TestPDFBalanceProven(t *testing.T) {
	top := head(720)
	for name, page := range map[string][]pdfItem{
		"on every line": sheet(top, row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"),
			row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"), row(660, "03/11/2026", "TARIFA", "", "-1,00", "1.099,00")),
		"by day": sheet(top, row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"),
			row(680, "02/11/2026", "PIX", "", "100,00", ""), row(660, "02/11/2026", "TARIFA", "", "-1,00", ""), row(640, "02/11/2026", "SALDO DO DIA", "", "", "1.099,00"),
			row(620, "03/11/2026", "PIX", "", "1,00", ""), row(600, "03/11/2026", "SALDO DO DIA", "", "", "1.100,00")),
		"only at the end": sheet(top, row(680, "02/11/2026", "PIX", "", "100,00", ""), row(660, "03/11/2026", "TARIFA", "", "-1,00", ""),
			printed(620, "Saldo anterior", "1.000,00"), printed(600, "Total de créditos", "100,00"), printed(580, "Total de débitos", "-1,00"), printed(560, "Saldo final", "1.099,00")),
		"summary on top": sheet([]pdfItem{at(40, 780, "Saldo inicial: R$ 1.000,00"), at(300, 780, "Saldo final: R$ 1.100,00")}, top, row(680, "02/11/2026", "PIX", "", "100,00", "")),
		"newest first": sheet(top, row(700, "03/11/2026", "TARIFA", "", "-1,00", "1.099,00"), row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"),
			row(660, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00")),
		"newest first in one day": sheet(top, row(700, "02/11/2026", "TARIFA", "", "-1,00", "1.099,00"), row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"),
			row(660, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00")),
		"overdrawn": sheet(top, row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "-50,00"), row(680, "02/11/2026", "PIX", "", "20,00", "-30,00")),
	} {
		if err := pdfErr(t, page); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A balance carried to the next page is the one the last page ended with.
	if err := pdfErr(t,
		sheet(top, row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00"), row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00")),
		sheet(top, row(700, "02/11/2026", "SALDO ANTERIOR", "", "", "1.100,00"), row(680, "03/11/2026", "PIX", "", "1,00", "1.101,00"))); err != nil {
		t.Errorf("carried balance: %v", err)
	}
}

func TestPDFBalanceRefused(t *testing.T) {
	top, opening := head(720), row(700, "01/11/2026", "SALDO ANTERIOR", "", "", "1.000,00")
	pix := row(680, "02/11/2026", "PIX", "", "100,00", "")

	var wrong *PDFBalanceError
	err := pdfErr(t, sheet(top, opening, row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00")),
		sheet(top, row(700, "05/11/2026", "PIX", "", "80,00", "1.108,00")))
	if !errors.As(err, &wrong) || wrong.Page != 2 || wrong.Date.Format("02/01") != "05/11" || wrong.Printed != "1108.00" || wrong.Computed != "1180.00" || wrong.Difference != "-72.00" {
		t.Errorf("misread amount: %+v, %v", wrong, err)
	}

	for name, page := range map[string][]pdfItem{
		"sign shown only by color": sheet(top, opening, row(680, "02/11/2026", "TARIFA", "", "1,00", "999,00")),
		"line missing":             sheet(top, opening, pix, row(660, "03/11/2026", "PIX", "", "1,00", "1.301,00")),
		"total of credits":         sheet(top, opening, row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"), printed(640, "Total de créditos", "150,00")),
		"total of debits":          sheet(top, opening, row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"), printed(640, "Saídas", "50,00")),
		"final balance":            sheet(top, opening, row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"), printed(640, "Saldo final", "1.150,00")),
		"two opening balances":     sheet(top, opening, row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"), printed(640, "Saldo anterior", "900,00")),
	} {
		if err := pdfErr(t, page); !errors.As(err, &wrong) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, page := range map[string][]pdfItem{
		"no opening balance":         sheet(top, row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00")),
		"no balance afterwards":      sheet(top, opening, pix),
		"last movements not covered": sheet(top, opening, row(680, "02/11/2026", "PIX", "", "100,00", "1.100,00"), row(660, "03/11/2026", "PIX", "", "1,00", "")),
	} {
		if err := pdfErr(t, page); !errors.Is(err, ErrPDFNoBalance) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := pdfErr(t, sheet(top, opening, row(680, "05/11/2026", "PIX", "", "100,00", "1.100,00"), row(660, "02/11/2026", "PIX", "", "1,00", "1.101,00"),
		row(640, "07/11/2026", "PIX", "", "1,00", "1.102,00"))); !errors.Is(err, ErrPDFNoTable) {
		t.Errorf("dates out of order: %v", err)
	}
}
