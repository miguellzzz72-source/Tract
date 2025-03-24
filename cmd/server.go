package main

import (
	"log"

	"github.com/miguellzzz72-source/tract"

	"github.com/miguellzzz72-source/tract/database"

	"github.com/miguellzzz72-source/tract/api"
	"github.com/miguellzzz72-source/tract/config"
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
			db, err := database.NewDataSource(cfg)
			if err != nil {
				log.Fatalf("Error getting datasource: %v\n", err)
			}
			newTract, err := tract.NewTract(db)
			if err != nil {
				log.Fatalf("Error creating tract: %v\n", err)
			}
			router := api.NewAPI(newTract).Router()
			err = router.Run(":" + cfg.Port)
			if err != nil {
				log.Fatal(err)
			}
		},
	}

	return cmd
}
