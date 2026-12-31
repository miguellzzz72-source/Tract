package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// LedgerEntries implements reconciliation.LedgerEntrySource over the internal ledger.
func (l LedgerCandidates) LedgerEntries(ctx context.Context, ids []string) ([]*reconciliation.LedgerEntry, error) {
	if l.Ledger == nil {
		return nil, errString("no ledger attached")
	}
	return l.Ledger.ReconciliationLedgerEntries(ctx, reconciliation.DefaultOwner, ids)
}

// ledgerEntries names the entries behind a set of internal ids, for whoever is asking.
//
// The account's own import comes first. What it does not hold can only be a transaction of
// the ledger, and each account is told about its own.
// A failure is logged and hides no pair or finding, for the reason sourcePrecision gives.
func (a Api) ledgerEntries(c *gin.Context, ids []string) map[string]*reconciliation.LedgerEntry {
	named := make(map[string]*reconciliation.LedgerEntry, len(ids))
	missing := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, seen := named[id]; !seen {
			named[id] = nil
			missing = append(missing, id)
		}
	}
	ask := func(source reconciliation.LedgerEntrySource) {
		if len(missing) == 0 {
			return
		}
		entries, err := source.LedgerEntries(c.Request.Context(), missing)
		if err != nil {
			logrus.WithError(err).Error("reconciliation: ledger entries could not be named")
			return
		}
		for _, e := range entries {
			named[e.ID] = e
		}
		rest := missing[:0]
		for _, id := range missing {
			if named[id] == nil {
				rest = append(rest, id)
			}
		}
		missing = rest
	}

	ask(a.recon(c))
	if internal, ok := a.reconLedger.(reconciliation.LedgerEntrySource); ok && a.isOperator(c) {
		ask(internal)
	} else if a.tract != nil {
		ask(BalanceCandidates{Ledger: a.tract, Owner: a.accountOwner(c)})
	}
	return named
}

func (a Api) pairResponses(c *gin.Context, pairs []*reconciliation.StoredPair, precision int) []model2.PairResponse {
	var ids []string
	for _, p := range pairs {
		ids = append(ids, p.InternalIDs...)
	}
	named := a.ledgerEntries(c, ids)
	out := model2.NewPairResponses(pairs, precision)
	for i := range out {
		out[i].LedgerEntries = model2.NewLedgerEntryResponses(out[i].InternalIDs, named)
	}
	return out
}

func (a Api) pairResponse(c *gin.Context, pair *reconciliation.StoredPair) model2.PairResponse {
	return a.pairResponses(c, []*reconciliation.StoredPair{pair}, a.sourcePrecision(c, pair.SourceID))[0]
}

func (a Api) exceptionResponses(c *gin.Context, list []*reconciliation.Exception) []model2.ExceptionResponse {
	var ids []string
	for _, e := range list {
		ids = append(ids, e.InternalIDs...)
	}
	named := a.ledgerEntries(c, ids)
	out := model2.NewExceptionResponses(list)
	for i := range out {
		out[i].LedgerEntries = model2.NewLedgerEntryResponses(out[i].InternalIDs, named)
	}
	return out
}

func (a Api) exceptionResponse(c *gin.Context, e *reconciliation.Exception) model2.ExceptionResponse {
	return a.exceptionResponses(c, []*reconciliation.Exception{e})[0]
}

// ResolveReconciliationExceptions closes several findings of one run with one decision.
//
// The findings are named one by one instead of by a filter: what the caller confirmed is
// exactly what may change. One somebody else decided in the meantime keeps that decision
// and is counted as skipped, together with ids that are not findings of this run.
func (a Api) ResolveReconciliationExceptions(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	runID, ok := c.Params.Get("id")
	if !ok {
		respondCode(c, apierror.ErrGenMissingParameter, "id is required", nil)
		return
	}

	var req model2.ResolveExceptionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil,
			withLegacyKey("errors"))
		return
	}
	status, actor, ok := resolutionFrom(c, req.ResolveExceptionRequest)
	if !ok {
		return
	}
	ids, err := distinctFindings(req.ExceptionIDs)
	if err != nil {
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil)
		return
	}

	ctx := c.Request.Context()
	if _, err := a.recon(c).Run(ctx, runID); err != nil {
		a.respondReconError(c, err)
		return
	}
	at := time.Now()
	changed, err := a.recon(c).ResolveExceptions(ctx, runID, ids, status, strings.TrimSpace(req.Resolution), actor, at)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	audited(c, runID, "", "status", status, "findings", strconv.Itoa(changed), "signed_as", actor.Name)
	c.JSON(http.StatusOK, model2.ResolveExceptionsResponse{
		RunID: runID, Status: status, Requested: len(ids), Changed: changed, Skipped: len(ids) - changed,
		ResolvedBy: actor.Name, ResolvedByKey: actor.Key, ResolvedAt: at,
	})
}

// distinctFindings checks the findings of a bulk decision and drops repeated ones.
func distinctFindings(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, errString("exception_ids is required")
	}
	if len(ids) > reconciliation.MaxBulkFindings {
		return nil, fmt.Errorf("exception_ids has %d findings, the limit for one request is %d", len(ids), reconciliation.MaxBulkFindings)
	}
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return nil, errString("exception_ids must not contain an empty id")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}
