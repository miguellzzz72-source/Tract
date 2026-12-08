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

package reconciliation

// The scheduled pull.
//
// Everything else in this module assumes somebody asked. A reconciliation that
// only runs when an operator presses a button is a tool; the product is a
// reconciliation that has already happened when the client wakes up. This is the
// piece that turns one into the other.
//
// Two properties shape the design:
//
//   - One broken source must not stop the others. A client with three connectors
//     and an expired token on one of them should still get the other two pulled,
//     and a report that names the failure. Aborting the whole run because of one
//     401 would mean an expired credential silently stops all reconciliation.
//   - A pull is not a match. They are separate steps with separate failure modes,
//     and the report keeps them apart: "imported 412 records, then matched" and
//     "imported 412 records, matching failed" are different facts.

import (
	"context"
	"fmt"
	"strings"
)

// SourceOutcome is what one pull did, for one source.
type SourceOutcome struct {
	SourceID string `json:"source_id"`
	Name     string `json:"name"`
	// Pulled is false when the ingest itself failed.
	Pulled bool `json:"pulled"`
	// Records and Skipped are the statement lines, stored and already known.
	Records int `json:"records"`
	Skipped int `json:"skipped"`
	// Matched is 1 when a matching pass ran, 0 when there was nothing to match.
	Matched  int `json:"matched"`
	Notified int `json:"notified"`
	// Findings is what the pass reported.
	FindingsOpen   int `json:"findings_open"`
	FindingsHigh   int `json:"findings_high"`
	FindingsMedium int `json:"findings_medium"`
	FindingsLow    int `json:"findings_low"`
	// Error is why the pull or the match failed, if either did.
	Error string `json:"error,omitempty"`
}

// PullFailure is one source that could not be pulled.
type PullFailure struct {
	SourceID string `json:"source_id"`
	Name     string `json:"name"`
	Error    string `json:"error"`
}

// PullReport is what one scheduled run did.
//
// It is a report and not an error because the run itself succeeded even when a
// source did not: the caller needs to know what happened to each one, and a
// single error would collapse three outcomes into one.
type PullReport struct {
	// Attempted is every active pull source the run found.
	Attempted int `json:"attempted"`
	// Pulled is the ones whose ingest completed.
	Pulled int `json:"pulled"`
	// Records is the total stored across them, after idempotency.
	Records int `json:"records"`
	// Skipped is how many rows were already known. A high number is not a
	// problem — it is the same statement arriving twice — but a number that
	// suddenly matches Records means the window is being re-fetched in full.
	Skipped int `json:"skipped"`
	// Matched is how many runs were executed after the pull.
	Matched int `json:"matched"`
	// Findings is what the run reported, by severity, so a caller can emit
	// metrics without re-reading the store. A dashboard that has to query the
	// database to draw a line is a dashboard nobody builds.
	FindingsOpen   int `json:"findings_open"`
	FindingsHigh   int `json:"findings_high"`
	FindingsMedium int `json:"findings_medium"`
	FindingsLow    int `json:"findings_low"`
	// Notified is how many notices were delivered. A notice that failed is
	// recorded separately: the reconciliation still happened, and a bounced
	// e-mail is not a failed close.
	Notified int `json:"notified"`
	// Outcomes is the same run, per source. The totals above are convenient for a
	// log line; a metric needs to say which source, because "three pulls failed"
	// does not tell an operator where to look.
	Outcomes []SourceOutcome `json:"outcomes,omitempty"`
	// Failed names every source that did not make it, with its reason.
	Failed []PullFailure `json:"failed"`
}

// Empty reports whether the run had nothing to do, which is a normal outcome on a
// deployment with no connectors and should not look like a failure.
func (r *PullReport) Empty() bool {
	return r.Attempted == 0
}

// FailedSources lists the identifiers that failed, for a log line or a metric.
func (r *PullReport) FailedSources() []string {
	out := make([]string, 0, len(r.Failed))
	for _, f := range r.Failed {
		out = append(out, f.SourceID)
	}
	return out
}

// PullAll pulls every active source that supports a pull, then optionally matches.
//
// cands may be nil, in which case the run stops after ingesting: matching needs a
// ledger, and a deployment without one should still be able to pull. Passing it
// explicitly rather than storing it on the Service keeps that visible.
func (s *Service) PullAll(ctx context.Context, cands CandidateSource) (*PullReport, error) {
	sources, err := s.Store.Sources(ctx, true, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}

	report := &PullReport{Failed: []PullFailure{}}
	for _, src := range sources {
		if !isPullable(src.Kind) {
			continue
		}
		// One source's failure is merged, never propagated: an expired token on
		// one connector must not stop the others from being pulled.
		one, _ := s.PullOne(ctx, src, cands)
		report.merge(one)
	}
	return report, nil
}

// PullOne pulls a single source, matches what arrived and notifies.
//
// It is the same work the scheduled run does, for one source, and it exists so
// there is exactly one definition of "a pull". The scheduled run loops over it, and
// the webhook-triggered pull calls it directly — two callers that must behave
// identically, which is only true if they run the same code.
//
// The returned report describes one source. The error is the pull's own failure;
// a failed match is reported inside the report and does not undo the ingest.
func (s *Service) PullOne(ctx context.Context, src *Source, cands CandidateSource) (*PullReport, error) {
	report := &PullReport{Failed: []PullFailure{}}
	if src == nil {
		return report, ErrNoSource
	}
	if !isPullable(src.Kind) {
		return report, fmt.Errorf("%w: source %s is %s, which cannot be pulled",
			ErrInvalidSource, src.ID, src.Kind)
	}
	report.Attempted = 1
	outcome := SourceOutcome{SourceID: src.ID, Name: src.Name}

	ing, err := s.IngestHTTP(ctx, src)
	if err != nil {
		// The ingest row already records the reason; the report carries it too so
		// a caller does not have to join the two to find out.
		report.Failed = append(report.Failed, PullFailure{
			SourceID: src.ID,
			Name:     src.Name,
			Error:    err.Error(),
		})
		outcome.Error = err.Error()
		report.Outcomes = append(report.Outcomes, outcome)
		return report, err
	}
	report.Pulled = 1
	outcome.Pulled = true
	if ing != nil {
		report.Records = ing.RecordCount
		report.Skipped = ing.SkippedCount
		outcome.Records = ing.RecordCount
		outcome.Skipped = ing.SkippedCount
	}

	// An empty ingest is not worth a run: a run with no records would be stored as
	// completed and would prove nothing. It is also what a webhook for an
	// already-pulled payment looks like.
	if cands == nil || ing == nil || ing.RecordCount == 0 {
		report.Outcomes = append(report.Outcomes, outcome)
		return report, nil
	}

	// Scoped to this ingest. An empty id here would load the source's whole
	// history and re-match old money on every event.
	run, merr := s.MatchRun(ctx, src, ing.ID, RunConfig{}, cands)
	if merr != nil {
		// A failed match does not un-pull the records. They are stored, the run
		// carries the reason, and the next run will try again.
		reason := merr.Error()
		if run != nil && run.Error != "" {
			reason = run.Error
		}
		report.Failed = append(report.Failed, PullFailure{
			SourceID: src.ID,
			Name:     src.Name,
			Error:    "matching failed: " + reason,
		})
		outcome.Error = "matching failed: " + reason
		report.Outcomes = append(report.Outcomes, outcome)
		return report, nil
	}
	report.Matched = 1
	outcome.Matched = 1

	// Telling somebody is part of the flow, not an afterthought: a run that ends
	// in silence means nobody looks until month-end.
	if s.Notifier == nil {
		report.Outcomes = append(report.Outcomes, outcome)
		return report, nil
	}
	notice := s.noticeFor(ctx, src, run, ing.RecordCount)
	if notice == nil {
		report.Outcomes = append(report.Outcomes, outcome)
		return report, nil
	}
	report.FindingsOpen = notice.FindingsOpen
	report.FindingsHigh = notice.FindingsHigh
	report.FindingsMedium = notice.FindingsMed
	report.FindingsLow = notice.FindingsLow
	outcome.FindingsOpen = notice.FindingsOpen
	outcome.FindingsHigh = notice.FindingsHigh
	outcome.FindingsMedium = notice.FindingsMed
	outcome.FindingsLow = notice.FindingsLow
	// A quiet day is a good outcome and a bad notification. Sending every run
	// would train the reader to ignore the ones that matter.
	if !notice.NeedsAttention() {
		report.Outcomes = append(report.Outcomes, outcome)
		return report, nil
	}
	if nerr := s.Notifier.Notify(ctx, notice); nerr != nil {
		report.Failed = append(report.Failed, PullFailure{
			SourceID: src.ID,
			Name:     src.Name,
			Error:    "notification failed: " + nerr.Error(),
		})
		outcome.Error = "notification failed: " + nerr.Error()
		report.Outcomes = append(report.Outcomes, outcome)
		return report, nil
	}
	report.Notified = 1
	outcome.Notified = 1
	report.Outcomes = append(report.Outcomes, outcome)
	return report, nil
}

// merge folds one source's report into a run's.
func (r *PullReport) merge(one *PullReport) {
	if one == nil {
		return
	}
	r.Attempted += one.Attempted
	r.Pulled += one.Pulled
	r.Records += one.Records
	r.Skipped += one.Skipped
	r.Matched += one.Matched
	r.FindingsOpen += one.FindingsOpen
	r.FindingsHigh += one.FindingsHigh
	r.FindingsMedium += one.FindingsMedium
	r.FindingsLow += one.FindingsLow
	r.Notified += one.Notified
	r.Outcomes = append(r.Outcomes, one.Outcomes...)
	r.Failed = append(r.Failed, one.Failed...)
}

// noticeFor assembles the notice for a run, reading its findings.
//
// A failure to read them is not fatal: the notice still says how many records
// arrived and how many pairs matched, which is the part the reader acts on first.
func (s *Service) noticeFor(ctx context.Context, src *Source, run *Run, records int) *Notice {
	if run == nil {
		return nil
	}
	exceptions, err := s.Store.Exceptions(ctx, run.ID, "", "", 0, 0)
	if err != nil {
		exceptions = nil
	}
	return BuildNotice(src, run, exceptions, records, s.now())
}

// isPullable reports whether a kind can be fetched on a schedule.
//
// Upload and push are excluded on purpose: they are initiated by the other side,
// and a scheduler that "pulled" them would either do nothing or invent a request.
func isPullable(kind string) bool {
	return kind == KindHTTP || kind == KindAbacatePay
}

// IsPullable reports whether a source kind can be fetched from a provider.
//
// Exported because the API needs the same answer, and a second copy of the rule is
// how the pull route ended up refusing the connector it exists for.
func IsPullable(kind string) bool { return isPullable(kind) }

// Summary renders the report for a log line.
func (r *PullReport) Summary() string {
	if r == nil {
		return "no report"
	}
	if r.Attempted == 0 {
		return "no pull sources configured"
	}
	out := fmt.Sprintf("%d source(s): %d pulled, %d record(s) stored, %d already known, %d matched",
		r.Attempted, r.Pulled, r.Records, r.Skipped, r.Matched)
	if len(r.Failed) > 0 {
		names := make([]string, 0, len(r.Failed))
		for _, f := range r.Failed {
			names = append(names, f.Name+": "+firstLine(f.Error))
		}
		out += "; failed: " + strings.Join(names, "; ")
	}
	return out
}

// firstLine keeps a log line a log line: a provider error can be a paragraph.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
