package main

// Wiring for the commercial layer. The service is only built when
// billing.enabled is true, so every existing deployment keeps its routes,
// quotas and startup behaviour unchanged until an operator opts in.

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// billingServiceFromConfig returns the configured billing service, or nil when
// billing is disabled or there is no database.
func billingServiceFromConfig(cfg *config.Configuration, db *sql.DB) *billing.Service {
	if cfg == nil || !cfg.Billing.Enabled || db == nil {
		return nil
	}
	return newBillingService(cfg.Billing, db, nil)
}

// newBillingService assembles billing from configuration. now is injectable
// for tests; nil means the wall clock.
func newBillingService(b config.BillingConfig, db *sql.DB, now func() time.Time) *billing.Service {
	svcCfg := billing.Config{
		DefaultOwner:  b.DefaultOwner,
		TrialDays:     billing.TrialDays,
		SignupEnabled: b.SignupEnabled,
		Now:           now,
	}

	if key := strings.TrimSpace(b.LicensePrivateKey); key != "" {
		priv, err := billing.ParsePrivateKey(key)
		if err != nil {
			logrus.WithError(err).Error("billing: license private key is invalid; license signing stays disabled")
		} else {
			svcCfg.SigningKey = priv
			if pub, ok := priv.Public().(ed25519.PublicKey); ok {
				svcCfg.VerifyKey = pub
			}
		}
	}
	if key := strings.TrimSpace(b.LicensePublicKey); key != "" {
		pub, err := billing.ParsePublicKey(key)
		if err != nil {
			logrus.WithError(err).Warn("billing: license public key is invalid; keeping the one derived from the private key")
		} else {
			svcCfg.VerifyKey = pub
		}
	}

	// Paddle is registered when either half is configured: an API key lets
	// checkout work, a webhook secret lets activations arrive. Missing one is a
	// configuration mistake that the endpoint reports honestly.
	if strings.TrimSpace(b.PaddleAPIKey) != "" || strings.TrimSpace(b.PaddleWebhookSecret) != "" {
		prices := map[string]string{}
		for key, priceID := range map[string]string{
			billing.PlanStarter + ":" + billing.IntervalMonthly: b.PaddlePriceStarterMonthly,
			billing.PlanStarter + ":" + billing.IntervalYearly:  b.PaddlePriceStarterYearly,
			billing.PlanPro + ":" + billing.IntervalMonthly:     b.PaddlePriceProMonthly,
			billing.PlanPro + ":" + billing.IntervalYearly:      b.PaddlePriceProYearly,
		} {
			if id := strings.TrimSpace(priceID); id != "" {
				prices[key] = id
			}
		}
		svcCfg.Providers = map[string]billing.Provider{
			"paddle": &billing.PaddleClient{
				APIKey:        strings.TrimSpace(b.PaddleAPIKey),
				WebhookSecret: strings.TrimSpace(b.PaddleWebhookSecret),
				BaseURL:       strings.TrimSpace(b.PaddleBaseURL),
				Prices:        prices,
			},
		}
	}

	return billing.NewService(billing.NewPostgresStore(db), svcCfg)
}

// billingBlocksWorker reports whether an account has exhausted its quota, so a
// scheduled pull does not keep ingesting into a blocked account.
func billingBlocksWorker(ctx context.Context, svc *billing.Service, owner string) (bool, error) {
	if svc == nil || owner != reconciliation.DefaultOwner {
		return false, nil
	}
	ent, err := svc.Entitlement(ctx, svc.DefaultOwner())
	if err != nil {
		logrus.WithError(err).Warn("billing: worker could not resolve entitlement; continuing")
		return false, nil
	}
	if ent.Blocked {
		logrus.WithFields(logrus.Fields{
			"owner": ent.OwnerID, "plan": ent.PlanID, "used": ent.UsedLines, "included": ent.IncludedLines,
		}).Warn("billing: scheduled pull skipped because the account is over quota")
		return true, nil
	}
	return false, nil
}

// billingMeterWorker records statement lines stored by a scheduled pull.
func billingMeterWorker(ctx context.Context, svc *billing.Service, owner string, lines int) {
	if svc == nil || lines <= 0 || owner != reconciliation.DefaultOwner {
		return
	}
	if _, err := svc.RecordUsage(ctx, svc.DefaultOwner(), int64(lines)); err != nil {
		logrus.WithError(err).Warn("billing: worker could not record usage")
	}
}
