package consoleauth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/sirupsen/logrus"
	"golang.org/x/oauth2"
)

const (
	googleIssuer  = "https://accounts.google.com"
	microsoftHost = "login.microsoftonline.com"
	// microsoftPersonal is the tenant of every personal Microsoft account.
	microsoftPersonal = "9188040d-6c67-4c5b-b112-36a304b66dad"
)

// BeginSSO starts a corporate sign-in for whoever has this email. It returns where to send
// the browser and the secret that the same browser has to bring back.
func (s *Service) BeginSSO(ctx context.Context, email string) (target, browser string, err error) {
	if s.sso.ConsoleURL == "" {
		return "", "", ErrNoSSO
	}
	if email, err = validateEmail(email); err != nil {
		return "", "", err
	}
	conn, err := s.store.SSOByDomain(ctx, emailDomain(email))
	if err != nil {
		return "", "", err
	}
	provider, _, err := s.discover(ctx, conn.Issuer)
	if err != nil {
		return "", "", err
	}
	client, err := s.oauth(provider, conn)
	if err != nil {
		return "", "", err
	}
	now := s.now().UTC()
	state, browser, nonce, verifier := newToken(), newToken(), newToken(), oauth2.GenerateVerifier()
	if err := s.store.SaveSSOLogin(ctx, &SSOLogin{StateHash: hashToken(state), BrowserHash: hashToken(browser),
		OwnerID: conn.OwnerID, Nonce: nonce, Verifier: verifier, ExpiresAt: now.Add(SSOLoginTTL)}, now); err != nil {
		return "", "", err
	}
	options := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("login_hint", email)}
	if conn.Issuer == googleIssuer {
		// It only picks the account to show. What counts is checked on the way back.
		options = append(options, oauth2.SetAuthURLParam("hd", conn.Domain))
	}
	return client.AuthCodeURL(state, options...), browser, nil
}

// SSOReturn is what came back from the provider, with the secret of the browser.
type SSOReturn struct {
	ConnectionID, Browser string
	State, Code, Issuer   string
}

// FinishSSO opens the session of whoever the provider confirmed.
func (s *Service) FinishSSO(ctx context.Context, back SSOReturn) (*Active, error) {
	now := s.now().UTC()
	login, err := s.store.TakeSSOLogin(ctx, hashToken(back.State), hashToken(back.Browser), now)
	if err != nil {
		return nil, err
	}
	conn, err := s.store.SSO(ctx, login.OwnerID)
	if errors.Is(err, ErrNoSSO) {
		return nil, ErrSSOExpired
	}
	if err != nil {
		return nil, err
	}
	// Each account has its own return address. An answer at the wrong one came from the
	// provider of somebody else, and its code must not reach this one.
	if connectionID(conn.OwnerID) != back.ConnectionID || (back.Issuer != "" && back.Issuer != conn.Issuer) {
		return nil, fmt.Errorf("%w: it answered at the address of another connection", ErrSSORefused)
	}
	if back.Code == "" {
		return nil, ErrSSORefused
	}
	who, err := s.identify(ctx, conn, login, back.Code)
	if err != nil {
		return nil, err
	}
	// A full account still lets in who is already there.
	if err := s.hasRoom(ctx, conn.OwnerID, ""); errors.Is(err, ErrUserLimit) {
		conn.DefaultRole = ""
	} else if err != nil {
		return nil, err
	}
	fresh := &User{ID: "usr_" + rand.Text(), Email: who.Email, Name: who.Name, Role: conn.DefaultRole, OwnerID: conn.OwnerID,
		PasswordHash: noPasswordTag + newToken(), VerifiedAt: &now, CreatedAt: now, UpdatedAt: now}
	token := newToken()
	session := &Session{TokenHash: hashToken(token), CSRFToken: newToken(), ViaSSO: true, CreatedAt: now, ExpiresAt: now.Add(SessionIdle)}
	if err := s.store.DeleteExpiredSessions(ctx, now); err != nil {
		return nil, err
	}
	user, err := s.store.OpenSSOSession(ctx, conn, who, fresh, session)
	if err != nil {
		return nil, err
	}
	return &Active{Token: token, CSRFToken: session.CSRFToken, ExpiresAt: session.ExpiresAt, ViaSSO: true, User: user}, nil
}

// identify trades the code for the provider's signed statement of who the person is.
func (s *Service) identify(ctx context.Context, conn *SSO, login *SSOLogin, code string) (who SSOIdentity, err error) {
	provider, _, err := s.discover(ctx, conn.Issuer)
	if err != nil {
		return who, err
	}
	client, err := s.oauth(provider, conn)
	if err != nil {
		return who, err
	}
	if client.ClientSecret, err = s.open(conn.clientSecret); err != nil {
		return who, fmt.Errorf("console: open the client secret: %w", err)
	}
	ctx = oidc.ClientContext(ctx, s.ssoClient())
	tokens, err := client.Exchange(ctx, code, oauth2.VerifierOption(login.Verifier))
	if err != nil {
		return who, fmt.Errorf("%w: %s", ErrSSORefused, exchangeFailure(err))
	}
	raw, _ := tokens.Extra("id_token").(string)
	statement, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: conn.ClientID, Now: s.now}).Verify(ctx, raw)
	if err != nil {
		return who, fmt.Errorf("%w: %v", ErrSSORefused, err)
	}
	if statement.Nonce != login.Nonce {
		return who, fmt.Errorf("%w: the statement is from another sign-in", ErrSSORefused)
	}
	var claims ssoClaims
	if err := statement.Claims(&claims); err != nil {
		return who, fmt.Errorf("%w: %v", ErrSSORefused, err)
	}
	return claims.identity(conn, statement.Subject)
}

// exchangeFailure says why a provider refused without repeating its whole answer in the log.
func exchangeFailure(err error) string {
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) {
		return fmt.Sprintf("status %d, %.80q", refused.Response.StatusCode, refused.ErrorCode)
	}
	return err.Error()
}

type ssoClaims struct {
	Email string `json:"email"`
	// EmailVerified is a boolean, except for the providers that send it as text.
	EmailVerified     any    `json:"email_verified"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
	HostedDomain      string `json:"hd"`
}

// identity decides whether the statement is about somebody of the company.
func (c ssoClaims) identity(conn *SSO, subject string) (SSOIdentity, error) {
	who := SSOIdentity{Subject: subject, Email: billing.NormalizeEmail(c.Email)}
	verified := c.EmailVerified == true || c.EmailVerified == "true"
	switch {
	case conn.Issuer == googleIssuer:
		// Anybody can open a personal Google account with a company address, and keep it
		// after leaving. Only hd says that the company manages the account.
		verified = verified && strings.EqualFold(c.HostedDomain, conn.Domain)
	case microsoftTenant(conn.Issuer) != "":
		// Microsoft does not say whether an email is verified. The issuer is one company's
		// directory, whose administrators write it, and the company proved the domain.
		if c.EmailVerified == nil {
			verified = true
		}
		if who.Email == "" {
			who.Email = billing.NormalizeEmail(c.PreferredUsername)
		}
	}
	if subject == "" || !verified || !billing.ValidEmail(who.Email) || emailDomain(who.Email) != conn.Domain {
		return SSOIdentity{}, ErrSSOEmail
	}
	who.Name, _ = validateName(c.Name)
	return who, nil
}

func emailDomain(email string) string { return email[strings.LastIndexByte(email, '@')+1:] }

// microsoftTenant returns the tenant of a Microsoft issuer, or nothing for the others.
func microsoftTenant(issuer string) string {
	u, err := url.Parse(issuer)
	if err != nil || !strings.EqualFold(u.Hostname(), microsoftHost) {
		return ""
	}
	tenant, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	return strings.ToLower(tenant)
}

// discover reads the provider's configuration, which has to name the very issuer it was
// asked for. It returns the issuer as the provider writes it: people leave out or add the
// slash at the end.
func (s *Service) discover(ctx context.Context, issuer string) (*oidc.Provider, string, error) {
	u, err := s.ssoURL(issuer)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, "", fmt.Errorf("%w: it must be a public address that starts with https://", ErrSSOIssuer)
	}
	switch microsoftTenant(issuer) {
	case "common", "organizations", "consumers", microsoftPersonal:
		return nil, "", fmt.Errorf("%w: use the directory (tenant) ID of the company, not the address shared by all of them", ErrSSOIssuer)
	}
	ctx = oidc.ClientContext(ctx, s.ssoClient())
	bare := strings.TrimRight(issuer, "/")
	var failure error
	for _, candidate := range []string{issuer, bare, bare + "/"} {
		provider, err := oidc.NewProvider(ctx, candidate)
		if err == nil {
			return provider, candidate, nil
		}
		if failure == nil {
			failure = err
		}
	}
	logrus.WithError(failure).WithField("issuer_host", u.Hostname()).Warn("console: could not read a sign-in provider")
	return nil, "", ErrSSOIssuer
}

// oauth describes this account's client of the provider, without its secret.
func (s *Service) oauth(provider *oidc.Provider, conn *SSO) (*oauth2.Config, error) {
	endpoint := provider.Endpoint()
	// The browser is sent to the first one. It is as untrusted as the issuer.
	for _, address := range []string{endpoint.AuthURL, endpoint.TokenURL} {
		if _, err := s.ssoURL(address); err != nil {
			return nil, fmt.Errorf("%w: it names an address that is not public or not https", ErrSSOIssuer)
		}
	}
	var offers struct {
		Methods []string `json:"token_endpoint_auth_methods_supported"`
	}
	if err := provider.Claims(&offers); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSSOIssuer, err)
	}
	// Said here because the library would otherwise try both, and a code works once.
	endpoint.AuthStyle = oauth2.AuthStyleInHeader
	if !slices.Contains(offers.Methods, "client_secret_basic") && slices.Contains(offers.Methods, "client_secret_post") {
		endpoint.AuthStyle = oauth2.AuthStyleInParams
	}
	return &oauth2.Config{ClientID: conn.ClientID, Endpoint: endpoint, RedirectURL: s.SSOReturnURL(conn.OwnerID),
		Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}, nil
}
