// Licensed under the Business Source License 1.1. See LICENSE.md.

package api

// Contracted fees of a source, and the check of a run against them.

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
)

// maxFeeContractBytes is far above any contract and far below a statement.
const maxFeeContractBytes = 64 << 10

// SetReconciliationSourceFees replaces the contract of a source. An empty body,
// or one with no payment method, removes it.
func (a Api) SetReconciliationSourceFees(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxFeeContractBytes))
	if err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, "the contract is too large or could not be read", nil)
		return
	}
	var probe struct {
		Methods []json.RawMessage `json:"meios"`
	}
	if len(data) == 0 || json.Unmarshal(data, &probe) == nil && len(probe.Methods) == 0 {
		data = nil
	}
	src, err := a.accountService(c).SetFeeContract(c.Request.Context(), c.Param("id"), data)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	audited(c, src.ID, src.Name)
	c.JSON(http.StatusOK, model2.NewSourceResponse(src))
}

// GetReconciliationRunFees checks a run against its source's contract.
func (a Api) GetReconciliationRunFees(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	ctx := c.Request.Context()
	run, err := a.recon(c).Run(ctx, c.Param("id"))
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	src, err := a.recon(c).Source(ctx, run.SourceID)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	report, err := a.accountService(c).CheckRunFees(ctx, src, run, a.reconCandidates(c))
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"currency": src.Currency, "report": report})
}
