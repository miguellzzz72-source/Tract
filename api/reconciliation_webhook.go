package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	model2 "github.com/miguellzzz72-source/tract/api/model"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/metrics"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/attribute"
	otelmetric "go.opentelemetry.io/otel/metric"
)

// webhookBodyLimit bounds one delivery. A statement event is a few kilobytes; a
// megabyte is generous and still keeps an anonymous POST from being a way to make
// the process allocate.
const webhookBodyLimit = 1 << 20

// webhookPullTimeout bounds the pull triggered by a delivery.
//
// The provider allows 30 seconds for the answer and we answer before pulling, so
// this bound is not about their timeout — it is about not leaving a goroutine
// stuck forever on a provider that stopped responding.
const webhookPullTimeout = 2 * time.Minute

func (a Api) registerReconciliationWebhookRoutes(router *gin.Engine) {
	router.POST("/reconciliation/webhooks/abacatepay/:source_id", a.ReceiveAbacatePayWebhook)
}

// ReceiveAbacatePayWebhook accepts one delivery and triggers a pull.
//
// It answers before pulling, deliberately. The provider gives 30 seconds and stops
// retrying after a 4xx; processing the statement inline would risk a timeout on a
// slow provider, and a timeout would be retried six more times over eighteen hours
// for an event we already recorded.
//
// The answer is 202 for a new event and 202 for a duplicate. A duplicate must also
// be a success: the provider retries on failure, and answering "error" to something
// already handled means it retries forever.
func (a Api) ReceiveAbacatePayWebhook(c *gin.Context) {
	if !a.requireReconStore(c) {
		return
	}

	sourceID, ok := c.Params.Get("source_id")
	if !ok || strings.TrimSpace(sourceID) == "" {
		respondCode(c, apierror.ErrGenMissingParameter, "source_id is required", nil)
		return
	}

	body, err := io.ReadAll(io.LimitReader(c.Request.Body, webhookBodyLimit))
	if err != nil {
		respondCode(c, apierror.ErrGenMalformedRequest, "could not read the event body", nil)
		return
	}

	ctx := c.Request.Context()
	src, store, err := a.webhookSource(ctx, sourceID)
	if err != nil {
		// A webhook pointing at a source that no longer exists must answer 4xx:
		// a 5xx would have the provider retry for eighteen hours against a URL
		// that will never work, and then disable the webhook.
		a.respondReconError(c, err)
		return
	}

	svc := a.reconService(store, reconciliation.DefaultOwner)
	outcome, err := svc.HandleWebhook(ctx, src, reconciliation.WebhookRequest{
		Body:         body,
		SecretHeader: c.GetHeader("X-Webhook-Secret"),
		SecretQuery:  c.Query("webhookSecret"),
		Signature:    c.GetHeader("X-Webhook-Signature"),
	}, a.webhookSecret())
	if err != nil {
		a.respondWebhookError(c, err)
		return
	}

	// Counted before the trigger so a duplicate is still visible: a burst of
	// retries is normal, a burst of duplicates from a provider that never got a
	// 2xx is not.
	webhookResult := "accepted"
	if outcome.Duplicate {
		webhookResult = "duplicate"
	}
	metrics.ReconWebhookTotal.Add(ctx, 1,
		otelmetric.WithAttributes(attribute.String("result", webhookResult)))

	if outcome.TriggerPull {
		// The request context is still alive here; the enqueue is a single Redis
		// write, so doing it before answering costs milliseconds and keeps the
		// trigger ordered with the response.
		a.triggerReconciliationPull(ctx, svc, src)
	}

	c.JSON(http.StatusAccepted, model2.NewWebhookOutcomeResponse(outcome))
}

// webhookSource finds the source a delivery is for.
//
// Only the operator's sources take deliveries. The secret is one per deployment, so
// honouring it for an account would mean giving every account a secret that opens
// the others'; accounts rely on the scheduled pull. Their sources answer like one
// that does not exist.
func (a Api) webhookSource(ctx context.Context, sourceID string) (*reconciliation.Source, reconciliation.Store, error) {
	owner, err := a.reconStores.SourceOwner(ctx, sourceID)
	if err != nil {
		return nil, nil, err
	}
	if owner != reconciliation.DefaultOwner {
		return nil, nil, reconciliation.ErrNoSource
	}
	store := a.reconStores.For(owner)
	src, err := store.Source(ctx, sourceID)
	return src, store, err
}

// webhookSecret resolves the shared secret from the deployment configuration.
func (a Api) webhookSecret() string {
	if a.reconWebhookSecret != nil {
		return a.reconWebhookSecret()
	}
	conf, err := config.Fetch()
	if err != nil || conf == nil {
		return ""
	}
	return conf.Reconciliation.WebhookSecret
}

// respondWebhookError maps a receiver failure to the status the provider acts on.
//
// The choice matters more than usual here, because the provider's retry policy is
// keyed on the status: 5xx retries, 4xx does not. Getting it backwards either
// retries a stranger's request six more times or drops a real event.
func (a Api) respondWebhookError(c *gin.Context, err error) {
	result := "rejected"
	defer func() {
		// Counted here so every refusal path is covered without repeating the
		// call in each branch: a receiver that silently stops accepting deliveries
		// looks exactly like a quiet day.
		if errors.Is(err, reconciliation.ErrWebhookNotConfigured) {
			result = "unavailable"
		}
		metrics.ReconWebhookTotal.Add(c.Request.Context(), 1,
			otelmetric.WithAttributes(attribute.String("result", result)))
	}()

	switch {
	case errors.Is(err, reconciliation.ErrWebhookNotConfigured):
		// Our problem, not theirs. A 5xx asks for a retry, which is right: once
		// the secret is configured the same delivery succeeds.
		logrus.Warn("reconciliation webhook received but no secret is configured; refusing")
		respondCode(c, apierror.ErrReconWebhookUnavailable,
			"webhook secret is not configured on this deployment", nil)
	case errors.Is(err, reconciliation.ErrWebhookUnauthorized):
		// Somebody else's traffic, or a rotated secret. Retrying will not help.
		respondCode(c, apierror.ErrReconWebhookUnauthorized,
			"webhook secret does not match", nil)
	case errors.Is(err, reconciliation.ErrWebhookSignature):
		// The body changed on the way, or the delivery did not come from a v2
		// webhook. Same 401 and no retry, and a message that says which check
		// failed — an operator debugging a proxy that rewrites bodies needs to know
		// it is not their secret.
		respondCode(c, apierror.ErrReconWebhookSignature, err.Error(), nil)
	case errors.Is(err, reconciliation.ErrInvalidWebhook):
		respondCode(c, apierror.ErrGenMalformedRequest, err.Error(), nil)
	default:
		a.respondReconError(c, err)
	}
}

// triggerReconciliationPull asks for the pull the event announced.
//
// Through the queue when one is configured, because a burst of payments must not
// become a burst of pulls: a hundred events in a second would open a hundred
// concurrent fetches against the provider, exhaust the connection pool and collect
// the same window a hundred times. The queue decides how many run at once, and its
// per-source deduplication collapses the burst into one pull.
//
// Without a queue it falls back to pulling here, detached from the request. That is
// correct for one event and wrong for a burst, which is why the fallback says so in
// the log rather than passing silently.
func (a Api) triggerReconciliationPull(ctx context.Context, svc *reconciliation.Service, src *reconciliation.Source) {
	if src == nil {
		return
	}

	if a.reconPullQueue != nil {
		if err := a.reconPullQueue(ctx, src.ID); err != nil {
			// The event is already recorded and the daily schedule covers anything
			// missed, so a failed enqueue is a delay, not a loss.
			logrus.WithError(err).WithField("source_id", src.ID).
				Warn("reconciliation: could not enqueue the pull for a webhook event")
		}
		return
	}

	if a.reconWebhookPull != nil {
		a.reconWebhookPull(src)
		return
	}

	logrus.WithField("source_id", src.ID).
		Warn("reconciliation: no pull queue configured; pulling in-process for this event")

	// Always the operator's ledger: webhookSource let nothing else through.
	cands := a.reconLedger
	go func() {
		// WithoutCancel: the handler's context is cancelled the moment the
		// response is written, which would kill the pull on its first query.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), webhookPullTimeout)
		defer cancel()
		if _, err := svc.PullOne(ctx, src, cands); err != nil {
			logrus.WithError(err).WithField("source_id", src.ID).
				Warn("reconciliation: pull triggered by webhook failed")
		}
	}()
}
