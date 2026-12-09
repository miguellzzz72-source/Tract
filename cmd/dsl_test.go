package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/workflowactivities"
	"github.com/miguellzzz72-source/tract/workflow"
)

func TestDSLCLIWorksWithoutLedgerConfiguration(t *testing.T) {
	t.Setenv("TRACT_DATA_SOURCE_DNS", "postgres://bad%zz")
	for _, verb := range []string{"check", "compile"} {
		t.Run(verb, func(t *testing.T) {
			var stdout bytes.Buffer
			cli := NewCLI()
			cli.cmd.SetOut(&stdout)
			cli.cmd.SetArgs([]string{"--config", filepath.Join(t.TempDir(), "does-not-exist.json"), "dsl", verb, "../demo/marketplace_payment.yaml"})
			if err := cli.cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if verb == "check" {
				if !strings.Contains(stdout.String(), "marketplace_payment") {
					t.Fatalf("expected check result, got %s", &stdout)
				}
				return
			}
			var def workflow.Definition
			if err := json.Unmarshal(stdout.Bytes(), &def); err != nil {
				t.Fatalf("expected pure workflow JSON: %v", err)
			}
			if err := workflow.ValidateWithActivities(&def, workflowactivities.Names()); err != nil {
				t.Fatalf("compiled JSON is incompatible with the executor's activities: %v", err)
			}
		})
	}
}

func TestDSLCLIRejectsInvalidLedgerConfiguration(t *testing.T) {
	for _, tc := range []struct{ name, verb, dsn, want string }{
		{"requires a DSN", "check", "", "set TRACT_DATA_SOURCE_DNS"},
		{"does not echo bad DSN", "check", "postgres://user:must-not-print@host/%zz", "invalid PostgreSQL DSN"},
		{"compile stays offline", "compile", "", "unknown flag: --ledger"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TRACT_DATA_SOURCE_DNS", tc.dsn)
			var stdout bytes.Buffer
			cli := NewCLI()
			cli.cmd.SetOut(&stdout)
			cli.cmd.SetArgs([]string{"dsl", tc.verb, "--ledger", "../demo/marketplace_payment.yaml"})
			err := cli.cmd.Execute()
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "must-not-print") {
				t.Fatalf("expected error containing %q without credentials, got %v", tc.want, err)
			}
			if stdout.Len() != 0 {
				t.Fatalf("invalid configuration produced output: %s", &stdout)
			}
		})
	}
}

func TestDSLCLICompileReportsDiagnosticsInsteadOfJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.yaml")
	if err := os.WriteFile(path, []byte("id: demo\nmy_field: value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	cli := NewCLI()
	cli.cmd.SetOut(&stdout)
	cli.cmd.SetArgs([]string{"dsl", "compile", path})
	err := cli.cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), path+":2:1") ||
		!strings.Contains(err.Error(), "[UNKNOWN_FIELD]") || !strings.Contains(err.Error(), "[GRAPH_EMPTY]") {
		t.Fatalf("expected source diagnostics, got %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("invalid input produced output: %s", &stdout)
	}
}
