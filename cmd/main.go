package main

import (
	"fmt"
	"log"
	"os"

	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/internal/notification"
	"github.com/miguellzzz72-source/tract/internal/webhooks"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// version is set at release time with -ldflags "-X main.version=v0.1.0".
// Without it, a binary someone downloaded cannot say which build it is, and
// the first support question is always "which version are you running".
var version = "dev"

// Tract represents the CLI application, encapsulating the root Cobra command.
type Tract struct {
	cmd *cobra.Command // Root command for the CLI application
}

// tractInstance holds the Tract instance and its configuration.
// This is used to store the runtime instance and configuration globally within the application.
type tractInstance struct {
	tract *tract.Tract          // Tract object initialized from configuration
	cnf   *config.Configuration // Configuration object holding runtime settings
	// webhooks tells the systems of each account. Only the worker has one here.
	webhooks *webhooks.Service
}

// recoverPanic handles any panics during program execution and logs the error using Logrus.
func recoverPanic() {
	if rec := recover(); rec != nil {
		logrus.Error(rec) // Log the recovered panic
		os.Exit(1)        // Exit the program with an error status
	}
}

// loadInstance loads the configuration file and initializes the Tract
// instance into app. Extracted from preRun so the initialization sequence
// returns errors instead of exiting, keeping the Fatal at the command layer.
func loadInstance(app *tractInstance, configFile string) error {
	// Initialize configuration from the specified configuration file.
	if err := config.InitConfig(configFile); err != nil {
		return fmt.Errorf("error loading config: %w", err)
	}

	// Fetch the configuration settings.
	cnf, err := config.Fetch()
	if err != nil {
		return err
	}

	// Initialize the Tract instance using the fetched configuration.
	newTract, err := setupTract(cnf)
	if err != nil {
		notification.NotifyError(err) // Notify via the internal notification system
		return err
	}

	// Assign the new Tract instance and configuration to the app struct.
	app.tract = newTract
	app.cnf = cnf

	return nil
}

// preRun sets up the configuration and initializes the Tract instance before running any command.
// It ensures that the configuration is loaded, and the Tract instance is initialized properly.
// configFile is a pointer because cobra parses --config after the hook is built.
func preRun(app *tractInstance, configFile *string) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if err := loadInstance(app, *configFile); err != nil {
			log.Fatal(err)
		}
		return nil
	}
}

// setupTract creates and initializes a new Tract instance based on the provided configuration.
// It connects to the data source (such as a database) using the configuration settings.
func setupTract(cfg *config.Configuration) (*tract.Tract, error) {
	// Initialize a new data source from the configuration.
	db, err := database.NewDataSource(cfg)
	if err != nil {
		return &tract.Tract{}, fmt.Errorf("error getting datasource: %v", err)
	}

	// Create a new Tract instance using the initialized data source.
	newTract, err := tract.NewTract(db)
	if err != nil {
		logrus.Error(err) // Log the error using Logrus
		return &tract.Tract{}, fmt.Errorf("error creating tract: %v", err)
	}
	return newTract, nil
}

// NewCLI creates the command-line interface (CLI) for the Tract application.
// It sets up the root command and subcommands like serverCommands, workerCommands, and migrateCommands.
func NewCLI() *Tract {
	var configFile string // Configuration file path (defaults to ./tract.json)
	b := &tractInstance{} // Instance of Tract to be passed into commands

	// Define the root command with usage and description.
	rootCmd := &cobra.Command{
		Use:     "tract",
		Short:   "Open source ledger",                       // Brief description for the CLI tool
		Version: version,                                    // --version prints this
		Run:     func(cmd *cobra.Command, args []string) {}, // Main function for the root command
		// A runtime failure (a compensated run, a refused transaction) is not a
		// usage error. Printing the full help on top of the real error hides
		// the signal and makes automation output noisy.
		SilenceUsage:  true,
		SilenceErrors: true, // executeCLI prints the error once, on stderr.
	}

	// Add a persistent flag to the root command for specifying the config file.
	rootCmd.PersistentFlags().StringVar(&configFile, "config", "./tract.json", "Path to the configuration file")

	// Set the persistent pre-run hook to initialize the app and config before executing any command.
	rootCmd.PersistentPreRunE = preRun(b, &configFile)

	// Add various subcommands to the root command.
	rootCmd.AddCommand(serverCommands(b))      // Command for starting the server
	rootCmd.AddCommand(workerCommands(b))      // Command for worker processes
	rootCmd.AddCommand(migrateCommands(b))     // Command for database/schema migrations
	rootCmd.AddCommand(verifyChainCommands(b)) // Command for verifying the transaction hash chain
	rootCmd.AddCommand(workflowCommands())     // Command for durable financial workflows
	rootCmd.AddCommand(dslCommands())          // Offline compiler for financial workflows
	rootCmd.AddCommand(reconcileCommand())     // Local statement-to-ledger reconciliation
	rootCmd.AddCommand(licenseCommands())      // Offline license issuance and verification

	return &Tract{cmd: rootCmd}
}

// executeCLI runs the root command, handling any errors that occur during execution.
// It serves as the main entry point for the CLI application.
func (w Tract) executeCLI() {
	if err := w.cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err) // Print any errors that occur
		os.Exit(1)                   // Exit the program with an error status
	}
}

// main is the main function and the entry point for the application.
// It recovers from any panic, initializes the CLI, and executes it.
func main() {
	defer recoverPanic() // Ensure that any panic is handled gracefully

	cli := NewCLI()  // Create the CLI application
	cli.executeCLI() // Execute the CLI commands
}
