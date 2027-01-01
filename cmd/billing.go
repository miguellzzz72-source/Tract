package main

// Wiring for the commercial layer. The service is only built when
// billing.enabled is true, so every existing deployment keeps its routes,
// quotas and startup behaviour unchanged until an operator opts in.

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/hibiken/asynq"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// billingServiceFromConfig returns the configured billing service, or nil when
// billing is disabled or there is no database.
func billingServiceFromConfig(cfg *config.Configuration, db *sql.DB) *billing.Service {
	if cfg == nil || !cfg.Billing.Enabled || db == nil {
		return nil
	}
	svcCfg := billingConfig(cfg.Billing, nil)
	svcCfg.Remind = billingReminder(cfg)
	return billing.NewService(billing.NewPostgresStore(db), svcCfg)
}

// newBillingService assembles billing from configuration. now is injectable
// for tests; nil means the wall clock.
func newBillingService(b config.BillingConfig, db *sql.DB, now func() time.Time) *billing.Service {
	return billing.NewService(billing.NewPostgresStore(db), billingConfig(b, now))
}

func billingConfig(b config.BillingConfig, now func() time.Time) billing.Config {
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

	if key := strings.TrimSpace(b.PixKey); key != "" {
		pix := billing.PixReceiver{Key: key, Name: b.PixName, City: b.PixCity}
		if err := pix.Check(); err != nil {
			logrus.WithError(err).Error("billing: plans are not sold by Pix; check TRACT_BILLING_PIX_KEY, _NAME and _CITY")
		} else {
			svcCfg.Pix = &pix
		}
	}

	return svcCfg
}

// billedOwner names the billing account of a reconciliation owner. They are the same
// except for the operator, which billing.default_owner may rename.
func billedOwner(svc *billing.Service, owner string) string {
	if owner == reconciliation.DefaultOwner {
		return svc.DefaultOwner()
	}
	return owner
}

// billingBlocksWorker reports whether an account has exhausted its quota, so a
// scheduled pull does not keep ingesting into a blocked account.
//
// When the quota cannot be read the operator's pull continues: missing it because the
// billing table hiccuped is worse than carrying a few lines. Anybody can open an
// account, so for the others the error is returned and the queue tries again.
func billingBlocksWorker(ctx context.Context, svc *billing.Service, owner string) (bool, error) {
	if svc == nil {
		return false, nil
	}
	ent, err := svc.Entitlement(ctx, billedOwner(svc, owner))
	if err != nil {
		if owner != reconciliation.DefaultOwner {
			return false, fmt.Errorf("resolve entitlement: %w", err)
		}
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

// billingMeterWorker records statement lines stored by a scheduled pull. They are
// stored, so they are charged even if the time of the task ran out meanwhile.
func billingMeterWorker(ctx context.Context, svc *billing.Service, owner string, lines int) {
	if svc == nil || lines <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if _, err := svc.RecordUsage(ctx, billedOwner(svc, owner), int64(lines)); err != nil {
		logrus.WithError(err).WithField("owner", owner).Warn("billing: worker could not record usage")
	}
}

// Renewals are checked every morning: the next charges are issued and sent, and the
// recurrences nobody pays end.
const (
	billingRenewalsTask     = "new:billing-renewals"
	billingRenewalsSchedule = "20 11 * * *"
)

func checksRenewals(cfg *config.Configuration) bool {
	return cfg.Billing.Enabled && strings.TrimSpace(cfg.Billing.PixKey) != ""
}

func (b *tractInstance) checkBillingRenewals(ctx context.Context, _ *asynq.Task) error {
	ds, err := database.GetDBConnection(b.cnf)
	if err != nil || ds == nil {
		return fmt.Errorf("billing renewals: no database: %w", err)
	}
	svc := billingServiceFromConfig(b.cnf, ds.Conn)
	if svc == nil {
		return nil
	}
	ended, err := svc.CheckRenewals(ctx)
	logrus.WithField("ended", ended).Info("billing: renewals checked")
	return err
}

// billingReminder sends a charge by email, or is nil when the deployment sends none. The
// Pix code is not in the message: a code by email is what a swindler would send.
func billingReminder(cfg *config.Configuration) func(context.Context, *billing.Recurrence, billing.Charge) error {
	mail, console, err := consoleMailFromConfig(cfg)
	if err != nil || mail == nil {
		return nil
	}
	return func(ctx context.Context, rec *billing.Recurrence, charge billing.Charge) error {
		plan, _ := billing.PlanByID(rec.PlanID)
		what := "do plano " + plan.Name
		if charge.Kind == billing.KindLines {
			what = fmt.Sprintf("das %d linhas acima do plano %s", charge.Lines, plan.Name)
		}
		return mail.Send(ctx, rec.Payer.Email, "Sua cobrança do Tract", fmt.Sprintf("Olá, %s!\n\n"+
			"A cobrança %s, de R$ %d,%02d, vence em %s. Para pagar por Pix, entre no Tract e abra Plano e uso:\n\n%s#/plano\n\n"+
			"Nunca mandamos código Pix por e-mail.\n",
			rec.Payer.Name, what, charge.AmountCents/100, charge.AmountCents%100, charge.Due.Format("02/01/2006"), console))
	}
}
