package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/push"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
)

// The notice of the day, on the phones of the people of an account. See internal/push. It is
// about a person and a browser, so only somebody signed in to the console reaches it.

// WithNotices lets people take the notice of the day on their phones.
func (a *Api) WithNotices(service *push.Service) *Api {
	a.notices = service
	return a
}

func (r consoleRoutes) registerNoticeRoutes(group *gin.RouterGroup) {
	group.GET("/today", r.GetConsoleToday)
	group.GET("/devices", r.ListConsoleDevices)
	group.POST("/devices", r.AddConsoleDevice)
	group.PUT("/devices/:id", r.ChangeConsoleDevice)
	group.DELETE("/devices/:id", r.RemoveConsoleDevice)
	group.POST("/devices/:id/test", r.TestConsoleDevice)
}

func respondNoticeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, push.ErrNotFound):
		respondCode(c, apierror.ErrConDeviceNotFound, err.Error(), nil)
	case errors.Is(err, push.ErrGone):
		respondCode(c, apierror.ErrConDeviceGone, err.Error(), nil)
	case errors.Is(err, push.ErrLimit):
		respondCode(c, apierror.ErrConDeviceLimit, err.Error(), nil)
	case errors.Is(err, push.ErrInvalid):
		respondCode(c, apierror.ErrGenValidation, err.Error(), nil)
	case errors.Is(err, push.ErrRefused):
		logrus.WithError(err).Warn("notices: not accepted")
		respondCode(c, apierror.ErrConNoticeRefused, push.ErrRefused.Error(), nil)
	default:
		logrus.WithError(err).Error("notices: request failed")
		respondCode(c, apierror.ErrGenInternal, sanitizedInternalMessage, nil)
	}
}

// requireNotices answers for a deployment that sends none.
func (r consoleRoutes) requireNotices(c *gin.Context) bool {
	if r.notices == nil {
		respondCode(c, apierror.ErrConNoticesOff, "this deployment does not send notices", nil)
		return false
	}
	return true
}

// today reads how the account of the caller stands.
func (r consoleRoutes) today(ctx context.Context, c *gin.Context) (*reconciliation.Today, error) {
	_, since := push.Day(time.Now())
	return r.recon(c).Today(ctx, since)
}

// GetConsoleToday says how the account stands, and what the notice of the day would say now.
func (r consoleRoutes) GetConsoleToday(c *gin.Context) {
	if _, ok := requireSession(c); !ok || !r.requireReconStore(c) {
		return
	}
	today, err := r.today(c.Request.Context(), c)
	if err != nil {
		r.respondReconError(c, err)
		return
	}
	message, ok := push.DailyMessage(today, true)
	answer := gin.H{"today": today, "notice": nil}
	if ok {
		answer["notice"] = message
	}
	c.JSON(http.StatusOK, answer)
}

// ListConsoleDevices lists the person's own, and what a browser needs to become one.
func (r consoleRoutes) ListConsoleDevices(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok {
		return
	}
	if r.notices == nil {
		c.JSON(http.StatusOK, gin.H{"enabled": false, "public_key": "", "devices": []string{}})
		return
	}
	key, err := r.notices.PublicKey(c.Request.Context())
	if err != nil {
		respondNoticeError(c, err)
		return
	}
	list, err := r.notices.List(c.Request.Context(), active.User.ID)
	if err != nil {
		respondNoticeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": true, "public_key": key, "devices": list})
}

// AddConsoleDevice takes the browser the person is at.
func (r consoleRoutes) AddConsoleDevice(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok || !r.requireNotices(c) {
		return
	}
	var req struct {
		Name         string            `json:"name"`
		ShowMoney    bool              `json:"show_money"`
		Subscription push.Subscription `json:"subscription"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	d, err := r.notices.Add(c.Request.Context(), active.User.OwnerID, active.User.ID, req.Name, req.ShowMoney, req.Subscription)
	if err != nil {
		respondNoticeError(c, err)
		return
	}
	audited(c, d.ID, d.Name)
	c.JSON(http.StatusCreated, d)
}

// ChangeConsoleDevice says whether amounts may show on a locked screen.
func (r consoleRoutes) ChangeConsoleDevice(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok || !r.requireNotices(c) {
		return
	}
	var req struct {
		ShowMoney *bool `json:"show_money" binding:"required"`
	}
	if !bindConsoleJSON(c, &req) {
		return
	}
	if err := r.notices.SetShowMoney(c.Request.Context(), active.User.ID, c.Param("id"), *req.ShowMoney); err != nil {
		respondNoticeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// RemoveConsoleDevice stops the notices there.
func (r consoleRoutes) RemoveConsoleDevice(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok || !r.requireNotices(c) {
		return
	}
	if err := r.notices.Remove(c.Request.Context(), active.User.ID, c.Param("id")); err != nil {
		respondNoticeError(c, err)
		return
	}
	audited(c, c.Param("id"), "")
	c.Status(http.StatusNoContent)
}

// TestConsoleDevice sends the notice of the day now, or says that it is on when there is none.
func (r consoleRoutes) TestConsoleDevice(c *gin.Context) {
	active, ok := requireSession(c)
	if !ok || !r.requireNotices(c) || !r.requireReconStore(c) {
		return
	}
	today, err := r.today(c.Request.Context(), c)
	if err != nil {
		r.respondReconError(c, err)
		return
	}
	err = r.notices.Test(c.Request.Context(), active.User.ID, c.Param("id"), func(showMoney bool) push.Message {
		if m, ok := push.DailyMessage(today, showMoney); ok {
			return m
		}
		return push.Welcome()
	})
	if err != nil {
		respondNoticeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
