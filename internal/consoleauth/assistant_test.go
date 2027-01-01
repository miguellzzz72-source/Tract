package consoleauth

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	claudeID   = "https://claude.ai/oauth/mcp-oauth-client-metadata"
	claudeBack = "https://claude.ai/api/mcp/auth_callback"
)

var pkceVerifier = strings.Repeat("v", 43)

func pkce(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func askedByClaude() AssistantRequest {
	return AssistantRequest{ClientID: claudeID, Name: "Claude", RedirectURI: claudeBack, Challenge: pkce(pkceVerifier)}
}

// connected signs the person in and connects Claude for them.
func connected(t *testing.T, svc *Service, email string) *AssistantTokens {
	t.Helper()
	active, err := svc.Login(t.Context(), email, goodPassword)
	require.NoError(t, err)
	code, err := svc.ConnectAssistant(t.Context(), active, askedByClaude())
	require.NoError(t, err)
	tokens, err := svc.TradeCode(t.Context(), code, claudeID, claudeBack, pkceVerifier)
	require.NoError(t, err)
	return tokens
}

func reads(t *testing.T, svc *Service, tokens *AssistantTokens) bool {
	t.Helper()
	_, _, err := svc.ResolveAssistant(t.Context(), tokens.Access)
	if err != nil {
		require.ErrorIs(t, err, ErrAssistantGrant)
	}
	return err == nil
}

func TestAssistantConnects(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, c, owner := bootstrapped(t, store)
		active, err := svc.Login(t.Context(), owner.Email, goodPassword)
		require.NoError(t, err)
		code, err := svc.ConnectAssistant(t.Context(), active, askedByClaude())
		require.NoError(t, err)
		list, err := svc.Assistants(t.Context(), owner)
		require.NoError(t, err)
		assert.Empty(t, list, "a code nobody traded is not a connection")

		tokens, err := svc.TradeCode(t.Context(), code, claudeID, claudeBack, pkceVerifier)
		require.NoError(t, err)
		assert.Equal(t, AssistantAccessTTL, tokens.ExpiresIn)
		assistant, user, err := svc.ResolveAssistant(t.Context(), tokens.Access)
		require.NoError(t, err)
		assert.Equal(t, owner.ID, user.ID)
		assert.Equal(t, "Claude", assistant.Name)

		list, err = svc.Assistants(t.Context(), owner)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, owner.Email, list[0].Person)
		require.NotNil(t, list[0].LastUsedAt)
		assert.True(t, list[0].LastUsedAt.Equal(c.Now()))

		for name, token := range map[string]string{"code": code, "refresh": tokens.Refresh, "nothing": "", "guess": "tract_at_" + newToken()} {
			_, _, err = svc.ResolveAssistant(t.Context(), token)
			assert.ErrorIs(t, err, ErrAssistantGrant, name)
		}
		c.advance(AssistantAccessTTL)
		assert.False(t, reads(t, svc, tokens))
	})
}

func TestAssistantCodeIsForWhoAsked(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, c, owner := bootstrapped(t, store)
		active, err := svc.Login(t.Context(), owner.Email, goodPassword)
		require.NoError(t, err)
		ask := func() string {
			code, err := svc.ConnectAssistant(t.Context(), active, askedByClaude())
			require.NoError(t, err)
			return code
		}
		for name, try := range map[string][3]string{
			"another program":  {"https://evil.example/client.json", claudeBack, pkceVerifier},
			"another address":  {claudeID, "https://evil.example/back", pkceVerifier},
			"another verifier": {claudeID, claudeBack, strings.Repeat("w", 43)},
			"no verifier":      {claudeID, claudeBack, ""},
		} {
			code := ask()
			_, err := svc.TradeCode(t.Context(), code, try[0], try[1], try[2])
			assert.ErrorIs(t, err, ErrAssistantGrant, name)
			_, err = svc.TradeCode(t.Context(), code, claudeID, claudeBack, pkceVerifier)
			assert.NoError(t, err, "a wrong try does not spend the code: "+name)
		}

		late := ask()
		c.advance(AssistantCodeTTL)
		_, err = svc.TradeCode(t.Context(), late, claudeID, claudeBack, pkceVerifier)
		assert.ErrorIs(t, err, ErrAssistantGrant)

		_, err = svc.ConnectAssistant(t.Context(), active, AssistantRequest{ClientID: claudeID, RedirectURI: claudeBack, Challenge: "plain"})
		assert.ErrorIs(t, err, ErrInvalidUser)
	})
}

func TestAssistantCodeUsedTwiceEndsTheConnection(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, owner := bootstrapped(t, store)
		active, err := svc.Login(t.Context(), owner.Email, goodPassword)
		require.NoError(t, err)
		code, err := svc.ConnectAssistant(t.Context(), active, askedByClaude())
		require.NoError(t, err)

		var wg sync.WaitGroup
		got, errs := make([]*AssistantTokens, 4), make([]error, 4)
		for i := range got {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got[i], errs[i] = svc.TradeCode(t.Context(), code, claudeID, claudeBack, pkceVerifier)
			}()
		}
		wg.Wait()
		won := 0
		for i, err := range errs {
			if err != nil {
				assert.ErrorIs(t, err, ErrAssistantGrant)
				continue
			}
			won++
			assert.False(t, reads(t, svc, got[i]), "nobody keeps what a code that leaked gave")
		}
		assert.Equal(t, 1, won)
	})
}

func TestAssistantRenews(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, c, owner := bootstrapped(t, store)
		first := connected(t, svc, owner.Email)
		_, err := svc.RenewAssistant(t.Context(), first.Refresh, "https://evil.example/client.json")
		assert.ErrorIs(t, err, ErrAssistantGrant)
		_, err = svc.RenewAssistant(t.Context(), first.Access, claudeID)
		assert.ErrorIs(t, err, ErrAssistantGrant)

		c.advance(AssistantIdle - time.Hour)
		second, err := svc.RenewAssistant(t.Context(), first.Refresh, claudeID)
		require.NoError(t, err)
		again, err := svc.RenewAssistant(t.Context(), first.Refresh, claudeID)
		require.NoError(t, err, "the answer may have been lost on the way")
		assert.True(t, reads(t, svc, second))
		assert.True(t, reads(t, svc, again))

		c.advance(assistantRetry + time.Second)
		_, err = svc.RenewAssistant(t.Context(), first.Refresh, claudeID)
		assert.ErrorIs(t, err, ErrAssistantGrant)
		assert.False(t, reads(t, svc, second), "two programs had the same token")
		_, err = svc.RenewAssistant(t.Context(), second.Refresh, claudeID)
		assert.ErrorIs(t, err, ErrAssistantGrant)

		third := connected(t, svc, owner.Email)
		c.advance(AssistantIdle)
		_, err = svc.RenewAssistant(t.Context(), third.Refresh, claudeID)
		assert.ErrorIs(t, err, ErrAssistantGrant)
	})
}

func TestAssistantEndsWithTheAccess(t *testing.T) {
	yes, no, viewer, password := true, false, RoleViewer, "senha escolhida pelo dono"
	for _, tc := range []struct {
		name   string
		change UserChange
		stays  bool
	}{
		{"deactivated", UserChange{Disabled: &yes}, false},
		{"password reset", UserChange{Password: &password}, false},
		{"another role", UserChange{Role: &viewer}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eachStore(t, func(t *testing.T, store Store) {
				svc, _, owner := bootstrapped(t, store)
				bia, err := svc.CreateUser(t.Context(), owner.OwnerID, NewUser{Email: "bia@empresa.com", Role: RoleFinance, Password: goodPassword})
				require.NoError(t, err)
				tokens := connected(t, svc, bia.Email)
				_, err = svc.UpdateUser(t.Context(), owner.OwnerID, bia.ID, tc.change)
				require.NoError(t, err)
				assert.Equal(t, tc.stays, reads(t, svc, tokens))
				if tc.stays {
					_, user, err := svc.ResolveAssistant(t.Context(), tokens.Access)
					require.NoError(t, err)
					assert.Equal(t, RoleViewer, user.Role, "it reads by the role of the moment")
					return
				}
				_, err = svc.UpdateUser(t.Context(), owner.OwnerID, bia.ID, UserChange{Disabled: &no})
				require.NoError(t, err)
				assert.False(t, reads(t, svc, tokens), "coming back does not bring the assistant back")
			})
		})
	}
}

func TestAssistantDisconnects(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, owner := bootstrapped(t, store)
		ctx := t.Context()
		person := func(account, email string, role Role) *User {
			u, err := svc.CreateUser(ctx, account, NewUser{Email: email, Role: role, Password: goodPassword})
			require.NoError(t, err)
			return u
		}
		bia, leo, stranger := person(owner.OwnerID, "bia@empresa.com", RoleViewer), person(owner.OwnerID, "leo@empresa.com", RoleFinance), person("acct_outra", "dono@outra.com", RoleOwner)
		tokens := connected(t, svc, bia.Email)
		mine, err := svc.Assistants(ctx, bia)
		require.NoError(t, err)
		require.Len(t, mine, 1)
		for who, user := range map[string]*User{"a colleague": leo, "another account": stranger} {
			list, err := svc.Assistants(ctx, user)
			require.NoError(t, err)
			assert.Empty(t, list, who)
			_, err = svc.DisconnectAssistant(ctx, user, mine[0].ID)
			assert.ErrorIs(t, err, ErrNoAssistant, who)
		}
		assert.True(t, reads(t, svc, tokens))
		list, err := svc.Assistants(ctx, owner)
		require.NoError(t, err)
		assert.Len(t, list, 1, "an owner answers for the account")
		gone, err := svc.DisconnectAssistant(ctx, owner, mine[0].ID)
		require.NoError(t, err)
		assert.Equal(t, bia.Email, gone.Person)
		assert.False(t, reads(t, svc, tokens))
		_, err = svc.RenewAssistant(ctx, tokens.Refresh, claudeID)
		assert.ErrorIs(t, err, ErrAssistantGrant)
	})
}

// A session that ended between the page and the button connects nothing.
func TestAssistantNeedsTheSamePassword(t *testing.T) {
	eachStore(t, func(t *testing.T, store Store) {
		svc, _, owner := bootstrapped(t, store)
		active, err := svc.Login(t.Context(), owner.Email, goodPassword)
		require.NoError(t, err)
		require.NoError(t, svc.ChangePassword(t.Context(), owner, goodPassword, "outra senha bem comprida"))
		_, err = svc.ConnectAssistant(t.Context(), active, askedByClaude())
		assert.ErrorIs(t, err, ErrNoSession)
	})
}

func TestAssistantFollowsTheCompanySignIn(t *testing.T) {
	eachSSOWorld(t, func(t *testing.T, w *ssoWorld) {
		p := w.connect(t, acmeAccount, "acme.com")
		byPassword := connected(t, w.Service, w.person(t, acmeAccount, "leo@acme.com", RoleFinance).Email)
		p.SignedIn(ana())
		active, err := w.signIn(t, "ana@acme.com")
		require.NoError(t, err)
		code, err := w.ConnectAssistant(t.Context(), active, askedByClaude())
		require.NoError(t, err)
		tokens, err := w.TradeCode(t.Context(), code, claudeID, claudeBack, pkceVerifier)
		require.NoError(t, err)

		w.advance(AssistantSSOMax - time.Hour)
		tokens, err = w.RenewAssistant(t.Context(), tokens.Refresh, claudeID)
		require.NoError(t, err)
		assert.Equal(t, time.Hour, tokens.ExpiresIn, "a renewal does not go past the last sign-in")
		byPassword, err = w.RenewAssistant(t.Context(), byPassword.Refresh, claudeID)
		require.NoError(t, err)

		required := change(p, "acme.com")
		required.Required = true
		_, err = w.SaveSSO(t.Context(), acmeAccount, required)
		require.NoError(t, err)
		assert.True(t, reads(t, w.Service, tokens))
		assert.False(t, reads(t, w.Service, byPassword), "the company asks for its own sign-in")
		w.advance(time.Hour)
		_, err = w.RenewAssistant(t.Context(), tokens.Refresh, claudeID)
		assert.ErrorIs(t, err, ErrAssistantGrant)
	})
}
