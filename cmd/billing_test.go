package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBillingServiceFromConfigIsOptIn(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	assert.Nil(t, billingServiceFromConfig(&config.Configuration{}, db), "billing must stay off by default")
	assert.Nil(t, billingServiceFromConfig(&config.Configuration{Billing: config.BillingConfig{Enabled: true}}, nil))

	pub, priv, err := billing.GenerateKeyPair()
	require.NoError(t, err)
	cfg := &config.Configuration{Billing: config.BillingConfig{
		Enabled:                   true,
		DefaultOwner:              "acme",
		PaddleAPIKey:              "pdl_api",
		PaddleWebhookSecret:       "pdl_ntfset_x",
		PaddlePriceStarterMonthly: "pri_starter_month",
		LicensePrivateKey:         billing.EncodeKey(priv),
		LicensePublicKey:          billing.EncodeKey(pub),
	}}
	svc := billingServiceFromConfig(cfg, db)
	require.NotNil(t, svc)
	assert.Equal(t, "acme", svc.DefaultOwner())
	assert.Equal(t, []string{"paddle"}, svc.ProviderNames())
	assert.True(t, svc.HasSigningKey())
	assert.Equal(t, billing.EncodeKey(pub), svc.LicensePublicKeyHex())

	// A malformed key disables signing instead of crashing the API at startup.
	bad := billingServiceFromConfig(&config.Configuration{Billing: config.BillingConfig{Enabled: true, LicensePrivateKey: "zz"}}, db)
	require.NotNil(t, bad)
	assert.False(t, bad.HasSigningKey())
}

func TestLicenseCLIRoundTrip(t *testing.T) {
	run := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		cmd := licenseCommands()
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(args)
		require.NoError(t, cmd.Execute(), "args %v: %s", args, out.String())
		return out.String()
	}

	keys := strings.Split(strings.TrimSpace(run("keygen")), "\n")
	require.Len(t, keys, 2)
	pub := strings.TrimPrefix(keys[0], "public_key=")
	priv := strings.TrimPrefix(keys[1], "private_key=")
	assert.Len(t, pub, 64)
	assert.True(t, strings.HasSuffix(priv, pub), "64-byte private key ends with its public key")

	token := strings.TrimSpace(run("issue", "--private-key", priv, "--owner", "acme", "--plan", "starter", "--days", "30"))
	assert.True(t, strings.HasPrefix(token, "trlic1."))

	verified := run("verify", "--token", token, "--public-key", pub)
	var claims billing.LicenseClaims
	require.NoError(t, json.Unmarshal([]byte(verified), &claims))
	assert.Equal(t, "acme", claims.OwnerID)
	assert.Equal(t, billing.PlanStarter, claims.PlanID)
	assert.Equal(t, int64(5000), claims.IncludedLines)
	assert.Equal(t, int64(5), claims.OveragePerLineCents)
	assert.True(t, claims.ExpiresAt.Equal(claims.IssuedAt.AddDate(0, 0, 30)))

	// Wrong key fails, and the failure is an error rather than a valid claim.
	var badOut bytes.Buffer
	bad := licenseCommands()
	bad.SetOut(&badOut)
	bad.SetErr(&badOut)
	bad.SetArgs([]string{"verify", "--token", token, "--public-key", strings.Repeat("0", 64)})
	assert.Error(t, bad.Execute())

	// Fixed sample from the billing package verifies through the CLI as well.
	now := time.Now().UTC()
	fixed, err := billing.SignLicense(privKeyFromHex(t, priv), billing.LicenseClaims{
		LicenseID: "lic_test", OwnerID: "acme", PlanID: billing.PlanEnterprise,
		IssuedAt: now, ExpiresAt: now.Add(24 * time.Hour),
	})
	require.NoError(t, err)
	enterprise := run("verify", "--token", fixed, "--public-key", pub)
	assert.Contains(t, enterprise, `"plan": "enterprise"`)
}

func privKeyFromHex(t *testing.T, value string) []byte {
	t.Helper()
	key, err := billing.ParsePrivateKey(value)
	require.NoError(t, err)
	return key
}
