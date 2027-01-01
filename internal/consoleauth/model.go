// Package consoleauth signs people in to the console.
//
// It knows users, passwords and sessions, and nothing about HTTP. A session is turned
// into the same principal an API key is, by the API's middleware, so what a person may
// do is decided where it already was: by scopes and by the account that owns the data.
package consoleauth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// DefaultOwner is the operator's account, the only one a self-hosted deployment has.
const DefaultOwner = reconciliation.DefaultOwner

const (
	// SessionIdle is how long a session lasts without use.
	SessionIdle = 12 * time.Hour
	// SessionMax is how long it lasts however much it is used.
	SessionMax = 7 * 24 * time.Hour
	// renewAfter keeps a busy session from writing to the database on every request.
	renewAfter = 5 * time.Minute

	// MinPasswordChars and MaxPasswordBytes bound a password. The maximum is in bytes
	// because that is what bcrypt reads: past it, two different passwords are the same.
	MinPasswordChars = 12
	MaxPasswordBytes = 72

	maxNameLen = 120
)

var (
	// ErrInvalidCredentials is every login failure. It does not say which part was
	// wrong, or that the user exists and was deactivated.
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrWrongPassword      = errors.New("the current password is wrong")
	ErrNoSession          = errors.New("session not found or expired")
	ErrNoUser             = errors.New("user not found")
	ErrEmailTaken         = errors.New("a user with this email already exists")
	ErrAlreadySetUp       = errors.New("the first user already exists; sign in instead")
	ErrUserLimit          = errors.New("the plan of this account includes no more people")
	ErrLastOwner          = errors.New("the last active owner cannot be deactivated or change role")
	ErrInvalidUser        = errors.New("invalid user")
	ErrBusy               = errors.New("too many people are signing in right now; try again in a moment")
	ErrPasswordLength     = fmt.Errorf("the password needs at least %d characters and at most %d bytes",
		MinPasswordChars, MaxPasswordBytes)
)

// Role is what a person may do.
type Role string

const (
	RoleOwner   Role = "owner"
	RoleFinance Role = "finance"
	RoleViewer  Role = "viewer"
)

// Scopes are the API-key scopes the role stands for. Managing users is not among them:
// it belongs to a signed-in owner, and a scope could be handed to an API key.
//
// The ledger is the owner's alone while the console has no screen for it: nobody can create
// an API key with a scope they do not have themselves.
func (r Role) Scopes() []string {
	switch r {
	case RoleOwner:
		return []string{"reconciliation:read", "reconciliation:write", "billing:read", "billing:write",
			"api-keys:read", "api-keys:write", "api-keys:delete",
			"ledgers:read", "ledgers:write", "balances:read", "balances:write",
			"identities:read", "identities:write", "identities:delete",
			"transactions:read", "transactions:write",
			"webhooks:read", "webhooks:write", "webhooks:delete"}
	case RoleFinance:
		return []string{"reconciliation:read", "reconciliation:write", "billing:read"}
	case RoleViewer:
		return []string{"reconciliation:read"}
	}
	return nil
}

func (r Role) valid() bool { return r == RoleOwner || r == RoleFinance || r == RoleViewer }

// User is a person who can sign in.
type User struct {
	ID           string     `json:"user_id"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	Role         Role       `json:"role"`
	OwnerID      string     `json:"owner_id"`
	PasswordHash string     `json:"-"`
	DisabledAt   *time.Time `json:"disabled_at,omitempty"`
	// VerifiedAt is when a link sent to the address was first opened.
	VerifiedAt *time.Time `json:"verified_at,omitempty"`
	// SecondFactorAt is when the person turned the second factor on. Nil means the
	// password alone signs them in.
	SecondFactorAt              *time.Time `json:"second_factor_at,omitempty"`
	factorSecret, factorPending string
	factorStep                  int64
	// SSOLinked says that the person already came in through the company's provider.
	SSOLinked bool      `json:"sso_linked"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Updated is a user after a change, with the API keys the change revoked.
type Updated struct {
	*User
	RevokedKeys []string `json:"revoked_keys,omitempty"`
}

// Session is one signed-in browser, as it is stored.
type Session struct {
	TokenHash string
	UserID    string
	CSRFToken string
	// ViaSSO says that the company's provider opened it, and not a password.
	ViaSSO    bool
	CreatedAt time.Time
	ExpiresAt time.Time
}

// NewUser is what creating a user takes. The password may be empty in an account with
// corporate sign-in: the person then comes in through the provider only.
type NewUser struct {
	Email    string
	Name     string
	Role     Role
	Password string
}

// UserChange is what may change about a user. Nil leaves a field as it is.
type UserChange struct {
	Name     *string
	Role     *Role
	Disabled *bool
	Password *string
}

// Update is a UserChange ready to be stored.
type Update struct {
	Name         *string
	Role         *Role
	Disabled     *bool
	PasswordHash *string
	// ExpectHash makes the update apply only while this is still the password.
	ExpectHash string
	// Verified confirms the address, if it was not confirmed yet.
	Verified bool
	// provenOwner says the change was made by the person, through a mailbox they had
	// already confirmed before it.
	provenOwner bool
	At          time.Time
}

func (u Update) endsSessions() bool {
	return u.PasswordHash != nil || (u.Disabled != nil && *u.Disabled)
}

// revokesKeys reports whether the API keys the person created go too. A key outlives the
// session that created it, so whoever loses the access that let them create keys must not
// keep it through one. A person changing their own password proves who they are with the
// current one, and their keys stay. So does one who resets it through an address that was
// already confirmed. When it was not, somebody else may have opened the account with that
// address and left a key behind.
func (u Update) revokesKeys() bool {
	reset := u.PasswordHash != nil && u.ExpectHash == "" && !u.provenOwner
	return reset || (u.Disabled != nil && *u.Disabled) || (u.Role != nil && *u.Role != RoleOwner)
}

// endsAssistants reports whether the assistants the person connected go too, which is when
// their keys would. A new role is not a reason: an assistant reads by the role of the moment.
func (u Update) endsAssistants() bool {
	u.Role = nil
	return u.revokesKeys()
}

// removesOwner reports whether the update takes an active owner away.
func (u Update) removesOwner(user *User) bool {
	if user.Role != RoleOwner || user.DisabledAt != nil {
		return false
	}
	return (u.Disabled != nil && *u.Disabled) || (u.Role != nil && *u.Role != RoleOwner)
}

func (u Update) apply(user *User) {
	if u.Name != nil {
		user.Name = *u.Name
	}
	if u.Role != nil {
		user.Role = *u.Role
	}
	if u.PasswordHash != nil {
		user.PasswordHash = *u.PasswordHash
	}
	if u.Verified && user.VerifiedAt == nil {
		at := u.At
		user.VerifiedAt = &at
	}
	if u.Disabled != nil {
		switch {
		case !*u.Disabled:
			user.DisabledAt = nil
		case user.DisabledAt == nil:
			at := u.At
			user.DisabledAt = &at
		}
	}
	user.UpdatedAt = u.At
}

// Store keeps users and sessions.
type Store interface {
	SSOStore
	AssistantStore
	HasUsers(ctx context.Context) (bool, error)
	// CreateFirstUser stores the user only while there is none, or ErrAlreadySetUp.
	CreateFirstUser(ctx context.Context, user *User) error
	// CreateUser stores a user, or ErrEmailTaken.
	CreateUser(ctx context.Context, user *User) error
	// DeleteUser removes a user of one account, whoever they are. It exists to undo a
	// signup that stopped halfway; people are deactivated, so that what they signed keeps
	// its author.
	DeleteUser(ctx context.Context, ownerID, userID string) error
	// UserByEmail finds a user by normalized email, deactivated or not, or ErrNoUser.
	UserByEmail(ctx context.Context, email string) (*User, error)
	Users(ctx context.Context, ownerID string) ([]*User, error)
	// UpdateUser changes a user of one account and, with the same transaction, ends
	// their sessions and revokes the API keys they created when the change calls for it.
	// It answers ErrNoUser, ErrLastOwner, or ErrWrongPassword when ExpectHash is no longer
	// the password.
	UpdateUser(ctx context.Context, ownerID, userID string, change Update) (*Updated, error)
	// SaveLink stores a link in place of the user's previous one for the same purpose,
	// and forgets the expired ones.
	SaveLink(ctx context.Context, link *Link, now time.Time) error
	// LinkExists answers ErrLinkInvalid unless the link could be used now.
	LinkExists(ctx context.Context, tokenHash string, purpose Purpose, now time.Time) error
	// UseLink spends a link and changes its user, all or nothing. It answers
	// ErrLinkInvalid when the link cannot be used, or its user was deactivated.
	UseLink(ctx context.Context, tokenHash string, purpose Purpose, change Update) (*Updated, error)
	// SavePendingFactor keeps a sealed secret until a code proves that the person has it.
	SavePendingFactor(ctx context.Context, userID, sealed string) error
	// EnableFactor turns the pending secret of user, as it was read, into the factor. It
	// stores the recovery codes and ends every session but one, or answers ErrCodeInvalid.
	EnableFactor(ctx context.Context, user *User, step int64, codeHashes []string, keepSession string, at time.Time) error
	// RemoveFactor turns the factor off and forgets its codes, or answers ErrNoUser.
	RemoveFactor(ctx context.Context, ownerID, userID string, at time.Time) error
	// SpendStep and SpendRecoveryCode accept a code once, and answer ErrCodeInvalid after.
	SpendStep(ctx context.Context, userID string, step int64) error
	SpendRecoveryCode(ctx context.Context, userID, codeHash string) error
	// OwnKey records who created an API key, or answers ErrNoSession if the person is no
	// longer active with this role and this password.
	OwnKey(ctx context.Context, user *User, keyID string) error

	// CreateSession stores a session if the user is still active and passwordHash is
	// still their password, or ErrInvalidCredentials.
	CreateSession(ctx context.Context, session *Session, passwordHash string) error
	// Session finds the unexpired session of an active user, or ErrNoSession. One opened
	// with a password does not count where the account requires its provider, except for
	// an owner.
	Session(ctx context.Context, tokenHash string, now time.Time) (*Session, *User, error)
	RenewSession(ctx context.Context, tokenHash string, expiresAt time.Time) error
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
}

func validateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if len(name) > maxNameLen {
		return "", fmt.Errorf("%w: the name must be at most %d characters", ErrInvalidUser, maxNameLen)
	}
	// The name signs resolutions and closes, so it has to be one readable line.
	if !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", fmt.Errorf("%w: the name has characters that cannot be printed", ErrInvalidUser)
	}
	return name, nil
}

func validateEmail(email string) (string, error) {
	email = billing.NormalizeEmail(email)
	if !billing.ValidEmail(email) {
		return "", fmt.Errorf("%w: enter a valid email address, like name@company.com", ErrInvalidUser)
	}
	return email, nil
}

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordChars || len(password) > MaxPasswordBytes {
		return ErrPasswordLength
	}
	return nil
}
