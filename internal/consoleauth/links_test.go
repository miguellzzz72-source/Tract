package consoleauth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const otherPassword = "outra senha bem longa"

func TestResetPassword(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, ana := bootstrapped(t, store)
		signedIn, err := svc.Login(t.Context(), ana.Email, goodPassword)
		require.NoError(t, err)
		link, err := svc.NewResetLink(t.Context(), " ANA@empresa.com ")
		require.NoError(t, err)
		assert.Equal(t, ana.ID, link.User.ID)

		_, err = svc.ResetPassword(t.Context(), link.Token, "curta")
		assert.ErrorIs(t, err, ErrPasswordLength)
		updated, err := svc.ResetPassword(t.Context(), link.Token, otherPassword)
		require.NoError(t, err, "a password that was refused must not spend the link")
		assert.NotNil(t, updated.VerifiedAt, "opening the link proves the address")

		_, err = svc.Resolve(t.Context(), signedIn.Token)
		assert.ErrorIs(t, err, ErrNoSession)
		_, err = svc.Login(t.Context(), ana.Email, goodPassword)
		assert.ErrorIs(t, err, ErrInvalidCredentials)
		_, err = svc.Login(t.Context(), ana.Email, otherPassword)
		assert.NoError(t, err)
		_, err = svc.ResetPassword(t.Context(), link.Token, goodPassword)
		assert.ErrorIs(t, err, ErrLinkInvalid, "a link works once")
	})
}

func TestLinksThatDoNotWork(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, clock, ana := bootstrapped(t, store)
		reset := func() string {
			link, err := svc.NewResetLink(t.Context(), ana.Email)
			require.NoError(t, err)
			return link.Token
		}
		refused := func(token, why string) {
			t.Helper()
			_, err := svc.ResetPassword(t.Context(), token, otherPassword)
			assert.ErrorIs(t, err, ErrLinkInvalid, why)
		}

		refused("", "no token")
		refused(newToken(), "made up")
		old := reset()
		reset()
		refused(old, "replaced by a newer one")
		late := reset()
		clock.advance(ResetLinkTTL)
		refused(late, "expired")

		verify, err := svc.NewVerifyLink(t.Context(), ana)
		require.NoError(t, err)
		refused(verify.Token, "a link that confirms an address does not change a password")
		assert.ErrorIs(t, svc.VerifyEmail(t.Context(), reset()), ErrLinkInvalid)

		pending := reset()
		require.NoError(t, svc.ChangePassword(t.Context(), ana, goodPassword, otherPassword))
		refused(pending, "the password was changed meanwhile")

		bia, err := svc.CreateUser(t.Context(), DefaultOwner, NewUser{Email: "bia@empresa.com", Role: RoleOwner, Password: goodPassword})
		require.NoError(t, err)
		link, err := svc.NewResetLink(t.Context(), bia.Email)
		require.NoError(t, err)
		gone := true
		_, err = svc.UpdateUser(t.Context(), DefaultOwner, bia.ID, UserChange{Disabled: &gone})
		require.NoError(t, err)
		refused(link.Token, "deactivated")
		_, err = svc.NewResetLink(t.Context(), bia.Email)
		assert.ErrorIs(t, err, ErrNoUser)
		_, err = svc.NewResetLink(t.Context(), "ninguem@empresa.com")
		assert.ErrorIs(t, err, ErrNoUser)
	})
}

func TestVerifyEmail(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, clock, ana := bootstrapped(t, store)
		link, err := svc.NewVerifyLink(t.Context(), ana)
		require.NoError(t, err)
		clock.advance(VerifyLinkTTL - time.Minute)
		session, err := svc.Login(t.Context(), ana.Email, goodPassword)
		require.NoError(t, err)
		require.NoError(t, svc.VerifyEmail(t.Context(), link.Token))
		assert.ErrorIs(t, svc.VerifyEmail(t.Context(), link.Token), ErrLinkInvalid)
		active, err := svc.Resolve(t.Context(), session.Token)
		require.NoError(t, err, "confirming an address signs nobody out")
		assert.NotNil(t, active.User.VerifiedAt)
	})
}

// An address that was never confirmed may have been typed by somebody else, who could have
// left an API key behind. Once it is confirmed, the keys are the person's own.
func TestResetRevokesKeysOnlyOfAnUnconfirmedAddress(t *testing.T) {
	store := NewMemoryStore()
	svc, _, ana := bootstrapped(t, store)
	reset := func(password string) []string {
		link, err := svc.NewResetLink(t.Context(), ana.Email)
		require.NoError(t, err)
		updated, err := svc.ResetPassword(t.Context(), link.Token, password)
		require.NoError(t, err)
		ana = updated.User
		return updated.RevokedKeys
	}
	require.NoError(t, svc.OwnKey(t.Context(), ana, "key_1"))
	assert.Equal(t, []string{"key_1"}, reset(otherPassword))
	require.NoError(t, svc.OwnKey(t.Context(), ana, "key_2"))
	assert.Empty(t, reset(goodPassword))
}
