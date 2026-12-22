package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/internal/providers/abacatepay"
	"github.com/miguellzzz72-source/tract/internal/providers/asaas"
	"github.com/miguellzzz72-source/tract/internal/providers/pagarme"
	"github.com/miguellzzz72-source/tract/internal/providers/stripe"
	"github.com/miguellzzz72-source/tract/internal/workflowactivities"
	"github.com/miguellzzz72-source/tract/workflow"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// workflowCommands groups the durable workflow tooling.
func workflowCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "workflow",
		Short: "Run and operate durable financial workflows",
	}
	cmd.AddCommand(
		workflowRunCommand(),
		workflowWorkerCommand(),
		workflowValidateCommand(),
	)
	return cmd
}

func newID(prefix string) string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
	}
	return prefix + hex.EncodeToString(b[:])
}

// openWorkflowStack wires config, database, ledger engine and store.
func openWorkflowStack() (*workflow.PostgresStore, *tract.Tract, *config.Configuration, func(), error) {
	cfg, err := config.Fetch()
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("load config: %w", err)
	}

	db, err := database.ConnectDB(cfg.DataSource)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("connect database: %w", err)
	}

	engine, err := setupTract(cfg)
	if err != nil {
		_ = db.Close()
		return nil, nil, nil, nil, fmt.Errorf("build ledger engine: %w", err)
	}

	cleanup := func() { _ = db.Close() }
	return workflow.NewPostgresStore(db), engine, cfg, cleanup, nil
}

// paymentProvidersFromConfig registers every provider this deployment can use
// and returns them behind a registry. AbacatePay is always registered, matching
// the pre-registry behavior; the default name must resolve or startup fails.
func paymentProvidersFromConfig(cfg *config.Configuration) (*providers.Registry, error) {
	if cfg == nil {
		return nil, fmt.Errorf("payment provider configuration is nil")
	}

	defaultName := strings.TrimSpace(cfg.Payments.DefaultProvider)
	if defaultName == "" {
		// A zero-value Configuration (tests, embedding) has not been through
		// validateAndAddDefaults; keep the historical AbacatePay default.
		defaultName = "abacatepay"
	}
	registry := providers.NewRegistry(defaultName)

	apiKey := cfg.Payments.AbacatePayAPIKey
	baseURL := cfg.Reconciliation.AbacatePayBaseURL
	if strings.TrimSpace(apiKey) == "" {
		baseURL = ""
	}
	provider, err := abacatepay.New(abacatepay.Config{
		APIKey:        apiKey,
		BaseURL:       baseURL,
		WebhookSecret: cfg.Reconciliation.WebhookSecret,
	})
	if err != nil {
		return nil, fmt.Errorf("create AbacatePay provider: %w", err)
	}
	if err := registry.Register("abacatepay", provider); err != nil {
		return nil, err
	}

	if key := strings.TrimSpace(cfg.Payments.StripeAPIKey); key != "" {
		stripeProvider, serr := stripe.New(stripe.Config{
			APIKey:        key,
			BaseURL:       cfg.Payments.StripeBaseURL,
			WebhookSecret: cfg.Payments.StripeWebhookSecret,
			APIVersion:    cfg.Payments.StripeAPIVersion,
			SuccessURL:    cfg.Payments.StripeSuccessURL,
			CancelURL:     cfg.Payments.StripeCancelURL,
		})
		if serr != nil {
			return nil, fmt.Errorf("create Stripe provider: %w", serr)
		}
		if serr := registry.Register("stripe", stripeProvider); serr != nil {
			return nil, serr
		}
	}

	if key := strings.TrimSpace(cfg.Payments.AsaasAPIKey); key != "" {
		asaasProvider, aerr := asaas.New(asaas.Config{
			APIKey:        key,
			CustomerID:    cfg.Payments.AsaasCustomerID,
			BaseURL:       cfg.Payments.AsaasBaseURL,
			WebhookSecret: cfg.Payments.AsaasWebhookSecret,
		})
		if aerr != nil {
			return nil, fmt.Errorf("create Asaas provider: %w", aerr)
		}
		if aerr := registry.Register("asaas", asaasProvider); aerr != nil {
			return nil, aerr
		}
	}

	if key := strings.TrimSpace(cfg.Payments.PagarMeSecretKey); key != "" {
		pagarmeProvider, perr := pagarme.New(pagarme.Config{
			SecretKey:        key,
			CustomerID:       cfg.Payments.PagarMeCustomerID,
			CustomerName:     cfg.Payments.PagarMeCustomerName,
			CustomerDocument: cfg.Payments.PagarMeCustomerDocument,
			CustomerEmail:    cfg.Payments.PagarMeCustomerEmail,
			BaseURL:          cfg.Payments.PagarMeBaseURL,
			WebhookSecret:    cfg.Payments.PagarMeWebhookSecret,
			WebhookHeader:    cfg.Payments.PagarMeWebhookHeader,
			WebhookMode:      cfg.Payments.PagarMeWebhookMode,
		})
		if perr != nil {
			return nil, fmt.Errorf("create Pagar.me provider: %w", perr)
		}
		if perr := registry.Register("pagarme", pagarmeProvider); perr != nil {
			return nil, perr
		}
	}

	if _, err := registry.Default(); err != nil {
		return nil, fmt.Errorf("payment providers (registered: %s): %w",
			strings.Join(registry.Names(), ", "), err)
	}
	return registry, nil
}

// loadDefinition reads and validates a definition file without touching the
// database. Shared by `run` and `validate` so both apply the same rules.
func loadDefinition(path string) (*workflow.Definition, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read definition: %w", err)
	}

	var def workflow.Definition
	if err := json.Unmarshal(raw, &def); err != nil {
		return nil, fmt.Errorf("parse definition: %w", err)
	}
	if def.ID == "" {
		def.ID = newID("wfd_")
	}
	if def.Version == 0 {
		def.Version = 1
	}

	// Reject a broken graph before it can touch money. The activity check is
	// what turns a typo in a node's activity name into a compile-time error.
	if err := workflow.ValidateWithActivities(&def, workflowactivities.Names()); err != nil {
		return nil, err
	}
	return &def, nil
}

// --- validate --------------------------------------------------------------

func workflowValidateCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate <definition.json>",
		Short: "Validate a definition offline (no database required)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			def, err := loadDefinition(args[0])
			if err != nil {
				return err
			}
			fmt.Printf("ok  %s v%d — %d nodes, %d edges\n",
				def.Name, def.Version, len(def.Nodes), len(def.Edges))
			return nil
		},
	}
	return cmd
}

// --- run -------------------------------------------------------------------

func workflowRunCommand() *cobra.Command {
	var (
		inputJSON string
		workerID  string
		lease     time.Duration
	)
	cmd := &cobra.Command{
		Use:   "run <definition.json>",
		Short: "Execute a workflow definition once and print its journal",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			def, err := loadDefinition(args[0])
			if err != nil {
				return err
			}
			// The CLI is an operator tool: the definition it runs is published
			// immediately, so the run references an immutable version.
			def.Status = workflow.StatusActive

			input := map[string]any{}
			if inputJSON != "" {
				if err := json.Unmarshal([]byte(inputJSON), &input); err != nil {
					return fmt.Errorf("parse --input: %w", err)
				}
			}

			store, engine, cfg, cleanup, err := openWorkflowStack()
			if err != nil {
				return err
			}
			defer cleanup()

			paymentProviders, err := paymentProvidersFromConfig(cfg)
			if err != nil {
				return fmt.Errorf("configure workflow payments: %w", err)
			}

			ctx := context.Background()
			if err := store.SaveDefinition(ctx, def); err != nil &&
				!errors.Is(err, workflow.ErrDefinitionImmutable) {
				return err
			}

			run := &workflow.Run{
				ID:                newID("wfr_"),
				DefinitionID:      def.ID,
				DefinitionVersion: def.Version,
				Status:            workflow.RunPending,
				Input:             input,
				Context:           map[string]any{},
				WorkerID:          workerID,
			}
			// Seed the context with the input so activities and edge conditions
			// can read it directly.
			for k, v := range input {
				run.Context[k] = v
			}
			if err := store.CreateRun(ctx, run); err != nil {
				return err
			}

			exec := &workflow.Executor{
				Store:        store,
				Activities:   workflowactivities.New(engine, paymentProviders),
				DefaultRetry: workflow.RetryPolicy{MaxAttempts: 3, Backoff: 200 * time.Millisecond},
				Lease:        lease,
			}

			fmt.Printf("run       %s\n", run.ID)
			fmt.Printf("workflow  %s v%d\n", def.Name, def.Version)
			fmt.Println()

			final, err := exec.Execute(ctx, run.ID)
			if err != nil {
				return fmt.Errorf("execute: %w", err)
			}
			if err := printJournal(ctx, store, final); err != nil {
				return err
			}
			if final.Status != workflow.RunCompleted {
				return fmt.Errorf("workflow ended as %s: %s", final.Status, final.Error)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&inputJSON, "input", "", "JSON object passed as the run input")
	cmd.Flags().StringVar(&workerID, "worker", "", "worker identity recorded on the lease (empty: no lease)")
	cmd.Flags().DurationVar(&lease, "lease", workflow.DefaultLease, "lease duration requested while executing")
	return cmd
}

func printJournal(ctx context.Context, store workflow.Store, run *workflow.Run) error {
	steps, err := store.Steps(ctx, run.ID)
	if err != nil {
		return err
	}

	fmt.Printf("%-22s %-4s %-11s %s\n", "NODE", "TRY", "STATUS", "DETAIL")
	fmt.Println("--------------------------------------------------------------------------")
	for _, s := range steps {
		detail := ""
		if s.Error != "" {
			detail = s.Error
		} else if s.Output != nil {
			keys := make([]string, 0, len(s.Output))
			for k := range s.Output {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for i, k := range keys {
				if i > 0 {
					detail += " "
				}
				detail += fmt.Sprintf("%s=%v", k, s.Output[k])
			}
		}
		if len(detail) > 52 {
			detail = detail[:49] + "..."
		}
		fmt.Printf("%-22s %-4d %-11s %s\n", s.NodeID, s.Attempt, s.Status, detail)
	}
	fmt.Println("--------------------------------------------------------------------------")
	fmt.Printf("status  %s\n", run.Status)
	if run.Error != "" {
		fmt.Printf("error   %s\n", run.Error)
	}
	return nil
}

// --- worker ----------------------------------------------------------------

func workflowWorkerCommand() *cobra.Command {
	var (
		workerID string
		lease    time.Duration
		poll     time.Duration
	)
	cmd := &cobra.Command{
		Use:   "worker",
		Short: "Claim and execute workflow runs until interrupted",
		RunE: func(_ *cobra.Command, _ []string) error {
			store, engine, cfg, cleanup, err := openWorkflowStack()
			if err != nil {
				return err
			}
			defer cleanup()

			paymentProviders, err := paymentProvidersFromConfig(cfg)
			if err != nil {
				return fmt.Errorf("configure workflow payments: %w", err)
			}

			if workerID == "" {
				workerID = newID("wfw_")
			}

			exec := &workflow.Executor{
				Store:        store,
				Activities:   workflowactivities.New(engine, paymentProviders),
				DefaultRetry: workflow.RetryPolicy{MaxAttempts: 3, Backoff: 500 * time.Millisecond},
				Lease:        lease,
			}

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			logrus.WithFields(logrus.Fields{
				"worker": workerID,
				"lease":  lease,
			}).Info("workflow worker started")

			for {
				if ctx.Err() != nil {
					logrus.Info("workflow worker stopped")
					return nil
				}

				run, err := store.ClaimRun(ctx, workerID, lease)
				if err != nil {
					logrus.WithError(err).Error("claim run failed")
					time.Sleep(poll)
					continue
				}
				if run == nil {
					time.Sleep(poll)
					continue
				}

				logrus.WithFields(logrus.Fields{
					"run":    run.ID,
					"worker": workerID,
				}).Info("executing run")

				final, err := exec.Execute(ctx, run.ID)
				switch {
				case err != nil:
					// The run stays resumable; the lease expires and another
					// worker retries it.
					logrus.WithError(err).WithField("run", run.ID).Warn("execution interrupted")
				case final != nil:
					logrus.WithFields(logrus.Fields{
						"run":    run.ID,
						"status": final.Status,
					}).Info("run finished")
				}
			}
		},
	}
	cmd.Flags().StringVar(&workerID, "id", "", "worker identity (generated when empty)")
	cmd.Flags().DurationVar(&lease, "lease", workflow.DefaultLease, "how long a claimed run stays locked")
	cmd.Flags().DurationVar(&poll, "poll", time.Second, "idle poll interval")
	return cmd
}
