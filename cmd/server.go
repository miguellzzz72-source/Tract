package main

import (
	"log"

	"github.com/miguellzzz72-source/tract/internal/notification"

	"github.com/caddyserver/certmagic"

	"github.com/miguellzzz72-source/tract"

	"github.com/miguellzzz72-source/tract/database"

	"github.com/miguellzzz72-source/tract/api"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/spf13/cobra"
)

func serveTLS(conf config.ServerConfig) error {
	// read and agree to your CA's legal documents
	certmagic.DefaultACME.Agreed = true
	// provide an email address
	certmagic.DefaultACME.Email = conf.Email

	_, err := certmagic.Listen([]string{conf.Domain})
	if err != nil {
		return err
	}

	return nil

}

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
				notification.NotifyError(err)
				log.Fatalf("Error getting datasource: %v\n", err)
			}
			newTract, err := tract.NewTract(db)
			if err != nil {
				notification.NotifyError(err)
				log.Fatalf("Error creating tract: %v\n", err)
			}
			router := api.NewAPI(newTract).Router()
			if cfg.Server.SSL {
				err := serveTLS(cfg.Server)
				if err != nil {
					log.Fatalf("Error creating tls: %v\n", err)
				}
			}
			err = router.Run(":" + cfg.Server.Port)
			if err != nil {
				log.Fatal(err)
			}
		},
	}

	return cmd
}
