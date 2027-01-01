package api

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	coremodel "github.com/miguellzzz72-source/tract/model"
	"github.com/sirupsen/logrus"
)

// signupPage is the self-contained signup screen: embedded so the binary is
// the deployment and the page can never be missing at runtime.
//
//go:embed static/signup.html
var signupPage []byte

// signupKeyCreator is what signup needs from the API-key store. It is a
// function field so the handler can be tested without a database: production
// wires tract.CreateAPIKey, tests pass a recorder.
type signupKeyCreator func(ctx context.Context, name, ownerID string, scopes []string, expiresAt time.Time) (*coremodel.APIKey, error)

// SignupPagePath is both the page and the POST endpoint for self-serve
// accounts. It is exempt from X-Tract-Key auth for the same reason as the
// console page: a browser navigation cannot set a header, and creating the
// first account is the point where no key exists yet.
const SignupPagePath = "/signup"

// signupKeyTTL is how long the key issued at signup stays valid. One year
// keeps the value bounded; accounts can mint additional keys with the
// api-keys scope through POST /api-keys.
const signupKeyTTL = 365 * 24 * time.Hour

// signupKeyScopes is the least privilege the console needs: reconciliation
// for the console UI, billing for the plan panel, and api-keys so the account
// can create narrower keys for its own integrations and revoke one that leaked. The ledger
// is there because no key can be given a scope that the key creating it lacks.
var signupKeyScopes = []string{
	"reconciliation:read",
	"reconciliation:write",
	"billing:read",
	"billing:write",
	"api-keys:read",
	"api-keys:write",
	"api-keys:delete",
	"ledgers:read",
	"ledgers:write",
	"balances:read",
	"balances:write",
	"identities:read",
	"identities:write",
	"identities:delete",
	"transactions:read",
	"transactions:write",
	"webhooks:read",
	"webhooks:write",
	"webhooks:delete",
}

// registerSignupRoutes mounts the public signup page and its endpoint.
func (a Api) registerSignupRoutes(router *gin.Engine) {
	router.GET(SignupPagePath, a.SignupPage)
	router.POST(SignupPagePath, a.limitSignups(), a.Signup)
}

// SignupPage serves the self-contained signup screen.
func (a Api) SignupPage(c *gin.Context) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	_, _ = c.Writer.Write(signupPage)
}

// Signup creates an account, an API key and the one-time Pro trial, then
// returns everything the page needs to open the console. The API key is
// plaintext in this response only; every later lookup sees the hash.
//
// Signup is disabled unless billing.signup_enabled is set. The key it returns is
// owned by the new account, and that owner is what keeps its reconciliation data
// apart from everybody else's; see accountOwner.
func (a Api) Signup(c *gin.Context) {
	if a.billing == nil || !a.billing.SignupEnabled() {
		respondCode(c, apierror.ErrBillUnavailable, "signup is not enabled in this deployment", nil)
		return
	}

	var req billing.SignupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return
	}

	ctx := c.Request.Context()
	account, err := a.billing.RegisterAccount(ctx, req)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}

	creator := a.signupKeyCreate
	if creator == nil {
		if a.tract == nil {
			respondCode(c, apierror.ErrBillUnavailable, "signup cannot create API keys in this deployment", nil)
			return
		}
		creator = a.tract.CreateAPIKey
	}
	expiresAt := a.billing.Now().Add(signupKeyTTL)
	key, err := creator(ctx, "Self-serve signup", account.AccountID, append([]string(nil), signupKeyScopes...), expiresAt)
	if err != nil {
		respondError(c, err)
		return
	}

	sub, ent := a.startSignupTrial(ctx, account.AccountID)
	a.pageSignup()

	c.JSON(http.StatusCreated, gin.H{
		"account_id":   account.AccountID,
		"email":        account.Email,
		"name":         account.Name,
		"api_key":      key.Key,
		"api_key_id":   key.APIKeyID,
		"scopes":       key.Scopes,
		"expires_at":   key.ExpiresAt,
		"console_url":  ReconciliationUIPath,
		"subscription": sub,
		"entitlement":  ent,
	})
}

// startSignupTrial starts the trial that comes with a signup. If it cannot start, the
// account is still valid on Free, and the console offers the trial button.
func (a Api) startSignupTrial(ctx context.Context, accountID string) (*billing.Subscription, *billing.Entitlement) {
	sub, ent, err := a.billing.StartTrial(ctx, accountID)
	if err != nil {
		if !errors.Is(err, billing.ErrTrialAlreadyUsed) {
			logrus.WithError(err).Warn("billing: signup could not start the trial")
		}
		return nil, nil
	}
	return sub, &ent
}
