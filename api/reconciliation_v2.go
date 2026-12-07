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
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// The reconciliation module adds a second, additive surface under
// /reconciliation. The routes that already existed — /reconciliation/upload,
// /reconciliation/start, /reconciliation/:id — are untouched, so a client that
// integrates with today's Tract keeps working exactly as it does.
//
// The split is:
//
//	source : where records come from (file, http pull, or provider push)
//	ingest : one batch that arrived, with its own counts and errors
//	record : one normalized external transaction, money as an exact integer
//
// Matching, exceptions, resolution and close build on these in later slices.

// registerReconciliationV2Routes mounts the module.
func (a Api) registerReconciliationV2Routes(router *gin.Engine) {
	router.POST("/reconciliation/sources", a.CreateReconciliationSource)
	router.GET("/reconciliation/sources", a.GetReconciliationSources)
	router.GET("/reconciliation/sources/:id", a.GetReconciliationSource)
	router.PUT("/reconciliation/sources/:id", a.UpdateReconciliationSource)

	// Three ways in, one normalization. A file is pushed by an operator, an
	// http source is pulled by Tract, and a push source is called by the
	// provider's webhook.
	router.POST("/reconciliation/sources/:id/upload", a.UploadToReconciliationSource)
	router.POST("/reconciliation/sources/:id/pull", a.PullReconciliationSource)
	router.POST("/reconciliation/sources/:id/records", a.PushToReconciliationSource)

	router.GET("/reconciliation/ingests", a.GetReconciliationIngests)
	router.GET("/reconciliation/ingests/:id", a.GetReconciliationIngest)
	router.GET("/reconciliation/ingests/:id/records", a.GetReconciliationIngestRecords)
}

// requireReconStore answers 503 when the API was built without a store.
func (a Api) requireReconStore(c *gin.Context) bool {
	if a.recon == nil {
		respondCode(c, apierror.ErrReconUnavailable,
			"reconciliation module is not available in this deployment", nil)
		return false
	}
	return true
}

// reconService builds the ingestion service on top of the store.
func (a Api) reconService() *reconciliation.Service {
	return &reconciliation.Service{Store: a.recon, HTTP: &reconciliation.HTTPProvider{}}
}

// respondReconError maps domain errors to catalog codes.
func (a Api) respondReconError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, reconciliation.ErrNoSource),
		errors.Is(err, reconciliation.ErrNoIngest),
		errors.Is(err, reconciliation.ErrNoRun),
		errors.Is(err, reconciliation.ErrNoPair),
		errors.Is(err, reconciliation.ErrNoException):
		respondCode(c, apierror.ErrReconNotFound, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrExceptionClosed):
		respondCode(c, apierror.ErrReconAlreadyReviewed, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrPairReviewed):
		// The decision is signed; changing it silently would erase who approved
		// what, which is the one thing this endpoint exists to prevent.
		respondCode(c, apierror.ErrReconAlreadyReviewed, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrInvalidDecision):
		respondCode(c, apierror.ErrReconInvalidDecision, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrTooManyRecords):
		respondCode(c, apierror.ErrReconSelectionTooLarge, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrNoRule):
		respondCode(c, apierror.ErrReconRuleNotFound, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrNoAdjustment):
		respondCode(c, apierror.ErrReconNotFound, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrInvalidRule):
		respondCode(c, apierror.ErrReconRuleInvalid, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrRuleAmbiguous):
		// Several rules cover the finding, so which account money lands in is
		// genuinely unknown. Guessing would produce a draft that looks approved.
		respondCode(c, apierror.ErrReconRuleAmbiguous, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrRuleInactive),
		errors.Is(err, reconciliation.ErrRuleMismatch),
		errors.Is(err, reconciliation.ErrNotAdjustable),
		errors.Is(err, reconciliation.ErrNothingToAdjust):
		respondCode(c, apierror.ErrReconAdjustmentNotAllowed, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrAdjustmentTooLarge):
		respondCode(c, apierror.ErrReconAdjustmentTooLarge, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrAdjustmentExists):
		respondCode(c, apierror.ErrReconAdjustmentExists, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrAdjustmentDecided):
		respondCode(c, apierror.ErrReconAlreadyReviewed, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrNotAuthorized):
		respondCode(c, apierror.ErrReconNotAuthorized, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrNoClose):
		// "This run has no close" is an answer, not a fault: an open run is the
		// normal state of a run.
		respondCode(c, apierror.ErrReconCloseNotFound, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrAlreadyClosed):
		// The existing close is not overwritten, so the message carries its
		// identifier: the caller wants to read the record, not to try again.
		respondCode(c, apierror.ErrReconAlreadyClosed, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrCloseBlocked):
		// Something is still open. 409 rather than 422: the request was
		// well-formed and the answer is "not yet", which may become "yes" once
		// the named findings are dealt with.
		respondCode(c, apierror.ErrReconCloseBlocked, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrCloseNeedsNote):
		respondCode(c, apierror.ErrReconCloseNeedsNote, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrMissingActor):
		// A decision without a name is a malformed request, not a server fault.
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrInvalidSource):
		// A source definition is the caller's own input, so a rejected one is a
		// validation failure. Reporting it as an upload failure would send an
		// operator looking at a file that was never involved.
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrInvalidFormat),
		errors.Is(err, reconciliation.ErrEmptyValue),
		errors.Is(err, reconciliation.ErrNotANumber),
		errors.Is(err, reconciliation.ErrAmountSign),
		errors.Is(err, reconciliation.ErrAmountPrecision),
		errors.Is(err, reconciliation.ErrAmountRange):
		// A record we cannot parse is the caller's to fix. Reporting 500 for it
		// sends an operator hunting for a server fault that does not exist.
		respondCode(c, apierror.ErrReconUploadFailed, err.Error(), nil)
	default:
		respondError(c, err)
	}
}

// --- sources ---------------------------------------------------------------

// CreateReconciliationSource registers a new origin of records.
func (a Api) CreateReconciliationSource(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}

	var req model2.SourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	src := req.ToSource()
	if err := src.Validate(); err != nil {
		a.respondReconError(c, err)
		return
	}

	ctx := c.Request.Context()
	if err := a.recon.SaveSource(ctx, src); err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewSourceResponse(src))
}

// GetReconciliationSources lists sources, optionally only the active ones.
func (a Api) GetReconciliationSources(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	activeOnly := false
	switch strings.ToLower(c.Query("active")) {
	case "", "false":
	case "true":
		activeOnly = true
	default:
		respondCode(c, apierror.ErrGenValidation, "active must be true or false", nil)
		return
	}

	sources, err := a.recon.Sources(c.Request.Context(), activeOnly, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}

	out := make([]model2.SourceResponse, 0, len(sources))
	for _, s := range sources {
		out = append(out, model2.NewSourceResponse(s))
	}
	c.JSON(http.StatusOK, out)
}

// GetReconciliationSource returns one source.
func (a Api) GetReconciliationSource(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	src, err := a.recon.Source(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewSourceResponse(src))
}

// UpdateReconciliationSource replaces a source's configuration.
func (a Api) UpdateReconciliationSource(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.SourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}

	ctx := c.Request.Context()
	existing, err := a.recon.Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}

	updated := req.ToSource()
	updated.ID = existing.ID
	if err := updated.Validate(); err != nil {
		a.respondReconError(c, err)
		return
	}
	if err := a.recon.UpdateSource(ctx, updated); err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewSourceResponse(updated))
}

// --- ingestion -------------------------------------------------------------

// UploadToReconciliationSource ingests a CSV or JSON document.
func (a Api) UploadToReconciliationSource(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	src, err := a.recon.Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if !src.Active {
		respondCode(c, apierror.ErrReconSourceInactive, "source is inactive", nil)
		return
	}

	// Bound the body before reading a byte of it.
	if cfg, cfgErr := config.Fetch(); cfgErr == nil && cfg.Server.MaxUploadSizeMB > 0 {
		maxBytes := int64(cfg.Server.MaxUploadSizeMB) * 1024 * 1024
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		if strings.Contains(err.Error(), "request body too large") {
			respondCode(c, apierror.ErrGenPayloadTooLarge,
				"upload exceeds the maximum allowed size", nil)
			return
		}
		respondCode(c, apierror.ErrReconUploadFailed, "a file part named \"file\" is required", nil)
		return
	}
	defer func() { _ = file.Close() }()

	format := formatFromFilename(header.Filename)
	if format == "" {
		respondCode(c, apierror.ErrReconUploadFailed,
			"file must end in .csv or .json", nil)
		return
	}

	ing, err := a.reconService().IngestFile(ctx, src, file, format)
	if err != nil {
		if ing != nil {
			// The ingest row exists and carries the reason; return it so the
			// caller sees the counts as well as the failure.
			c.JSON(http.StatusUnprocessableEntity, gin.H{
				"error":   err.Error(),
				"ingest":  model2.NewIngestResponse(ing),
				"message": "the file was recorded as a failed ingest; see error for the reason",
			})
			return
		}
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewIngestResponse(ing))
}

// PullReconciliationSource fetches from an http source now.
func (a Api) PullReconciliationSource(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	src, err := a.recon.Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if src.Kind != reconciliation.KindHTTP {
		respondCode(c, apierror.ErrReconSourceKindMismatch,
			"only http sources can be pulled; use upload or push for "+src.Kind, nil)
		return
	}
	if !src.Active {
		respondCode(c, apierror.ErrReconSourceInactive, "source is inactive", nil)
		return
	}

	ing, err := a.reconService().IngestHTTP(ctx, src)
	if err != nil {
		if ing != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{
				"error":  err.Error(),
				"ingest": model2.NewIngestResponse(ing),
			})
			return
		}
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewIngestResponse(ing))
}

// PushToReconciliationSource ingests records a provider posts to us.
func (a Api) PushToReconciliationSource(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ctx := c.Request.Context()
	src, err := a.recon.Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if !src.Active {
		respondCode(c, apierror.ErrReconSourceInactive, "source is inactive", nil)
		return
	}

	// Read with a hard ceiling: a webhook endpoint that accepts unbounded
	// bodies is a memory exhaustion bug waiting for a bad day.
	const maxPushBytes = 8 << 20
	payload, err := io.ReadAll(io.LimitReader(c.Request.Body, maxPushBytes+1))
	if err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, "could not read the request body", nil)
		return
	}
	if int64(len(payload)) > maxPushBytes {
		respondCode(c, apierror.ErrGenPayloadTooLarge, "payload exceeds 8MB", nil)
		return
	}
	if len(payload) == 0 {
		respondCode(c, apierror.ErrGenValidation, "request body is empty", nil)
		return
	}

	ing, err := a.reconService().IngestPush(ctx, src, payload)
	if err != nil {
		if ing != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{
				"error":  err.Error(),
				"ingest": model2.NewIngestResponse(ing),
			})
			return
		}
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusCreated, model2.NewIngestResponse(ing))
}

// --- ingests ---------------------------------------------------------------

// GetReconciliationIngests lists ingests, newest first.
func (a Api) GetReconciliationIngests(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}

	status := c.Query("status")
	if status != "" && status != reconciliation.IngestPending &&
		status != reconciliation.IngestRunning && status != reconciliation.IngestCompleted &&
		status != reconciliation.IngestFailed {
		respondCode(c, apierror.ErrGenValidation,
			"status must be pending, running, completed or failed", nil)
		return
	}

	ingests, err := a.recon.Ingests(c.Request.Context(), c.Query("source_id"), status, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}

	out := make([]model2.IngestResponse, 0, len(ingests))
	for _, ing := range ingests {
		out = append(out, model2.NewIngestResponse(ing))
	}
	c.JSON(http.StatusOK, out)
}

// GetReconciliationIngest returns one ingest.
func (a Api) GetReconciliationIngest(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	id, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	ing, err := a.recon.Ingest(c.Request.Context(), id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewIngestResponse(ing))
}

// GetReconciliationIngestRecords returns the normalized records of one ingest.
func (a Api) GetReconciliationIngestRecords(c *gin.Context) {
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

	ctx := c.Request.Context()
	// Check the ingest exists first: an empty list and a missing ingest must
	// not look the same to someone debugging a silent upload.
	if _, err := a.recon.Ingest(ctx, id); err != nil {
		a.respondReconError(c, err)
		return
	}

	records, err := a.recon.Records(ctx, id, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewRecordResponses(records))
}

// formatFromFilename maps an extension to a parser.
func formatFromFilename(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv", ".txt", ".tsv":
		return "csv"
	case ".json":
		return "json"
	default:
		return ""
	}
}
