package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// The resolution surface: turning a finding into a prepared journal entry, with
// an explicit rule and a named approver standing between the two.
//
// Nothing here posts to the ledger. A draft is a proposal that has been checked,
// authorised and stored; posting it is a separate act by a separate caller, and
// keeping it that way is what stops a reconciliation bug from becoming an
// accounting incident.

// registerReconciliationAdjustmentRoutes mounts the adjustment endpoints.
func (a Api) registerReconciliationAdjustmentRoutes(router *gin.Engine) {
	router.POST("/reconciliation/adjustment-rules", a.CreateReconciliationAdjustmentRule)
	router.GET("/reconciliation/adjustment-rules", a.GetReconciliationAdjustmentRules)
	router.GET("/reconciliation/adjustment-rules/:id", a.GetReconciliationAdjustmentRule)
	router.POST("/reconciliation/adjustment-rules/:id/deactivate", a.DeactivateReconciliationAdjustmentRule)

	router.POST("/reconciliation/exceptions/:id/adjustment", a.PrepareReconciliationAdjustment)
	router.GET("/reconciliation/exceptions/:id/adjustments", a.GetReconciliationExceptionAdjustments)

	router.GET("/reconciliation/adjustments", a.GetReconciliationAdjustments)
	router.GET("/reconciliation/adjustments/:id", a.GetReconciliationAdjustment)
	router.POST("/reconciliation/adjustments/:id/approve", a.ApproveReconciliationAdjustment)
	router.POST("/reconciliation/adjustments/:id/reject", a.RejectReconciliationAdjustment)
}

// CreateReconciliationAdjustmentRule stores a rule.
func (a Api) CreateReconciliationAdjustmentRule(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}

	var req model2.AdjustmentRuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	rule := req.ToRule()
	if err := rule.Validate(); err != nil {
		respondCode(c, apierror.ErrReconRuleInvalid, err.Error(), nil)
		return
	}

	ctx := c.Request.Context()
	// A rule pointing at a source that does not exist never applies, and the
	// silence would be blamed on the matcher.
	if rule.SourceID != "" {
		if _, err := a.recon(c).Source(ctx, rule.SourceID); err != nil {
			a.respondReconError(c, err)
			return
		}
	}

	if err := a.recon(c).SaveAdjustmentRule(ctx, rule); err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewAdjustmentRuleResponse(rule))
}

// GetReconciliationAdjustmentRules lists rules.
func (a Api) GetReconciliationAdjustmentRules(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	kind := strings.ToLower(strings.TrimSpace(c.Query("kind")))
	switch kind {
	case "", reconciliation.ExcMissingInLedger, reconciliation.ExcOrphanInLedger,
		reconciliation.ExcAmountMismatch:
	default:
		respondCode(c, apierror.ErrGenValidation,
			"kind must be missing_in_ledger, orphan_in_ledger or amount_mismatch", nil)
		return
	}

	activeOnly := strings.EqualFold(c.Query("active"), "true")

	rules, err := a.recon(c).AdjustmentRules(c.Request.Context(), c.Query("source_id"), kind, activeOnly, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewAdjustmentRuleResponses(rules))
}

// GetReconciliationAdjustmentRule returns one rule.
func (a Api) GetReconciliationAdjustmentRule(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	rule, err := a.recon(c).AdjustmentRule(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewAdjustmentRuleResponse(rule))
}

// DeactivateReconciliationAdjustmentRule switches a rule off.
//
// Rules are deactivated, never deleted: a draft prepared under one has to keep
// pointing at the permission it was prepared under.
func (a Api) DeactivateReconciliationAdjustmentRule(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	rule, err := a.recon(c).DeactivateAdjustmentRule(c.Request.Context(), id, time.Now())
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewAdjustmentRuleResponse(rule))
}

// PrepareReconciliationAdjustment prepares an entry for one finding.
func (a Api) PrepareReconciliationAdjustment(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.PrepareAdjustmentRequest
	if err := bindOptionalJSON(c, &req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	ctx := c.Request.Context()
	exc, err := a.recon(c).Exception(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	// A closed finding has already been dealt with. Preparing an entry against
	// it would book a correction for something a human says is settled.
	if exc.Status != reconciliation.ExcOpen {
		a.respondReconError(c, fmt.Errorf("%w: the finding is %s",
			reconciliation.ErrExceptionClosed, exc.Status))
		return
	}

	rule, err := resolveAdjustmentRule(ctx, a.recon(c), exc, strings.TrimSpace(req.RuleID))
	if err != nil {
		a.respondReconError(c, err)
		return
	}

	draft, err := reconciliation.PrepareAdjustment(exc, rule, time.Now())
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if err := a.recon(c).SaveAdjustment(ctx, draft); err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewAdjustmentResponse(draft))
}

// resolveAdjustmentRule picks the rule that governs a finding.
//
// One rule means there is nothing to choose. Several means the module cannot
// know which account money belongs in, so it refuses and names them: a draft
// prepared against the wrong rule is worse than no draft, because it looks
// approved.
//
// None is reported precisely. "No rule books this kind" and "the rule that
// books it is switched off" send an operator to two different places, and the
// second one must not be answered by creating a duplicate rule.
func resolveAdjustmentRule(ctx context.Context, store reconciliation.Store, exc *reconciliation.Exception, ruleID string) (*reconciliation.AdjustmentRule, error) {
	if ruleID != "" {
		return store.AdjustmentRule(ctx, ruleID)
	}

	rules, err := store.AdjustmentRules(ctx, exc.SourceID, exc.Kind, true, 0, 0)
	if err != nil {
		return nil, err
	}
	switch len(rules) {
	case 0:
		return nil, noActiveRuleError(ctx, store, exc)
	case 1:
		return rules[0], nil
	default:
		ids := make([]string, 0, len(rules))
		for _, r := range rules {
			ids = append(ids, r.ID)
		}
		return nil, fmt.Errorf("%w: %s; name one with rule_id",
			reconciliation.ErrRuleAmbiguous, strings.Join(ids, ", "))
	}
}

// noActiveRuleError distinguishes a missing rule from a disabled one.
func noActiveRuleError(ctx context.Context, store reconciliation.Store, exc *reconciliation.Exception) error {
	all, err := store.AdjustmentRules(ctx, exc.SourceID, exc.Kind, false, 0, 0)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		return fmt.Errorf("%w: no rule books %s for source %s; create one with the accounts this client uses",
			reconciliation.ErrNoRule, exc.Kind, exc.SourceID)
	}
	names := make([]string, 0, len(all))
	for _, r := range all {
		names = append(names, r.ID+" ("+r.Name+")")
	}
	return fmt.Errorf("%w: the rule that books %s for source %s is switched off: %s",
		reconciliation.ErrRuleInactive, exc.Kind, exc.SourceID, strings.Join(names, ", "))
}

// GetReconciliationExceptionAdjustments lists every draft prepared for a finding.
func (a Api) GetReconciliationExceptionAdjustments(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	if _, err := a.recon(c).Exception(ctx, id); err != nil {
		a.respondReconError(c, err)
		return
	}

	drafts, err := a.recon(c).AdjustmentsByException(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewAdjustmentResponses(drafts))
}

// GetReconciliationAdjustments lists a run's drafts.
func (a Api) GetReconciliationAdjustments(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	runID := strings.TrimSpace(c.Query("run_id"))
	if runID == "" {
		respondCode(c, apierror.ErrGenMissingParameter,
			"run_id is required; use /reconciliation/exceptions/:id/adjustments for one finding", nil)
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	switch status {
	case "", reconciliation.AdjDraft, reconciliation.AdjApproved, reconciliation.AdjRejected:
	default:
		respondCode(c, apierror.ErrGenValidation,
			"status must be draft, approved or rejected", nil)
		return
	}

	ctx := c.Request.Context()
	if _, err := a.recon(c).Run(ctx, runID); err != nil {
		a.respondReconError(c, err)
		return
	}

	drafts, err := a.recon(c).AdjustmentsByRun(ctx, runID, status, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewAdjustmentResponses(drafts))
}

// GetReconciliationAdjustment returns one draft.
func (a Api) GetReconciliationAdjustment(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	draft, err := a.recon(c).Adjustment(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewAdjustmentResponse(draft))
}

// ApproveReconciliationAdjustment records an authorised approval.
func (a Api) ApproveReconciliationAdjustment(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.ApproveAdjustmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}
	approver := strings.TrimSpace(req.Approver)
	if approver == "" {
		respondCode(c, apierror.ErrGenValidation,
			"approver is required: an approval that does not say who gave it is not one", nil)
		return
	}

	draft, err := a.recon(c).ApproveAdjustment(c.Request.Context(), id, approver, time.Now())
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewAdjustmentResponse(draft))
}

// RejectReconciliationAdjustment refuses a prepared entry.
func (a Api) RejectReconciliationAdjustment(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.RejectAdjustmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}
	reviewer := strings.TrimSpace(req.Reviewer)
	if reviewer == "" {
		respondCode(c, apierror.ErrGenValidation, "reviewer is required", nil)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		respondCode(c, apierror.ErrGenValidation,
			"reason is required: say why the entry is wrong, not just that it is", nil)
		return
	}

	draft, err := a.recon(c).RejectAdjustment(c.Request.Context(), id, reviewer, reason, time.Now())
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewAdjustmentResponse(draft))
}
