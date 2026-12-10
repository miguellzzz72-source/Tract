package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/metrics"
	"github.com/miguellzzz72-source/tract/internal/paymentevents"
	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/attribute"
	otelmetric "go.opentelemetry.io/otel/metric"
)

// paymentWebhookBodyLimit bounds one delivery. A payment event is a few
// kilobytes; one megabyte is generous and still keeps an anonymous POST from
// being a way to make the process allocate.
const paymentWebhookBodyLimit = 1 << 20

func (a Api) registerPaymentWebhookRoutes(router *gin.Engine) {
	router.POST("/payments/webhooks/:provider", a.ReceivePaymentWebhook)
}

// ReceivePaymentWebhook accepts one provider delivery and records it durably.
//
// It answers 202 before acting, deliberately: the provider retries on a 5xx and
// stops on a 4xx, so an 2xx for both a new event and a duplicate is the only
// answer that lets a retry finish while a real payment is never dropped. The
// event row is the handoff to the projection consumer; this handler does not
// change ledger or workflow state.
func (a Api) ReceivePaymentWebhook(c *gin.Context) {
	result := "rejected"
	// The label is bounded on purpose: this route is public and runs before
	// authentication, so a raw path parameter would let an anonymous caller
	// create unlimited metric series.
	metricProvider := "unknown"
	defer func() {
		metrics.PaymentWebhookTotal.Add(c.Request.Context(), 1,
			otelmetric.WithAttributes(
				attribute.String("provider", metricProvider),
				attribute.String("result", result)))
	}()

	if a.paymentProviders == nil || a.paymentEvents == nil {
		result = "unavailable"
		respondCode(c, apierror.ErrPaymentWebhookUnavailable,
			"payment webhook receiver is not configured on this deployment", nil)
		return
	}

	// Normalize exactly like the registry does: a delivery to /payments/webhooks/Ab
	// and one to /payments/webhooks/ab must deduplicate against the same key.
	name := strings.ToLower(strings.TrimSpace(c.Param("provider")))
	provider, err := a.paymentProviders.Resolve(name)
	if err != nil {
		if errors.Is(err, providers.ErrUnknownProvider) {
			respondCode(c, apierror.ErrPaymentWebhookUnknownProvider, err.Error(), nil)
			return
		}
		// A registry without a usable default is our misconfiguration, not theirs.
		result = "unavailable"
		respondCode(c, apierror.ErrPaymentWebhookUnavailable, err.Error(), nil)
		return
	}
	metricProvider = name

	body, tooLarge, err := readPaymentWebhookBody(c.Request.Body)
	if err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, "could not read the event body", nil)
		return
	}
	if tooLarge {
		respondCode(c, apierror.ErrGenPayloadTooLarge, "event body exceeds the size limit", nil)
		return
	}

	event, err := provider.ParseWebhook(providers.WebhookRequest{
		Body:    body,
		Headers: c.Request.Header,
		Query:   c.Request.URL.Query(),
	})
	if err != nil {
		a.respondPaymentWebhookError(c, name, err, &result)
		return
	}

	if strings.TrimSpace(event.ID) == "" {
		respondCode(c, apierror.ErrPaymentWebhookInvalid,
			"webhook delivery is missing an event ID", nil)
		return
	}

	duplicate, err := a.paymentEvents.Record(c.Request.Context(), paymentevents.Record{
		Provider:    name,
		EventID:     event.ID,
		Type:        event.Type,
		State:       event.State,
		Recognized:  event.Recognized,
		ResourceIDs: event.ResourceIDs,
		Raw:         event.RawData,
		ReceivedAt:  time.Now().UTC(),
	})
	if err != nil {
		logrus.WithError(err).WithField("provider", name).
			Error("payment webhook: could not record the delivery")
		respondCode(c, apierror.ErrGenInternal,
			"could not record the webhook delivery", nil)
		return
	}

	result = "accepted"
	if duplicate {
		result = "duplicate"
	}
	logrus.WithFields(logrus.Fields{
		"provider":   name,
		"event_id":   event.ID,
		"event_type": event.Type,
		"recognized": event.Recognized,
		"duplicate":  duplicate,
	}).Info("payment webhook accepted")

	c.JSON(http.StatusAccepted, gin.H{"status": result, "event_id": event.ID})
}

// respondPaymentWebhookError maps an adapter failure to the status the provider
// acts on. A typed refusal stops the retries; an unexpected failure asks for one,
// because dropping a real payment is worse than retrying a bug.
func (a Api) respondPaymentWebhookError(c *gin.Context, providerName string, err error, result *string) {
	switch {
	case errors.Is(err, providers.ErrWebhookNotConfigured):
		*result = "unavailable"
		logrus.WithField("provider", providerName).
			Warn("payment webhook received but the provider has no webhook secret configured")
		respondCode(c, apierror.ErrPaymentWebhookUnavailable, err.Error(), nil)
	case errors.Is(err, providers.ErrWebhookUnauthorized):
		respondCode(c, apierror.ErrPaymentWebhookUnauthorized, err.Error(), nil)
	case errors.Is(err, providers.ErrInvalidWebhook):
		respondCode(c, apierror.ErrPaymentWebhookInvalid, err.Error(), nil)
	default:
		logrus.WithError(err).WithField("provider", providerName).
			Warn("payment webhook: unexpected parse failure")
		respondCode(c, apierror.ErrGenInternal,
			"could not process the webhook delivery", nil)
	}
}

// readPaymentWebhookBody reads at most one body plus one byte, so a body exactly
// at the limit is accepted and the byte past it is detectable instead of silently
// truncated.
func readPaymentWebhookBody(body io.Reader) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(body, paymentWebhookBodyLimit+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > paymentWebhookBodyLimit {
		return nil, true, nil
	}
	return data, false, nil
}
