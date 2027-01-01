package consoleauth

import (
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

const goodPassword = "uma senha bem longa"

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// eachStore runs the same test on both stores. The PostgreSQL half needs a migrated
// test database and empties its console users; CI fails when it is skipped.
func eachStore(t *testing.T, test func(t *testing.T, store Store)) {
	t.Run("memory", func(t *testing.T) { test(t, NewMemoryStore()) })
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
		}
		db, err := sql.Open("postgres", dsn)
		require.NoError(t, err)
		clean := func() {
			_, err := db.Exec(`DELETE FROM tract.console_sso; DELETE FROM tract.console_users`)
			require.NoError(t, err)
		}
		clean()
		t.Cleanup(func() { clean(); _ = db.Close() })
		test(t, NewPostgresStore(db))
	})
}

func newTestService(t *testing.T, store Store) (*Service, *clock) {
	t.Helper()
	c := &clock{now: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)}
	svc, err := NewService(store, Config{Now: c.Now, HashCost: bcrypt.MinCost})
	require.NoError(t, err)
	return svc, c
}

func bootstrapped(t *testing.T, store Store) (*Service, *clock, *User) {
	t.Helper()
	svc, c := newTestService(t, store)
	u, err := svc.Bootstrap(t.Context(), NewUser{Email: "Ana@Empresa.com", Name: "Ana", Password: goodPassword})
	require.NoError(t, err)
	return svc, c, u
}

func TestBootstrap(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _ := newTestService(t, store)
		ctx := t.Context()
		pending, err := svc.SetupRequired(ctx)
		require.NoError(t, err)
		assert.True(t, pending)

		// Several people racing for the first account: exactly one gets it.
		var wg sync.WaitGroup
		errs := make([]error, 8)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = svc.Bootstrap(ctx, NewUser{
					Email: string(rune('a'+i)) + "@empresa.com", Name: "x", Role: RoleViewer, Password: goodPassword})
			}()
		}
		wg.Wait()
		created := 0
		for _, err := range errs {
			if err == nil {
				created++
			} else {
				assert.ErrorIs(t, err, ErrAlreadySetUp)
			}
		}
		assert.Equal(t, 1, created)

		users, err := svc.Users(ctx, DefaultOwner)
		require.NoError(t, err)
		require.Len(t, users, 1)
		assert.Equal(t, RoleOwner, users[0].Role, "the first user is always the owner")
		assert.Equal(t, DefaultOwner, users[0].OwnerID)

		pending, err = svc.SetupRequired(ctx)
		require.NoError(t, err)
		assert.False(t, pending)
	})
}

func TestLogin(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, _ := bootstrapped(t, store)
		ctx := t.Context()

		login, err := svc.Login(ctx, " ANA@empresa.com ", goodPassword)
		require.NoError(t, err, "the email ignores case and spaces")
		assert.Equal(t, "ana@empresa.com", login.User.Email)
		assert.NotEmpty(t, login.CSRFToken)
		assert.NotEqual(t, login.Token, login.CSRFToken)

		// What is stored cannot be used as a cookie.
		stored := hashToken(login.Token)
		assert.NotEqual(t, login.Token, stored)
		_, err = svc.Resolve(ctx, stored)
		assert.ErrorIs(t, err, ErrNoSession)

		got, err := svc.Resolve(ctx, login.Token)
		require.NoError(t, err)
		assert.Equal(t, login.User.ID, got.User.ID)
		assert.Equal(t, login.CSRFToken, got.CSRFToken)

		for _, attempt := range [][2]string{
			{"ana@empresa.com", "senha errada de teste"},
			{"ninguem@empresa.com", goodPassword},
			{"", ""},
			{"ana@empresa.com", ""},
			{"ana@empresa.com", goodPassword + strings.Repeat("x", 80)},
		} {
			_, err := svc.Login(ctx, attempt[0], attempt[1])
			assert.Equal(t, ErrInvalidCredentials, err, "every failure is the same failure")
		}
	})
}

// bcrypt reads 72 bytes and drops the rest.
func TestPasswordPastBcryptLimitDoesNotMatch(t *testing.T) {
	svc, _ := newTestService(t, NewMemoryStore())
	exact := strings.Repeat("a", 72)
	_, err := svc.Bootstrap(t.Context(), NewUser{Email: "ana@empresa.com", Password: exact})
	require.NoError(t, err)
	_, err = svc.Login(t.Context(), "ana@empresa.com", exact+"b")
	assert.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestSessionLifetime(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, c, _ := bootstrapped(t, store)
		ctx := t.Context()

		idle, err := svc.Login(ctx, "ana@empresa.com", goodPassword)
		require.NoError(t, err)
		used, err := svc.Login(ctx, "ana@empresa.com", goodPassword)
		require.NoError(t, err)
		start := c.Now()

		c.advance(SessionIdle - time.Hour)
		got, err := svc.Resolve(ctx, used.Token)
		require.NoError(t, err)
		assert.True(t, got.Renewed)
		assert.True(t, c.Now().Add(SessionIdle).Equal(got.ExpiresAt))
		again, err := svc.Resolve(ctx, used.Token)
		require.NoError(t, err)
		assert.False(t, again.Renewed, "a renewal is not repeated on every request")

		c.advance(time.Hour)
		_, err = svc.Resolve(ctx, idle.Token)
		assert.ErrorIs(t, err, ErrNoSession, "12 hours without use end the session")

		for c.Now().Before(start.Add(SessionMax)) {
			got, err = svc.Resolve(ctx, used.Token)
			require.NoError(t, err)
			assert.False(t, got.ExpiresAt.After(start.Add(SessionMax)))
			c.advance(SessionIdle / 2)
		}
		_, err = svc.Resolve(ctx, used.Token)
		assert.ErrorIs(t, err, ErrNoSession, "7 days end it however much it is used")
	})
}

func TestWhatEndsSessions(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, ana := bootstrapped(t, store)
		ctx := t.Context()
		bia, err := svc.CreateUser(ctx, DefaultOwner, NewUser{
			Email: "bia@empresa.com", Name: "Bia", Role: RoleFinance, Password: goodPassword})
		require.NoError(t, err)

		login := func(email, password string) string {
			t.Helper()
			l, err := svc.Login(ctx, email, password)
			require.NoError(t, err)
			return l.Token
		}
		ended := func(token, why string) {
			t.Helper()
			_, err := svc.Resolve(ctx, token)
			assert.ErrorIs(t, err, ErrNoSession, why)
		}

		one, two := login(bia.Email, goodPassword), login(bia.Email, goodPassword)
		other := login(ana.Email, goodPassword)
		require.NoError(t, svc.Logout(ctx, one))
		ended(one, "logout")
		_, err = svc.Resolve(ctx, two)
		assert.NoError(t, err, "logout ends one session, not all of them")

		const next = "outra senha bem longa"
		assert.ErrorIs(t, svc.ChangePassword(ctx, bia, "senha errada de teste", next), ErrWrongPassword)
		_, err = svc.Resolve(ctx, two)
		assert.NoError(t, err)
		require.NoError(t, svc.ChangePassword(ctx, bia, goodPassword, next))
		ended(two, "password change")
		_, err = svc.Login(ctx, bia.Email, goodPassword)
		assert.ErrorIs(t, err, ErrInvalidCredentials)

		three, disabled, enabled := login(bia.Email, next), true, false
		_, err = svc.UpdateUser(ctx, DefaultOwner, bia.ID, UserChange{Disabled: &disabled})
		require.NoError(t, err)
		ended(three, "deactivation")
		_, err = svc.Login(ctx, bia.Email, next)
		assert.Equal(t, ErrInvalidCredentials, err, "a deactivated user is told nothing more")
		_, err = svc.UpdateUser(ctx, DefaultOwner, bia.ID, UserChange{Disabled: &enabled})
		require.NoError(t, err)
		ended(three, "a session does not come back with the user")

		four, reset := login(bia.Email, next), "senha escolhida pelo dono"
		_, err = svc.UpdateUser(ctx, DefaultOwner, bia.ID, UserChange{Password: &reset})
		require.NoError(t, err)
		ended(four, "password reset")

		// The role is read on every request, so a demotion needs no new login.
		five, viewer := login(bia.Email, reset), RoleViewer
		_, err = svc.UpdateUser(ctx, DefaultOwner, bia.ID, UserChange{Role: &viewer})
		require.NoError(t, err)
		got, err := svc.Resolve(ctx, five)
		require.NoError(t, err)
		assert.Equal(t, RoleViewer, got.User.Role)

		_, err = svc.Resolve(ctx, other)
		assert.NoError(t, err, "nobody else was signed out")
	})
}

// A login that checked the old password must not open a session after the change ended
// them all.
func TestPasswordChangeBeatsALoginInFlight(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, c, ana := bootstrapped(t, store)
		stale, err := store.UserByEmail(t.Context(), ana.Email)
		require.NoError(t, err)
		require.NoError(t, svc.ChangePassword(t.Context(), ana, goodPassword, "outra senha bem longa"))
		err = store.CreateSession(t.Context(), &Session{TokenHash: "h", UserID: stale.ID, CSRFToken: "c",
			CreatedAt: c.Now(), ExpiresAt: c.Now().Add(time.Hour)}, stale.PasswordHash)
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})
}

func TestLastOwnerStays(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, ana := bootstrapped(t, store)
		ctx := t.Context()
		disabled, finance := true, RoleFinance
		_, err := svc.UpdateUser(ctx, DefaultOwner, ana.ID, UserChange{Disabled: &disabled})
		assert.ErrorIs(t, err, ErrLastOwner)
		_, err = svc.UpdateUser(ctx, DefaultOwner, ana.ID, UserChange{Role: &finance})
		assert.ErrorIs(t, err, ErrLastOwner)

		bia, err := svc.CreateUser(ctx, DefaultOwner, NewUser{Email: "bia@empresa.com", Role: RoleOwner, Password: goodPassword})
		require.NoError(t, err)

		// Two owners leaving at the same moment: one of them stays.
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, id := range []string{ana.ID, bia.ID} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = svc.UpdateUser(ctx, DefaultOwner, id, UserChange{Disabled: &disabled})
			}()
		}
		wg.Wait()
		if errs[0] == nil {
			errs[0], errs[1] = errs[1], errs[0]
		}
		assert.NoError(t, errs[1])
		assert.ErrorIs(t, errs[0], ErrLastOwner)
	})
}

func TestUsersBelongToAnAccount(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, ana := bootstrapped(t, store)
		ctx := t.Context()
		other, err := svc.CreateUser(ctx, "acct_other", NewUser{Email: "c@outra.com", Role: RoleOwner, Password: goodPassword})
		require.NoError(t, err)

		users, err := svc.Users(ctx, DefaultOwner)
		require.NoError(t, err)
		require.Len(t, users, 1)
		assert.Equal(t, ana.ID, users[0].ID)

		name := "x"
		_, err = svc.UpdateUser(ctx, DefaultOwner, other.ID, UserChange{Name: &name})
		assert.ErrorIs(t, err, ErrNoUser)
		_, err = svc.UpdateUser(ctx, "acct_other", ana.ID, UserChange{Name: &name})
		assert.ErrorIs(t, err, ErrNoUser)

		// An owner of one account is not another account's spare owner.
		disabled := true
		_, err = svc.UpdateUser(ctx, DefaultOwner, ana.ID, UserChange{Disabled: &disabled})
		assert.ErrorIs(t, err, ErrLastOwner)
	})
}

// A signup that stops halfway frees the email, and touches nobody of another account.
func TestUndoCreateFreesTheEmail(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, ana := bootstrapped(t, store)
		req := NewUser{Email: "bia@loja.com", Role: RoleOwner, Password: goodPassword}
		bia, err := svc.CreateUser(t.Context(), "acct_1", req)
		require.NoError(t, err)

		require.NoError(t, svc.UndoCreate(t.Context(), &User{ID: ana.ID, OwnerID: "acct_1"}))
		_, err = svc.Login(t.Context(), ana.Email, goodPassword)
		assert.NoError(t, err, "a user of another account was removed")

		require.NoError(t, svc.UndoCreate(t.Context(), bia))
		_, err = svc.Login(t.Context(), bia.Email, goodPassword)
		assert.ErrorIs(t, err, ErrInvalidCredentials)
		_, err = svc.CreateUser(t.Context(), "acct_2", req)
		assert.NoError(t, err)
	})
}

func TestUserValidation(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, _ := bootstrapped(t, store)
		ctx := t.Context()
		valid := NewUser{Email: "bia@empresa.com", Name: "Bia", Role: RoleViewer, Password: goodPassword}
		for name, tc := range map[string]struct {
			change func(*NewUser)
			want   error
		}{
			"taken email":   {func(u *NewUser) { u.Email = "ANA@empresa.com" }, ErrEmailTaken},
			"no email":      {func(u *NewUser) { u.Email = "bia" }, ErrInvalidUser},
			"unknown role":  {func(u *NewUser) { u.Role = "admin" }, ErrInvalidUser},
			"no role":       {func(u *NewUser) { u.Role = "" }, ErrInvalidUser},
			"long name":     {func(u *NewUser) { u.Name = strings.Repeat("x", 121) }, ErrInvalidUser},
			"control chars": {func(u *NewUser) { u.Name = "Bia\nAprovado" }, ErrInvalidUser},
			"11 characters": {func(u *NewUser) { u.Password = strings.Repeat("x", 11) }, ErrPasswordLength},
			"73 characters": {func(u *NewUser) { u.Password = strings.Repeat("x", 73) }, ErrPasswordLength},
			"over 72 bytes": {func(u *NewUser) { u.Password = strings.Repeat("ã", 37) }, ErrPasswordLength},
		} {
			u := valid
			tc.change(&u)
			_, err := svc.CreateUser(ctx, DefaultOwner, u)
			assert.ErrorIs(t, err, tc.want, name)
		}
		u, err := svc.CreateUser(ctx, DefaultOwner, valid)
		require.NoError(t, err)
		assert.NotContains(t, u.PasswordHash, goodPassword)
	})
}

// An unknown email still pays for a password check.
func TestUnknownEmailCostsTheSame(t *testing.T) {
	svc, _, _ := bootstrapped(t, NewMemoryStore())
	compared := 0
	compare := svc.compare
	svc.compare = func(hash, password []byte) error {
		compared++
		cost, err := bcrypt.Cost(hash)
		require.NoError(t, err)
		assert.Equal(t, bcrypt.MinCost, cost)
		return compare(hash, password)
	}
	for i, email := range []string{"ana@empresa.com", "ninguem@empresa.com", "nem-e-email"} {
		_, err := svc.Login(t.Context(), email, "senha errada de teste")
		assert.Equal(t, ErrInvalidCredentials, err)
		assert.Equal(t, i+1, compared, email)
	}
}

func TestRoleScopes(t *testing.T) {
	assert.Equal(t, []string{"reconciliation:read", "reconciliation:write", "billing:read", "billing:write",
		"api-keys:read", "api-keys:write", "api-keys:delete",
		"ledgers:read", "ledgers:write", "balances:read", "balances:write",
		"identities:read", "identities:write", "identities:delete",
		"transactions:read", "transactions:write",
		"webhooks:read", "webhooks:write", "webhooks:delete"}, RoleOwner.Scopes())
	assert.Equal(t, []string{"reconciliation:read", "reconciliation:write", "billing:read"}, RoleFinance.Scopes())
	assert.Equal(t, []string{"reconciliation:read"}, RoleViewer.Scopes())
	assert.Empty(t, Role("admin").Scopes())
}
