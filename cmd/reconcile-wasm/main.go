//go:build js && wasm

// Browser entry point for the offline reconcile.
//
// It calls the same ReconcileLocalFiles the CLI calls, so a report produced in
// the browser cannot disagree with one produced in the terminal. The page only
// has to hand over the two files as bytes and render the HTML that comes back.
//
// No network: the module never opens a socket. The files stay in the tab.
package main

import (
	"encoding/json"
	"math/big"
	"syscall/js"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

func main() {
	js.Global().Set("tractReconcile", js.FuncOf(reconcile))
	select {}
}

// reconcile(statementName, statementBytes, ledgerName, ledgerBytes) -> JSON string.
// statementBytes / ledgerBytes are Uint8Array (or any array-like of numbers).
func reconcile(_ js.Value, args []js.Value) any {
	if len(args) < 4 {
		return errorJSON("uso: tractReconcile(nomeExtrato, bytesExtrato, nomeLivro, bytesLivro)")
	}
	statementName := args[0].String()
	statementData := copyBytes(args[1])
	ledgerName := args[2].String()
	ledgerData := copyBytes(args[3])

	if len(statementData) == 0 {
		return errorJSON("o extrato está vazio")
	}
	if len(ledgerData) == 0 {
		return errorJSON("o livro está vazio")
	}

	opts := reconciliation.LocalOptions{
		Currency:  "BRL",
		Precision: 100,
		Tolerance: big.NewInt(0),
		Window:    7 * 24 * time.Hour,
		Now:       time.Now().UTC(),
	}

	report, err := reconciliation.ReconcileLocalFiles(
		reconciliation.LocalFile{Name: statementName, Data: statementData},
		reconciliation.LocalFile{Name: ledgerName, Data: ledgerData},
		opts,
		"auto",
	)
	if err != nil {
		return errorJSON(err.Error())
	}

	html, err := reconciliation.RenderLocalReportHTML(report)
	if err != nil {
		return errorJSON("gerar relatório: " + err.Error())
	}

	payload := map[string]any{
		"ok":   true,
		"html": string(html),
		"summary": map[string]any{
			"statementLines": report.Stats.StatementLines,
			"ledgerEntries":  report.Stats.LedgerEntries,
			"matched":        report.Stats.Matched,
			"review":         report.Stats.Review,
			"ambiguous":      report.Stats.Ambiguous,
			"findings":       report.Stats.Findings,
		},
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return errorJSON("serializar resultado: " + err.Error())
	}
	return string(out)
}

func copyBytes(v js.Value) []byte {
	n := v.Get("length").Int()
	if n <= 0 {
		return nil
	}
	buf := make([]byte, n)
	js.CopyBytesToGo(buf, v)
	return buf
}

func errorJSON(msg string) string {
	out, _ := json.Marshal(map[string]any{"ok": false, "error": msg})
	return string(out)
}
