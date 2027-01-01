package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// Billing routes. Billing is an optional module, attached with WithBilling:
// when it is absent every account endpoint answers 503 and the rest of the API
// behaves exactly as before. The plan catalog and the webhook receiver are the
// two routes the auth middleware lets through without a key; see
// middleware.Authenticate for why each is safe.

// registerBillingRoutes mounts the commercial endpoints.
func (a Api) registerBillingRoutes(router *gin.Engine) {
	router.GET("/billing/plans", a.GetBillingPlans)
	router.GET("/billing/subscription", a.GetBillingSubscription)
	router.POST("/billing/trial", a.StartBillingTrial)
	router.POST("/billing/checkout", a.CreateBillingCheckout)
	a.registerPixRoutes(router)
	router.GET("/billing/profile", a.GetBillingProfile)
	router.PUT("/billing/profile", a.SaveBillingProfile)
	router.GET("/billing/usage", a.GetBillingUsage)
	router.POST("/billing/license", a.CreateBillingLicense)
	router.POST("/billing/webhooks/:provider", a.ReceiveBillingWebhook)
}

func (a Api) requireBilling(c *gin.Context) bool {
	if a.billing == nil {
		respondCode(c, apierror.ErrBillUnavailable,
			"billing is not enabled in this deployment", nil)
		return false
	}
	return true
}

// billingAccount resolves which account a request bills to. A scoped API key
// with an owner id bills that owner; master-key traffic and keys without an
// owner bill the deployment's default owner.
func (a Api) billingAccount(c *gin.Context) string {
	if principal, ok := currentAPIKeyPrincipal(c); ok && principal != nil {
		owner := strings.TrimSpace(principal.OwnerID)
		// Somebody signed in to the operator's account is the operator, who bills to
		// whatever account the deployment named for it.
		_, signedIn := authz.ConsoleSession(c)
		if owner != "" && (!signedIn || owner != reconciliation.DefaultOwner) {
			return owner
		}
	}
	if owner := strings.TrimSpace(a.billingOwner); owner != "" {
		return owner
	}
	if a.billing != nil {
		return a.billing.DefaultOwner()
	}
	return "default"
}

// respondBillingError maps the billing package's sentinel errors onto the
// public error catalog. Anything unrecognized falls back to the generic mapper.
func (a Api) respondBillingError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, billing.ErrOwnerRequired), errors.Is(err, billing.ErrInvalidRequest):
		respondCode(c, apierror.ErrBillInvalidRequest, err.Error(), nil)
	case errors.Is(err, billing.ErrNoRecurrence):
		respondCode(c, apierror.ErrBillNoRecurrence, err.Error(), nil)
	case errors.Is(err, billing.ErrLineUsed):
		respondCode(c, apierror.ErrBillLineUsed, err.Error(), nil)
	case errors.Is(err, billing.ErrNoCharge):
		respondCode(c, apierror.ErrBillNoCharge, err.Error(), nil)
	case errors.Is(err, billing.ErrClaimWaiting), errors.Is(err, billing.ErrRecurrenceOpen):
		respondCode(c, apierror.ErrBillClaimWaiting, err.Error(), nil)
	case errors.Is(err, billing.ErrPlanUnavailable):
		respondCode(c, apierror.ErrBillPlanUnavailable, err.Error(), nil)
	case errors.Is(err, billing.ErrTrialAlreadyUsed):
		respondCode(c, apierror.ErrBillTrialAlreadyUsed, err.Error(), nil)
	case errors.Is(err, billing.ErrEmailTaken):
		respondCode(c, apierror.ErrBillEmailTaken, "an account with this email already exists; sign in with your API key or use another email", nil)
	case errors.Is(err, billing.ErrProviderUnavailable):
		respondCode(c, apierror.ErrBillProviderUnavailable, err.Error(), nil)
	case errors.Is(err, billing.ErrProviderRejected):
		respondCode(c, apierror.ErrBillProviderRejected, err.Error(), nil)
	case errors.Is(err, billing.ErrUnknownProvider):
		respondCode(c, apierror.ErrBillWebhookUnknownProvider, err.Error(), nil)
	case errors.Is(err, billing.ErrWebhookUnavailable):
		respondCode(c, apierror.ErrBillWebhookUnavailable, err.Error(), nil)
	case errors.Is(err, billing.ErrLicenseUnavailable):
		respondCode(c, apierror.ErrBillLicenseUnavailable, err.Error(), nil)
	case errors.Is(err, billing.ErrInvalidSignature):
		respondCode(c, apierror.ErrBillWebhookUnauthorized, err.Error(), nil)
	case errors.Is(err, billing.ErrInvalidWebhook), errors.Is(err, billing.ErrWebhookEventMismatch):
		respondCode(c, apierror.ErrBillWebhookInvalid, err.Error(), nil)
	case errors.Is(err, billing.ErrLicenseNotInPlan):
		respondPlanLimit(c, "license", 0)
	case errors.Is(err, billing.ErrLicenseNotActive):
		respondCode(c, apierror.ErrBillLicenseNotActive, err.Error(), nil)
	default:
		respondError(c, err)
	}
}

// GetBillingPlans returns the public plan catalog.
func (a Api) GetBillingPlans(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"currency":   billing.CurrencyBRL,
		"trial_days": billing.TrialDays,
		"plans":      billing.Catalog(),
	})
}

// GetBillingSubscription returns everything the console needs in one call:
// subscription, resolved entitlement, current usage and recent history.
func (a Api) GetBillingSubscription(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	ctx := c.Request.Context()
	owner := a.billingAccount(c)

	sub, err := a.billing.Subscription(ctx, owner)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	ent, err := a.billing.Entitlement(ctx, owner)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	current, history, err := a.billing.Usage(ctx, owner, 6)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	if history == nil {
		history = []billing.Usage{}
	}
	c.JSON(http.StatusOK, gin.H{
		"account_id":         owner,
		"subscription":       sub,
		"entitlement":        ent,
		"usage":              gin.H{"current": current, "history": history},
		"plans":              a.billing.Plans(),
		"providers":          a.billing.ProviderNames(),
		"sells_by_pix":       a.billing.SellsByPix(),
		"confirms_payments":  a.billing.SellsByPix() && a.isOperator(c),
		"trial_days":         billing.TrialDays,
		"license_public_key": a.billing.LicensePublicKeyHex(),
	})
}

// StartBillingTrial opens the one-time cardless trial for the account.
func (a Api) StartBillingTrial(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	sub, ent, err := a.billing.StartTrial(c.Request.Context(), a.billingAccount(c))
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"subscription": sub, "entitlement": ent})
}

// CreateBillingCheckout creates a hosted checkout for a self-serve paid plan, or starts its
// charges by Pix, which are then at /billing/invoices.
func (a Api) CreateBillingCheckout(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	var req struct {
		PlanID     string `json:"plan_id"`
		Interval   string `json:"interval"`
		SuccessURL string `json:"success_url"`
		// Extras are bought on top of the plan.
		Extras billing.Extras `json:"extras"`
		// Payer is needed when sells_by_pix says so.
		Payer billing.Payer `json:"payer"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return
	}
	checkout, err := a.billing.CreateCheckout(c.Request.Context(),
		a.billingAccount(c), req.PlanID, req.Interval, req.SuccessURL, req.Extras, req.Payer)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	audited(c, checkout.Reference, "", "plan", req.PlanID, "interval", req.Interval)
	c.JSON(http.StatusCreated, checkout)
}

// GetBillingUsage returns the current period usage and recent history.
func (a Api) GetBillingUsage(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	ctx := c.Request.Context()
	owner := a.billingAccount(c)
	current, history, err := a.billing.Usage(ctx, owner, 24)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	if history == nil {
		history = []billing.Usage{}
	}
	c.JSON(http.StatusOK, gin.H{
		"account_id": owner,
		"period":     current.Period,
		"lines":      current.Lines,
		"updated_at": current.UpdatedAt,
		"history":    history,
	})
}

// CreateBillingLicense signs an offline license token for the account's active
// plan or trial. It is what a hybrid customer copies into their self-hosted
// deployment.
func (a Api) CreateBillingLicense(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	token, claims, err := a.billing.IssueLicense(c.Request.Context(), a.billingAccount(c))
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"license":    token,
		"claims":     claims,
		"public_key": a.billing.LicensePublicKeyHex(),
	})
}

// billingWebhookBodyLimit bounds a provider delivery. Paddle payloads are a
// few kilobytes; 1 MiB leaves room for future fields without letting an
// unauthenticated caller allocate freely.
const billingWebhookBodyLimit = 1 << 20

// ReceiveBillingWebhook accepts a signed provider notification. The provider
// authenticates itself with its signature; the auth middleware lets the path
// through without an API key for that reason.
func (a Api) ReceiveBillingWebhook(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	provider := c.Param("provider")
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, billingWebhookBodyLimit+1))
	if err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, "could not read the request body", nil)
		return
	}
	if len(body) == 0 {
		respondCode(c, apierror.ErrBillWebhookInvalid, "request body is empty", nil)
		return
	}
	if len(body) > billingWebhookBodyLimit {
		respondCode(c, apierror.ErrGenPayloadTooLarge, "webhook payload exceeds 1MB", nil)
		return
	}
	res, err := a.billing.HandleWebhook(c.Request.Context(), provider, c.Request.Header, body)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	// 200 even for duplicates and ignored events: the provider delivered it,
	// and a non-2xx would only make it retry something already handled.
	c.JSON(http.StatusOK, gin.H{
		"received":     true,
		"duplicate":    res.Duplicate,
		"ignored":      res.Ignored,
		"event_type":   res.EventType,
		"subscription": res.Subscription,
	})
}

// requireBillableAction blocks new billable work when billing is attached and
// the account has exhausted its quota. A deployment without billing is
// unrestricted, which is what keeps self-hosted installs unchanged.
func (a Api) requireBillableAction(c *gin.Context) bool {
	if a.billing == nil {
		return true
	}
	ent, err := a.billing.Entitlement(c.Request.Context(), a.billingAccount(c))
	if err != nil {
		a.respondBillingError(c, err)
		return false
	}
	if ent.BlockReason == billing.BlockReasonLinesUnpaid {
		respondCode(c, apierror.ErrBillQuotaExceeded,
			"lines unpaid: the lines over the plan wait for a late payment", gin.H{"entitlement": ent, "upgrade_url": "/reconciliation/ui#billing"})
		return false
	}
	if ent.Blocked {
		respondCode(c, apierror.ErrBillQuotaExceeded,
			"quota exhausted: "+strconv.FormatInt(ent.UsedLines, 10)+" of "+
				strconv.FormatInt(ent.IncludedLines, 10)+" lines used in "+ent.Period+
				"; upgrade or wait for the next period",
			gin.H{"entitlement": ent, "upgrade_url": "/reconciliation/ui#billing"})
		return false
	}
	return true
}

// recordBillableUsage meters accepted statement lines and exposes the running
// total on response headers so a client can warn before hitting the cap.
func (a Api) recordBillableUsage(c *gin.Context, lines int) {
	if a.billing == nil || lines <= 0 {
		return
	}
	// The lines are stored, so a caller that hung up meanwhile still used them.
	usage, err := a.billing.RecordUsage(context.WithoutCancel(c.Request.Context()), a.billingAccount(c), int64(lines))
	if err != nil {
		// The ingest already succeeded. Failing the response now would make the
		// caller retry a file that was accepted; the missed metric is logged.
		logrus.WithError(err).Warn("billing: could not record usage")
		return
	}
	c.Header("X-Tract-Usage-Lines", strconv.FormatInt(usage.Lines, 10))
	c.Header("X-Tract-Usage-Period", usage.Period)
}
