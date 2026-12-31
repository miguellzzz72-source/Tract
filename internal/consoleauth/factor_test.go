package consoleauth

import (
	"encoding/base32"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The vectors of RFC 6238, appendix B, cut to the six digits the apps show.
func TestTOTPMatchesTheStandard(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for at, code := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		step, ok, err := matchTOTP(secret, code, time.Unix(at, 0))
		require.NoError(t, err)
		assert.True(t, ok, code)
		assert.Equal(t, at/30, step)
		for _, off := range []int64{-90, 90} {
			_, ok, _ = matchTOTP(secret, code, time.Unix(at+off, 0))
			assert.False(t, ok, "%s at %d", code, off)
		}
	}
}

func (c *clock) code(t *testing.T, secret string) string {
	t.Helper()
	key, err := base32Plain.DecodeString(secret)
	require.NoError(t, err)
	return totpCode(key, c.Now().Unix()/30)
}

// withFactor turns the factor on for a user and returns their secret and recovery codes.
func withFactor(t *testing.T, svc *Service, c *clock, user *User) (string, []string) {
	t.Helper()
	session, err := svc.Login(t.Context(), user.Email, goodPassword)
	require.NoError(t, err)
	factor, err := svc.BeginSecondFactor(t.Context(), user, goodPassword)
	require.NoError(t, err)
	codes, err := svc.EnableSecondFactor(t.Context(), user, session.Token, c.code(t, factor.Secret))
	require.NoError(t, err)
	return factor.Secret, codes
}

func TestSecondFactor(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, clock, ana := bootstrapped(t, store)
		elsewhere, err := svc.Login(t.Context(), ana.Email, goodPassword)
		require.NoError(t, err)
		here, err := svc.Login(t.Context(), ana.Email, goodPassword)
		require.NoError(t, err)

		_, err = svc.BeginSecondFactor(t.Context(), ana, "errada errada")
		assert.ErrorIs(t, err, ErrWrongPassword)
		_, err = svc.EnableSecondFactor(t.Context(), ana, here.Token, "123456")
		assert.ErrorIs(t, err, ErrCodeInvalid, "nothing was begun")
		factor, err := svc.BeginSecondFactor(t.Context(), ana, goodPassword)
		require.NoError(t, err)
		u, err := url.Parse(factor.URL)
		require.NoError(t, err)
		assert.Equal(t, "/Tract:ana@empresa.com", u.Path)
		assert.Equal(t, factor.Secret, u.Query().Get("secret"))

		// Beginning changes nothing by itself.
		_, err = svc.Login(t.Context(), ana.Email, goodPassword)
		require.NoError(t, err)
		_, err = svc.EnableSecondFactor(t.Context(), ana, here.Token, "000000")
		assert.ErrorIs(t, err, ErrCodeInvalid)
		used := clock.code(t, factor.Secret)
		codes, err := svc.EnableSecondFactor(t.Context(), ana, here.Token, used[:3]+" "+used[3:])
		require.NoError(t, err)
		require.Len(t, codes, recoveryCodes)
		assert.Regexp(t, regexp.MustCompile(`^([a-z2-7]{4}-){3}[a-z2-7]{4}$`), codes[0])
		_, err = svc.Resolve(t.Context(), here.Token)
		assert.NoError(t, err)
		_, err = svc.Resolve(t.Context(), elsewhere.Token)
		assert.ErrorIs(t, err, ErrNoSession, "it was opened with the password alone")
		_, err = svc.BeginSecondFactor(t.Context(), ana, goodPassword)
		assert.ErrorIs(t, err, ErrFactorOn)

		login := func(password, code string) error {
			_, err := svc.LoginWithCode(t.Context(), ana.Email, password, code)
			return err
		}
		assert.ErrorIs(t, login(goodPassword, ""), ErrCodeRequired)
		assert.ErrorIs(t, login("errada errada", ""), ErrInvalidCredentials, "without the password nobody learns about the factor")
		assert.ErrorIs(t, login("errada errada", used), ErrInvalidCredentials)
		assert.ErrorIs(t, login(goodPassword, used), ErrCodeInvalid, "a code works once, even the one that turned it on")
		clock.advance(30 * time.Second)
		next := clock.code(t, factor.Secret)
		assert.NoError(t, login(goodPassword, next))
		assert.ErrorIs(t, login(goodPassword, next), ErrCodeInvalid)

		assert.NoError(t, login(goodPassword, strings.ToUpper(codes[3])))
		assert.ErrorIs(t, login(goodPassword, codes[3]), ErrCodeInvalid, "a recovery code works once")

		clock.advance(30 * time.Second)
		assert.ErrorIs(t, svc.DisableSecondFactor(t.Context(), ana, goodPassword, "000000"), ErrCodeInvalid)
		assert.ErrorIs(t, svc.DisableSecondFactor(t.Context(), ana, "errada errada", clock.code(t, factor.Secret)), ErrWrongPassword)
		require.NoError(t, svc.DisableSecondFactor(t.Context(), ana, goodPassword, clock.code(t, factor.Secret)))
		assert.NoError(t, login(goodPassword, ""))

		// Turned on again, it starts over: the old codes are gone.
		clock.advance(30 * time.Second)
		withFactor(t, svc, clock, ana)
		assert.ErrorIs(t, login(goodPassword, codes[4]), ErrCodeInvalid)
	})
}

func TestResetSecondFactorStaysInTheAccount(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, clock, _ := bootstrapped(t, store)
		bia, err := svc.CreateUser(t.Context(), "acct_1", NewUser{Email: "bia@loja.com", Role: RoleFinance, Password: goodPassword})
		require.NoError(t, err)
		withFactor(t, svc, clock, bia)
		assert.ErrorIs(t, svc.ResetSecondFactor(t.Context(), DefaultOwner, bia.ID), ErrNoUser)
		_, err = svc.Login(t.Context(), bia.Email, goodPassword)
		assert.ErrorIs(t, err, ErrCodeRequired)
		require.NoError(t, svc.ResetSecondFactor(t.Context(), "acct_1", bia.ID))
		_, err = svc.Login(t.Context(), bia.Email, goodPassword)
		assert.NoError(t, err)
	})
}

// Whoever takes over a mailbox still does not have the phone.
func TestPasswordResetKeepsTheSecondFactor(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, clock, ana := bootstrapped(t, store)
		withFactor(t, svc, clock, ana)
		link, err := svc.NewResetLink(t.Context(), ana.Email)
		require.NoError(t, err)
		_, err = svc.ResetPassword(t.Context(), link.Token, otherPassword)
		require.NoError(t, err)
		_, err = svc.Login(t.Context(), ana.Email, otherPassword)
		assert.ErrorIs(t, err, ErrCodeRequired)
	})
}

func TestTheSecretIsStoredSealed(t *testing.T) {
	store := NewMemoryStore()
	c := &clock{now: time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)}
	svc, err := NewService(store, Config{Now: c.Now, HashCost: 4,
		Seal: func(s string) (string, error) { return "sealed:" + s, nil },
		Open: func(s string) (string, error) { return strings.TrimPrefix(s, "sealed:"), nil }})
	require.NoError(t, err)
	ana, err := svc.Bootstrap(t.Context(), NewUser{Email: "ana@empresa.com", Password: goodPassword})
	require.NoError(t, err)
	secret, _ := withFactor(t, svc, c, ana)
	stored, err := store.UserByEmail(t.Context(), ana.Email)
	require.NoError(t, err)
	assert.Equal(t, "sealed:"+secret, stored.factorSecret)
}
