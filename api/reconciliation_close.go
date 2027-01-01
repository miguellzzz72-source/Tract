package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
)

// The close surface: the point where a reconciliation stops being a working
// document and becomes a record.
//
// Two properties are enforced here rather than trusted to the caller:
//
//   - A close is signed. closed_by is the declaration — the person willing to
//     put their name on the numbers — and the authenticated key is recorded
//     beside it. A named key stands in when the declaration is empty; the
//     master key names nobody, so there the declaration is required.
//   - A close happens once. A second POST answers 409 RECON_ALREADY_CLOSED with
//     the identifier of the close that exists, so the caller can read it instead
//     of trying again — because trying again would mean overwriting a signature.

// registerReconciliationCloseRoutes mounts the close endpoints.
func (a Api) registerReconciliationCloseRoutes(router *gin.Engine) {
	router.POST("/reconciliation/runs/:id/close", a.CloseReconciliationRun)
	router.GET("/reconciliation/runs/:id/close", a.GetReconciliationRunClose)

	router.GET("/reconciliation/closes", a.GetReconciliationCloses)
	router.GET("/reconciliation/closes/:id", a.GetReconciliationClose)
}

// CloseReconciliationRun signs a run closed.
func (a Api) CloseReconciliationRun(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.CloseRunRequest
	if err := bindOptionalJSON(c, &req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	actor := actorFromContext(c, req.ClosedBy)
	if actor.Name == "" {
		respondCode(c, apierror.ErrGenValidation,
			"closed_by is required: a close that does not say who signed it is not a record", nil)
		return
	}

	ctx := c.Request.Context()
	// The run is read first so a wrong identifier answers 404 rather than
	// failing later inside the close computation with something less precise.
	run, err := a.recon(c).Run(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	src, err := a.recon(c).Source(ctx, run.SourceID)
	if err != nil {
		a.respondReconError(c, err)
		return
	}

	close, err := a.accountService(c).CloseRun(ctx, src, id, actor, req.Note)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	audited(c, id, src.Name, "signed_as", actor.Name)
	answer := model2.NewCloseResponse(close)
	a.announceClose(c, src, closeNews{CloseID: answer.CloseID, RunID: answer.RunID, SourceID: answer.SourceID, PeriodStart: answer.PeriodStart,
		PeriodEnd: answer.PeriodEnd, Currency: answer.Currency, StatementTotal: answer.StatementTotal, LedgerTotal: answer.LedgerTotal,
		Difference: answer.Difference, Residual: answer.Residual, Balanced: answer.Balanced, OpenFindings: answer.ExceptionsOpen, ClosedBy: answer.ClosedBy})
	c.JSON(http.StatusCreated, answer)
}

// GetReconciliationRunClose returns the close of one run.
func (a Api) GetReconciliationRunClose(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	// Distinguishing "no such run" from "that run is not closed" matters: the
	// first is a bad identifier, the second is a normal state of a good one.
	if _, err := a.recon(c).Run(ctx, id); err != nil {
		a.respondReconError(c, err)
		return
	}

	close, err := a.recon(c).CloseForRun(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewCloseResponse(close))
}

// GetReconciliationCloses lists closes, newest first.
func (a Api) GetReconciliationCloses(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	closes, err := a.recon(c).Closes(c.Request.Context(), strings.TrimSpace(c.Query("source_id")), limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewCloseResponses(closes))
}

// GetReconciliationClose returns one close by its own identifier.
func (a Api) GetReconciliationClose(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}
	close, err := a.recon(c).Close(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewCloseResponse(close))
}
