package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/sirupsen/logrus"
)

func (a Api) signupEnabled() bool { return a.billing != nil && a.billing.SignupEnabled() }

// SignupConsole creates a customer's account with a password: the account, the person
// who owns it and the trial, and leaves them signed in. Unlike POST /signup it hands out
// no API key. Whoever wants one creates it in the console, where it has a name and can be
// revoked.
//
// It is refused while the deployment has no user. The first one is the operator's, and
// needs the master key: a visitor must not get there before.
func (r consoleRoutes) SignupConsole(c *gin.Context) {
	if !r.signupEnabled() {
		respondCode(c, apierror.ErrBillUnavailable, "signup is not enabled in this deployment", nil)
		return
	}
	var req struct {
		consoleCredentials
		Company string `json:"company"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	ctx := c.Request.Context()
	pending, err := r.console.SetupRequired(ctx)
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	if pending {
		respondCode(c, apierror.ErrBillUnavailable, "signup opens after the operator creates the first user", nil)
		return
	}
	account, err := r.billing.PrepareAccount(billing.SignupRequest{Email: req.Email, Name: req.Name, Company: req.Company})
	if err != nil {
		r.respondBillingError(c, err)
		return
	}

	// The person first: that is where every refusal is. If the account then cannot be
	// stored, the person goes too, or their email would be taken by nothing.
	user, err := r.console.CreateUser(ctx, account.AccountID, consoleauth.NewUser{
		Email: req.Email, Name: req.Name, Role: consoleauth.RoleOwner, Password: req.Password})
	if err != nil {
		respondConsoleError(c, err)
		return
	}
	if err := r.billing.SaveAccount(ctx, account); err != nil {
		if undo := r.console.UndoCreate(ctx, user); undo != nil {
			logrus.WithError(undo).WithField("user_id", user.ID).Error("console: could not undo a signup")
		}
		if errors.Is(err, billing.ErrEmailTaken) {
			err = consoleauth.ErrEmailTaken
		}
		respondConsoleError(c, err)
		return
	}
	r.startSignupTrial(ctx, account.AccountID)
	if mail := r.consoleMail; mail != nil && mail.limits.take(mail.limits.email, user.Email) {
		mail.inBackground(func(ctx context.Context) error { return mail.sendVerify(ctx, r.console, user) })
	}
	r.pageSignup()
	logrus.WithField("account_id", account.AccountID).Info("console: account created")
	_ = r.openSession(c, http.StatusCreated, consoleCredentials{Email: user.Email, Password: req.Password})
}
