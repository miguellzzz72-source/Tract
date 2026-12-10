package metrics

import (
	"go.opentelemetry.io/otel/metric"
)

// PaymentWebhookTotal counts payment provider webhook deliveries. Attributes:
// provider, result (accepted, duplicate, rejected, unavailable).
//
// Like the reconciliation instruments, this counter exists because the receiver
// runs unattended: a provider that keeps retrying and a provider nobody
// configured look identical in a log, and only one of them is a quiet day.
var PaymentWebhookTotal metric.Int64Counter

// PaymentsProjectionTotal counts projected, skipped and failed payment events.
// Attributes: result (processed, skipped, failed).
var PaymentsProjectionTotal metric.Int64Counter

// InitPayments registers the payment instruments.
func InitPayments() error {
	var err error
	PaymentWebhookTotal, err = meter.Int64Counter("tract.payments.webhook.total",
		metric.WithDescription("Payment provider webhook deliveries by result"),
		metric.WithUnit("{delivery}"),
	)
	if err != nil {
		return err
	}

	PaymentsProjectionTotal, err = meter.Int64Counter("tract.payments.projection.total",
		metric.WithDescription("Payment webhook events by projection result"),
		metric.WithUnit("{event}"),
	)
	return err
}
