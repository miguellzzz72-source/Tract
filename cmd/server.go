package main

import (
	"log"

	"github.com/sirupsen/logrus"

	"github.com/miguellzzz72-source/tract"

	"github.com/caddyserver/certmagic"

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

func serverCommands(b *tractInstance) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start",
		Short: "start tract server",
		Run: func(cmd *cobra.Command, args []string) {
			_, err := tract.SetupOTelSDK(cmd.Context())
			if err != nil {
				return
			}
			router := api.NewAPI(b.tract).Router()
			cfg, err := config.Fetch()
			if err != nil {
				log.Fatal(err)
			}
			if cfg.Server.SSL {
				err := serveTLS(cfg.Server)
				if err != nil {
					log.Fatalf("Error creating tls: %v\n", err)
				}
			}
			logrus.Infof("Tract sever running on localhost:%s ✅", cfg.Server.Port)
			err = router.Run(":" + cfg.Server.Port)
			if err != nil {
				log.Fatal(err)
			}
		},
	}

	return cmd
}
