package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// PreviewReconciliationSource tries an http source and stores nothing. With source_id the
// headers left masked are the ones stored, as long as they still go to the same host.
func (a Api) PreviewReconciliationSource(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	var req model2.SourcePreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return
	}
	src := req.ToSource()
	if req.SourceID != "" {
		stored, err := a.recon(c).Source(c.Request.Context(), req.SourceID)
		if err == nil {
			err = src.KeepSecrets(stored)
		}
		if err != nil {
			a.respondReconError(c, err)
			return
		}
	}
	preview, err := a.accountService(c).PreviewHTTP(c.Request.Context(), reconciliation.PreviewRequest{Source: src, Detect: req.Detect})
	if err != nil {
		a.logHiddenError(c, err)
		a.respondConnectError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.SourcePreviewResponse{Preview: *preview, Records: model2.NewRecordResponses(preview.Records)})
}
