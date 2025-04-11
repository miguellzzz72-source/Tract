package main

import (
	"fmt"
	"log"
	"os"

	"github.com/miguellzzz72-source/tract/internal/notification"

	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/sirupsen/logrus"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/spf13/cobra"
)

type Tract struct {
	cmd *cobra.Command
}

type tractInstance struct {
	tract *tract.Tract
	cnf  *config.Configuration
}

func recoverPanic() {
	if rec := recover(); rec != nil {
		logrus.Error(rec)
		os.Exit(1)
	}
}

func preRun(app *tractInstance) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		err := config.InitConfig("tract.json")
		if err != nil {
			log.Fatal("error loading config", err)
		}

		cnf, err := config.Fetch()
		if err != nil {
			return err
		}
		err = config.SetGrafanaExporterEnvs()
		if err != nil {
			return err
		}
		newTract, err := setupTract(cnf)
		if err != nil {
			notification.NotifyError(err)
			log.Fatal(err)
		}

		app.tract = newTract
		app.cnf = cnf

		return nil
	}
}

func setupTract(cfg *config.Configuration) (*tract.Tract, error) {
	db, err := database.NewDataSource(cfg)
	if err != nil {
		return &tract.Tract{}, fmt.Errorf("Error getting datasource: %v\n", err)
	}
	newTract, err := tract.NewTract(db)
	if err != nil {
		return &tract.Tract{}, fmt.Errorf("Error creating tract: %v\n", err)
	}
	return newTract, nil
}

func NewCLI() *Tract {
	var configFile string
	b := &tractInstance{}

	var rootCmd = &cobra.Command{
		Use:   "tract",
		Short: "Open source ledger",
		Run:   func(cmd *cobra.Command, args []string) {},
	}
	rootCmd.PersistentFlags().StringVar(&configFile, "config", "./tract.json", "Configuration file for wallet lite")
	rootCmd.PersistentPreRunE = preRun(b)

	rootCmd.AddCommand(serverCommands(b))
	rootCmd.AddCommand(workerCommands())
	rootCmd.AddCommand(migrateCommands(b))
	rootCmd.AddCommand(backupCommands(b))
	return &Tract{cmd: rootCmd}
}

func (w Tract) executeCLI() {
	if err := w.cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	defer recoverPanic()
	cli := NewCLI()
	cli.executeCLI()
}
