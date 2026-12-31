package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
)

func respondProfile(c *gin.Context, p *billing.Profile) {
	c.JSON(http.StatusOK, gin.H{"profile": p, "complete": p.Complete()})
}

// GetBillingProfile answers with who the account is.
func (a Api) GetBillingProfile(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	p, err := a.billing.Profile(c.Request.Context(), a.billingAccount(c))
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	respondProfile(c, p)
}

// SaveBillingProfile stores who the account is.
func (a Api) SaveBillingProfile(c *gin.Context) {
	if !a.requireBilling(c) {
		return
	}
	var req billing.Profile
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return
	}
	p, err := a.billing.SaveProfile(c.Request.Context(), a.billingAccount(c), req)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	// Not the CPF or the phone: the log is read by more people, and kept for longer.
	audited(c, "", p.Company)
	respondProfile(c, p)
}
