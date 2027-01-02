package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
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
	router.POST("/reconciliation/sources/preview", a.PreviewReconciliationSource)
	router.GET("/reconciliation/sources", a.GetReconciliationSources)
	router.GET("/reconciliation/sources/:id", a.GetReconciliationSource)
	router.PUT("/reconciliation/sources/:id", a.UpdateReconciliationSource)
	router.PUT("/reconciliation/sources/:id/fees", a.SetReconciliationSourceFees)
	router.GET("/reconciliation/runs/:id/fees", a.GetReconciliationRunFees)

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
	if a.reconStores == nil {
		respondCode(c, apierror.ErrReconUnavailable,
			"reconciliation module is not available in this deployment", nil)
		return false
	}
	return true
}

// reconService builds the ingestion service on top of one account's store.
func (a Api) reconService(store reconciliation.Store, owner string) *reconciliation.Service {
	// The connector is injectable, and its endpoint is configurable, so a test or a
	// sandbox can stand in for production without changing what the code asks for.
	// Dropping this back to a bare provider silently sends every call to the real
	// API — which is how the connect tests started getting a 401 from AbacatePay
	// instead of an answer from their own stub.
	provider := a.reconHTTP
	if provider == nil {
		provider = &reconciliation.HTTPProvider{}
	}
	if conf, err := config.Fetch(); err == nil && conf != nil {
		if provider.AbacatePayBaseURL == "" {
			provider.AbacatePayBaseURL = conf.Reconciliation.AbacatePayBaseURL
		}
		if provider.StripeBaseURL == "" {
			provider.StripeBaseURL = conf.Reconciliation.StripeBaseURL
		}
		if provider.MercadoPagoBaseURL == "" {
			provider.MercadoPagoBaseURL = conf.Reconciliation.MercadoPagoBaseURL
		}
		if provider.PagarMeBaseURL == "" {
			provider.PagarMeBaseURL = conf.Reconciliation.PagarMeBaseURL
		}
		if provider.AsaasBaseURL == "" {
			provider.AsaasBaseURL = conf.Reconciliation.AsaasBaseURL
		}
	}
	svc := &reconciliation.Service{Store: store, HTTP: provider}
	if a.tract != nil {
		svc.Balances = BalanceCandidates{Ledger: a.tract, Owner: owner}
	}
	return svc
}

// respondReconError maps domain errors to catalog codes.
func (a Api) respondReconError(c *gin.Context, err error) {
	if code, ok := reconErrorCode(err); ok {
		respondCode(c, code, err.Error(), nil)
		return
	}
	respondError(c, err)
}

// reconErrorCode resolves a reconciliation error to a catalog code.
//
// It is a function of its own rather than a switch that writes the response,
// because one endpoint cannot use the writer: a failed matching pass answers
// with the run alongside the error, and the caller still needs a stable code to
// branch on instead of parsing a message.
func reconErrorCode(err error) (apierror.ErrorCode, bool) {
	switch {
	case errors.Is(err, reconciliation.ErrNoSource),
		errors.Is(err, reconciliation.ErrNoIngest),
		errors.Is(err, reconciliation.ErrNoRun),
		errors.Is(err, reconciliation.ErrNoPair),
		errors.Is(err, reconciliation.ErrNoException),
		errors.Is(err, reconciliation.ErrNoAdjustment):
		return apierror.ErrReconNotFound, true
	case errors.Is(err, reconciliation.ErrExceptionClosed),
		errors.Is(err, reconciliation.ErrPairReviewed),
		errors.Is(err, reconciliation.ErrAdjustmentDecided):
		// A decision is signed. Changing it silently would erase who approved
		// what, which is the one thing these endpoints exist to prevent.
		return apierror.ErrReconAlreadyReviewed, true
	case errors.Is(err, reconciliation.ErrInvalidDecision):
		return apierror.ErrReconInvalidDecision, true
	case errors.Is(err, reconciliation.ErrTooManyRecords):
		return apierror.ErrReconSelectionTooLarge, true
	case errors.Is(err, reconciliation.ErrAccountLimit):
		return apierror.ErrReconAccountLimit, true
	case errors.Is(err, reconciliation.ErrNoRule):
		return apierror.ErrReconRuleNotFound, true
	case errors.Is(err, reconciliation.ErrInvalidRule):
		return apierror.ErrReconRuleInvalid, true
	case errors.Is(err, reconciliation.ErrRuleAmbiguous):
		// Several rules cover the finding, so which account money lands in is
		// genuinely unknown. Guessing would produce a draft that looks approved.
		return apierror.ErrReconRuleAmbiguous, true
	case errors.Is(err, reconciliation.ErrRuleInactive),
		errors.Is(err, reconciliation.ErrRuleMismatch),
		errors.Is(err, reconciliation.ErrNotAdjustable),
		errors.Is(err, reconciliation.ErrNothingToAdjust):
		return apierror.ErrReconAdjustmentNotAllowed, true
	case errors.Is(err, reconciliation.ErrAdjustmentTooLarge):
		return apierror.ErrReconAdjustmentTooLarge, true
	case errors.Is(err, reconciliation.ErrAdjustmentExists):
		return apierror.ErrReconAdjustmentExists, true
	case errors.Is(err, reconciliation.ErrNotAuthorized):
		return apierror.ErrReconNotAuthorized, true
	case errors.Is(err, reconciliation.ErrNoClose):
		// "This run has no close" is an answer, not a fault: an open run is the
		// normal state of a run.
		return apierror.ErrReconCloseNotFound, true
	case errors.Is(err, reconciliation.ErrAlreadyClosed):
		// The existing close is not overwritten, so the message carries its
		// identifier: the caller wants to read the record, not to try again.
		return apierror.ErrReconAlreadyClosed, true
	case errors.Is(err, reconciliation.ErrCloseBlocked):
		// Something is still open. 409 rather than 422: the request was
		// well-formed and the answer is "not yet", which may become "yes" once
		// the named findings are dealt with.
		return apierror.ErrReconCloseBlocked, true
	case errors.Is(err, reconciliation.ErrCloseNeedsNote):
		return apierror.ErrReconCloseNeedsNote, true
	case errors.Is(err, reconciliation.ErrMissingActor),
		errors.Is(err, reconciliation.ErrInvalidSource):
		// A decision without a name, and a source definition that does not
		// validate, are both the caller's own input. Reporting either as an
		// upload failure would send an operator looking at a file that was
		// never involved.
		return apierror.ErrGenValidation, true
	case errors.Is(err, reconciliation.ErrSourcePrecisionLocked):
		return apierror.ErrReconSourcePrecisionLocked, true
	case errors.Is(err, reconciliation.ErrPrecisionMismatch):
		// The data itself is inconsistent, so no retry of the same request will
		// help: somebody has to look at the source and its history.
		return apierror.ErrReconPrecisionMismatch, true
	case errors.Is(err, reconciliation.ErrInvalidFormat),
		errors.Is(err, reconciliation.ErrLedgerDebitCredit),
		errors.Is(err, reconciliation.ErrLedgerIndicator),
		errors.Is(err, reconciliation.ErrEmptyValue),
		errors.Is(err, reconciliation.ErrNotANumber),
		errors.Is(err, reconciliation.ErrAmountSign),
		errors.Is(err, reconciliation.ErrAmountPrecision),
		errors.Is(err, reconciliation.ErrAmountRange):
		// A record we cannot parse is the caller's to fix. Reporting 500 for it
		// sends an operator hunting for a server fault that does not exist.
		return apierror.ErrReconUploadFailed, true
	}
	return "", false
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

	if !a.requireOwnLedger(c, req.Config) {
		return
	}

	src := req.ToSource()
	var ok bool
	if src.Config.BalanceID, ok = a.ownBalance(c, src.Config.BalanceID, src.Currency); !ok {
		return
	}
	if err := src.Validate(); err != nil {
		a.respondReconError(c, err)
		return
	}

	if !a.mayConnect(c, nil, src) {
		return
	}
	ctx := c.Request.Context()
	if err := a.recon(c).SaveSource(ctx, src); err != nil {
		a.respondReconError(c, err)
		return
	}
	audited(c, src.ID, src.Name, "kind", string(src.Kind))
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

	sources, err := a.recon(c).Sources(c.Request.Context(), activeOnly, limit, offset)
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

	src, err := a.recon(c).Source(c.Request.Context(), id)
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

	if !a.requireOwnLedger(c, req.Config) {
		return
	}

	ctx := c.Request.Context()
	existing, err := a.recon(c).Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}

	updated := req.ToSource()
	if updated.Config.BalanceID, ok = a.ownBalance(c, updated.Config.BalanceID, updated.Currency); !ok {
		return
	}
	updated.ID = existing.ID
	updated.Config.FeeContract = existing.Config.FeeContract

	// A client that read the source, renamed it and sent the whole object back is
	// sending the mask where the credential was. A masked value means "unchanged";
	// without this the stored credential becomes the literal "********" and the
	// next pull fails with a 401 that reads like a revoked key.
	if err := updated.KeepSecrets(existing); err != nil {
		a.respondReconError(c, err)
		return
	}
	if err := updated.Validate(); err != nil {
		a.respondReconError(c, err)
		return
	}

	if !a.mayConnect(c, existing, updated) {
		return
	}

	// Changing the precision re-scales nothing. Records already stored keep the
	// minor units they were parsed into, so after the change the source would
	// hold rows in two units and every later sum would add cents to thousandths.
	// Refusing is cheaper than discovering it in a close.
	if updated.Precision != existing.Precision {
		recs, err := a.recon(c).RecordsBySource(ctx, id, 1, 0)
		if err != nil {
			a.respondReconError(c, err)
			return
		}
		if len(recs) > 0 {
			a.respondReconError(c, fmt.Errorf(
				"%w: source %s already holds records at precision %d; "+
					"create a new source instead of re-scaling the old one",
				reconciliation.ErrSourcePrecisionLocked, id, existing.Precision))
			return
		}
	}

	if err := a.recon(c).UpdateSource(ctx, updated); err != nil {
		a.respondReconError(c, err)
		return
	}
	audited(c, updated.ID, updated.Name)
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
	src, err := a.recon(c).Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if !src.Active {
		respondCode(c, apierror.ErrReconSourceInactive, "source is inactive", nil)
		return
	}
	if !a.requireBillableAction(c) {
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
			"file must end in .csv, .json, .ofx, .xlsx, .xls or .pdf", nil)
		return
	}

	ing, err := a.accountService(c).IngestFile(ctx, src, file, format)
	if err != nil {
		a.logHiddenError(c, err)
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
	a.recordBillableUsage(c, ing.RecordCount)
	audited(c, src.ID, src.Name, "lines", strconv.Itoa(ing.RecordCount))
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
	src, err := a.recon(c).Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	// Pullable is the module's own definition, not a list repeated here. The
	// provider connector is pullable too, and duplicating the rule in the handler
	// is how the route came to refuse the connector it was built for.
	if !reconciliation.IsPullable(src.Kind) {
		respondCode(c, apierror.ErrReconSourceKindMismatch,
			"only http and provider sources can be pulled; use upload or push for "+src.Kind, nil)
		return
	}
	if !src.Active {
		respondCode(c, apierror.ErrReconSourceInactive, "source is inactive", nil)
		return
	}
	if !a.requireBillableAction(c) {
		return
	}

	ing, err := a.accountService(c).IngestHTTP(ctx, src)
	if err != nil {
		a.logHiddenError(c, err)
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
	a.recordBillableUsage(c, ing.RecordCount)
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
	src, err := a.recon(c).Source(ctx, id)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if !src.Active {
		respondCode(c, apierror.ErrReconSourceInactive, "source is inactive", nil)
		return
	}
	if !a.requireBillableAction(c) {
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

	ing, err := a.accountService(c).IngestPush(ctx, src, payload)
	if err != nil {
		a.logHiddenError(c, err)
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
	a.recordBillableUsage(c, ing.RecordCount)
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

	// Normalised like the exception filters. Without it, "Completed" or
	// "completed " was a validation error instead of a filter.
	status := strings.ToLower(strings.TrimSpace(c.Query("status")))
	if status != "" && status != reconciliation.IngestPending &&
		status != reconciliation.IngestRunning && status != reconciliation.IngestCompleted &&
		status != reconciliation.IngestFailed {
		respondCode(c, apierror.ErrGenValidation,
			"status must be pending, running, completed or failed", nil)
		return
	}

	ingests, err := a.recon(c).Ingests(c.Request.Context(), c.Query("source_id"), status, limit, offset)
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

	ing, err := a.recon(c).Ingest(c.Request.Context(), id)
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
	if _, err := a.recon(c).Ingest(ctx, id); err != nil {
		a.respondReconError(c, err)
		return
	}

	records, err := a.recon(c).Records(ctx, id, limit, offset)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewRecordResponses(records))
}

// bindOptionalJSON decodes a body that may be absent.
//
// The previous check was ContentLength > 0, which is -1 for a chunked request —
// every request through a proxy that streams, and any client that does not set
// Content-Length. Those callers had their payload silently dropped: a close with a
// note came back as "closed_by is required", which reads like a missing field and is
// actually a missing body.
//
// io.EOF is the only error that means "no body". Everything else is the caller's
// problem and must be reported.
func bindOptionalJSON(c *gin.Context, dst any) error {
	err := c.ShouldBindJSON(dst)
	if err == nil || errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// formatFromFilename maps an extension to a parser.
func formatFromFilename(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv", ".txt", ".tsv":
		return "csv"
	case ".json":
		return "json"
	case ".ofx", ".qfx":
		return "ofx"
	case ".xlsx":
		return "xlsx"
	case ".xls":
		return "xls"
	case ".pdf":
		return "pdf"
	default:
		return ""
	}
}
