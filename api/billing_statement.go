package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/billing"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// The operator's bank statement, read to suggest which charges were paid. It is read and
// forgotten: only the lines that may have paid a charge go back to the browser.

// statementLimit is far more than a year of a small company's account.
const statementLimit = 5 << 20

// ReadBillingStatement suggests which open charges a statement pays.
func (a Api) ReadBillingStatement(c *gin.Context) {
	if !a.requireOperator(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, statementLimit+1<<16)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) || strings.Contains(err.Error(), "request body too large") {
			respondCode(c, apierror.ErrGenPayloadTooLarge, "the statement must have at most 5 MB", nil)
			return
		}
		respondCode(c, apierror.ErrBillStatementUnreadable, "send the statement in a part named \"file\"", nil)
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, statementLimit+1))
	if err != nil || len(data) > statementLimit {
		respondCode(c, apierror.ErrGenPayloadTooLarge, "the statement must have at most 5 MB", nil)
		return
	}
	records, unread, err := reconciliation.ReadStatement(reconciliation.LocalFile{Name: header.Filename, Data: data})
	if err != nil {
		respondCode(c, apierror.ErrBillStatementUnreadable, err.Error(), nil)
		return
	}
	var lines []billing.BankLine
	var from, to time.Time
	deposits := 0
	for _, r := range records {
		if r.Amount == nil || !r.Amount.IsInt64() || (r.Currency != "" && r.Currency != billing.CurrencyBRL) {
			continue
		}
		line := billing.BankLine{Day: billing.StatementDay(r.OccurredAt), AmountCents: r.Amount.Int64(),
			Text: strings.TrimSpace(r.Description + " " + r.Reference)}
		lines = append(lines, line)
		if line.AmountCents > 0 {
			deposits++
		}
		if from.IsZero() || line.Day.Before(from) {
			from = line.Day
		}
		if line.Day.After(to) {
			to = line.Day
		}
	}
	found, unsure, err := a.billing.SuggestPayments(c.Request.Context(), lines)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"suggestions": found, "unsure": unsure, "deposits": deposits, "unread": len(unread), "from": from, "to": to})
}

// ConfirmBillingReceipts settles the charges the operator picked from a statement.
func (a Api) ConfirmBillingReceipts(c *gin.Context) {
	if !a.requireOperator(c) {
		return
	}
	var req struct {
		Payments []billing.Confirmation `json:"payments"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return
	}
	by := settledBy(c)
	results, err := a.billing.ConfirmPayments(c.Request.Context(), req.Payments, by)
	if err != nil {
		a.respondBillingError(c, err)
		return
	}
	type refusal struct {
		ChargeID string `json:"charge_id"`
		Reason   string `json:"reason"`
	}
	confirmed, refused := []string{}, []refusal{}
	for _, r := range results {
		if r.Error == nil {
			confirmed = append(confirmed, r.ChargeID)
			a.chargeSettled(c, r.Receipt, by)
			continue
		}
		reason := "failed"
		switch {
		case errors.Is(r.Error, billing.ErrLineUsed):
			reason = "line_used"
		case errors.Is(r.Error, billing.ErrNoCharge):
			reason = "not_open"
		case errors.Is(r.Error, billing.ErrInvalidRequest):
			reason = "invalid"
		default:
			logrus.WithError(r.Error).WithField("charge_id", r.ChargeID).Error("billing: a payment could not be confirmed")
		}
		refused = append(refused, refusal{ChargeID: r.ChargeID, Reason: reason})
	}
	if len(confirmed) == 0 {
		notAudited(c)
	}
	audited(c, "", "", "payments", strconv.Itoa(len(confirmed)))
	c.JSON(http.StatusOK, gin.H{"confirmed": confirmed, "refused": refused})
}
