package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/sirupsen/logrus"
)

// Corporate sign-in: an owner sets it up, and their people come in through the company's own
// provider. The rules are in consoleauth/sso.go.

// ssoLimitAddress is how many sign-ins an address may start per hour. A whole office may
// share one.
const ssoLimitAddress = 200

func newSSOLimits() *linkLimits {
	l := newLinkLimits()
	l.address = newAllowance(ssoLimitAddress, ssoLimitAddress)
	return l
}

// BeginConsoleSSO tells the console where to send somebody to sign in.
func (r consoleRoutes) BeginConsoleSSO(c *gin.Context) {
	var req struct {
		Email string `json:"email"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	if !r.sso.take(r.sso.address, clientNetwork(r.clientIP(c))) {
		respondCode(c, apierror.ErrGenRateLimited, "too many attempts; wait a few minutes and try again", nil)
		return
	}
	target, secret, err := r.console.BeginSSO(c.Request.Context(), req.Email)
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	authz.SetSSOCookie(c, secret, consoleauth.SSOLoginTTL)
	c.JSON(http.StatusOK, gin.H{"url": target})
}

// ssoFailures are the reasons the console explains to a person who came back without a
// session. Only their names go in the address.
var ssoFailures = []struct {
	err  error
	name string
}{
	{consoleauth.ErrSSOExpired, "expirou"},
	{consoleauth.ErrSSOEmail, "email"},
	{consoleauth.ErrSSOUnknown, "sem-cadastro"},
	{consoleauth.ErrSSODisabled, "desativado"},
	{consoleauth.ErrSSOOtherOwner, "outra-conta"},
	{consoleauth.ErrSSOMismatch, "outra-pessoa"},
	{consoleauth.ErrSSORefused, "recusado"},
	{consoleauth.ErrSSOIssuer, "provedor"},
}

// FinishConsoleSSO receives who comes back from a provider. A browser is what calls it, so
// it answers with the console either way.
func (r consoleRoutes) FinishConsoleSSO(c *gin.Context) {
	console := r.console.ConsoleURL()
	if console == "" {
		respondConsoleError(c, consoleauth.ErrNoSSO)
		return
	}
	secret := authz.SSOCookie(c)
	authz.SetSSOCookie(c, "", 0)
	// The address of this page carries the code. No other page needs to know it.
	c.Header("Referrer-Policy", "no-referrer")
	active, err := r.console.FinishSSO(c.Request.Context(), consoleauth.SSOReturn{
		ConnectionID: c.Param("connection"), Browser: secret,
		State: c.Query("state"), Code: c.Query("code"), Issuer: c.Query("iss"),
	})
	if err != nil {
		failure := "falhou"
		for _, known := range ssoFailures {
			if errors.Is(err, known.err) {
				failure = known.name
				break
			}
		}
		entry := logrus.WithError(err).WithFields(logrus.Fields{"client_ip": r.clientIP(c), "reason": failure})
		if failure == "falhou" {
			entry.Error("console: corporate sign-in failed")
		} else {
			entry.Warn("console: corporate sign-in refused")
		}
		notAudited(c)
		c.Redirect(http.StatusSeeOther, console+"#/login-da-empresa/"+failure)
		return
	}
	logrus.WithField("user_id", active.User.ID).Info("console: signed in through the company's provider")
	r.giveSession(c, active)
	c.Redirect(http.StatusSeeOther, console)
}

// ssoResponse is the configuration without its secret, and what the owner has to copy to
// the provider and to the DNS.
func (r consoleRoutes) ssoResponse(ownerID string, conn *consoleauth.SSO) gin.H {
	out := gin.H{"return_url": r.console.SSOReturnURL(ownerID), "connection": conn}
	if conn != nil {
		out["dns_record"] = gin.H{"type": "TXT", "name": conn.RecordName(), "value": conn.RecordValue()}
	}
	return out
}

// GetConsoleSSO shows the corporate sign-in of the caller's account. An empty return_url
// says that the deployment does not know its own address yet.
func (r consoleRoutes) GetConsoleSSO(c *gin.Context) {
	owner, _, ok := requireUserAdmin(c)
	if !ok {
		return
	}
	conn, err := r.console.SSO(c.Request.Context(), owner)
	if err != nil && !errors.Is(err, consoleauth.ErrNoSSO) {
		respondConsoleError(c, err)
		return
	}
	c.JSON(http.StatusOK, r.ssoResponse(owner, conn))
}

// SaveConsoleSSO sets up the corporate sign-in of the caller's account.
func (r consoleRoutes) SaveConsoleSSO(c *gin.Context) {
	owner, actor, ok := requireUserAdmin(c)
	if !ok || r.refuseUnverified(c) || !r.mayUseCompanyLogin(c) {
		return
	}
	var req struct {
		Issuer       string           `json:"issuer"`
		ClientID     string           `json:"client_id"`
		ClientSecret string           `json:"client_secret"`
		Domain       string           `json:"domain"`
		DefaultRole  consoleauth.Role `json:"default_role"`
		Required     bool             `json:"required"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	conn, err := r.console.SaveSSO(c.Request.Context(), owner, consoleauth.SSOChange{
		Issuer: req.Issuer, ClientID: req.ClientID, ClientSecret: req.ClientSecret, Domain: req.Domain,
		DefaultRole: req.DefaultRole, Required: req.Required})
	r.answerSSO(c, owner, actor, conn, err, "console: corporate sign-in saved")
}

// VerifyConsoleSSO looks for the DNS record that proves the domain.
func (r consoleRoutes) VerifyConsoleSSO(c *gin.Context) {
	owner, actor, ok := requireUserAdmin(c)
	if !ok {
		return
	}
	conn, err := r.console.VerifySSODomain(c.Request.Context(), owner)
	r.answerSSO(c, owner, actor, conn, err, "console: domain of the corporate sign-in verified")
}

func (r consoleRoutes) answerSSO(c *gin.Context, owner, actor string, conn *consoleauth.SSO, err error, message string) {
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	logrus.WithFields(logrus.Fields{"by": actorName(actor), "owner_id": owner, "domain": conn.Domain,
		"issuer": conn.Issuer, "required": conn.Required, "default_role": conn.DefaultRole}).Info(message)
	audited(c, "", conn.Domain, "issuer", conn.Issuer, "default_role", string(conn.DefaultRole), "password_off", yes(conn.Required))
	c.JSON(http.StatusOK, r.ssoResponse(owner, conn))
}

// DeleteConsoleSSO turns the corporate sign-in of the caller's account off.
func (r consoleRoutes) DeleteConsoleSSO(c *gin.Context) {
	owner, actor, ok := requireUserAdmin(c)
	if !ok {
		return
	}
	if err := r.console.DeleteSSO(c.Request.Context(), owner); err != nil {
		respondConsoleError(c, err)
		return
	}
	logrus.WithFields(logrus.Fields{"by": actorName(actor), "owner_id": owner}).Info("console: corporate sign-in removed")
	c.Status(http.StatusNoContent)
}

// unlinkSSO forgets who a colleague is in the provider.
func (r consoleRoutes) unlinkSSO(c *gin.Context, owner, actor, id string, on, mixed bool) {
	if on || mixed {
		respondCode(c, apierror.ErrGenValidation, "sso_linked can only be false, and is sent alone", nil)
		return
	}
	if err := r.console.UnlinkSSO(c.Request.Context(), owner, id); err != nil {
		respondConsoleError(c, err)
		return
	}
	logrus.WithFields(logrus.Fields{"by": actorName(actor), "user_id": id}).Info("console: unlinked from the company's provider")
	audited(c, id, r.personName(c, owner, id), "company_login", "unlinked")
	c.Status(http.StatusNoContent)
}
