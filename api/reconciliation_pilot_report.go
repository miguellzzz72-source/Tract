package api

// The pilot report surface. It exists so a pilot's result is read from the
// closes the customer signed, not from a spreadsheet assembled after the fact.
// The same endpoint answers JSON for tooling and Markdown for the document a
// founder sends to the customer or pastes into an application.

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

const pilotReportDateFormat = "2006-01-02"

// registerReconciliationPilotReportRoutes mounts the pilot report endpoint.
func (a Api) registerReconciliationPilotReportRoutes(router *gin.Engine) {
	router.GET("/reconciliation/pilot-report", a.GetReconciliationPilotReport)
}

// GetReconciliationPilotReport computes the pilot evidence for a period.
//
// Query parameters:
//   - source_id: optional; without it every source is aggregated.
//   - from, to:  calendar dates (YYYY-MM-DD). Default: the last 30 days.
//   - format:    "markdown" (or "md") for the document, otherwise JSON.
func (a Api) GetReconciliationPilotReport(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}

	now := time.Now().UTC()
	to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -29)

	if v := strings.TrimSpace(c.Query("from")); v != "" {
		parsed, err := time.Parse(pilotReportDateFormat, v)
		if err != nil {
			respondCode(c, apierror.ErrGenValidation, "from must be a calendar date (YYYY-MM-DD)", nil)
			return
		}
		from = parsed
	}
	if v := strings.TrimSpace(c.Query("to")); v != "" {
		parsed, err := time.Parse(pilotReportDateFormat, v)
		if err != nil {
			respondCode(c, apierror.ErrGenValidation, "to must be a calendar date (YYYY-MM-DD)", nil)
			return
		}
		to = parsed
	}
	if from.After(to) {
		respondCode(c, apierror.ErrGenValidation, "from must not be after to", nil)
		return
	}

	sourceID := strings.TrimSpace(c.Query("source_id"))
	ctx := c.Request.Context()
	if sourceID != "" {
		// A typo in source_id must not produce a clean "insufficient data"
		// report: that would read as "the pilot has no closes" instead of
		// "this source does not exist".
		if _, err := a.recon(c).Source(ctx, sourceID); err != nil {
			a.respondReconError(c, err)
			return
		}
	}

	closes, err := a.recon(c).PilotCloses(ctx, sourceID, from, to)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	report := reconciliation.ComputePilotReport(closes, from, to)
	report.SourceID = sourceID

	switch strings.ToLower(strings.TrimSpace(c.Query("format"))) {
	case "markdown", "md":
		c.Data(http.StatusOK, "text/markdown; charset=utf-8", []byte(report.Markdown()))
	default:
		c.JSON(http.StatusOK, report)
	}
}
