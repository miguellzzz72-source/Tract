package billing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// MaxSignupTextLen bounds the free-text fields a self-serve signup stores.
const MaxSignupTextLen = 120

// Account is a self-serve customer record. The account id doubles as the
// billing owner: API keys, subscriptions and usage rows all reference it, so
// there is no second identity to keep in sync.
type Account struct {
	AccountID string    `json:"account_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name,omitempty"`
	Company   string    `json:"company,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// SignupRequest is what the public signup form posts.
type SignupRequest struct {
	Email   string `json:"email"`
	Name    string `json:"name"`
	Company string `json:"company"`
}

// NormalizeEmail lowercases and trims an address so "Maria@Example.com" and
// "maria@example.com" cannot both register.
func NormalizeEmail(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// ValidEmail reports whether the value is a plain, deliverable-looking address.
// It accepts only a bare address (no display name) and requires a dot in the
// domain: the signup form has no verification step yet, and "a@b" would create
// an account nobody can ever recover.
func ValidEmail(value string) bool {
	if value == "" || len(value) > 254 || strings.ContainsAny(value, " \t\r\n<>") {
		return false
	}
	addr, err := mail.ParseAddress(value)
	if err != nil || addr.Address != value || addr.Name != "" {
		return false
	}
	at := strings.LastIndex(value, "@")
	if at <= 0 || at == len(value)-1 {
		return false
	}
	domain := value[at+1:]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

// RegisterAccount validates and stores a new self-serve account. It does not
// touch API keys or subscriptions; those are orchestration owned by the API
// layer, which has the key store and the trial rules.
func (s *Service) RegisterAccount(ctx context.Context, req SignupRequest) (*Account, error) {
	email := NormalizeEmail(req.Email)
	if !ValidEmail(email) {
		return nil, fmt.Errorf("%w: enter a valid email address, like name@company.com", ErrInvalidRequest)
	}
	name := strings.TrimSpace(req.Name)
	company := strings.TrimSpace(req.Company)
	if len(name) > MaxSignupTextLen || len(company) > MaxSignupTextLen {
		return nil, fmt.Errorf("%w: name and company must be at most %d characters", ErrInvalidRequest, MaxSignupTextLen)
	}
	account := &Account{
		AccountID: newAccountID(),
		Email:     email,
		Name:      name,
		Company:   company,
		CreatedAt: s.now(),
	}
	if err := s.store.CreateAccount(ctx, account); err != nil {
		return nil, err
	}
	return account, nil
}

// SignupEnabled reports whether this deployment accepts public signups.
func (s *Service) SignupEnabled() bool { return s.cfg.SignupEnabled }

// AccountPrefix starts every self-serve account id. The API tells an account's key
// from the operator's by it, so it must not change while accounts exist.
const AccountPrefix = "acct_"

func newAccountID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf(AccountPrefix+"%d", time.Now().UnixNano())
	}
	return AccountPrefix + hex.EncodeToString(b[:])
}
