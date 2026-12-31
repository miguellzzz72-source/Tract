package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	authz "github.com/miguellzzz72-source/tract/api/middleware"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// ledgerPushRequest is the body of a real-time push.
//
// Entries is an array so a client can send one or a thousand with the same shape.
// Pushing one at a time — the way an ERP does it as invoices are booked — is an
// array of one, and a batch is the same request with more in it.
type ledgerPushRequest struct {
	Currency  string            `json:"currency"`
	Precision int               `json:"precision"`
	Label     string            `json:"label"`
	Entries   []ledgerPushEntry `json:"entries"`
}

// ledgerPushEntry is one entry, in the canonical vocabulary.
type ledgerPushEntry struct {
	ExternalID  string `json:"external_id"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	OccurredAt  string `json:"occurred_at"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
}

func (a Api) registerReconciliationLedgerRoutes(router *gin.Engine) {
	router.POST("/reconciliation/ledger/import", a.ImportReconciliationLedger)
	router.POST("/reconciliation/ledger/entries", a.PushReconciliationLedgerEntries)
}

// ledgerFormMemory is how much of an uploaded file stays in memory; the rest goes to a
// temporary file. The router uses the same value.
const ledgerFormMemory = 8 << 20

// ImportReconciliationLedger loads the client's ledger entries from a file.
//
// This is the other half of a reconciliation that most providers cannot offer: a
// payment provider has the statement, and only the client has the ledger. Importing
// it here is what turns "here is your statement" into "here is what does not add
// up".
//
// One endpoint for every ERP. The canonical fields and the field map are the same
// machinery the statement upload uses, so an ERP that exports CSV needs no adapter
// and no deployment.
func (a Api) ImportReconciliationLedger(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}

	// Bound the body before anything reads it: asking for the first form field parses
	// the whole upload.
	if cfg, cfgErr := config.Fetch(); cfgErr == nil && cfg.Server.MaxUploadSizeMB > 0 {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body,
			int64(cfg.Server.MaxUploadSizeMB)*1024*1024)
	}
	var tooLarge *http.MaxBytesError
	if err := c.Request.ParseMultipartForm(ledgerFormMemory); errors.As(err, &tooLarge) {
		respondCode(c, apierror.ErrGenPayloadTooLarge, "upload exceeds the maximum allowed size", nil)
		return
	}

	currency := strings.ToUpper(strings.TrimSpace(c.PostForm("currency")))
	if currency == "" {
		respondCode(c, apierror.ErrGenValidation,
			"currency is required: the ledger has to be imported in the same unit as the statement", nil)
		return
	}

	precision, err := strconv.Atoi(strings.TrimSpace(c.PostForm("precision")))
	if err != nil || precision <= 0 {
		// No default. A ledger imported at the wrong precision is off by a hundred
		// on every row, and the error looks like a systematic divergence rather
		// than a unit mistake.
		respondCode(c, apierror.ErrGenValidation,
			"precision is required and must be positive, e.g. 100 for cents", nil)
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		respondCode(c, apierror.ErrGenValidation, `a file part named "file" is required`, nil)
		return
	}
	defer func() { _ = file.Close() }()

	format := formatFromFilename(header.Filename)
	if format == "" {
		respondCode(c, apierror.ErrGenValidation, "file must end in .csv, .json, .ofx, .xlsx or .xls", nil)
		return
	}

	opts := reconciliation.ImportOptions{
		Currency:     currency,
		Precision:    precision,
		Label:        strings.TrimSpace(c.PostForm("label")),
		AmountFormat: strings.TrimSpace(c.PostForm("amount_format")),
	}
	if fieldMap := strings.TrimSpace(c.PostForm("field_map")); fieldMap != "" {
		if err := json.Unmarshal([]byte(fieldMap), &opts.FieldMap); err != nil {
			respondCode(c, apierror.ErrGenValidation,
				"field_map must be a JSON object of canonical field to column, e.g. {\"amount\":\"Valor\"}", nil)
			return
		}
	}

	result, err := a.accountService(c).ImportLedgerEntries(c.Request.Context(), file, format, opts)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	a.warnUnusedLedger(c, result)
	audited(c, "", "", "imported", strconv.Itoa(result.Imported), "skipped", strconv.Itoa(result.Skipped))
	c.JSON(http.StatusCreated, result)
}

// PushReconciliationLedgerEntries accepts ledger entries as they happen.
//
// The file import exists for a monthly close; this exists for the ERP that knows an
// invoice was booked the moment it was booked. Same table, same matcher, same
// idempotency — only the transport differs.
func (a Api) PushReconciliationLedgerEntries(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}

	var req ledgerPushRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, "invalid body: "+err.Error(), nil)
		return
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		respondCode(c, apierror.ErrGenValidation,
			"currency is required: the ledger has to be imported in the same unit as the statement", nil)
		return
	}
	if req.Precision <= 0 {
		respondCode(c, apierror.ErrGenValidation,
			"precision is required and must be positive, e.g. 100 for cents", nil)
		return
	}
	if len(req.Entries) == 0 {
		respondCode(c, apierror.ErrGenValidation, "entries is required", nil)
		return
	}

	entries := make([]reconciliation.LedgerEntryInput, 0, len(req.Entries))
	for i, e := range req.Entries {
		occurredAt, perr := time.Parse(time.RFC3339, strings.TrimSpace(e.OccurredAt))
		if perr != nil {
			// Rejected as a whole rather than partially: a client that sent a bad
			// date has a bug, and importing the rest would hide it behind a count
			// that looks almost right.
			respondCode(c, apierror.ErrGenValidation,
				"entry "+strconv.Itoa(i)+": occurred_at must be RFC3339, e.g. 2026-01-05T12:00:00Z", nil)
			return
		}
		entries = append(entries, reconciliation.LedgerEntryInput{
			ExternalID:  e.ExternalID,
			Amount:      e.Amount,
			Currency:    e.Currency,
			OccurredAt:  occurredAt,
			Reference:   e.Reference,
			Description: e.Description,
		})
	}

	result, err := a.accountService(c).PushLedgerEntries(c.Request.Context(), entries,
		reconciliation.ImportOptions{
			Currency:  currency,
			Precision: req.Precision,
			Label:     strings.TrimSpace(req.Label),
		})
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	a.warnUnusedLedger(c, result)
	c.JSON(http.StatusCreated, result)
}

// warnUnusedLedger flags entries stored on a server that matches against its
// internal ledger: the import succeeds and no run ever reads them. Accounts
// always match their imports, so only the operator is told.
func (a Api) warnUnusedLedger(c *gin.Context, result *reconciliation.ImportResult) {
	if _, internal := a.reconLedger.(LedgerCandidates); !internal || !a.isOperator(c) || result.Imported+result.Skipped == 0 {
		return
	}
	result.Warning = "these entries were stored but will not be used: matching reads the internal ledger. " +
		"Set TRACT_RECONCILIATION_CANDIDATE_SOURCE=erp and restart the server and workers to match against them"
	logrus.Warn("reconciliation ledger import: " + result.Warning)
}

// actorFromContext names who is behind a decision.
//
// Two facts, and the record keeps them apart: the declared name is what the person
// says, the key name is what authenticated. Neither replaces the other — a
// credential proves the call, a declaration expresses intent — so an auditor sees
// both and can tell a claim from a fact.
//
// When the key is named and the caller declared nothing, the key's name is used: a
// per-person key already identifies the person, and making them type it again is
// friction that buys nothing. With the master key there is no name to fall back on,
// so the declaration stays required — which is the honest outcome, because that key
// belongs to the operator and names nobody.
//
// Somebody signed in to the console is that person: see declaredName.
func actorFromContext(c *gin.Context, declared string) reconciliation.Actor {
	actor := reconciliation.Actor{Name: declaredName(c, declared)}
	if v, ok := c.Get("apiKey"); ok {
		if k, ok := v.(*model.APIKey); ok && k != nil {
			actor.Key = strings.TrimSpace(k.Name)
		}
	}
	if actor.Name == "" {
		actor.Name = actor.Key
	}
	return actor
}

// declaredName is the name a decision is signed with. A caller with a key declares it.
// A session already proves who is there, so it signs with that person's name and
// whatever the request says is ignored: anybody could type a colleague's.
func declaredName(c *gin.Context, declared string) string {
	session, ok := authz.ConsoleSession(c)
	if !ok {
		return strings.TrimSpace(declared)
	}
	if session.User.Name != "" {
		return session.User.Name
	}
	return session.User.Email
}

// approverName is the name looked up in a rule's list of approvers. Somebody signed in to
// the console is there by email: names are not unique, and an owner can give anybody the
// name of an approver.
func approverName(c *gin.Context, declared string) string {
	if session, ok := authz.ConsoleSession(c); ok {
		return session.User.Email
	}
	return strings.TrimSpace(declared)
}
