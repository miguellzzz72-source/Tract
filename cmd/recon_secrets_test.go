package main

import (
	"context"
	"testing"

	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sealedByServer returns a credential as the server stores it under a key, and leaves
// this process with no key, like one that has just started.
func sealedByServer(t *testing.T, key string) string {
	t.Helper()
	_, err := reconciliation.ConfigureSecrets(key)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = reconciliation.ConfigureSecrets("") })
	sealed, err := reconciliation.SealForStorage("tok_provider")
	require.NoError(t, err)
	require.True(t, reconciliation.IsSealed(sealed))
	_, err = reconciliation.ConfigureSecrets("")
	require.NoError(t, err)
	return sealed
}

// The workers read the credentials the server sealed. Without the same key every
// scheduled pull fails.
func TestWorkersOpenWhatTheServerSealed(t *testing.T) {
	const key = "a-key-of-exactly-thirty-two-byte"
	for name, set := range map[string]func(*config.Configuration){
		"dedicated key":       func(c *config.Configuration) { c.ReconSecretKey = key },
		"tokenization secret": func(c *config.Configuration) { c.TokenizationSecret = key },
	} {
		t.Run(name, func(t *testing.T) {
			sealed := sealedByServer(t, key)
			b := newCmdTestInstance(t)
			set(b.cnf)
			ctx, stop := context.WithCancel(t.Context())
			stop() // started and stopped is enough
			require.NoError(t, runWorkers(ctx, b, b.cnf))
			plain, err := reconciliation.OpenFromStorage(sealed)
			require.NoError(t, err)
			assert.Equal(t, "tok_provider", plain)
		})
	}
}

// Other people's provider credentials must not be stored in plaintext.
func TestSignupRequiresASealingKey(t *testing.T) {
	signup := config.BillingConfig{SignupEnabled: true}
	require.ErrorContains(t, checkSignupHasSealingKey(&config.Configuration{Billing: signup, ReconSecretKey: "  "}), "billing.signup_enabled")
	assert.NoError(t, checkSignupHasSealingKey(&config.Configuration{Billing: signup, ReconSecretKey: "k"}))
	assert.NoError(t, checkSignupHasSealingKey(&config.Configuration{Billing: signup, TokenizationSecret: "k"}))
	assert.NoError(t, checkSignupHasSealingKey(&config.Configuration{}), "a deployment without signup still starts without a key")

	conf := &config.Configuration{Billing: signup}
	err := runWorkers(t.Context(), &tractInstance{cnf: conf}, conf)
	assert.ErrorContains(t, err, "TRACT_RECON_SECRET_KEY", "the workers have to refuse before they connect to anything")
}
