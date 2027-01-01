package api

// Which account a request belongs to, and what that account may reach.
//
// A handler never holds a reconciliation store: it asks recon(c) for the caller's,
// and an identifier that belongs to somebody else is simply not in it.

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// accountOwner names the account a request acts for.
//
// Only a key issued to a self-serve account is an account of its own. The master
// key, insecure mode and the operator's named keys ("ana@finance") all share the
// default account, as they did before accounts existed. The answer comes from the
// key alone: turning billing off must not merge the accounts it created.
func (a Api) accountOwner(c *gin.Context) string {
	if principal, ok := currentAPIKeyPrincipal(c); ok && principal != nil {
		if owner := strings.TrimSpace(principal.OwnerID); strings.HasPrefix(owner, billing.AccountPrefix) {
			return owner
		}
	}
	return reconciliation.DefaultOwner
}

// isOperator reports whether the request acts for the operator's own account.
func (a Api) isOperator(c *gin.Context) bool {
	return a.accountOwner(c) == reconciliation.DefaultOwner
}

// recon returns the reconciliation data of the caller's account. Call it after
// requireReconStore.
func (a Api) recon(c *gin.Context) reconciliation.Store {
	return a.reconStores.For(a.accountOwner(c))
}

// accountService builds the reconciliation service of the caller's account.
func (a Api) accountService(c *gin.Context) *reconciliation.Service {
	svc := a.reconService(a.recon(c), a.accountOwner(c))
	svc.HideErrorDetail = !a.isOperator(c)
	owner := a.accountOwner(c)
	svc.Announce = func(ctx context.Context, event string, data any) { a.webhooks.Announce(ctx, owner, event, data) }
	return svc
}

// logHiddenError keeps for the operator what an account is not told.
func (a Api) logHiddenError(c *gin.Context, err error) {
	if a.isOperator(c) {
		return
	}
	logrus.WithFields(logrus.Fields{"owner": a.accountOwner(c), "path": c.Request.URL.Path}).
		Warn("reconciliation: " + reconciliation.ErrorDetail(err))
}

// reconCandidates returns the ledger side the caller may match against, or nil when
// the deployment has none. What the deployment is configured with is the operator's: an
// account matches against the book it imported, or against a balance of its own ledger when
// the source names one (see BalanceCandidates).
func (a Api) reconCandidates(c *gin.Context) reconciliation.CandidateSource {
	if a.isOperator(c) {
		return a.reconLedger
	}
	return reconciliation.ERPCandidates{Store: a.recon(c)}
}

// requireOwnLedger refuses a source configuration that names a ledger, unless the
// operator sent it.
func (a Api) requireOwnLedger(c *gin.Context, cfg reconciliation.SourceConfig) bool {
	if strings.TrimSpace(cfg.LedgerID) == "" || a.isOperator(c) {
		return true
	}
	respondCode(c, apierror.ErrGenValidation,
		"config.ledger_id is not available to this account: use config.balance_id to compare with a balance of its own ledger", nil)
	return false
}

// operatorOnly refuses accounts on routes that work on the operator's ledger.
func (a Api) operatorOnly(c *gin.Context) {
	if !a.isOperator(c) {
		respondCode(c, apierror.ErrAuthInsufficientPermissions,
			"this endpoint works on the operator's ledger and is not available to this account", nil)
		c.Abort()
	}
}
