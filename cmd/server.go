package main

import (
	"log"

	"github.com/miguellzzz72-source/tract/api"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/ledger"
	"github.com/spf13/cobra"
)

func serverCommands() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start",
		Short: "start tract server",
		Run: func(cmd *cobra.Command, args []string) {
			cfg, err := config.Fetch()
			if err != nil {
				log.Fatalf("Error getting config: %v\n", err)
			}

			api := api.NewAPI(ledger.NewLedger()).Router()

			err = api.Run(":" + cfg.Port)

			if err != nil {
				panic(err)
			}
		},
	}

	return cmd
}
