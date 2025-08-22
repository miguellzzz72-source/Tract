/*
Copyright 2024 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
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
		return &tract.Tract{}, fmt.Errorf("error getting datasource: %v", err)
	}
	newTract, err := tract.NewTract(db)
	if err != nil {
		return &tract.Tract{}, fmt.Errorf("error creating tract: %v", err)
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
	rootCmd.AddCommand(workerCommands(b))
	rootCmd.AddCommand(migrateCommands(b))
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
