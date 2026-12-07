/*
Copyright 2024 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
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
//   - A close is signed. closed_by is required, and it is not taken from the API
//     key: the key says which application is calling, the signature says which
//     person is willing to put their name on the numbers.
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
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
				withLegacyKey("errors"))
			return
		}
	}

	actor := strings.TrimSpace(req.ClosedBy)
	if actor == "" {
		respondCode(c, apierror.ErrGenValidation,
			"closed_by is required: a close that does not say who signed it is not a record", nil)
		return
	}

	ctx := c.Request.Context()
	// The run is read first so a wrong identifier answers 404 rather than
	// failing later inside the close computation with something less precise.
	run, err := a.recon.Run(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	src, err := a.recon.Source(ctx, run.SourceID)
	if err != nil {
		a.respondReconError(c, err)
		return
	}

	close, err := a.reconService().CloseRun(ctx, src, id, actor, req.Note)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewCloseResponse(close))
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
	if _, err := a.recon.Run(ctx, id); err != nil {
		a.respondReconError(c, err)
		return
	}

	close, err := a.recon.CloseForRun(ctx, id)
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

	closes, err := a.recon.Closes(c.Request.Context(), strings.TrimSpace(c.Query("source_id")), limit, offset)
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
	close, err := a.recon.Close(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewCloseResponse(close))
}
