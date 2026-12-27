package reconciliation

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLocalReferencePilot pins the 3k-order synthetic pilot: the public
// reference dataset under demo/pilot-reference must keep producing the same
// headline numbers and never auto-confirm a wrong or false pair. Future
// matching changes get an automatic regression check instead of relying on
// someone remembering to run scripts/pilot_reference.py.
func TestLocalReferencePilot(t *testing.T) {
	dir := filepath.Join("..", "demo", "pilot-reference")
	stmt, err := os.ReadFile(filepath.Join(dir, "extrato.csv"))
	if err != nil {
		t.Fatalf("read statement: %v", err)
	}
	ledger, err := os.ReadFile(filepath.Join(dir, "livro.csv"))
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	opts := LocalOptions{
		Currency:     "BRL",
		Precision:    100,
		Tolerance:    big.NewInt(50),
		ToleranceBps: 400,
		Window:       DefaultWindow,
		AllowGroups:  true,
		Now:          time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC),
	}
	report, err := ReconcileLocalFiles(
		LocalFile{Name: "extrato.csv", Data: stmt},
		LocalFile{Name: "livro.csv", Data: ledger},
		opts,
		"auto",
	)
	if err != nil {
		t.Fatalf("ReconcileLocalFiles: %v", err)
	}

	want := LocalStats{
		StatementLines:    5700,
		LedgerEntries:     5821,
		Matched:           5010,
		Review:            76,
		Ambiguous:         284,
		Unmatched:         330,
		Orphans:           300,
		Findings:          1064,
		FindingsHigh:      630,
		FindingsMedium:    434,
		RejectedStatement: 0,
		RejectedLedger:    0,
	}
	if report.Stats != want {
		t.Fatalf("pilot stats = %+v, want %+v", report.Stats, want)
	}
	for _, p := range report.Pairs {
		if p.Status == PairAmbiguous && len(p.Alternatives) == 0 {
			t.Fatalf("ambiguous pair %s has no alternatives", p.Statement.ID)
		}
		if p.Status != PairAmbiguous && len(p.Alternatives) != 0 {
			t.Fatalf("non-ambiguous pair %s lists alternatives", p.Statement.ID)
		}
	}

	truthData, err := os.ReadFile(filepath.Join(dir, "ground_truth.json"))
	if err != nil {
		t.Fatalf("read ground truth: %v", err)
	}
	var truth struct {
		Statement [][]any `json:"statement"`
		Ledger    [][]any `json:"ledger"`
	}
	if err := json.Unmarshal(truthData, &truth); err != nil {
		t.Fatalf("parse ground truth: %v", err)
	}
	type rowMeta struct {
		order  string
		cohort string
		kind   string
	}
	stmtMeta := make(map[int]rowMeta, len(truth.Statement))
	for _, r := range truth.Statement {
		stmtMeta[int(r[0].(float64))] = rowMeta{order: r[1].(string), cohort: r[2].(string), kind: r[3].(string)}
	}
	ledgerByOrderKind := make(map[string][]int)
	for _, r := range truth.Ledger {
		m := rowMeta{order: r[1].(string), cohort: r[2].(string), kind: r[3].(string)}
		ledgerByOrderKind[m.order+"\x00"+m.kind] = append(ledgerByOrderKind[m.order+"\x00"+m.kind], int(r[0].(float64)))
	}

	paired := make(map[int]bool, len(report.Pairs))
	for _, p := range report.Pairs {
		row := parseNumericID(t, p.Statement.ID, "stmt_")
		paired[row] = true
		meta, ok := stmtMeta[row]
		if !ok {
			t.Fatalf("pair references unknown statement row %d", row)
		}
		if expected := expectedPilotLedgerKind(meta.cohort, meta.kind); expected == "" {
			t.Fatalf("row %d (%s/%s) must stay unpaired, got status %s", row, meta.cohort, meta.kind, p.Status)
		} else {
			wantRows := ledgerByOrderKind[meta.order+"\x00"+expected]
			gotRows := make([]int, 0, len(p.Ledger))
			for _, e := range p.Ledger {
				gotRows = append(gotRows, parseNumericID(t, e.ID, "led_"))
			}
			if !sameIntSet(gotRows, wantRows) {
				if p.Status == PairMatched {
					t.Fatalf("auto pair for row %d (%s/%s) picked ledger %v, want %v",
						row, meta.cohort, meta.kind, gotRows, wantRows)
				}
			}
			if p.Status == PairMatched && meta.cohort == "grouped_batch" && !p.Grouped {
				t.Fatalf("batch row %d auto-matched without grouping", row)
			}
		}
	}
	for row := range stmtMeta {
		if !paired[row] && expectedPilotLedgerKind(stmtMeta[row].cohort, stmtMeta[row].kind) != "" {
			t.Fatalf("matchable statement row %d has no pair", row)
		}
	}
}

func parseNumericID(t *testing.T, id, prefix string) int {
	t.Helper()
	if !strings.HasPrefix(id, prefix) {
		t.Fatalf("id %q does not start with %q", id, prefix)
	}
	var n int
	if _, err := fmt.Sscanf(strings.TrimPrefix(id, prefix), "%d", &n); err != nil {
		t.Fatalf("id %q: %v", id, err)
	}
	return n
}

func expectedPilotLedgerKind(cohort, stmtKind string) string {
	switch cohort {
	case "missing_in_ledger":
		return ""
	case "ledger_net_only":
		if stmtKind == "sale" {
			return "net"
		}
		return ""
	case "grouped_batch":
		if stmtKind == "batch" {
			return "member"
		}
		return ""
	default:
		return stmtKind
	}
}

func sameIntSet(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[int]int, len(a))
	for _, v := range a {
		seen[v]++
	}
	for _, v := range b {
		if seen[v] == 0 {
			return false
		}
		seen[v]--
	}
	return true
}
