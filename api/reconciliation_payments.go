package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
)

// maxPaymentSearch is longer than any identifier a provider hands out.
const maxPaymentSearch = 200

// paymentFilter reads the filter both payment routes take, and answers when it is wrong.
// The days are the statement's, and both are included.
func (a Api) paymentFilter(c *gin.Context) (f reconciliation.PaymentFilter, ok bool) {
	refuse := func(message string) (reconciliation.PaymentFilter, bool) {
		respondCode(c, apierror.ErrGenValidation, message, nil)
		return f, false
	}
	f = reconciliation.PaymentFilter{
		SourceID: strings.TrimSpace(c.Query("source_id")),
		Status:   strings.ToLower(strings.TrimSpace(c.Query("status"))),
		Method:   strings.ToLower(strings.TrimSpace(c.Query("method"))),
		Search:   strings.TrimSpace(c.Query("search")),
	}
	if !reconciliation.KnownPaymentStatus(f.Status) {
		return refuse("status must be paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable or failed")
	}
	if len(f.Search) > maxPaymentSearch {
		return refuse("search is too long")
	}
	for _, bound := range []struct {
		name string
		into *time.Time
		days int
	}{{"from", &f.From, 0}, {"to", &f.To, 1}} {
		raw := strings.TrimSpace(c.Query(bound.name))
		if raw == "" {
			continue
		}
		day, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return refuse(bound.name + " must be a date like 2026-12-31")
		}
		*bound.into = day.AddDate(0, 0, bound.days)
	}
	return f, a.requireReconStore(c)
}

// GetReconciliationPayments lists the payments of every provider, newest first.
func (a Api) GetReconciliationPayments(c *gin.Context) {
	limit, offset, ok := paginationParams(c)
	if !ok {
		return
	}
	filter, ok := a.paymentFilter(c)
	if !ok {
		return
	}
	filter.Limit, filter.Offset = limit, offset
	list, err := a.recon(c).Payments(c.Request.Context(), filter)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	var ids []string
	for _, p := range list {
		for _, m := range p.Movements {
			ids = append(ids, m.InternalIDs...)
		}
	}
	c.JSON(http.StatusOK, model2.NewPaymentResponses(list, a.ledgerEntries(c, ids)))
}

// GetReconciliationPaymentSummary adds up the payments a filter chooses, by currency.
func (a Api) GetReconciliationPaymentSummary(c *gin.Context) {
	filter, ok := a.paymentFilter(c)
	if !ok {
		return
	}
	totals, err := a.recon(c).SummarizePayments(c.Request.Context(), filter)
	if err != nil {
		a.respondReconError(c, err)
		return
	}
	c.JSON(http.StatusOK, model2.NewPaymentTotalResponses(totals))
}
