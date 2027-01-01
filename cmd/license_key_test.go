package main

import (
	"context"
	"testing"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type keptKey struct{ value string }

func (k *keptKey) LicenseKey(_ context.Context, fresh string) (string, error) {
	if k.value == "" {
		k.value = fresh
	}
	return k.value, nil
}

// The key is made once: a licence signed today has to be good after the server starts again.
func TestTheServerKeepsItsOwnLicenseKey(t *testing.T) {
	ctx, kept := context.Background(), &keptKey{}
	const secret = "a-secret-of-the-server-0123456789"
	start := func(sealing string) (*billing.Service, error) {
		svc := billing.NewService(billing.NewMemoryStore(), billing.Config{})
		return svc, ownLicenseKey(ctx, svc, kept, sealing)
	}
	first, err := start(secret)
	require.NoError(t, err)
	require.True(t, first.HasSigningKey())
	assert.NotContains(t, kept.value, first.LicensePublicKeyHex(), "the key is sealed")

	again, err := start(secret)
	require.NoError(t, err)
	assert.Equal(t, first.LicensePublicKeyHex(), again.LicensePublicKeyHex())
	_, _, err = first.StartTrial(ctx, "acct_a")
	require.NoError(t, err)
	token, _, err := first.IssueLicense(ctx, "acct_a")
	require.NoError(t, err)
	claims, err := again.VerifyLicense(token)
	require.NoError(t, err)
	assert.Equal(t, "acct_a", claims.OwnerID)

	before := kept.value
	other, err := start("another-secret-0123456789-abcdefgh")
	require.Error(t, err)
	assert.False(t, other.HasSigningKey())
	assert.Equal(t, before, kept.value, "the key of the licences already issued is not replaced")
}
