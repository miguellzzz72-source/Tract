package api

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/audit"
	"github.com/sirupsen/logrus"
)

// Plans sold by Pix straight to the operator's key: the customer's charges, and the
// operator's list of what to confirm.

func (a Api) registerPixRoutes(router *gin.Engine) {
	router.GET("/billing/invoices", a.GetBillingInvoices)
	router.POST("/billing/invoices/:id/claim", a.ClaimBillingInvoice)
	router.POST("/billing/cancel", a.CancelBillingRenewal)
	router.GET("/billing/receipts", a.ListBillingReceipts)
	router.PUT("/billing/receipts/:id", a.SettleBillingReceipt)
	router.POST("/billing/receipts/statement", a.ReadBillingStatement)
	router.POST("/billing/receipts/confirm", a.ConfirmBillingReceipts)
}

// invoice is a charge with what it takes to pay it.
type invoice struct {
	billing.Charge
	PixCode string `json:"pix_code,omitempty"`
	QR      gin.H  `json:"qr,omitempty"`
}

// GetBillingInvoices lists the charges of the account, with the Pix code of the open ones.
func (a Api) GetBillingInvoices(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	owner := a.billingAccount(c)
	rec, charges, err := a.billing.Invoices(c.Request.Context(), owner)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	// What is owed for lines is owed with or without a plan that renews.
	lines, err := a.billing.LineCharges(c.Request.Context(), owner)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	invoices := []invoice{}
	for _, charge := range append(charges, lines...) {
		item := invoice{Charge: charge, PixCode: a.billing.PixCode(charge)}
		if item.PixCode != "" {
			size, path, err := qrPath(item.PixCode)
			if err != nil {
				a.respondBillingError(c, err)
				return
			}
			item.QR = gin.H{"size": size, "path": path}
		}
		invoices = append(invoices, item)
	}
	c.JSON(http.StatusOK, gin.H{"recurrence": rec, "invoices": invoices})
}

// ClaimBillingInvoice records that the customer says they paid.
func (a Api) ClaimBillingInvoice(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	owner := a.billingAccount(c)
	news, err := a.billing.ClaimPaid(c.Request.Context(), owner, c.Param("id"))
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	if news != nil {
		a.pageClaim(news)
	}
	logrus.WithFields(logrus.Fields{"owner_id": owner, "charge_id": c.Param("id")}).Info("billing: a customer says they paid")
	c.Status(http.StatusNoContent)
}

// CancelBillingRenewal stops the charges of the account.
func (a Api) CancelBillingRenewal(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	owner := a.billingAccount(c)
	sub, err := a.billing.CancelRenewal(c.Request.Context(), owner)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	logrus.WithField("owner_id", owner).Info("billing: renewal cancelled")
	c.JSON(http.StatusOK, gin.H{"subscription": sub})
}

// requireOperator keeps customers away from the list where payments are confirmed: whoever
// gets there gives plans away.
func (a Api) requireOperator(c *gin.Context) bool {
	if !a.requireBilling(c) {
		return false
	}
	if !a.isOperator(c) {
		respondCode(c, apierror.ErrAuthInsufficientPermissions, "only the operator of this deployment confirms payments", nil)
		return false
	}
	return true
}

// ListBillingReceipts lists the charges of every account.
func (a Api) ListBillingReceipts(c *gin.Context) {
	if !a.requireOperator(c) {
		return
	}
	receipts, err := a.billing.Receipts(c.Request.Context())
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"receipts": receipts})
}

// SettleBillingReceipt records what the operator found in the bank.
func (a Api) SettleBillingReceipt(c *gin.Context) {
	if !a.requireOperator(c) {
		return
	}
	var req struct {
		Status billing.ChargeStatus `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return
	}
	by := settledBy(c)
	receipt, err := a.billing.Settle(c.Request.Context(), c.Param("id"), req.Status, by)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	rec, amount := receipt.Recurrence, a.chargeSettled(c, receipt, by)
	audited(c, receipt.ID, rec.Payer.Name, "status", string(receipt.Status), "amount", amount, "plan", rec.PlanID, "account", rec.OwnerID)
	c.JSON(http.StatusOK, receipt)
}

// settledBy is who confirms a payment, as it is kept with the charge.
func settledBy(c *gin.Context) string {
	if principal, ok := currentAPIKeyPrincipal(c); ok && principal != nil {
		return principal.APIKeyID
	}
	return "master key"
}

// chargeSettled writes down a settled charge, also in the activity of the account that pays
// it, which does not see who at the operator did it. It returns the amount as text.
func (a Api) chargeSettled(c *gin.Context, receipt *billing.Receipt, by string) string {
	rec := receipt.Recurrence
	logrus.WithFields(logrus.Fields{"by": by, "charge_id": receipt.ID, "owner_id": rec.OwnerID, "status": receipt.Status}).
		Info("billing: charge settled")
	amount := fmt.Sprintf("%d.%02d", receipt.AmountCents/100, receipt.AmountCents%100)
	if rec.OwnerID != a.accountOwner(c) {
		a.recordAudit(c.Request.Context(), audit.Event{OwnerID: rec.OwnerID, Action: "billing.payment_settled", Actor: audit.Actor{Kind: audit.Operator},
			TargetID: receipt.ID, Details: map[string]string{"status": string(receipt.Status), "amount": amount, "plan": rec.PlanID}})
	}
	return amount
}
