package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// caseRun checks the store and the run a case route names. A missing run must not look
// like a run without cases.
func (a Api) caseRun(c *gin.Context) (string, bool) {
	if !a.requireReconStore(c) {
		return "", false
	}
	id := c.Param("id")
	if _, err := a.recon(c).Run(c.Request.Context(), id); err != nil {
		a.respondReconError(c, err)
		return "", false
	}
	return id, true
}

// GetReconciliationRunCases lists a run's cases, the most serious and the most money
// first. A case is decided through its findings.
func (a Api) GetReconciliationRunCases(c *gin.Context) {
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}
	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	switch status {
	case "", reconciliation.CaseOpen, reconciliation.CaseDecided:
	default:
		respondCode(c, apierror.ErrGenValidation, "status must be open or decided", nil)
		return
	}
	id, ok := a.caseRun(c)
	if !ok {
		return
	}
	list, err := a.recon(c).Cases(c.Request.Context(), id, status, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	var entries []string
	for _, item := range list {
		for _, e := range item.Ledger {
			entries = append(entries, e.ID)
		}
		for _, cause := range item.Causes {
			for _, e := range cause.Ledger {
				entries = append(entries, e.ID)
			}
		}
	}
	c.JSON(http.StatusOK, model2.NewCaseResponses(list, a.ledgerEntries(c, entries)))
}

// GetReconciliationCaseSummary counts a run's cases and adds up the money still open.
func (a Api) GetReconciliationCaseSummary(c *gin.Context) {
	id, ok := a.caseRun(c)
	if !ok {
		return
	}
	summary, err := a.recon(c).SummarizeCases(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.CaseSummaryResponse{RunID: id, CaseSummary: *summary})
}
