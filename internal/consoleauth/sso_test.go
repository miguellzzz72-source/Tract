package consoleauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/consoleauth/ssotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

const (
	acmeAccount  = "acct_acme"
	otherAccount = "acct_outra"
)

// ssoWorld has two accounts with an owner each, and a DNS that the test writes.
type ssoWorld struct {
	*Service
	*clock
	store Store
	dns   map[string][]string
	owner *User
}

func newSSOWorld(t *testing.T, store Store) *ssoWorld {
	t.Helper()
	w := &ssoWorld{store: store, clock: &clock{now: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)}, dns: map[string][]string{}}
	svc, err := NewService(store, Config{Now: w.clock.Now, HashCost: bcrypt.MinCost, SSO: SSOConfig{
		ConsoleURL: "https://app.tract.test/app/", AllowPrivate: true,
		LookupTXT: func(_ context.Context, name string) ([]string, error) {
			if records, ok := w.dns[name]; ok {
				return records, nil
			}
			return nil, errors.New("no such host")
		}}})
	require.NoError(t, err)
	w.Service = svc
	w.owner = w.person(t, acmeAccount, "dona@acme.com", RoleOwner)
	w.person(t, otherAccount, "dono@outra.com", RoleOwner)
	return w
}

func (w *ssoWorld) person(t *testing.T, account, email string, role Role) *User {
	t.Helper()
	u, err := w.CreateUser(t.Context(), account, NewUser{Email: email, Name: email, Role: role, Password: goodPassword})
	require.NoError(t, err)
	return u
}

func (w *ssoWorld) provider(t *testing.T, account string) *ssotest.IdP {
	t.Helper()
	p := ssotest.New()
	t.Cleanup(p.Close)
	p.Now = w.clock.Now
	p.Redirect = w.SSOReturnURL(account)
	return p
}

func change(p *ssotest.IdP, domain string) SSOChange {
	return SSOChange{Issuer: p.URL, ClientID: ssotest.ClientID, ClientSecret: ssotest.ClientSecret, Domain: domain, DefaultRole: RoleViewer}
}

// connect sets an account up all the way to a proved domain.
func (w *ssoWorld) connect(t *testing.T, account, domain string) *ssotest.IdP {
	t.Helper()
	p := w.provider(t, account)
	conn, err := w.SaveSSO(t.Context(), account, change(p, domain))
	require.NoError(t, err)
	w.dns[conn.RecordName()+"."] = []string{"v=spf1 -all", conn.RecordValue()}
	_, err = w.VerifySSODomain(t.Context(), account)
	require.NoError(t, err)
	return p
}

// visit sends a browser to the provider and reads the address it is sent back to.
func visit(t *testing.T, target string) SSOReturn {
	t.Helper()
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(target)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusFound, res.StatusCode)
	at, err := res.Location()
	require.NoError(t, err)
	q := at.Query()
	return SSOReturn{ConnectionID: at.Path[len("/console/auth/sso/callback/"):], State: q.Get("state"), Code: q.Get("code"), Issuer: q.Get("iss")}
}

func (w *ssoWorld) signIn(t *testing.T, email string) (*Active, error) {
	t.Helper()
	target, browser, err := w.BeginSSO(t.Context(), email)
	require.NoError(t, err)
	back := visit(t, target)
	back.Browser = browser
	return w.FinishSSO(t.Context(), back)
}

func ana(extra ...any) map[string]any {
	claims := map[string]any{"sub": "ana-1", "email": "Ana@Acme.com", "email_verified": true, "name": "Ana Lima"}
	for i := 0; i < len(extra); i += 2 {
		claims[extra[i].(string)] = extra[i+1]
	}
	return claims
}

func eachSSOWorld(t *testing.T, test func(t *testing.T, w *ssoWorld)) {
	eachStore(t, func(t *testing.T, store Store) { test(t, newSSOWorld(t, store)) })
}

func TestSSOSignsIn(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		offered, err := w.SSOAvailable(ctx)
		require.NoError(t, err)
		assert.False(t, offered)

		p := w.connect(t, acmeAccount, "acme.com")
		p.SignedIn(ana())
		active, err := w.signIn(t, "ana@acme.com")
		require.NoError(t, err)
		assert.Equal(t, "ana@acme.com", active.User.Email)
		assert.Equal(t, "Ana Lima", active.User.Name)
		assert.Equal(t, RoleViewer, active.User.Role)
		assert.Equal(t, acmeAccount, active.User.OwnerID)
		assert.NotNil(t, active.User.VerifiedAt)
		resolved, err := w.Resolve(ctx, active.Token)
		require.NoError(t, err)
		assert.True(t, resolved.ViaSSO)
		assert.True(t, resolved.User.SSOLinked)

		// The same person comes back as the same user, even with another address.
		p.SignedIn(ana("email", "ana.lima@acme.com", "name", "Outro Nome"))
		again, err := w.signIn(t, "ana@acme.com")
		require.NoError(t, err)
		assert.Equal(t, active.User.ID, again.User.ID)
		assert.Equal(t, "ana@acme.com", again.User.Email)

		// Without a password, no password works.
		for _, guess := range []string{"", "!", goodPassword} {
			_, err = w.Login(ctx, "ana@acme.com", guess)
			assert.ErrorIs(t, err, ErrInvalidCredentials)
		}
		offered, err = w.SSOAvailable(ctx)
		require.NoError(t, err)
		assert.True(t, offered)
	})
}

func TestSSOLinksWhoIsRegistered(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		p := w.connect(t, acmeAccount, "acme.com")
		registered := w.person(t, acmeAccount, "ana@acme.com", RoleFinance)
		p.SignedIn(ana())
		active, err := w.signIn(t, "ana@acme.com")
		require.NoError(t, err)
		assert.Equal(t, registered.ID, active.User.ID)
		assert.Equal(t, RoleFinance, active.User.Role)

		// The address was given to somebody else, who does not inherit Ana's user.
		p.SignedIn(ana("sub", "ana-2"))
		_, err = w.signIn(t, "ana@acme.com")
		assert.ErrorIs(t, err, ErrSSOMismatch)

		// Until an owner says so, which also ends the session the first one had.
		assert.ErrorIs(t, w.UnlinkSSO(ctx, otherAccount, registered.ID), ErrNoUser)
		require.NoError(t, w.UnlinkSSO(ctx, acmeAccount, registered.ID))
		_, err = w.Resolve(ctx, active.Token)
		assert.ErrorIs(t, err, ErrNoSession)
		_, err = w.signIn(t, "ana@acme.com")
		assert.NoError(t, err)

		off := true
		_, err = w.UpdateUser(ctx, acmeAccount, registered.ID, UserChange{Disabled: &off})
		require.NoError(t, err)
		_, err = w.signIn(t, "ana@acme.com")
		assert.ErrorIs(t, err, ErrSSODisabled)
	})
}

func TestSSOTakesOnlyRegisteredPeople(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		p := w.connect(t, acmeAccount, "acme.com")
		next := change(p, "acme.com")
		next.DefaultRole, next.ClientSecret = "", ""
		_, err := w.SaveSSO(ctx, acmeAccount, next)
		require.NoError(t, err)
		p.SignedIn(ana())
		_, err = w.signIn(t, "ana@acme.com")
		assert.ErrorIs(t, err, ErrSSOUnknown)

		// Who is registered needs no password, but only where there is another way in.
		_, err = w.CreateUser(ctx, otherAccount, NewUser{Email: "x@outra.com", Role: RoleViewer})
		assert.ErrorIs(t, err, ErrPasswordLength)
		_, err = w.CreateUser(ctx, acmeAccount, NewUser{Email: "ana@acme.com", Role: RoleFinance})
		require.NoError(t, err)
		active, err := w.signIn(t, "ana@acme.com")
		require.NoError(t, err)
		assert.Equal(t, RoleFinance, active.User.Role)
	})
}

func TestSSORefusesOtherAccounts(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		w.connect(t, acmeAccount, "acme.com")

		// Another account claims the same domain. Even with the record in the DNS of a
		// domain it does not own, it cannot have both.
		p := w.provider(t, otherAccount)
		conn, err := w.SaveSSO(ctx, otherAccount, change(p, "acme.com"))
		require.NoError(t, err)
		_, err = w.VerifySSODomain(ctx, otherAccount)
		assert.ErrorIs(t, err, ErrDomainPending, "the record of one account proves nothing for another")
		w.dns[conn.RecordName()+"."] = []string{conn.RecordValue()}
		_, err = w.VerifySSODomain(ctx, otherAccount)
		assert.ErrorIs(t, err, ErrDomainTaken)

		// Its provider vouches for people of the first one.
		p = w.connect(t, otherAccount, "outra.com")
		for _, claims := range []map[string]any{ana(), ana("email", "dona@acme.com"), ana("email", "a@sub.outra.com"), ana("email", "x@outra.com@acme.com")} {
			p.SignedIn(claims)
			_, err = w.signIn(t, "ana@outra.com")
			assert.ErrorIs(t, err, ErrSSOEmail, "%v", claims)
		}

		// Somebody of that domain who already belongs to the first account stays there.
		w.person(t, acmeAccount, "maria@outra.com", RoleOwner)
		p.SignedIn(ana("email", "maria@outra.com"))
		_, err = w.signIn(t, "maria@outra.com")
		assert.ErrorIs(t, err, ErrSSOOtherOwner)
	})
}

// TestSSOStolenCode is a provider that sends its visitor on to another company's provider,
// to receive the code of that one and use it. The return address gives it away.
func TestSSOStolenCode(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		victim, thief := w.connect(t, acmeAccount, "acme.com"), w.connect(t, otherAccount, "outra.com")
		victim.SignedIn(ana())

		// The thief starts a sign-in at the victim's company, to use its challenge and nonce.
		wanted, _, err := w.BeginSSO(ctx, "x@acme.com")
		require.NoError(t, err)
		// Ana starts one at the thief's, whose provider sends her there with her own state.
		mine, browser, err := w.BeginSSO(ctx, "ana@outra.com")
		require.NoError(t, err)
		own, err := url.Parse(mine)
		require.NoError(t, err)
		trap, err := url.Parse(wanted)
		require.NoError(t, err)
		q := trap.Query()
		q.Set("state", own.Query().Get("state"))
		trap.RawQuery = q.Encode()

		back := visit(t, trap.String())
		back.Browser = browser
		_, err = w.FinishSSO(ctx, back)
		assert.ErrorIs(t, err, ErrSSORefused)
		assert.Nil(t, thief.Seen, "the code reached the provider that wanted it")
	})
}

func TestSSOReturnBelongsToOneBrowserOnce(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		p := w.connect(t, acmeAccount, "acme.com")
		p.SignedIn(ana())
		target, browser, err := w.BeginSSO(ctx, "ana@acme.com")
		require.NoError(t, err)
		back := visit(t, target)

		for _, stranger := range []string{"", "another"} {
			back.Browser = stranger
			_, err = w.FinishSSO(ctx, back)
			assert.ErrorIs(t, err, ErrSSOExpired)
		}
		back.Browser = browser
		_, err = w.FinishSSO(ctx, back)
		require.NoError(t, err)
		_, err = w.FinishSSO(ctx, back)
		assert.ErrorIs(t, err, ErrSSOExpired, "it worked twice")

		target, browser, err = w.BeginSSO(ctx, "ana@acme.com")
		require.NoError(t, err)
		back = visit(t, target)
		back.Browser = browser
		w.advance(SSOLoginTTL)
		_, err = w.FinishSSO(ctx, back)
		assert.ErrorIs(t, err, ErrSSOExpired)

		p.SignedIn(nil)
		_, err = w.signIn(t, "ana@acme.com")
		assert.ErrorIs(t, err, ErrSSORefused, "the person gave up at the provider")
	})
}

func TestSSOForgedStatements(t *testing.T) {
	stranger, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	w := newSSOWorld(t, NewMemoryStore())
	p := w.connect(t, acmeAccount, "acme.com")
	p.SignedIn(ana())
	for name, forge := range map[string]func(header, claims map[string]any) *rsa.PrivateKey{
		"another key":     func(_, _ map[string]any) *rsa.PrivateKey { return stranger },
		"no signature":    func(h, _ map[string]any) *rsa.PrivateKey { h["alg"] = "none"; return nil },
		"another issuer":  func(_, c map[string]any) *rsa.PrivateKey { c["iss"] = "https://accounts.google.com"; return nil },
		"another client":  func(_, c map[string]any) *rsa.PrivateKey { c["aud"] = "another"; return nil },
		"another sign-in": func(_, c map[string]any) *rsa.PrivateKey { c["nonce"] = "another"; return nil },
		"no nonce":        func(_, c map[string]any) *rsa.PrivateKey { delete(c, "nonce"); return nil },
		"expired": func(_, c map[string]any) *rsa.PrivateKey {
			c["exp"] = w.clock.Now().Add(-time.Minute).Unix()
			return nil
		},
		"unverified email": func(_, c map[string]any) *rsa.PrivateKey { c["email_verified"] = false; return nil },
		"silent on email":  func(_, c map[string]any) *rsa.PrivateKey { delete(c, "email_verified"); return nil },
		"no subject":       func(_, c map[string]any) *rsa.PrivateKey { delete(c, "sub"); return nil },
	} {
		p.Forge = forge
		_, err := w.signIn(t, "ana@acme.com")
		assert.Error(t, err, name)
		assert.True(t, errors.Is(err, ErrSSORefused) || errors.Is(err, ErrSSOEmail), "%s: %v", name, err)
	}
	p.Forge = nil
	_, err = w.signIn(t, "ana@acme.com")
	assert.NoError(t, err, "the honest one still works")
}

func TestSSOClaimsOfKnownProviders(t *testing.T) {
	const tenant = "https://login.microsoftonline.com/11111111-2222-3333-4444-555555555555/v2.0"
	for _, c := range []struct {
		name, issuer string
		claims       ssoClaims
		email        string
	}{
		{"google workspace", googleIssuer, ssoClaims{Email: "ana@acme.com", EmailVerified: true, HostedDomain: "acme.com"}, "ana@acme.com"},
		{"personal google with a company address", googleIssuer, ssoClaims{Email: "ana@acme.com", EmailVerified: true}, ""},
		{"another workspace", googleIssuer, ssoClaims{Email: "ana@acme.com", EmailVerified: true, HostedDomain: "outra.com"}, ""},
		{"microsoft", tenant, ssoClaims{Email: "Ana@acme.com"}, "ana@acme.com"},
		{"microsoft without a mailbox", tenant, ssoClaims{PreferredUsername: "ana@acme.com"}, "ana@acme.com"},
		{"microsoft guest", tenant, ssoClaims{Email: "ana@gmail.com", PreferredUsername: "ana@acme.com"}, ""},
		{"microsoft says no", tenant, ssoClaims{Email: "ana@acme.com", EmailVerified: false}, ""},
		{"lookalike of microsoft", "https://login.microsoftonline.com.evil.test/x/v2.0", ssoClaims{Email: "ana@acme.com"}, ""},
		{"verified as text", "https://idp.acme.com", ssoClaims{Email: "ana@acme.com", EmailVerified: "true"}, "ana@acme.com"},
		{"no address", "https://idp.acme.com", ssoClaims{EmailVerified: true, PreferredUsername: "ana@acme.com"}, ""},
	} {
		who, err := c.claims.identity(&SSO{Issuer: c.issuer, Domain: "acme.com"}, "sub")
		assert.Equal(t, c.email, who.Email, c.name)
		assert.Equal(t, c.email == "", errors.Is(err, ErrSSOEmail), c.name)
	}
	who, err := ssoClaims{Email: "ana@acme.com", EmailVerified: true, Name: "Ana\nLima"}.identity(&SSO{Domain: "acme.com"}, "sub")
	require.NoError(t, err)
	assert.Empty(t, who.Name, "a name that cannot sign a close is left out")
}
