package consoleauth

import (
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/consoleauth/ssotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSSORequired(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		w.person(t, acmeAccount, "leo@acme.com", RoleFinance)
		p := w.connect(t, acmeAccount, "acme.com")
		next := change(p, "acme.com")
		next.Required = true
		_, err := w.SaveSSO(ctx, acmeAccount, next)
		require.ErrorIs(t, err, ErrSSOUntested)

		p.SignedIn(ana())
		company, err := w.signIn(t, "ana@acme.com")
		require.NoError(t, err)
		withPassword, err := w.Login(ctx, "leo@acme.com", goodPassword)
		require.NoError(t, err)
		owner, err := w.Login(ctx, "dona@acme.com", goodPassword)
		require.NoError(t, err)

		_, err = w.SaveSSO(ctx, acmeAccount, next)
		require.NoError(t, err)
		_, err = w.Resolve(ctx, withPassword.Token)
		assert.ErrorIs(t, err, ErrNoSession, "a session opened with a password outlived the rule")
		for _, still := range []*Active{company, owner} {
			_, err = w.Resolve(ctx, still.Token)
			assert.NoError(t, err)
		}
		_, err = w.Login(ctx, "leo@acme.com", goodPassword)
		assert.ErrorIs(t, err, ErrSSORequired)
		_, err = w.Login(ctx, "leo@acme.com", "a senha errada mesmo")
		assert.ErrorIs(t, err, ErrInvalidCredentials, "only who knows the password learns of the rule")
		_, err = w.Login(ctx, "dona@acme.com", goodPassword)
		assert.NoError(t, err, "an owner always has a way in")
		_, err = w.Login(ctx, "dono@outra.com", goodPassword)
		assert.NoError(t, err)

		// Another provider has to prove itself again.
		q := w.provider(t, acmeAccount)
		next = change(q, "acme.com")
		next.Required = true
		_, err = w.SaveSSO(ctx, acmeAccount, next)
		assert.ErrorIs(t, err, ErrSSOUntested)
	})
}

func TestSSOChangesStartOver(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		p := w.connect(t, acmeAccount, "acme.com")
		p.SignedIn(ana())
		active, err := w.signIn(t, "ana@acme.com")
		require.NoError(t, err)

		// A role is not a new provider: nobody is signed out, and the secret stays.
		next := change(p, "acme.com")
		next.ClientSecret, next.DefaultRole = "", RoleFinance
		conn, err := w.SaveSSO(ctx, acmeAccount, next)
		require.NoError(t, err)
		assert.NotNil(t, conn.TestedAt)
		_, err = w.Resolve(ctx, active.Token)
		require.NoError(t, err)

		// A sign-in on its way does not land on a configuration it did not start from.
		target, browser, err := w.BeginSSO(ctx, "ana@acme.com")
		require.NoError(t, err)
		_, err = w.SaveSSO(ctx, acmeAccount, next)
		require.NoError(t, err)
		back := visit(t, target)
		back.Browser = browser
		_, err = w.FinishSSO(ctx, back)
		assert.ErrorIs(t, err, ErrSSOExpired)

		// The stored secret never goes to an address it was not given for.
		q := w.provider(t, acmeAccount)
		next = change(q, "acme.com")
		next.ClientSecret = ""
		_, err = w.SaveSSO(ctx, acmeAccount, next)
		require.ErrorIs(t, err, ErrSSOSecret)
		conn, err = w.SaveSSO(ctx, acmeAccount, change(q, "acme.com"))
		require.NoError(t, err)
		assert.Nil(t, conn.TestedAt)
		assert.NotNil(t, conn.DomainVerifiedAt, "the domain is still theirs")
		_, err = w.Resolve(ctx, active.Token)
		assert.ErrorIs(t, err, ErrNoSession, "the old provider's session went on")

		// Another domain has to be proved.
		conn, err = w.SaveSSO(ctx, acmeAccount, change(q, "acme.com.br"))
		require.NoError(t, err)
		assert.Nil(t, conn.DomainVerifiedAt)
		for _, email := range []string{"ana@acme.com", "ana@acme.com.br"} {
			_, _, err = w.BeginSSO(ctx, email)
			assert.ErrorIs(t, err, ErrNoSSO)
		}

		assert.ErrorIs(t, w.DeleteSSO(ctx, otherAccount), ErrNoSSO)
		require.NoError(t, w.DeleteSSO(ctx, acmeAccount))
		_, err = w.SSO(ctx, acmeAccount)
		assert.ErrorIs(t, err, ErrNoSSO)
	})
}

func TestSSOKeepsAWayIn(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		ctx := t.Context()
		p := w.connect(t, acmeAccount, "acme.com")
		p.SignedIn(ana())
		active, err := w.signIn(t, "ana@acme.com")
		require.NoError(t, err)
		role, off := RoleOwner, true
		_, err = w.UpdateUser(ctx, acmeAccount, active.User.ID, UserChange{Role: &role})
		require.NoError(t, err)
		_, err = w.UpdateUser(ctx, acmeAccount, w.owner.ID, UserChange{Disabled: &off})
		require.NoError(t, err)

		// Ana is the only owner now, and has no password.
		assert.ErrorIs(t, w.DeleteSSO(ctx, acmeAccount), ErrSSOLastWay)
		_, err = w.SaveSSO(ctx, acmeAccount, change(p, "acme.com.br"))
		assert.ErrorIs(t, err, ErrSSOLastWay)
		_, err = w.Resolve(ctx, active.Token)
		assert.NoError(t, err, "what was refused changed nothing")
		conn, err := w.SSO(ctx, acmeAccount)
		require.NoError(t, err)
		assert.Equal(t, "acme.com", conn.Domain)
	})
}

func TestSSOSessionEndsTheSameDay(t *testing.T) {
	w := newSSOWorld(t, NewMemoryStore())
	p := w.connect(t, acmeAccount, "acme.com")
	p.SignedIn(ana())
	active, err := w.signIn(t, "ana@acme.com")
	require.NoError(t, err)
	for range 11 {
		w.advance(time.Hour)
		_, err = w.Resolve(t.Context(), active.Token)
		require.NoError(t, err)
	}
	w.advance(time.Hour)
	_, err = w.Resolve(t.Context(), active.Token)
	assert.ErrorIs(t, err, ErrNoSession)
}

func TestSSORefusesBadConfigurations(t *testing.T) {
	w := newSSOWorld(t, NewMemoryStore())
	p := w.provider(t, acmeAccount)
	for name, c := range map[string]struct {
		edit func(*SSOChange)
		want error
	}{
		"no client":             {func(c *SSOChange) { c.ClientID = " " }, ErrInvalidUser},
		"no domain":             {func(c *SSOChange) { c.Domain = "" }, ErrInvalidUser},
		"an address":            {func(c *SSOChange) { c.Domain = "ana@acme.com" }, ErrInvalidUser},
		"owner by default":      {func(c *SSOChange) { c.DefaultRole = RoleOwner }, ErrInvalidUser},
		"endless":               {func(c *SSOChange) { c.ClientSecret = strings.Repeat("x", maxSSOField+1) }, ErrInvalidUser},
		"no secret":             {func(c *SSOChange) { c.ClientSecret = "" }, ErrSSOSecret},
		"not an address":        {func(c *SSOChange) { c.Issuer = "javascript:alert(1)" }, ErrSSOIssuer},
		"without tls":           {func(c *SSOChange) { c.Issuer = "http://10.0.0.9" }, ErrSSOIssuer},
		"with a query":          {func(c *SSOChange) { c.Issuer += "?a=b" }, ErrSSOIssuer},
		"everybody's microsoft": {func(c *SSOChange) { c.Issuer = "https://login.microsoftonline.com/common/v2.0" }, ErrSSOIssuer},
		"personal microsoft":    {func(c *SSOChange) { c.Issuer = "https://login.microsoftonline.com/" + microsoftPersonal + "/v2.0" }, ErrSSOIssuer},
		"nobody there":          {func(c *SSOChange) { c.Issuer = "http://127.0.0.1:1" }, ErrSSOIssuer},
	} {
		next := change(p, "acme.com")
		c.edit(&next)
		_, err := w.SaveSSO(t.Context(), acmeAccount, next)
		assert.ErrorIs(t, err, c.want, name)
	}

	// What the provider says about itself is not trusted either.
	for name, lie := range map[string]func(map[string]any){
		"script":         func(d map[string]any) { d["authorization_endpoint"] = "javascript:alert(document.domain)" },
		"no tls":         func(d map[string]any) { d["token_endpoint"] = "http://acme.com/token" },
		"another issuer": func(d map[string]any) { d["issuer"] = "https://accounts.google.com" },
		"endless":        func(d map[string]any) { d["padding"] = strings.Repeat("x", ssoMaxBody) },
	} {
		p.Configuration = lie
		_, err := w.SaveSSO(t.Context(), acmeAccount, change(p, "acme.com"))
		assert.ErrorIs(t, err, ErrSSOIssuer, name)
	}

	// The slash at the end is a detail. The way the client is presented is not.
	p.Configuration = func(d map[string]any) { d["token_endpoint_auth_methods_supported"] = []string{"client_secret_post"} }
	next := change(p, " @Acme.com ")
	next.Issuer += "/"
	conn, err := w.SaveSSO(t.Context(), acmeAccount, next)
	require.NoError(t, err)
	assert.Equal(t, p.URL, conn.Issuer)
	assert.Equal(t, "acme.com", conn.Domain)
}

// TestSSOStaysOnPublicAddresses is a deployment with strangers: their provider cannot be a
// machine next to this server.
func TestSSOStaysOnPublicAddresses(t *testing.T) {
	p := ssotest.New()
	t.Cleanup(p.Close)
	svc, err := NewService(NewMemoryStore(), Config{SSO: SSOConfig{ConsoleURL: "https://app.tract.test/app/"}})
	require.NoError(t, err)
	for _, issuer := range []string{p.URL, strings.Replace(p.URL, "http:", "https:", 1), "https://169.254.169.254", "https://localhost:5432"} {
		next := change(p, "acme.com")
		next.Issuer = issuer
		_, err = svc.SaveSSO(t.Context(), acmeAccount, next)
		assert.ErrorIs(t, err, ErrSSOIssuer, issuer)
	}
	assert.Zero(t, p.Exchanged)

	off, err := NewService(NewMemoryStore(), Config{})
	require.NoError(t, err)
	_, err = off.SaveSSO(t.Context(), acmeAccount, change(p, "acme.com"))
	assert.ErrorIs(t, err, ErrSSOUnavailable)
	assert.Empty(t, off.SSOReturnURL(acmeAccount))
}
