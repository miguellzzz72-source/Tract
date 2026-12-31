package api

// What the plan of an account includes besides lines. The operator has no plan to respect,
// and a deployment without billing has no limits here.

import (
	"context"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// limitsOf answers nil when nothing limits the account.
func (a Api) limitsOf(ctx context.Context, owner string) (*billing.Limits, error) {
	if a.billing == nil || owner == reconciliation.DefaultOwner {
		return nil, nil
	}
	ent, err := a.billing.Entitlement(ctx, owner)
	if err != nil {
		return nil, err
	}
	return &ent.Limits, nil
}

// limits is limitsOf the caller. It has answered the request when ok is false.
func (a Api) limits(c *gin.Context) (limits *billing.Limits, ok bool) {
	limits, err := a.limitsOf(c.Request.Context(), a.accountOwner(c))
	if err != nil {
		a.respondBillingError(c, err)
		return nil, false
	}
	return limits, true
}

func respondPlanLimit(c *gin.Context, what string, most int64) {
	respondCode(c, apierror.ErrBillPlanLimit, fmt.Sprintf("the plan of this account includes no more: %s: %d", what, most),
		gin.H{"limit": what, "included": most})
}

// linkUserLimit makes the plan count the people of an account, however they come in.
func (a *Api) linkUserLimit() {
	if a.console == nil || a.billing == nil {
		return
	}
	a.console.LimitUsers(func(ctx context.Context, owner string) (int, error) {
		limits, err := a.limitsOf(ctx, owner)
		if err != nil || limits == nil {
			return billing.Unlimited, err
		}
		return limits.Users, nil
	})
}

// mayUseCompanyLogin refuses setting up corporate sign-in without a plan that has it. What is
// set up already keeps working, or people would be locked out when a plan ends.
func (a Api) mayUseCompanyLogin(c *gin.Context) bool {
	limits, ok := a.limits(c)
	if !ok {
		return false
	}
	if limits != nil && !limits.CompanyLogin {
		respondPlanLimit(c, "company_login", 0)
		return false
	}
	return true
}

// fetches says whether a source brings statements by itself.
func fetches(s *reconciliation.Source) bool {
	return s != nil && s.Active && s.Kind != reconciliation.KindFile && s.Kind != reconciliation.KindPush
}

// mayConnect refuses one connection too many. before is what the source was, or nil.
func (a Api) mayConnect(c *gin.Context, before, after *reconciliation.Source) bool {
	if !fetches(after) || fetches(before) {
		return true
	}
	limits, ok := a.limits(c)
	if !ok || limits == nil || limits.Connections < 0 {
		return ok
	}
	sources, err := a.recon(c).Sources(c.Request.Context(), true, 1000, 0)
	if err != nil {
		a.respondReconError(c, err)
		return false
	}
	connected := 0
	for _, s := range sources {
		if fetches(s) {
			connected++
		}
	}
	if connected >= limits.Connections {
		respondPlanLimit(c, "connections", int64(limits.Connections))
		return false
	}
	return true
}

// activitySince is the oldest event the plan shows. The zero time shows them all.
func (a Api) activitySince(ctx context.Context, owner string) (time.Time, error) {
	limits, err := a.limitsOf(ctx, owner)
	if err != nil || limits == nil || limits.ActivityDays < 0 {
		return time.Time{}, err
	}
	return a.billing.Now().AddDate(0, 0, -limits.ActivityDays), nil
}
