package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// openPaymentRequest is one charge that moved no money yet, from a system of the
// customer's own. Days are written like 2026-12-31.
type openPaymentRequest struct {
	PaymentID   string `json:"payment_id"`
	Status      string `json:"status"`
	Amount      string `json:"amount"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Method      string `json:"method"`
	CreatedAt   string `json:"created_at"`
	DueAt       string `json:"due_at"`
}

// ReplaceReconciliationOpenPayments stores the open charges of a source, in place of the
// ones stored before. One bad item refuses all of them: half a picture is a wrong one.
func (a Api) ReplaceReconciliationOpenPayments(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}
	var items []openPaymentRequest
	if err := c.ShouldBindJSON(&items); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil, withLegacyKey("errors"))
		return
	}
	ctx := c.Request.Context()
	src, err := a.recon(c).Source(ctx, c.Param("id"))
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	if len(items) > reconciliation.MaxOpenPayments {
		respondCode(c, apierror.ErrGenValidation, fmt.Sprintf("a source has at most %d open payments", reconciliation.MaxOpenPayments), nil)
		return
	}
	list := make([]*reconciliation.OpenPayment, 0, len(items))
	seen := map[string]bool{}
	for i, item := range items {
		open, err := item.read(src)
		if err == nil && seen[open.PaymentID] {
			err = errString("payment_id is repeated")
		}
		if err != nil {
			respondCode(c, apierror.ErrGenValidation, fmt.Sprintf("item %d: %v", i, err), nil)
			return
		}
		seen[open.PaymentID] = true
		list = append(list, open)
	}
	now := time.Now().UTC()
	if err := a.recon(c).ReplaceOpenPayments(ctx, src.ID, list, now); err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"source_id": src.ID, "count": len(list), "as_of": now})
}

func (r openPaymentRequest) read(src *reconciliation.Source) (*reconciliation.OpenPayment, error) {
	precision := src.Precision
	if precision <= 0 {
		precision = 100
	}
	open := &reconciliation.OpenPayment{
		PaymentID: strings.TrimSpace(r.PaymentID), Status: strings.ToLower(strings.TrimSpace(r.Status)),
		Reference: strings.TrimSpace(r.Reference), Description: strings.TrimSpace(r.Description),
		Method: reconciliation.PaymentMethod(r.Method), Currency: src.Currency, Precision: precision,
	}
	if open.PaymentID == "" {
		return nil, errString("payment_id is required")
	}
	if !reconciliation.KnownOpenStatus(open.Status) {
		return nil, errString("status must be pending, overdue, receivable or failed")
	}
	amount, err := reconciliation.ParseAmount(r.Amount, precision, reconciliation.FormatPlain)
	if err != nil || amount.Sign() <= 0 {
		return nil, errString("amount must be a positive decimal like 10.00")
	}
	open.Amount = amount
	if open.CreatedAt, err = reconciliation.ParseTime(r.CreatedAt); err != nil {
		return nil, errString("created_at must be a date like 2026-12-31")
	}
	if strings.TrimSpace(r.DueAt) != "" {
		if open.DueAt, err = reconciliation.ParseTime(r.DueAt); err != nil {
			return nil, errString("due_at must be a date like 2026-12-31")
		}
	}
	return open, nil
}
