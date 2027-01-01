package main

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// giveLicenseKey lets a server that was given no key sign licences with one of its own, which
// it makes once and keeps in the database, sealed with the key that seals the providers'
// credentials. Without that key it signs nothing: a signing key must not be kept in the clear.
func giveLicenseKey(ctx context.Context, svc *billing.Service, db *sql.DB, cfg *config.Configuration) {
	sealing, _ := reconSealingKey(cfg)
	if svc.HasSigningKey() || sealing == "" {
		return
	}
	if err := ownLicenseKey(ctx, svc, billing.NewPostgresStore(db), sealing); err != nil {
		logrus.WithError(err).Error("billing: this server cannot issue licences")
	}
}

type licenseKeyStore interface {
	LicenseKey(ctx context.Context, fresh string) (string, error)
}

func ownLicenseKey(ctx context.Context, svc *billing.Service, store licenseKeyStore, sealing string) error {
	sealer, err := reconciliation.NewSealer(sealing)
	if err != nil {
		return err
	}
	_, private, err := billing.GenerateKeyPair()
	if err != nil {
		return err
	}
	fresh, err := sealer.Seal(billing.EncodeKey(private))
	if err != nil {
		return err
	}
	kept, err := store.LicenseKey(ctx, fresh)
	if err != nil {
		return err
	}
	// A key sealed with another secret stays as it is: licences already out there need it.
	opened, err := sealer.Open(kept)
	if err != nil {
		return fmt.Errorf("the stored key was sealed with another TRACT_RECON_SECRET_KEY: %w", err)
	}
	if private, err = billing.ParsePrivateKey(opened); err != nil {
		return err
	}
	svc.SignWith(private)
	return nil
}
