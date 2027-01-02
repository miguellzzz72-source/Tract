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
	"errors"
	"fmt"
	"math/big"
	"syscall/js"
	"time"

	"github.com/miguellzzz72-source/tract/reconciliation"
)

// maxWasmFileBytes bounds one input file. The browser already holds the file in
// memory; copying a huge declaration into the 32-bit wasm heap would take the
// whole tab down instead of returning an error.
const maxWasmFileBytes = 32 << 20

func main() {
	js.Global().Set("tractReconcile", js.FuncOf(reconcile))
	select {}
}

// reconcile(statementName, statementBytes, ledgerName, ledgerBytes, contractJSON?, optionsJSON?)
// -> JSON string.
// statementBytes / ledgerBytes are Uint8Array, Uint8ClampedArray or ArrayBuffer.
// contractJSON is the text of the PSP contract; absent, undefined, null or empty
// means no fee and payout check.
// optionsJSON is {"language":"en","currency":"USD","dates":"mdy"}, every key optional. Without
// it the report is in Portuguese and in reais, with the day first.
//
// Every failure, including a panic inside the reconciler, comes back as an
// {ok:false, error} JSON string: a panic in a wasm callback terminates the Go
// runtime and the page would lose the function for every later attempt.
func reconcile(_ js.Value, args []js.Value) (result any) {
	defer func() {
		if r := recover(); r != nil {
			result = errorJSON(fmt.Sprintf("erro interno ao conciliar: %v", r))
		}
	}()

	if len(args) < 4 {
		return errorJSON("uso: tractReconcile(nomeExtrato, bytesExtrato, nomeLivro, bytesLivro, contratoJSON?, opcoesJSON?)")
	}
	if args[0].Type() != js.TypeString || args[2].Type() != js.TypeString {
		return errorJSON("os nomes do extrato e do livro precisam ser texto")
	}
	statementName := args[0].String()
	ledgerName := args[2].String()

	statementData, err := copyBytes(args[1])
	if err != nil {
		return errorJSON("extrato: " + err.Error())
	}
	ledgerData, err := copyBytes(args[3])
	if err != nil {
		return errorJSON("livro: " + err.Error())
	}

	if len(statementData) == 0 {
		return errorJSON("o extrato está vazio")
	}
	if len(ledgerData) == 0 {
		return errorJSON("o livro está vazio")
	}

	contract, err := contractArg(args)
	if err != nil {
		return errorJSON(err.Error())
	}

	chosen, err := optionsArg(args)
	if err != nil {
		return errorJSON(err.Error())
	}

	// Same first-try preset as the CLI defaults: 0.50 plus 4% of the statement
	// amount, a 45-day window for card D+30 settlement, and reference-backed
	// grouping on because the browser page has no flags and a batch payout is
	// part of a normal first try.
	opts := reconciliation.LocalOptions{
		Language:     chosen.language,
		Dates:        chosen.dates,
		Currency:     chosen.currency,
		Precision:    100,
		Tolerance:    big.NewInt(50),
		ToleranceBps: 400,
		Window:       reconciliation.DefaultWindow,
		AllowGroups:  true,
		Now:          time.Now().UTC(),
		Contract:     contract,
	}

	report, err := reconciliation.ReconcileLocalFiles(
		reconciliation.LocalFile{Name: statementName, Data: statementData},
		reconciliation.LocalFile{Name: ledgerName, Data: ledgerData},
		opts,
		"auto",
	)
	if errors.Is(err, reconciliation.ErrDateOrder) {
		// The page answers this one with its own question.
		return failureJSON("date_order", err.Error())
	}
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
			"cases":          len(report.Cases),
			"sameTotal":      report.Statement.Total == report.Ledger.Total,
		},
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return errorJSON("serializar resultado: " + err.Error())
	}
	return string(out)
}

// contractArg reads the optional fifth argument. A contract that cannot be read
// is an error, never a report that silently skips the check.
func contractArg(args []js.Value) (*reconciliation.Contract, error) {
	if len(args) < 5 || args[4].IsUndefined() || args[4].IsNull() {
		return nil, nil
	}
	if args[4].Type() != js.TypeString {
		return nil, fmt.Errorf("o contrato precisa ser o texto do JSON")
	}
	text := args[4].String()
	if text == "" {
		return nil, nil
	}
	if len(text) > maxWasmFileBytes {
		return nil, fmt.Errorf("contrato grande demais (%d bytes; máximo %d)", len(text), maxWasmFileBytes)
	}
	return reconciliation.ParseContract([]byte(text), 100)
}

// copyBytes validates the JS value before copying: js.CopyBytesToGo panics on
// anything that is not a Uint8Array/Uint8ClampedArray, and v.Get("length") on a
// non-object throws.
func copyBytes(v js.Value) ([]byte, error) {
	if v.Type() != js.TypeObject {
		return nil, fmt.Errorf("os dados precisam ser um Uint8Array")
	}
	uint8Array := js.Global().Get("Uint8Array")
	if v.InstanceOf(js.Global().Get("Uint8ClampedArray")) {
		v = uint8Array.New(v)
	} else if v.InstanceOf(js.Global().Get("ArrayBuffer")) {
		v = uint8Array.New(v)
	} else if !v.InstanceOf(uint8Array) {
		return nil, fmt.Errorf("os dados precisam ser um Uint8Array (recebido outro tipo)")
	}

	n := v.Get("length").Int()
	if n <= 0 {
		return nil, nil
	}
	if n > maxWasmFileBytes {
		return nil, fmt.Errorf("arquivo grande demais (%d bytes; máximo %d)", n, maxWasmFileBytes)
	}
	buf := make([]byte, n)
	if copied := js.CopyBytesToGo(buf, v); copied != n {
		return nil, fmt.Errorf("leitura incompleta dos dados")
	}
	return buf, nil
}

type browserOptions struct {
	language reconciliation.Language
	currency string
	dates    reconciliation.DateOrder
}

// optionsArg reads the optional sixth argument.
func optionsArg(args []js.Value) (browserOptions, error) {
	out := browserOptions{currency: "BRL"}
	if len(args) < 6 || args[5].IsUndefined() || args[5].IsNull() {
		return out, nil
	}
	var raw struct{ Language, Currency, Dates string }
	if args[5].Type() != js.TypeString || json.Unmarshal([]byte(args[5].String()), &raw) != nil {
		return out, fmt.Errorf("the options must be JSON text")
	}
	var known bool
	if out.language, known = reconciliation.ParseLanguage(raw.Language); !known {
		return out, fmt.Errorf("unknown language %q", raw.Language)
	}
	if out.dates, known = reconciliation.ParseDateOrder(raw.Dates); !known {
		return out, fmt.Errorf("unknown date order %q", raw.Dates)
	}
	if raw.Currency != "" {
		out.currency = raw.Currency
	}
	return out, nil
}

func errorJSON(msg string) string { return failureJSON("", msg) }

// failureJSON names a failure the page has an answer for. Most have only the sentence.
func failureJSON(code, msg string) string {
	out, _ := json.Marshal(struct {
		OK    bool   `json:"ok"`
		Code  string `json:"code,omitempty"`
		Error string `json:"error"`
	}{false, code, msg})
	return string(out)
}
