package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/webhooks"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// Where the systems of an account hear about it. See internal/webhooks, and docs/webhooks.md
// for who listens. /hooks is something else: the operator's own, over everybody's ledger.

const webhookPage = 50

// WithWebhooks lets accounts be told what happens in them.
func (a *Api) WithWebhooks(service *webhooks.Service) *Api {
	a.webhooks = service
	if a.tract != nil && service != nil {
		a.tract.AnnounceTo(service)
	}
	return a
}

func (a Api) registerWebhookRoutes(router *gin.Engine) {
	group := router.Group("/webhooks", a.requireWebhooks)
	group.GET("", a.ListWebhooks)
	group.POST("", a.CreateWebhook)
	group.GET("/:id", a.GetWebhook)
	group.PUT("/:id", a.UpdateWebhook)
	group.DELETE("/:id", a.DeleteWebhook)
	group.POST("/:id/secret", a.RenewWebhookSecret)
	group.POST("/:id/test", a.TestWebhook)
	group.GET("/:id/deliveries", a.ListWebhookDeliveries)
	group.GET("/:id/deliveries/:delivery", a.GetWebhookDelivery)
	group.POST("/:id/deliveries/:delivery/resend", a.ResendWebhookDelivery)
}

func (a Api) requireWebhooks(c *gin.Context) {
	if a.webhooks == nil {
		respondCode(c, apierror.ErrWhkUnavailable, "webhooks need the database, which is not available", nil)
		c.Abort()
	}
}

func respondWebhookError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, webhooks.ErrNotFound):
		respondCode(c, apierror.ErrWhkNotFound, err.Error(), nil)
	case errors.Is(err, webhooks.ErrLimit):
		respondCode(c, apierror.ErrWhkLimit, err.Error(), nil)
	case errors.Is(err, webhooks.ErrInvalid):
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil)
	default:
		logrus.WithError(err).Error("webhooks: request failed")
		respondCode(c, apierror.ErrGenInternal, sanitizedInternalMessage, nil)
	}
}

type webhookRequest struct {
	URL         *string   `json:"url"`
	Description *string   `json:"description"`
	Events      *[]string `json:"events"`
	Active      *bool     `json:"active"`
}

func bindWebhook(c *gin.Context) (change webhooks.Change, ok bool) {
	var req webhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, sanitizeBindError(err), nil)
		return change, false
	}
	return webhooks.Change(req), true
}

// withSecret is the one answer that has the signing secret in it.
type withSecret struct {
	*webhooks.Webhook
	Secret string `json:"secret"`
}

// ListWebhooks lists the addresses of the account, and the events there are to ask for.
func (a Api) ListWebhooks(c *gin.Context) {
	list, err := a.webhooks.List(c.Request.Context(), a.accountOwner(c))
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"webhooks": list, "events": webhooks.Events, "limit": webhooks.MaxPerAccount})
}

// CreateWebhook adds an address, and answers with the secret this once.
func (a Api) CreateWebhook(c *gin.Context) {
	change, ok := bindWebhook(c)
	if !ok {
		return
	}
	w, secret, err := a.webhooks.Create(c.Request.Context(), a.accountOwner(c), change)
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	audited(c, w.ID, w.URL)
	c.JSON(http.StatusCreated, withSecret{w, secret})
}

// GetWebhook answers with one address.
func (a Api) GetWebhook(c *gin.Context) {
	w, err := a.webhooks.Get(c.Request.Context(), a.accountOwner(c), c.Param("id"))
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	c.JSON(http.StatusOK, w)
}

// UpdateWebhook changes what was sent and leaves the rest.
func (a Api) UpdateWebhook(c *gin.Context) {
	change, ok := bindWebhook(c)
	if !ok {
		return
	}
	w, err := a.webhooks.Update(c.Request.Context(), a.accountOwner(c), c.Param("id"), change)
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	state := ""
	if change.Active != nil {
		state = map[bool]string{true: "on", false: "off"}[w.Active]
	}
	audited(c, w.ID, w.URL, "sending", state)
	c.JSON(http.StatusOK, w)
}

// DeleteWebhook forgets an address and what was sent to it.
func (a Api) DeleteWebhook(c *gin.Context) {
	w, err := a.webhooks.Delete(c.Request.Context(), a.accountOwner(c), c.Param("id"))
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	audited(c, w.ID, w.URL)
	c.Status(http.StatusNoContent)
}

// RenewWebhookSecret replaces the secret, as when it leaked.
func (a Api) RenewWebhookSecret(c *gin.Context) {
	w, secret, err := a.webhooks.RenewSecret(c.Request.Context(), a.accountOwner(c), c.Param("id"))
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	audited(c, w.ID, w.URL)
	c.JSON(http.StatusOK, withSecret{w, secret})
}

// TestWebhook sends an event made for it.
func (a Api) TestWebhook(c *gin.Context) {
	d, err := a.webhooks.SendTest(c.Request.Context(), a.accountOwner(c), c.Param("id"))
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, d)
}

// ListWebhookDeliveries lists what was sent to an address, the newest first.
func (a Api) ListWebhookDeliveries(c *gin.Context) {
	limit := webhookPage
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			respondCode(c, apierror.ErrGenValidation, "limit must be between 1 and 200", nil)
			return
		}
		limit = n
	}
	list, err := a.webhooks.Deliveries(c.Request.Context(), a.accountOwner(c), c.Param("id"), c.Query("status"), c.Query("before"), limit+1)
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deliveries": list[:min(len(list), limit)], "more": len(list) > limit})
}

// GetWebhookDelivery answers with one, and what was sent.
func (a Api) GetWebhookDelivery(c *gin.Context) {
	d, err := a.webhooks.Delivery(c.Request.Context(), a.accountOwner(c), c.Param("id"), c.Param("delivery"))
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

// ResendWebhookDelivery tries one again from the start.
func (a Api) ResendWebhookDelivery(c *gin.Context) {
	d, err := a.webhooks.Resend(c.Request.Context(), a.accountOwner(c), c.Param("id"), c.Param("delivery"))
	if err != nil {
		respondWebhookError(c, err)
		return
	}
	d.Payload = nil
	c.JSON(http.StatusAccepted, d)
}

// closeNews says what somebody signed.
type closeNews struct {
	CloseID        string `json:"close_id"`
	RunID          string `json:"run_id"`
	SourceID       string `json:"source_id"`
	SourceName     string `json:"source_name"`
	PeriodStart    string `json:"period_start"`
	PeriodEnd      string `json:"period_end"`
	Currency       string `json:"currency"`
	StatementTotal string `json:"statement_total"`
	LedgerTotal    string `json:"ledger_total"`
	Difference     string `json:"difference"`
	Residual       string `json:"residual"`
	Balanced       bool   `json:"balanced"`
	OpenFindings   int    `json:"open_findings"`
	ClosedBy       string `json:"closed_by"`
}

func (a Api) announceClose(c *gin.Context, src *reconciliation.Source, signed closeNews) {
	signed.SourceName = src.Name
	a.webhooks.Announce(c.Request.Context(), a.accountOwner(c), reconciliation.EventClosed, signed)
}
