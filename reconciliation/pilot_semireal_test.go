package reconciliation

import (
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLocalSemiRealPilotFormatsAgree pins the semi-real pilot across its four
// statement encodings: bank CSV (cp1252, preamble, repeated header), OFX SGML,
// XLSX and legacy XLS. All four must produce the same stats, including the one
// rejected invalid row and the 94.7% automatic match rate.
func TestLocalSemiRealPilotFormatsAgree(t *testing.T) {
	dir := filepath.Join("..", "demo", "pilot-semireal")
	opts := LocalOptions{
		Currency:     "BRL",
		Precision:    100,
		Tolerance:    big.NewInt(50),
		ToleranceBps: 400,
		Window:       DefaultWindow,
		AllowGroups:  true,
		Now:          time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC),
	}
	want := LocalStats{
		StatementLines:    2412,
		LedgerEntries:     2435,
		Matched:           2160,
		Review:            52,
		Ambiguous:         68,
		Unmatched:         132,
		Orphans:           96,
		Findings:          356,
		FindingsHigh:      228,
		FindingsMedium:    128,
		RejectedStatement: 1,
	}
	variants := []struct {
		name     string
		stmtName string
		ledName  string
	}{
		{"bank-csv", "extrato.csv", "livro.csv"},
		{"psp-ofx", "extrato.ofx", "livro.csv"},
		{"erp-xlsx", "extrato.xlsx", "livro.xlsx"},
		{"legacy-xls", "extrato.xls", "livro.xls"},
	}
	for _, v := range variants {
		stmt, err := os.ReadFile(filepath.Join(dir, v.name, v.stmtName))
		if err != nil {
			t.Fatalf("%s statement: %v", v.name, err)
		}
		ledger, err := os.ReadFile(filepath.Join(dir, v.name, v.ledName))
		if err != nil {
			t.Fatalf("%s ledger: %v", v.name, err)
		}
		report, err := ReconcileLocalFiles(
			LocalFile{Name: v.stmtName, Data: stmt},
			LocalFile{Name: v.ledName, Data: ledger},
			opts, "auto",
		)
		if err != nil {
			t.Fatalf("%s ReconcileLocalFiles: %v", v.name, err)
		}
		if report.Stats != want {
			t.Fatalf("%s stats = %+v, want %+v", v.name, report.Stats, want)
		}
	}
}
