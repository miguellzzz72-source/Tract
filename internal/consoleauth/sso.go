package consoleauth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/netguard"
)

// Corporate sign-in. An account names its own OpenID Connect provider and proves that it
// owns the email domain of its people. The rules that keep accounts apart:
//
//   - A domain counts only after a DNS record proved it, and for one account at a time.
//   - A provider only ever signs in people of the account that configured it.
//   - A person is the provider's identifier. The email finds them once, the first time.
//   - Each account has its own return address, so that one account's provider cannot pass
//     along a sign-in that was meant for another's.
//   - Owners keep their password. A provider that is down locks nobody out for good.

const (
	// SSOSessionMax is shorter than SessionMax: the provider only says that a person left
	// the company when they sign in again.
	SSOSessionMax = 12 * time.Hour
	// SSOLoginTTL is how long somebody has to come back from the provider.
	SSOLoginTTL = 10 * time.Minute

	ssoTimeout    = 10 * time.Second
	ssoMaxBody    = 1 << 20
	dnsTimeout    = 5 * time.Second
	domainRecord  = "_tract."
	domainPrefix  = "tract-verification="
	maxSSOField   = 500
	noPasswordTag = "!"
)

var (
	ErrNoSSO          = errors.New("corporate sign-in is not set up")
	ErrSSOUnavailable = errors.New("this deployment does not know its public address; set console.url to use corporate sign-in")
	ErrSSOChanged     = errors.New("somebody else changed the corporate sign-in meanwhile; reload and try again")
	ErrSSOIssuer      = errors.New("could not read the configuration of this provider; check its address")
	ErrSSOSecret      = errors.New("a new provider or client needs its client secret")
	ErrSSOUntested    = errors.New("sign in through the provider once before making it the only way in")
	ErrDomainPending  = errors.New("the DNS record was not found yet; it can take a while to show up")
	ErrDomainTaken    = errors.New("another account already uses this domain")
	ErrSSOLastWay     = errors.New("no active owner has a password; set one first, or nobody could get back in")
	// ErrSSORequired is answered only when the password was right.
	ErrSSORequired = errors.New("your company asks you to sign in with its own login")

	// What may go wrong on the way back from the provider.
	ErrSSOExpired    = errors.New("the sign-in took too long or was started in another browser")
	ErrSSORefused    = errors.New("the provider did not confirm the sign-in")
	ErrSSOEmail      = errors.New("the provider did not confirm an email of the company's domain")
	ErrSSOUnknown    = errors.New("nobody registered this person in Tract")
	ErrSSODisabled   = errors.New("this person was deactivated in Tract")
	ErrSSOOtherOwner = errors.New("this email belongs to another account")
	ErrSSOMismatch   = errors.New("this email is linked to a different person in the provider")
)

// SSOConfig is what corporate sign-in takes from the deployment.
type SSOConfig struct {
	// ConsoleURL is the console's public address, ending in "/app/". Empty turns corporate
	// sign-in off. It is never taken from a request.
	ConsoleURL string
	// AllowPrivate lets the provider be on a private network, or on this machine without
	// TLS. It is for a deployment whose accounts are all trusted.
	AllowPrivate bool
	// LookupTXT reads DNS. Nil uses the system's resolver.
	LookupTXT func(ctx context.Context, name string) ([]string, error)
}

// SSO is the corporate sign-in of one account.
type SSO struct {
	OwnerID      string `json:"-"`
	Issuer       string `json:"issuer"`
	ClientID     string `json:"client_id"`
	clientSecret string
	Domain       string `json:"domain"`
	domainToken  string
	// DomainVerifiedAt is when the DNS record was found. Nobody signs in before that.
	DomainVerifiedAt *time.Time `json:"domain_verified_at,omitempty"`
	DefaultRole      Role       `json:"default_role"`
	// Required leaves the password to owners only.
	Required bool `json:"required"`
	// TestedAt is when somebody first signed in with this configuration.
	TestedAt  *time.Time `json:"tested_at,omitempty"`
	revision  int64
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RecordName and RecordValue are the DNS record that proves the domain.
func (c *SSO) RecordName() string  { return domainRecord + c.Domain }
func (c *SSO) RecordValue() string { return domainPrefix + c.domainToken }

// SSOChange is the whole configuration, as an owner writes it.
type SSOChange struct {
	Issuer   string
	ClientID string
	// ClientSecret may be empty to keep the stored one, while issuer and client stay.
	ClientSecret string
	Domain       string
	DefaultRole  Role
	Required     bool
}

// SSOLogin is a sign-in that left for the provider.
type SSOLogin struct {
	StateHash, BrowserHash string
	OwnerID                string
	Nonce, Verifier        string
	ExpiresAt              time.Time
}

// SSOIdentity is who the provider says came back.
type SSOIdentity struct {
	Subject, Email, Name string
}

// SSOStore keeps the corporate sign-ins.
type SSOStore interface {
	// SSO finds the configuration of an account, or ErrNoSSO.
	SSO(ctx context.Context, ownerID string) (*SSO, error)
	// SSOByDomain finds the one that proved a domain, or ErrNoSSO.
	SSOByDomain(ctx context.Context, domain string) (*SSO, error)
	// HasSSO reports whether any account proved a domain.
	HasSSO(ctx context.Context) (bool, error)
	// SaveSSO stores conn over the revision it was read at, zero for a new one, or answers
	// ErrSSOChanged. relink forgets who the people are in the provider and ends the
	// sessions it opened, or answers ErrSSOLastWay.
	SaveSSO(ctx context.Context, conn *SSO, relink bool) error
	// VerifySSODomain marks the domain of conn as proved, or answers ErrDomainTaken.
	VerifySSODomain(ctx context.Context, conn *SSO, at time.Time) error
	// DeleteSSO removes the configuration and ends the sessions it opened, or answers
	// ErrSSOLastWay.
	DeleteSSO(ctx context.Context, ownerID string) error
	SaveSSOLogin(ctx context.Context, login *SSOLogin, now time.Time) error
	// TakeSSOLogin spends a sign-in that this browser started, or answers ErrSSOExpired.
	TakeSSOLogin(ctx context.Context, stateHash, browserHash string, now time.Time) (*SSOLogin, error)
	// OpenSSOSession finds, links or creates the person and stores their session, all or
	// nothing and only while conn is still the configuration. fresh is who is created when
	// the account takes people nobody registered.
	OpenSSOSession(ctx context.Context, conn *SSO, who SSOIdentity, fresh *User, session *Session) (*User, error)
	// UnlinkSSO forgets who a person is in the provider, or answers ErrNoUser.
	UnlinkSSO(ctx context.Context, ownerID, userID string) error
}

// SSOAvailable reports whether the sign-in page should offer it.
func (s *Service) SSOAvailable(ctx context.Context) (bool, error) {
	if s.sso.ConsoleURL == "" {
		return false, nil
	}
	return s.store.HasSSO(ctx)
}

// SSO reads the configuration of an account, or ErrNoSSO.
func (s *Service) SSO(ctx context.Context, ownerID string) (*SSO, error) {
	return s.store.SSO(ctx, ownerID)
}

// SaveSSO sets up the corporate sign-in of an account. The provider is read before anything
// is stored, so a wrong address is refused here and not to the first person who signs in.
func (s *Service) SaveSSO(ctx context.Context, ownerID string, change SSOChange) (*SSO, error) {
	if s.sso.ConsoleURL == "" {
		return nil, ErrSSOUnavailable
	}
	change, err := cleanSSO(change)
	if err != nil {
		return nil, err
	}
	old, err := s.store.SSO(ctx, ownerID)
	if err != nil && !errors.Is(err, ErrNoSSO) {
		return nil, err
	}
	provider, issuer, err := s.discover(ctx, change.Issuer)
	if err != nil {
		return nil, err
	}
	if _, err := s.oauth(provider, &SSO{}); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	conn := &SSO{OwnerID: ownerID, Issuer: issuer, ClientID: change.ClientID, Domain: change.Domain,
		domainToken: rand.Text(), DefaultRole: change.DefaultRole, Required: change.Required, CreatedAt: now, UpdatedAt: now}
	relink := false
	if old != nil {
		conn.CreatedAt, conn.revision = old.CreatedAt, old.revision
		if old.Domain == conn.Domain {
			conn.domainToken, conn.DomainVerifiedAt = old.domainToken, old.DomainVerifiedAt
		}
		// The secret belongs to a client of a provider. Sent to another address, it would
		// be given away by whoever changed the address.
		sameClient := old.Issuer == conn.Issuer && old.ClientID == conn.ClientID
		if sameClient {
			conn.clientSecret = old.clientSecret
		}
		if relink = !sameClient || old.Domain != conn.Domain; !relink {
			conn.TestedAt = old.TestedAt
		}
	}
	if change.ClientSecret != "" {
		if conn.clientSecret, err = s.seal(change.ClientSecret); err != nil {
			return nil, fmt.Errorf("console: %w", err)
		}
	}
	if conn.clientSecret == "" {
		return nil, ErrSSOSecret
	}
	if conn.Required && (conn.TestedAt == nil || conn.DomainVerifiedAt == nil) {
		return nil, ErrSSOUntested
	}
	if err := s.store.SaveSSO(ctx, conn, relink); err != nil {
		return nil, err
	}
	return conn, nil
}

func cleanSSO(change SSOChange) (SSOChange, error) {
	change.Issuer = strings.TrimSpace(change.Issuer)
	change.ClientID = strings.TrimSpace(change.ClientID)
	change.ClientSecret = strings.TrimSpace(change.ClientSecret)
	change.Domain = strings.ToLower(strings.Trim(strings.TrimSpace(change.Domain), "@."))
	switch {
	case change.ClientID == "" || max(len(change.Issuer), len(change.ClientID), len(change.ClientSecret)) > maxSSOField:
		return change, fmt.Errorf("%w: issuer and client_id are required, with at most %d characters", ErrInvalidUser, maxSSOField)
	case !strings.Contains(change.Domain, ".") || !billing.ValidEmail("a@"+change.Domain):
		return change, fmt.Errorf("%w: enter the domain of the company's email, like empresa.com.br", ErrInvalidUser)
	case change.DefaultRole != "" && change.DefaultRole != RoleViewer && change.DefaultRole != RoleFinance:
		return change, fmt.Errorf("%w: default_role must be empty, finance or viewer", ErrInvalidUser)
	}
	return change, nil
}

// VerifySSODomain looks for the DNS record that proves the domain.
func (s *Service) VerifySSODomain(ctx context.Context, ownerID string) (*SSO, error) {
	conn, err := s.store.SSO(ctx, ownerID)
	if err != nil || conn.DomainVerifiedAt != nil {
		return conn, err
	}
	lookup, cancel := context.WithTimeout(ctx, dnsTimeout)
	defer cancel()
	// The dot at the end keeps the resolver from trying the server's own domains.
	records, err := s.lookupTXT(lookup, conn.RecordName()+".")
	if err != nil || !slices.ContainsFunc(records, func(r string) bool { return strings.TrimSpace(r) == conn.RecordValue() }) {
		return nil, ErrDomainPending
	}
	at := s.now().UTC()
	if err := s.store.VerifySSODomain(ctx, conn, at); err != nil {
		return nil, err
	}
	conn.DomainVerifiedAt = &at
	return conn, nil
}

func (s *Service) lookupTXT(ctx context.Context, name string) ([]string, error) {
	if s.sso.LookupTXT != nil {
		return s.sso.LookupTXT(ctx, name)
	}
	return net.DefaultResolver.LookupTXT(ctx, name)
}

// DeleteSSO turns the corporate sign-in of an account off.
func (s *Service) DeleteSSO(ctx context.Context, ownerID string) error {
	return s.store.DeleteSSO(ctx, ownerID)
}

// UnlinkSSO lets the next person who signs in with this user's email become them. It is for
// an email whose identifier changed in the provider.
func (s *Service) UnlinkSSO(ctx context.Context, ownerID, userID string) error {
	return s.store.UnlinkSSO(ctx, ownerID, userID)
}

// SSOReturnURL is what the company registers in its provider. It is known before anything is
// set up, because most providers ask for it first.
func (s *Service) SSOReturnURL(ownerID string) string {
	if s.sso.ConsoleURL == "" {
		return ""
	}
	return strings.TrimSuffix(s.sso.ConsoleURL, "app/") + "console/auth/sso/callback/" + connectionID(ownerID)
}

// connectionID names an account in its return address. It is not a secret.
func connectionID(ownerID string) string { return hashToken("sso:" + ownerID)[:24] }

// ConsoleURL is where a sign-in ends.
func (s *Service) ConsoleURL() string { return s.sso.ConsoleURL }

// HasPassword reports whether the person has a way in besides the company's provider.
func (u *User) HasPassword() bool { return !strings.HasPrefix(u.PasswordHash, noPasswordTag) }

// refusesPassword reports whether the account wants this person to use its provider.
func (s *Service) refusesPassword(ctx context.Context, user *User) (bool, error) {
	if user.Role == RoleOwner {
		return false, nil
	}
	conn, err := s.store.SSO(ctx, user.OwnerID)
	if errors.Is(err, ErrNoSSO) {
		return false, nil
	}
	return err == nil && conn.Required, err
}

// takesNoPassword reports whether a person created without a password has another way in.
func (s *Service) takesNoPassword(ctx context.Context, ownerID string) bool {
	conn, err := s.store.SSO(ctx, ownerID)
	return err == nil && conn.DomainVerifiedAt != nil
}

// ssoURL checks an address that came from an account, or from its provider.
func (s *Service) ssoURL(raw string) (*url.URL, error) {
	u, err := netguard.ValidateURL(raw, nil, s.sso.AllowPrivate)
	if err != nil {
		return nil, err
	}
	local := s.sso.AllowPrivate && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
	if u.Scheme != "https" && !local {
		return nil, fmt.Errorf("%s is not https", u.Hostname())
	}
	return u, nil
}

// ssoClient talks to a provider that an account chose: public addresses only, over TLS,
// and never more than a little.
func (s *Service) ssoClient() *http.Client {
	client := netguard.NewClient(netguard.Options{Timeout: ssoTimeout, MaxRedirects: 2, AllowPrivate: s.sso.AllowPrivate})
	client.Transport = ssoTransport{next: client.Transport, check: s.ssoURL}
	return client
}

type ssoTransport struct {
	next  http.RoundTripper
	check func(string) (*url.URL, error)
}

func (t ssoTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if _, err := t.check(req.URL.String()); err != nil {
		return nil, err
	}
	res, err := t.next.RoundTrip(req)
	if err == nil {
		res.Body = http.MaxBytesReader(nil, res.Body, ssoMaxBody)
	}
	return res, err
}
