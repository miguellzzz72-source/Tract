package dsl_test

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/dsl"
	"github.com/miguellzzz72-source/tract/workflow"
)

func marketplace(t *testing.T) string {
	t.Helper()
	source, err := os.ReadFile("../demo/marketplace_payment.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(source)
}

func TestCompileMarketplace(t *testing.T) {
	def, diagnostics := dsl.Compile(t.Context(), []byte(marketplace(t)), nil)
	if len(diagnostics) != 0 || def == nil {
		t.Fatalf("expected a definition, got %v", diagnostics)
	}
	if err := workflow.Validate(def); err != nil {
		t.Fatal(err)
	}
	settle, ok := def.Node("settle")
	if !ok || settle.Activity != "ledger.transfer" || settle.Compensate != "ledger.refund" ||
		settle.Retry.Backoff != 100*time.Millisecond || settle.Retry.MaxAttempts != 3 ||
		def.Status != workflow.StatusDraft || def.ID != "wfd_marketplace_payment" || def.Version != 1 ||
		len(def.Edges) != 1 || def.Edges[0].From != "checkout" || def.Edges[0].To != "settle" {
		t.Fatalf("unexpected definition: %+v", def)
	}

	var got, want any
	if err := json.Unmarshal(settle.Config, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{
		"source":"@tract_demo_buyer", "description":"marketplace payment", "currency":"BRL",
		"precision":100, "amount":1000, "atomic_split":true,
		"destinations":[
			{"identifier":"@tract_demo_seller","distribution":"85%"},
			{"identifier":"@tract_demo_platform","distribution":"15%"}
		]
	}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("incorrect runtime config: %s", settle.Config)
	}
}

func assertDiagnostic(t *testing.T, diagnostics []dsl.Diagnostic, code, path string) {
	t.Helper()
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code && diagnostic.Path == path {
			if diagnostic.Line < 1 || diagnostic.Column < 1 || diagnostic.Message == "" {
				t.Fatalf("diagnostic has no source location or message: %+v", diagnostic)
			}
			return
		}
	}
	t.Fatalf("expected %s at %s, got %+v", code, path, diagnostics)
}

func TestCompileTransferChecks(t *testing.T) {
	const config = "nodes[1].config"
	for _, tc := range []struct{ name, before, after, code, path string }{
		{"percentage under 100", "'15%'", "'14%'", "PERCENTAGE_TOTAL", config + ".destinations"},
		{"percentage over 100", "'15%'", "'16%'", "PERCENTAGE_TOTAL", config + ".destinations"},
		{"negative percentage", "'15%'", "'-15%'", "INVALID_PERCENTAGE", config + ".destinations[1].distribution"},
		{"non-percent leg", "'15%'", "left", "INVALID_PERCENTAGE", config + ".destinations[1].distribution"},
		{"split of one cent", "1000.00", "0.01", "FRACTIONAL_MINOR_UNITS", config + ".destinations[0].distribution"},
		{"split of 99 cents", "1000.00", "0.99", "FRACTIONAL_MINOR_UNITS", config + ".destinations[1].distribution"},
		{"fractional total", "1000.00", "1000.001", "FRACTIONAL_MINOR_UNITS", config + ".amount"},
		{"zero total", "1000.00", "0", "INVALID_AMOUNT", config + ".amount"},
		{"no fixed total", "      amount: 1000.00\n", "", "REQUIRED_FIELD", config + ".amount"},
		{"float changes amount", "1000.00", "90071992547409.91", "INVALID_AMOUNT", config + ".amount"},
		{"different currency", "distribution: '15%'", "distribution: '15%'\n          currency: USD", "CURRENCY_MISMATCH", config + ".destinations[1].currency"},
		{"different precision", "distribution: '85%'", "distribution: '85%'\n          precision: 1000", "PRECISION_MISMATCH", config + ".destinations[0].precision"},
		{"conflicting funding rules", "require_funds: true", "require_funds: true\n      allow_overdraft: true", "FUNDS_OVERDRAFT_CONFLICT", config + ".require_funds"},
		{"ambiguous destination", "      destinations:", "      destination: extra\n      destinations:", "DESTINATION_CONFLICT", config + ".destinations"},
		{"overwritten leg", "@tract_demo_platform", "@tract_demo_seller", "REPEATED_ACCOUNT", config + ".destinations[1].identifier"},
		{"idempotency override", "activity: ledger.transfer", "activity: ledger.transfer\n    idempotency: none", "MISSING_IDEMPOTENCY", "nodes[1].idempotency"},
		{"unknown money activity not made safe by declaration", "activity: ledger.transfer", "activity: provider.payout\n    idempotency: step", "MISSING_IDEMPOTENCY", "nodes[1].activity"},
		{"unverified compensation", "compensate: ledger.refund", "compensate: provider.reverse", "MISSING_IDEMPOTENCY", "nodes[1].compensate"},
		{"journal prefix reserved", "- id: settle", "- id: 'compensate:other'", "INVALID_NODE_ID", "nodes[1].id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := strings.Replace(marketplace(t), tc.before, tc.after, 1)
			def, diagnostics := dsl.Compile(t.Context(), []byte(source), nil)
			if def != nil {
				t.Fatal("invalid input produced executable JSON")
			}
			assertDiagnostic(t, diagnostics, tc.code, tc.path)
		})
	}
}

func TestCompileReportsIndependentErrorsTogether(t *testing.T) {
	source := strings.ReplaceAll(marketplace(t), "'15%'", "'14%'")
	source = strings.ReplaceAll(source, "to: settle", "to: unknown")
	source = strings.ReplaceAll(source, "currency: BRL", "currncy: BRL")
	def, diagnostics := dsl.Compile(t.Context(), []byte(source), nil)
	if def != nil {
		t.Fatal("invalid input produced a definition")
	}
	assertDiagnostic(t, diagnostics, "UNKNOWN_FIELD", "nodes[1].config.currncy")
	assertDiagnostic(t, diagnostics, "PERCENTAGE_TOTAL", "nodes[1].config.destinations")
	assertDiagnostic(t, diagnostics, "GRAPH_UNKNOWN_TARGET", "edges[0].to")
	for _, d := range diagnostics {
		if d.Code == "UNKNOWN_FIELD" && (d.Line != 18 || d.Column != 7) {
			t.Fatalf("unknown field should point to its key, got %+v", d)
		}
	}
}

func TestCompileRejectsConditionsUnsupportedByTheExecutor(t *testing.T) {
	source := strings.Replace(marketplace(t), "to: settle", "to: settle\n    condition: 'amount > 100'", 1)
	def, diagnostics := dsl.Compile(t.Context(), []byte(source), nil)
	if def != nil {
		t.Fatal("unsupported condition produced a definition")
	}
	assertDiagnostic(t, diagnostics, "INVALID_CONDITION", "edges[0].condition")
}

func TestCompileRejectsAmbiguousYAML(t *testing.T) {
	for _, tc := range []struct{ name, source, code, path string }{
		{"empty", "# comment\n", "EMPTY_DOCUMENT", "$"},
		{"syntax", "name: [\n", "INVALID_YAML", "$"},
		{"multiple", "name: first\n---\nname: second\n", "MULTIPLE_DOCUMENTS", "$"},
		{"duplicate", "name: first\nname: second\n", "DUPLICATE_FIELD", "name"},
		{"alias", "id: &id wfd_example\nname: *id\n", "WRONG_TYPE", "name"},
		{"oversized", strings.Repeat(" ", (1<<20)+1), "DOCUMENT_TOO_LARGE", "$"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			def, diagnostics := dsl.Compile(t.Context(), []byte(tc.source), nil)
			if def != nil {
				t.Fatal("invalid input produced a definition")
			}
			assertDiagnostic(t, diagnostics, tc.code, tc.path)
		})
	}
}
