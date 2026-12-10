package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/miguellzzz72-source/tract/dsl"
	"github.com/miguellzzz72-source/tract/workflow"
	"github.com/spf13/cobra"
)

func dslCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dsl",
		Short: "Check and compile financial workflow YAML (offline by default)",
		// Neither offline validation nor the optional database snapshot needs
		// the ledger runtime, Redis or the root command's configuration hook.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
	}
	var useLedger bool
	check := dslCommand("check", "Check workflow YAML, optionally against the ledger", &useLedger, func(w io.Writer, def *workflow.Definition) error {
		mode := "offline"
		if useLedger {
			mode = "PostgreSQL snapshot"
		}
		_, err := fmt.Fprintf(w, "ok  %s v%d — %d nodes, %d edges (%s)\n", def.Name, def.Version, len(def.Nodes), len(def.Edges), mode)
		return err
	})
	check.Flags().BoolVar(&useLedger, "ledger", false, "Check accounts and available funds using a read-only PostgreSQL snapshot (TRACT_DATA_SOURCE_DNS)")
	cmd.AddCommand(check, dslCommand("compile", "Compile a workflow YAML file to JSON offline", nil, func(w io.Writer, def *workflow.Definition) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(def)
	}))
	return cmd
}

func dslCommand(verb, short string, useLedger *bool, output func(io.Writer, *workflow.Definition) error) *cobra.Command {
	return &cobra.Command{
		Use:   verb + " <workflow.yaml>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			source, err := io.ReadAll(io.LimitReader(f, dsl.MaxSourceBytes+1))
			if err != nil {
				return fmt.Errorf("read %s: %w", path, err)
			}
			def, diagnostics, err := compileDSL(cmd.Context(), source, useLedger != nil && *useLedger)
			if err != nil {
				return err
			}
			if len(diagnostics) != 0 {
				var lines strings.Builder
				for _, d := range diagnostics {
					fmt.Fprintf(&lines, "%s:%d:%d: [%s] %s: %s\n", path, d.Line, d.Column, d.Code, d.Path, d.Message)
				}
				return errors.New(strings.TrimSuffix(lines.String(), "\n"))
			}
			return output(cmd.OutOrStdout(), def)
		},
	}
}

func compileDSL(ctx context.Context, source []byte, useLedger bool) (*workflow.Definition, []dsl.Diagnostic, error) {
	if !useLedger {
		def, diagnostics := dsl.Compile(ctx, source, nil)
		return def, diagnostics, nil
	}

	dsn := strings.TrimSpace(os.Getenv("TRACT_DATA_SOURCE_DNS"))
	if dsn == "" {
		return nil, nil, errors.New("dsl check --ledger: set TRACT_DATA_SOURCE_DNS to the PostgreSQL DSN")
	}
	connector, err := pq.NewConnector(dsn)
	if err != nil {
		// A driver parse error can quote the DSN, including its credentials.
		return nil, nil, errors.New("dsl check --ledger: invalid PostgreSQL DSN in TRACT_DATA_SOURCE_DNS")
	}
	db := sql.OpenDB(connector)
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	snapshot, err := dsl.NewPostgresLedger(ctx, db)
	if err != nil {
		return nil, nil, fmt.Errorf("open read-only PostgreSQL snapshot: %w", err)
	}
	defer func() { _ = snapshot.Close() }()

	def, diagnostics := dsl.Compile(ctx, source, snapshot)
	return def, diagnostics, nil
}
