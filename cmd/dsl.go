package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/miguellzzz72-source/tract/dsl"
	"github.com/miguellzzz72-source/tract/workflow"
)

func dslCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dsl",
		Short: "Check and compile financial workflow YAML offline",
		// Override the root hook: compiling a document needs neither config
		// nor a running ledger. Live ledger checks are not wired into the CLI.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
	}
	cmd.AddCommand(
		dslCommand("check", "Check a workflow YAML file offline", func(w io.Writer, def *workflow.Definition) error {
			_, err := fmt.Fprintf(w, "ok  %s v%d — %d nodes, %d edges (offline)\n", def.Name, def.Version, len(def.Nodes), len(def.Edges))
			return err
		}),
		dslCommand("compile", "Compile a workflow YAML file to JSON", func(w io.Writer, def *workflow.Definition) error {
			encoder := json.NewEncoder(w)
			encoder.SetIndent("", "  ")
			return encoder.Encode(def)
		}),
	)
	return cmd
}

func dslCommand(verb, short string, output func(io.Writer, *workflow.Definition) error) *cobra.Command {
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
			def, diagnostics := dsl.Compile(cmd.Context(), source, nil)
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
