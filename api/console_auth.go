package api

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// The console's own routes: signing in, the session, and who else may sign in. What the
// console shows comes from the same endpoints an integration uses, with the session as
// the principal; see middleware.authenticateSession.

// consoleRoutes is the API plus the login limits, which live as long as the router.
type consoleRoutes struct {
	Api
	limits *loginLimits
	// sso counts the sign-ins sent to a provider per address: each one makes this server
	// call another.
	sso *linkLimits
}

func (a Api) registerConsoleRoutes(router *gin.Engine) {
	r := consoleRoutes{Api: a, limits: newLoginLimits(), sso: newSSOLimits()}
	group := router.Group("/console", r.requireConsole)

	group.GET("/auth/status", r.GetConsoleStatus)
	group.POST("/auth/bootstrap", r.BootstrapConsole)
	group.POST("/auth/login", r.LoginConsole)
	group.POST("/auth/signup", r.limitSignups(), r.SignupConsole)
	group.POST("/auth/forgot", r.ForgotConsolePassword)
	group.POST("/auth/reset", r.ResetConsolePassword)
	group.POST("/auth/verify", r.VerifyConsoleEmail)
	group.POST("/auth/verify/resend", r.ResendConsoleVerification)
	group.POST("/auth/second-factor", r.BeginConsoleFactor)
	group.POST("/auth/second-factor/enable", r.EnableConsoleFactor)
	group.POST("/auth/second-factor/disable", r.DisableConsoleFactor)
	group.POST("/auth/logout", r.LogoutConsole)
	group.GET("/auth/me", r.GetConsoleMe)
	group.POST("/auth/password", r.ChangeConsolePassword)

	group.POST("/auth/sso", r.BeginConsoleSSO)
	group.GET("/auth/sso/callback/:connection", r.FinishConsoleSSO)
	group.GET("/sso", r.GetConsoleSSO)
	group.PUT("/sso", r.SaveConsoleSSO)
	group.DELETE("/sso", r.DeleteConsoleSSO)
	group.POST("/sso/verify", r.VerifyConsoleSSO)

	group.GET("/activity", r.ListConsoleActivity)
	group.GET("/activity.csv", r.ExportConsoleActivity)

	group.GET("/export", r.DownloadConsoleAccount)

	group.GET("/users", r.ListConsoleUsers)
	group.POST("/users", r.CreateConsoleUser)
	group.PUT("/users/:id", r.UpdateConsoleUser)

	group.GET("/assistants", r.ListConsoleAssistants)
	group.GET("/assistants/request", r.GetAssistantRequest)
	group.POST("/assistants", r.AnswerAssistantRequest)
	group.DELETE("/assistants/:id", r.DisconnectConsoleAssistant)

	r.registerNoticeRoutes(group)
}

func (r consoleRoutes) requireConsole(c *gin.Context) {
	if r.console == nil {
		respondCode(c, apierror.ErrConUnavailable, "the console is not available in this deployment", nil)
		c.Abort()
	}
}

// bindConsoleJSON reads a body that must say it is JSON. A page of another site can post
// a form without asking, but not this content type, so it cannot sign a visitor in as
// somebody else.
func bindConsoleJSON(c *gin.Context, dst any) bool {
	if c.ContentType() != "application/json" {
		respondCode(c, apierror.ErrGenMalformedRequest, "Content-Type must be application/json", nil)
		return false
	}
	if err := c.ShouldBindJSON(dst); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, "the body is not the expected JSON", nil)
		return false
	}
	return true
}

func respondConsoleError(c *gin.Context, err error) {
	for _, known := range []struct {
		err  error
		code apierror.ErrorCode
	}{
		{consoleauth.ErrInvalidCredentials, apierror.ErrAuthInvalidCredentials},
		{consoleauth.ErrWrongPassword, apierror.ErrConWrongPassword},
		{consoleauth.ErrPasswordLength, apierror.ErrConPasswordInvalid},
		{consoleauth.ErrInvalidUser, apierror.ErrGenValidation},
		{consoleauth.ErrEmailTaken, apierror.ErrConEmailTaken},
		{consoleauth.ErrNoUser, apierror.ErrConUserNotFound},
		{consoleauth.ErrUserLimit, apierror.ErrBillPlanLimit},
		{consoleauth.ErrLastOwner, apierror.ErrConLastOwner},
		{consoleauth.ErrAlreadySetUp, apierror.ErrConAlreadySetUp},
		{consoleauth.ErrBusy, apierror.ErrConBusy},
		{consoleauth.ErrLinkInvalid, apierror.ErrConLinkInvalid},
		{consoleauth.ErrCodeRequired, apierror.ErrConCodeRequired},
		{consoleauth.ErrCodeInvalid, apierror.ErrConCodeInvalid},
		{consoleauth.ErrFactorOn, apierror.ErrConFactorOn},
		{consoleauth.ErrNoAssistant, apierror.ErrConAssistantNotFound},
		{consoleauth.ErrNoSSO, apierror.ErrConSSONotFound},
		{consoleauth.ErrSSOUnavailable, apierror.ErrConSSOUnavailable},
		{consoleauth.ErrSSORequired, apierror.ErrConSSORequired},
		{consoleauth.ErrSSOIssuer, apierror.ErrConSSOProvider},
		{consoleauth.ErrSSOSecret, apierror.ErrConSSOSecret},
		{consoleauth.ErrSSOUntested, apierror.ErrConSSOUntested},
		{consoleauth.ErrSSOChanged, apierror.ErrConSSOChanged},
		{consoleauth.ErrSSOLastWay, apierror.ErrConSSOLastWay},
		{consoleauth.ErrDomainPending, apierror.ErrConDomainPending},
		{consoleauth.ErrDomainTaken, apierror.ErrConDomainTaken},
	} {
		if errors.Is(err, known.err) {
			respondCode(c, known.code, err.Error(), nil)
			return
		}
	}
	logrus.WithError(err).Error("console: request failed")
	respondCode(c, apierror.ErrGenInternal, sanitizedInternalMessage, nil)
}

// hasMasterKey checks the key itself. With server.secure off nobody did it before the
// handler, and these routes must not be open even then.
func hasMasterKey(c *gin.Context) bool {
	if isMasterKeyRequest(c) {
		return true
	}
	conf, err := config.Fetch()
	return err == nil && conf != nil && conf.Server.SecretKey != "" &&
		subtle.ConstantTimeCompare([]byte(conf.Server.SecretKey), []byte(c.GetHeader(authz.KeyHeader))) == 1
}

// GetConsoleStatus tells the sign-in page whether to offer the first access instead.
func (r consoleRoutes) GetConsoleStatus(c *gin.Context) {
	pending, err := r.console.SetupRequired(c.Request.Context())
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	sso, err := r.console.SSOAvailable(c.Request.Context())
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	status := gin.H{"setup_required": pending, "signup_enabled": !pending && r.signupEnabled(),
		"email_enabled": r.consoleMail != nil, "sso_enabled": sso}
	if conf, err := config.Fetch(); err == nil && conf != nil && conf.Console.Support != "" {
		status["support"] = conf.Console.Support
	}
	if previewDeployment() {
		status["preview"] = true
	}
	c.JSON(http.StatusOK, status)
}

// previewDeployment says whether the operator marked this deployment as one to try.
func previewDeployment() bool {
	conf, err := config.Fetch()
	return err == nil && conf != nil && conf.Console.Preview
}

type consoleCredentials struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
	// Code is the second factor, from the app or a recovery code.
	Code string `json:"code"`
}

// BootstrapConsole creates the first user and signs them in.
func (r consoleRoutes) BootstrapConsole(c *gin.Context) {
	attempt, ok := r.limits.begin(c, r.clientIP(c), "")
	if !ok {
		return
	}
	if !hasMasterKey(c) {
		respondCode(c, apierror.ErrAuthMasterKeyRequired,
			"creating the first user needs the master key (server.secret_key) in "+authz.KeyHeader, nil)
		return
	}
	attempt.excuse()
	var req consoleCredentials
	if !bindConsoleJSON(c, &req) {
		return
	}
	user, err := r.console.Bootstrap(c.Request.Context(),
		consoleauth.NewUser{Email: req.Email, Name: req.Name, Password: req.Password})
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	logrus.WithField("user_id", user.ID).Info("console: first user created")
	_ = r.openSession(c, http.StatusCreated, consoleCredentials{Email: user.Email, Password: req.Password})
}

// LoginConsole signs somebody in.
func (r consoleRoutes) LoginConsole(c *gin.Context) {
	var req consoleCredentials
	if !bindConsoleJSON(c, &req) {
		return
	}
	attempt, ok := r.limits.begin(c, r.clientIP(c), req.Email)
	if !ok {
		return
	}
	if req.Code != "" && !r.limits.codeLeft(req.Email) {
		attempt.excuse()
		respondCode(c, apierror.ErrGenRateLimited, "too many wrong codes; wait an hour and try again", nil)
		return
	}
	switch err := r.openSession(c, http.StatusOK, req); {
	case err == nil:
		attempt.succeed()
	case errors.Is(err, consoleauth.ErrCodeInvalid):
		r.limits.wrongCode(req.Email)
	case !errors.Is(err, consoleauth.ErrInvalidCredentials):
		attempt.excuse()
	}
}

// openSession signs somebody in. It answers the request either way, and returns why it
// failed.
func (r consoleRoutes) openSession(c *gin.Context, status int, who consoleCredentials) error {
	ctx := c.Request.Context()
	active, err := r.console.LoginWithCode(ctx, who.Email, who.Password, who.Code)
	if err != nil {
		if errors.Is(err, consoleauth.ErrInvalidCredentials) {
			logrus.WithField("client_ip", r.clientIP(c)).Warn("console: sign-in refused")
		}
		respondConsoleError(c, err)
		return err
	}
	r.giveSession(c, active)
	c.JSON(status, r.sessionResponse(active))
	return nil
}

// giveSession puts a new session in the browser.
func (r consoleRoutes) giveSession(c *gin.Context, active *consoleauth.Active) {
	// The browser is about to forget the session it had, so nobody else should keep it.
	if old := authz.SessionToken(c); old != "" {
		if err := r.console.Logout(c.Request.Context(), old); err != nil {
			logrus.WithError(err).Warn("console: could not end the previous session")
		}
	}
	authz.SetSessionCookie(c, active.Token, active.ExpiresAt)
	auditedAs(c, active.User)
	if active.ViaSSO {
		audited(c, "", "", "with", "company login")
	}
}

// requireSession answers 401 when nobody is signed in, which includes the master key.
func requireSession(c *gin.Context) (*consoleauth.Active, bool) {
	active, ok := authz.ConsoleSession(c)
	if !ok {
		respondCode(c, apierror.ErrAuthSessionExpired, "sign in to the console first", nil)
	}
	return active, ok
}

// LogoutConsole ends the session of this browser.
func (r consoleRoutes) LogoutConsole(c *gin.Context) {
	if _, ok := requireSession(c); !ok {
		return
	}
	if err := r.console.Logout(c.Request.Context(), authz.SessionToken(c)); err != nil {
		respondConsoleError(c, err)
		return
	}
	authz.SetSessionCookie(c, "", time.Time{})
	c.Status(http.StatusNoContent)
}

// GetConsoleMe is what the console loads first: who is signed in, what they may do and
// how this deployment is set up.
func (r consoleRoutes) GetConsoleMe(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, r.sessionResponse(active))
}

// ChangeConsolePassword replaces the caller's password and ends all their sessions,
// this one included.
func (r consoleRoutes) ChangeConsolePassword(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok {
		return
	}
	var req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	attempt, ok := r.limits.begin(c, r.clientIP(c), active.User.Email)
	if !ok {
		return
	}
	err := r.console.ChangePassword(c.Request.Context(), active.User, req.Current, req.New)
	if !errors.Is(err, consoleauth.ErrWrongPassword) {
		attempt.excuse()
	}
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	logrus.WithField("user_id", active.User.ID).Info("console: password changed")
	authz.SetSessionCookie(c, "", time.Time{})
	c.Status(http.StatusNoContent)
}

func (r consoleRoutes) sessionResponse(active *consoleauth.Active) gin.H {
	deployment := gin.H{
		"candidate_source": "ledger",
		"billing_enabled":  r.billing != nil,
		"auth_disabled":    false,
		"email_enabled":    r.consoleMail != nil,
	}
	if previewDeployment() {
		deployment["preview"] = true
	}
	if conf, err := config.Fetch(); err == nil && conf != nil {
		// Accounts always match against the book they imported; see reconCandidates.
		if active.User.OwnerID != reconciliation.DefaultOwner ||
			strings.EqualFold(strings.TrimSpace(conf.Reconciliation.CandidateSource), "erp") {
			deployment["candidate_source"] = "erp"
		}
		deployment["auth_disabled"] = !conf.Server.Secure
	}
	return gin.H{
		"user":       active.User,
		"scopes":     active.User.Role.Scopes(),
		"csrf_token": active.CSRFToken,
		"expires_at": active.ExpiresAt,
		"via_sso":    active.ViaSSO,
		// Without a password there is nothing to change, and no second factor to turn on.
		"sso_only":   !active.User.HasPassword(),
		"deployment": deployment,
	}
}
