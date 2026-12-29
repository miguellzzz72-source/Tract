package main

// The key that seals provider credentials at rest. The server writes them and the
// workers read them, so both take the key from here.

import (
	"errors"
	"strings"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// reconSealingKey picks the key, or "" when the deployment has none.
//
// Falling back to the tokenization secret keeps existing deployments working. It is a
// weaker arrangement: rotating that key invalidates stored credentials too.
func reconSealingKey(cfg *config.Configuration) (key string, fallback bool) {
	if strings.TrimSpace(cfg.ReconSecretKey) != "" {
		return cfg.ReconSecretKey, false
	}
	if strings.TrimSpace(cfg.TokenizationSecret) != "" {
		return cfg.TokenizationSecret, true
	}
	return "", false
}

// configureReconSecrets installs the key. Call it before a reconciliation store is
// used.
//
// Without a key, provider tokens are stored in plaintext and the process says so:
// refusing to start would break every deployment that upgrades without reading the
// changelog. A deployment with signup is refused earlier, by checkSignupHasSealingKey.
func configureReconSecrets(cfg *config.Configuration) {
	key, fallback := reconSealingKey(cfg)
	if fallback {
		logrus.Info("reconciliation: sealing provider credentials with TRACT_TOKENIZATION_SECRET; " +
			"set TRACT_RECON_SECRET_KEY to use a dedicated key")
	}
	if warning, err := reconciliation.ConfigureSecrets(key); err != nil {
		logrus.WithError(err).Warn("reconciliation: credential sealing unavailable")
	} else if warning != "" {
		logrus.Warn("reconciliation: " + warning)
	}
}

// checkSignupHasSealingKey refuses to run a public signup that would keep other
// people's provider credentials in plaintext.
func checkSignupHasSealingKey(cfg *config.Configuration) error {
	if key, _ := reconSealingKey(cfg); cfg.Billing.SignupEnabled && key == "" {
		return errors.New("billing.signup_enabled requires a sealing key: " +
			"without one the provider credentials of every account are stored in plaintext; " +
			"set TRACT_RECON_SECRET_KEY, the same value for the server and the workers")
	}
	return nil
}
