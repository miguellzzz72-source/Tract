package consoleauth

import (
	"context"
	"errors"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
)

// Links prove that somebody reads the mailbox of a user. One confirms the address, the
// other lets a person who forgot their password choose a new one.

// Purpose is what a link is for. A link for one thing is no use for the other.
type Purpose string

const (
	PurposeReset  Purpose = "reset"
	PurposeVerify Purpose = "verify"
)

const (
	// ResetLinkTTL is short because the link is as good as the password.
	ResetLinkTTL  = time.Hour
	VerifyLinkTTL = 48 * time.Hour
)

// ErrLinkInvalid is a link that never existed, expired, was used or was replaced.
var ErrLinkInvalid = errors.New("this link expired or was already used; ask for another one")

// Link is a link as it is stored.
type Link struct {
	TokenHash string
	UserID    string
	Purpose   Purpose
	ExpiresAt time.Time
}

// SentLink is a link to be emailed. Token exists here only.
type SentLink struct {
	User  *User
	Token string
}

// NewResetLink makes the link for somebody who forgot their password. It answers
// ErrNoUser when there is nobody to send it to, which the caller must not repeat to
// whoever asked.
func (s *Service) NewResetLink(ctx context.Context, email string) (*SentLink, error) {
	if email = billing.NormalizeEmail(email); !billing.ValidEmail(email) {
		return nil, ErrNoUser
	}
	user, err := s.store.UserByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user.DisabledAt != nil {
		return nil, ErrNoUser
	}
	return s.newLink(ctx, user, PurposeReset, ResetLinkTTL)
}

// NewVerifyLink makes the link that confirms a user's address.
func (s *Service) NewVerifyLink(ctx context.Context, user *User) (*SentLink, error) {
	return s.newLink(ctx, user, PurposeVerify, VerifyLinkTTL)
}

func (s *Service) newLink(ctx context.Context, user *User, purpose Purpose, ttl time.Duration) (*SentLink, error) {
	token := newToken()
	now := s.now().UTC()
	if err := s.store.SaveLink(ctx, &Link{
		TokenHash: hashToken(token), UserID: user.ID, Purpose: purpose, ExpiresAt: now.Add(ttl)}, now); err != nil {
		return nil, err
	}
	return &SentLink{User: user, Token: token}, nil
}

// ResetPassword replaces the password of whoever the link was sent to, and ends all
// their sessions. Opening the link also confirms the address.
func (s *Service) ResetPassword(ctx context.Context, token, password string) (*Updated, error) {
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	// Checked before the password is hashed: a made-up link must stay cheap to refuse.
	if err := s.store.LinkExists(ctx, hashToken(token), PurposeReset, now); err != nil {
		return nil, err
	}
	hash, err := s.hash(ctx, password)
	if err != nil {
		return nil, err
	}
	return s.store.UseLink(ctx, hashToken(token), PurposeReset, Update{PasswordHash: &hash, Verified: true, At: now})
}

// VerifyEmail confirms the address the link was sent to.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	_, err := s.store.UseLink(ctx, hashToken(token), PurposeVerify, Update{Verified: true, At: s.now().UTC()})
	return err
}
