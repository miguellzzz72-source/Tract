package consoleauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// An assistant is a program, like Claude or ChatGPT, that somebody let read their account.
// It gets a one-use code through the browser and trades it for two tokens of its own, so it
// never sees a password, a session or an API key. What it may read is decided on every
// request by who connected it, as that person stands now.

const (
	// AssistantCodeTTL is how long the program has to trade the code.
	AssistantCodeTTL = 5 * time.Minute
	// AssistantAccessTTL is how long a token reads before it has to be renewed. A
	// disconnected assistant stops at once whatever this says: every token is looked up.
	AssistantAccessTTL = 8 * time.Hour
	// AssistantIdle is how long a connection lasts without being renewed.
	AssistantIdle = 90 * 24 * time.Hour
	// AssistantSSOMax is how long one lasts in all when the company's provider signed the
	// person in. Only a new sign-in tells whether they still work there.
	AssistantSSOMax = 30 * 24 * time.Hour
	// assistantRetry is how long a renewal may be asked for again: the answer to the first
	// may have been lost on the way. After it, two programs have the same token.
	assistantRetry = 5 * time.Minute
	// assistantSeen keeps a busy assistant from writing to the database on every request.
	assistantSeen = 5 * time.Minute

	assistantCodePrefix    = "tract_ac_"
	assistantAccessPrefix  = "tract_at_"
	assistantRefreshPrefix = "tract_rt_"
)

var (
	// ErrAssistantGrant is every code or token that cannot be used, without saying why.
	ErrAssistantGrant = errors.New("the authorization is invalid, expired or was withdrawn")
	ErrNoAssistant    = errors.New("assistant not found")
	errChallenge      = fmt.Errorf("%w: code_challenge must be the S256 of a verifier", ErrInvalidUser)

	challengeShape = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	verifierShape  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

// Assistant is one connection: a person and a program.
type Assistant struct {
	ID     string `json:"assistant_id"`
	UserID string `json:"user_id"`
	// ClientID is the address the program publishes about itself, and Name what it says there.
	ClientID string `json:"client_id"`
	Name     string `json:"name"`
	// Person is the email of who connected it. Only a list fills it.
	Person string `json:"person,omitempty"`
	ViaSSO bool   `json:"-"`
	// ConnectedAt is when the program traded its code. Until then there is no connection.
	ConnectedAt *time.Time `json:"connected_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	CreatedAt   time.Time  `json:"-"`
	ExpiresAt   time.Time  `json:"expires_at"`
}

// until is when a connection renewed now ends.
func (a *Assistant) until(now time.Time) time.Time {
	end := now.Add(AssistantIdle)
	if limit := a.CreatedAt.Add(AssistantSSOMax); a.ViaSSO && limit.Before(end) {
		end = limit
	}
	return end
}

// AssistantSecret is a code or a token, as it is stored.
type AssistantSecret struct {
	Hash        string
	AssistantID string
	Kind        string
	// RedirectURI and Challenge are what a code was asked with.
	RedirectURI, Challenge string
	ExpiresAt              time.Time
	SpentAt                *time.Time
}

const (
	secretCode    = "code"
	secretAccess  = "access"
	secretRefresh = "refresh"
)

// AssistantTrade is what becomes of a connection when a code or a renewal is presented.
type AssistantTrade struct {
	// Issue are the secrets to store. None means the trade was refused.
	Issue []AssistantSecret
	// Withdraw ends the connection: somebody else has its secret.
	Withdraw bool
}

// AssistantStore keeps the connections. They belong to people, so losing the access ends them
// in the same transaction; see UpdateUser.
type AssistantStore interface {
	// SaveAssistant stores a connection that waits for its code to be traded, while the
	// person is still active with this password, or answers ErrNoSession. It also forgets
	// what expired.
	SaveAssistant(ctx context.Context, assistant *Assistant, code AssistantSecret, passwordHash string, now time.Time) error
	// TradeAssistant shows decide an unexpired secret and its connection, with nobody else
	// trading it meanwhile, and does what it answers. It changes the connection to what decide
	// left in it. An unknown secret, or one of somebody who may not sign in, is ErrAssistantGrant.
	TradeAssistant(ctx context.Context, hash string, now time.Time, decide func(*AssistantSecret, *Assistant) AssistantTrade) error
	// AssistantByAccess finds who an access token reads as, or answers ErrAssistantGrant.
	AssistantByAccess(ctx context.Context, hash string, now time.Time) (*Assistant, *User, error)
	SeeAssistant(ctx context.Context, assistantID string, now time.Time) error
	// Assistants lists the connections of an account, or of one person in it.
	Assistants(ctx context.Context, ownerID, userID string, now time.Time) ([]*Assistant, error)
	// DeleteAssistant ends a connection of an account, or of one person in it, and returns
	// what it was, or answers ErrNoAssistant.
	DeleteAssistant(ctx context.Context, ownerID, userID, assistantID string) (*Assistant, error)
}

// AssistantRequest is what the program asked for and the person agreed to. Whoever fills it
// must have checked that the address belongs to the program.
type AssistantRequest struct {
	ClientID, Name         string
	RedirectURI, Challenge string
}

// ValidChallenge says whether a PKCE challenge can have come from a verifier.
func ValidChallenge(challenge string) bool { return challengeShape.MatchString(challenge) }

// ConnectAssistant gives the code that lets a program read what this person reads.
func (s *Service) ConnectAssistant(ctx context.Context, active *Active, req AssistantRequest) (code string, err error) {
	if !ValidChallenge(req.Challenge) {
		return "", errChallenge
	}
	now := s.now().UTC()
	code = assistantCodePrefix + newToken()
	assistant := &Assistant{ID: "ast_" + rand.Text(), UserID: active.User.ID, ClientID: req.ClientID, Name: req.Name,
		ViaSSO: active.ViaSSO, CreatedAt: now, ExpiresAt: now.Add(AssistantCodeTTL)}
	return code, s.store.SaveAssistant(ctx, assistant, AssistantSecret{Hash: hashToken(code), AssistantID: assistant.ID, Kind: secretCode,
		RedirectURI: req.RedirectURI, Challenge: req.Challenge, ExpiresAt: assistant.ExpiresAt}, active.User.PasswordHash, now)
}

// AssistantTokens are what the program keeps.
type AssistantTokens struct {
	Access, Refresh string
	ExpiresIn       time.Duration
}

// TradeCode gives the program its first tokens. A code works once: the second time, either
// of the two that had it may be a thief, so the connection ends.
func (s *Service) TradeCode(ctx context.Context, code, clientID, redirectURI, verifier string) (*AssistantTokens, error) {
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	return s.tradeAssistant(ctx, code, assistantCodePrefix, secretCode, clientID, func(secret *AssistantSecret, _ time.Time) (ok, stolen bool) {
		if secret.SpentAt != nil {
			return false, true
		}
		return verifierShape.MatchString(verifier) && secret.RedirectURI == redirectURI &&
			subtle.ConstantTimeCompare([]byte(secret.Challenge), []byte(challenge)) == 1, false
	})
}

// RenewAssistant trades a renewal token for a new pair.
func (s *Service) RenewAssistant(ctx context.Context, refresh, clientID string) (*AssistantTokens, error) {
	return s.tradeAssistant(ctx, refresh, assistantRefreshPrefix, secretRefresh, clientID, func(secret *AssistantSecret, now time.Time) (ok, stolen bool) {
		late := secret.SpentAt != nil && now.Sub(*secret.SpentAt) > assistantRetry
		return !late, late
	})
}

func (s *Service) tradeAssistant(ctx context.Context, token, prefix, kind, clientID string,
	check func(*AssistantSecret, time.Time) (ok, stolen bool)) (*AssistantTokens, error) {
	if !strings.HasPrefix(token, prefix) {
		return nil, ErrAssistantGrant
	}
	now := s.now().UTC()
	tokens := &AssistantTokens{Access: assistantAccessPrefix + newToken(), Refresh: assistantRefreshPrefix + newToken(), ExpiresIn: AssistantAccessTTL}
	traded := false
	err := s.store.TradeAssistant(ctx, hashToken(token), now, func(secret *AssistantSecret, assistant *Assistant) AssistantTrade {
		if secret.Kind != kind || assistant.ClientID != clientID {
			return AssistantTrade{}
		}
		ok, stolen := check(secret, now)
		if !ok {
			return AssistantTrade{Withdraw: stolen}
		}
		if assistant.ConnectedAt == nil {
			assistant.ConnectedAt = &now
		}
		assistant.ExpiresAt = assistant.until(now)
		access := now.Add(AssistantAccessTTL)
		if access.After(assistant.ExpiresAt) {
			access = assistant.ExpiresAt
		}
		tokens.ExpiresIn, traded = access.Sub(now), true
		return AssistantTrade{Issue: []AssistantSecret{
			{Hash: hashToken(tokens.Access), AssistantID: assistant.ID, Kind: secretAccess, ExpiresAt: access},
			{Hash: hashToken(tokens.Refresh), AssistantID: assistant.ID, Kind: secretRefresh, ExpiresAt: assistant.ExpiresAt},
		}}
	})
	if err != nil {
		return nil, err
	}
	if !traded {
		return nil, ErrAssistantGrant
	}
	return tokens, nil
}

// LooksLikeAssistant reports whether a token can be one of an assistant. It asks nothing of
// the database, so a guess costs nothing.
func LooksLikeAssistant(token string) bool {
	return strings.HasPrefix(token, assistantAccessPrefix) && len(token) == len(assistantAccessPrefix)+43
}

// ResolveAssistant finds who a token reads as.
func (s *Service) ResolveAssistant(ctx context.Context, token string) (*Assistant, *User, error) {
	if !LooksLikeAssistant(token) {
		return nil, nil, ErrAssistantGrant
	}
	now := s.now().UTC()
	assistant, user, err := s.store.AssistantByAccess(ctx, hashToken(token), now)
	if err != nil {
		return nil, nil, err
	}
	if assistant.LastUsedAt == nil || now.Sub(*assistant.LastUsedAt) >= assistantSeen {
		if err := s.store.SeeAssistant(ctx, assistant.ID, now); err != nil {
			return nil, nil, err
		}
	}
	return assistant, user, nil
}

// scopeOfAssistants says whose connections somebody sees: an owner answers for the account.
func scopeOfAssistants(user *User) string {
	if user.Role == RoleOwner {
		return ""
	}
	return user.ID
}

// Assistants lists the connections this person may end.
func (s *Service) Assistants(ctx context.Context, user *User) ([]*Assistant, error) {
	return s.store.Assistants(ctx, user.OwnerID, scopeOfAssistants(user), s.now().UTC())
}

// DisconnectAssistant ends a connection. Its tokens stop at once.
func (s *Service) DisconnectAssistant(ctx context.Context, user *User, assistantID string) (*Assistant, error) {
	return s.store.DeleteAssistant(ctx, user.OwnerID, scopeOfAssistants(user), assistantID)
}
