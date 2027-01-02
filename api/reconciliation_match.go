package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// LedgerCandidates adapts a Tract ledger to the matcher's view.
//
// The adapter lives here rather than as a method named Candidates on Tract
// because the matcher's vocabulary is narrow on purpose: it wants an amount, a
// currency and an instant, not a transaction.
type LedgerCandidates struct {
	Ledger *tract.Tract
}

// Candidates implements reconciliation.CandidateSource.
func (l LedgerCandidates) Candidates(ctx context.Context, currency string, precision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	if l.Ledger == nil {
		return nil, errString("no ledger attached")
	}
	return l.Ledger.ReconciliationCandidates(ctx, currency, precision, from, to)
}

// CandidatesForLedger scopes the pool to one ledger. It is an optional
// capability: a matcher that knows the source's ledger calls this instead of
// Candidates, so a transaction from another ledger cannot enter the pool.
func (l LedgerCandidates) CandidatesForLedger(ctx context.Context, ledgerID, currency string, precision int, from, to time.Time) ([]*reconciliation.Candidate, error) {
	if l.Ledger == nil {
		return nil, errString("no ledger attached")
	}
	return l.Ledger.ReconciliationCandidatesForLedger(ctx, ledgerID, currency, precision, from, to)
}

// The matching surface. A run is one pass of the matcher; a pair is one
// proposal with the evidence behind it, and it stays a proposal until a named
// human confirms or rejects it.

// registerReconciliationMatchRoutes mounts the matching endpoints.
func (a Api) registerReconciliationMatchRoutes(router *gin.Engine) {
	router.POST("/reconciliation/sources/:id/match", a.StartReconciliationMatch)

	router.GET("/reconciliation/runs", a.GetReconciliationRuns)
	router.GET("/reconciliation/runs/:id", a.GetReconciliationRun)
	router.GET("/reconciliation/runs/:id/pairs", a.GetReconciliationRunPairs)

	router.GET("/reconciliation/payments", a.GetReconciliationPayments)
	router.PUT("/reconciliation/sources/:id/open-payments", a.ReplaceReconciliationOpenPayments)
	router.GET("/reconciliation/payments/summary", a.GetReconciliationPaymentSummary)

	router.GET("/reconciliation/pairs/:id", a.GetReconciliationPair)
	router.POST("/reconciliation/pairs/:id/review", a.ReviewReconciliationPair)
}

// requireMatcher answers 503 when the module or its ledger view is missing.
func (a Api) requireMatcher(c *gin.Context) bool {
	if !a.requireReconStore(c) {
		return false
	}
	if a.reconCandidates(c) == nil {
		respondCode(c, apierror.ErrReconUnavailable,
			"reconciliation matching needs a ledger connection", nil)
		return false
	}
	return true
}

// StartReconciliationMatch runs the matcher over a source.
func (a Api) StartReconciliationMatch(c *gin.Context) {
	if !a.requireMatcher(c) {
		return
	}
	if !a.requireBillableAction(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.RunRequest
	// An empty body is a valid request: it means "match with the defaults".
	if err := bindOptionalJSON(c, &req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}
	if err := validateRunRequest(req); err != nil {
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil)
		return
	}

	ctx := c.Request.Context()
	src, err := a.recon(c).Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if !src.Active {
		respondCode(c, apierror.ErrReconSourceInactive, "source is inactive", nil)
		return
	}

	run, err := a.accountService(c).MatchRun(ctx, src, req.IngestID, req.ToRunConfig(), a.reconCandidates(c))
	if err != nil {
		if run != nil {
			// The run exists and carries the reason; return it so the caller
			// sees what was attempted, not just that it failed. The catalog code
			// travels with it: a client that has to branch on this response
			// should read a stable code, not parse a sentence.
			code, _ := reconErrorCode(err)
			c.JSON(http.StatusUnprocessableEntity, gin.H{
				"error":        err.Error(),
				"message":      "the run was recorded as failed; see error for the reason",
				"run":          model2.NewRunResponse(run),
				errorDetailKey: apierror.APIError{Code: code, Message: err.Error()},
			})
			return
		}
		a.respondReconError(c, err)
		return
	}
	audited(c, run.ID, "", "source", run.SourceID, "matched", strconv.Itoa(run.Matched), "unmatched", strconv.Itoa(run.Unmatched))
	c.JSON(http.StatusCreated, model2.NewRunResponse(run))
}

// GetReconciliationRuns lists runs, newest first.
func (a Api) GetReconciliationRuns(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	switch status {
	case "", reconciliation.RunPending, reconciliation.RunRunning,
		reconciliation.RunCompleted, reconciliation.RunFailed:
	default:
		respondCode(c, apierror.ErrGenValidation,
			"status must be pending, running, completed or failed", nil)
		return
	}

	runs, err := a.recon(c).Runs(c.Request.Context(), c.Query("source_id"), status, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewRunResponses(runs))
}

// GetReconciliationRun returns one run.
func (a Api) GetReconciliationRun(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	run, err := a.recon(c).Run(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewRunResponse(run))
}

// GetReconciliationRunPairs lists the pairs of a run.
func (a Api) GetReconciliationRunPairs(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	switch status {
	case "", reconciliation.PairMatched, reconciliation.PairReview,
		reconciliation.PairAmbiguous, reconciliation.PairConfirmed,
		reconciliation.PairRejected, reconciliation.PairUnmatched:
	default:
		respondCode(c, apierror.ErrGenValidation,
			"status must be matched, review, ambiguous, confirmed, rejected or unmatched", nil)
		return
	}

	ctx := c.Request.Context()
	run, err := a.recon(c).Run(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}

	pairs, err := a.recon(c).Pairs(ctx, id, status, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, a.pairResponses(c, pairs, a.sourcePrecision(c, run.SourceID)))
}

// GetReconciliationPair returns one pair.
func (a Api) GetReconciliationPair(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	pair, err := a.recon(c).Pair(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, a.pairResponse(c, pair))
}

// ReviewReconciliationPair records a human decision.
//
// The reviewer is required. An approval that does not say who gave it is not an
// audit trail, and this endpoint exists to produce one.
func (a Api) ReviewReconciliationPair(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.ReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	if decision != reconciliation.PairConfirmed && decision != reconciliation.PairRejected {
		respondCode(c, apierror.ErrReconInvalidDecision,
			"decision must be confirmed or rejected", nil)
		return
	}
	// The name comes from the body or, when the key is named, from the key
	// itself. The key is recorded alongside either way, so the record says which
	// part is a declaration and which part is a fact.
	actor := actorFromContext(c, req.Reviewer)
	if actor.Name == "" {
		respondCode(c, apierror.ErrGenValidation,
			"reviewer is required: an approval without a name is not an audit trail", nil)
		return
	}

	ctx := c.Request.Context()
	pair, err := a.recon(c).ReviewPair(ctx, id, decision, actor, time.Now())
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if pair.Status == reconciliation.PairConfirmed {
		// Another statement may still say that this entry never came.
		if err := reconciliation.SettleMissing(ctx, a.recon(c), pair.SourceID, pair.RunID, pair.InternalIDs, time.Now()); err != nil {
			a.logHiddenError(c, err)
		}
	}
	audited(c, id, "", "decision", decision, "signed_as", actor.Name)
	c.JSON(http.StatusOK, a.pairResponse(c, pair))
}

// sourcePrecision reads the precision a pair's minor units are expressed in.
//
// It falls back to 100 rather than failing: the precision only affects how the
// amount is rendered, and refusing to show a pair because a source row is gone
// would hide the reconciliation history.
func (a Api) sourcePrecision(c *gin.Context, sourceID string) int {
	src, err := a.recon(c).Source(c.Request.Context(), sourceID)
	if err != nil || src == nil || src.Precision <= 0 {
		return 100
	}
	return src.Precision
}

// validateRunRequest rejects the values that would make a run meaningless.
func validateRunRequest(req model2.RunRequest) error {
	if req.WindowSec < 0 {
		return errString("window_sec must be zero or greater")
	}
	if req.MinScore < 0 || req.MinScore > 100 {
		return errString("min_score must be between 0 and 100")
	}
	if req.AutoScore < 0 || req.AutoScore > 100 {
		return errString("auto_score must be between 0 and 100")
	}
	if req.AutoScore > 0 && req.MinScore > 0 && req.AutoScore < req.MinScore {
		return errString("auto_score must not be below min_score")
	}
	if req.MaxGroupSize < 0 || req.MaxGroupSize > 10 {
		return errString("max_group_size must be between 0 and 10")
	}
	if len(req.Tolerance) > 32 {
		return errString("tolerance is too long")
	}
	if req.TolerancePercent != "" {
		if len(req.TolerancePercent) > 16 {
			return errString("tolerance_percent is too long")
		}
		if _, err := reconciliation.ParseTolerancePercent(req.TolerancePercent); err != nil {
			return errString("tolerance_percent must be a percentage between 0 and 100 with at most two decimals")
		}
	}
	return nil
}

// errString is a tiny error so validation messages stay allocation-free.
type errString string

func (e errString) Error() string { return string(e) }

// --- exceptions ------------------------------------------------------------

// registerReconciliationExceptionRoutes mounts the exception endpoints.
func (a Api) registerReconciliationExceptionRoutes(router *gin.Engine) {
	router.GET("/reconciliation/runs/:id/exceptions", a.GetReconciliationRunExceptions)
	router.GET("/reconciliation/runs/:id/exceptions/summary", a.GetReconciliationExceptionSummary)
	router.POST("/reconciliation/runs/:id/exceptions/resolve", a.ResolveReconciliationExceptions)
	router.GET("/reconciliation/runs/:id/cases", a.GetReconciliationRunCases)
	router.GET("/reconciliation/runs/:id/cases/summary", a.GetReconciliationCaseSummary)
	router.GET("/reconciliation/exceptions/:id", a.GetReconciliationException)
	router.POST("/reconciliation/exceptions/:id/resolve", a.ResolveReconciliationException)
}

// GetReconciliationRunExceptions lists a run's findings, most urgent first.
func (a Api) GetReconciliationRunExceptions(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	switch status {
	case "", reconciliation.ExcOpen, reconciliation.ExcResolved, reconciliation.ExcIgnored:
	default:
		respondCode(c, apierror.ErrGenValidation,
			"status must be open, resolved or ignored", nil)
		return
	}

	kind := strings.ToLower(strings.TrimSpace(c.Query("kind")))
	switch kind {
	case "", reconciliation.ExcMissingInLedger, reconciliation.ExcOrphanInLedger,
		reconciliation.ExcAmbiguousMatch, reconciliation.ExcAmountMismatch,
		reconciliation.ExcDateMismatch:
	default:
		respondCode(c, apierror.ErrGenValidation,
			"kind must be missing_in_ledger, orphan_in_ledger, ambiguous_match, amount_mismatch or date_mismatch", nil)
		return
	}

	ctx := c.Request.Context()
	// Check the run exists first: an empty list and a missing run must not look
	// the same to someone debugging a silent match.
	if _, err := a.recon(c).Run(ctx, id); err != nil {
		a.respondReconError(c, err)
		return
	}

	list, err := a.recon(c).Exceptions(ctx, id, status, kind, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, a.exceptionResponses(c, list))
}

// GetReconciliationExceptionSummary returns the open findings by severity.
func (a Api) GetReconciliationExceptionSummary(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	if _, err := a.recon(c).Run(ctx, id); err != nil {
		a.respondReconError(c, err)
		return
	}

	counts, err := a.recon(c).CountExceptions(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	c.JSON(http.StatusOK, gin.H{
		"run_id": id,
		"open":   total,
		"by_severity": gin.H{
			reconciliation.SeverityHigh:   counts[reconciliation.SeverityHigh],
			reconciliation.SeverityMedium: counts[reconciliation.SeverityMedium],
			reconciliation.SeverityLow:    counts[reconciliation.SeverityLow],
		},
	})
}

// GetReconciliationException returns one finding.
func (a Api) GetReconciliationException(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	e, err := a.recon(c).Exception(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, a.exceptionResponse(c, e))
}

// ResolveReconciliationException closes a finding.
//
// A closure without a stated reason and a named reviewer is refused. The name is
// the declaration; the key that authenticated is recorded beside it, and a named
// key stands in when the declaration is empty. This is the record an auditor
// reads months later, and "resolved" alone answers nothing.
func (a Api) ResolveReconciliationException(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.ResolveExceptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	status, actor, ok := resolutionFrom(c, req)
	if !ok {
		return
	}

	e, err := a.recon(c).ResolveException(c.Request.Context(), id, status,
		strings.TrimSpace(req.Resolution), actor, time.Now())
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	audited(c, id, "", "status", status, "signed_as", actor.Name)
	c.JSON(http.StatusOK, a.exceptionResponse(c, e))
}

// resolutionFrom checks a decision about one finding or many, and says who is behind it.
func resolutionFrom(c *gin.Context, req model2.ResolveExceptionRequest) (string, reconciliation.Actor, bool) {
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != reconciliation.ExcResolved && status != reconciliation.ExcIgnored {
		respondCode(c, apierror.ErrReconInvalidDecision,
			"status must be resolved or ignored", nil)
		return "", reconciliation.Actor{}, false
	}
	if strings.TrimSpace(req.Resolution) == "" {
		respondCode(c, apierror.ErrGenValidation,
			"resolution is required: say what was done, not just that it is done", nil)
		return "", reconciliation.Actor{}, false
	}
	// The name comes from the body or, when the key is named, from the key itself.
	// The key is recorded alongside either way.
	actor := actorFromContext(c, req.Reviewer)
	if actor.Name == "" {
		respondCode(c, apierror.ErrGenValidation,
			"reviewer is required: a resolution without a name is not a record", nil)
		return "", reconciliation.Actor{}, false
	}
	return status, actor, true
}
