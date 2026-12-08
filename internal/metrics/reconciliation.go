/*
Copyright 2024 Tract Finance Authors.
Copyright 2024-2026 Tract Finance Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package metrics

import (
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Reconciliation instruments.
//
// They exist because the module runs unattended. A scheduled pull that fails at
// 06:00 writes a log line nobody reads until somebody notices the reconciliation
// screen is empty, and "empty" and "broken" look the same from the outside. These
// counters are the difference between the two.
//
// The domain does not emit them. It returns a report, and the edges — the worker
// and the API — turn that report into counters. A reconciliation package that
// imported a metrics library would be a reconciliation package that cannot be
// tested without one.
var (
	// ReconPullTotal counts one pull per source. Attributes: source, result.
	ReconPullTotal metric.Int64Counter
	// ReconPullDuration is how long a pull took, to spot a provider that got slow
	// before it starts timing out.
	ReconPullDuration metric.Float64Histogram
	// ReconRecordsTotal counts statement lines. Attributes: source, kind
	// (stored, already_known).
	ReconRecordsTotal metric.Int64Counter
	// ReconMatchTotal counts matching passes. Attributes: source, result.
	ReconMatchTotal metric.Int64Counter
	// ReconFindingsTotal counts findings by severity. Attributes: source, severity.
	ReconFindingsTotal metric.Int64Counter
	// ReconNotificationTotal counts notices. Attributes: result (sent, failed).
	ReconNotificationTotal metric.Int64Counter
	// ReconWebhookTotal counts deliveries. Attributes: result
	// (accepted, duplicate, rejected, unavailable).
	ReconWebhookTotal metric.Int64Counter
	// ReconPruneDeletedTotal counts pruned deliveries, so the housekeeping job is
	// visible instead of assumed.
	ReconPruneDeletedTotal metric.Int64Counter
)

// InitReconciliation registers the reconciliation instruments.
func InitReconciliation() error {
	var err error

	ReconPullTotal, err = meter.Int64Counter("tract.reconciliation.pull.total",
		metric.WithDescription("Pulls by source and result"),
		metric.WithUnit("{pull}"),
	)
	if err != nil {
		return err
	}

	ReconPullDuration, err = meter.Float64Histogram("tract.reconciliation.pull.duration",
		metric.WithDescription("Duration of a source pull"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return err
	}

	ReconRecordsTotal, err = meter.Int64Counter("tract.reconciliation.records.total",
		metric.WithDescription("Statement lines by source and kind"),
		metric.WithUnit("{record}"),
	)
	if err != nil {
		return err
	}

	ReconMatchTotal, err = meter.Int64Counter("tract.reconciliation.match.total",
		metric.WithDescription("Matching passes by source and result"),
		metric.WithUnit("{run}"),
	)
	if err != nil {
		return err
	}

	ReconFindingsTotal, err = meter.Int64Counter("tract.reconciliation.findings.total",
		metric.WithDescription("Findings reported by severity"),
		metric.WithUnit("{finding}"),
	)
	if err != nil {
		return err
	}

	ReconNotificationTotal, err = meter.Int64Counter("tract.reconciliation.notification.total",
		metric.WithDescription("Notices by result"),
		metric.WithUnit("{notice}"),
	)
	if err != nil {
		return err
	}

	ReconWebhookTotal, err = meter.Int64Counter("tract.reconciliation.webhook.total",
		metric.WithDescription("Webhook deliveries by result"),
		metric.WithUnit("{delivery}"),
	)
	if err != nil {
		return err
	}

	ReconPruneDeletedTotal, err = meter.Int64Counter("tract.reconciliation.prune.deleted.total",
		metric.WithDescription("Webhook deliveries removed by the housekeeping job"),
		metric.WithUnit("{delivery}"),
	)
	return err
}

// ReconSource is the attribute value used for a source.
//
// The source id and not its name: a name is editable and would split one series
// into two the day somebody renames it.
func ReconSource(sourceID string) attribute.KeyValue {
	return attribute.String("source", sourceID)
}
