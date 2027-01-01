package reconciliation

import (
	"context"
	"time"
)

// What the systems of an account may hear about it. The names are part of the API; see
// internal/webhooks, which sends them.
const (
	EventCompleted    = "reconciliation.completed"
	EventClosed       = "reconciliation.closed"
	EventSourceFailed = "source.failed"
)

// RunNews says how a reconciliation ended, which is enough to know whether somebody has to look.
type RunNews struct {
	RunID      string `json:"run_id"`
	SourceID   string `json:"source_id"`
	SourceName string `json:"source_name"`
	IngestID   string `json:"ingest_id,omitempty"`
	// The days of the statement, both included.
	PeriodStart string `json:"period_start,omitempty"`
	PeriodEnd   string `json:"period_end,omitempty"`
	Lines       int    `json:"lines"`
	Matched     int    `json:"matched"`
	// Review are the pairs somebody has to confirm.
	Review    int `json:"review"`
	Unmatched int `json:"unmatched"`
	// OpenCases and OpenMoney are what does not reconcile. Offsetting means that the balances
	// agree and the money does not.
	OpenCases  int              `json:"open_cases"`
	OpenMoney  []LocalCaseTotal `json:"open_money"`
	Offsetting bool             `json:"offsetting"`
	FinishedAt *time.Time       `json:"finished_at"`
}

// SourceNews says that a statement could not be fetched.
type SourceNews struct {
	SourceID   string `json:"source_id"`
	SourceName string `json:"source_name"`
	Reason     string `json:"reason"`
}

func (s *Service) announceRun(ctx context.Context, src *Source, run *Run, records []*Record) {
	if s.Announce == nil {
		return
	}
	news := RunNews{RunID: run.ID, SourceID: src.ID, SourceName: src.Name, IngestID: run.IngestID, Lines: run.RecordCount, Matched: run.Matched,
		Review: run.Review + run.Ambiguous, Unmatched: run.Unmatched, OpenMoney: []LocalCaseTotal{}, FinishedAt: run.FinishedAt}
	first, last := time.Time{}, time.Time{}
	for _, r := range records {
		if at := r.OccurredAt.UTC(); first.IsZero() || at.Before(first) {
			first = at
		}
		if at := r.OccurredAt.UTC(); at.After(last) {
			last = at
		}
	}
	if !first.IsZero() {
		news.PeriodStart, news.PeriodEnd = first.Format(time.DateOnly), last.Format(time.DateOnly)
	}
	// The counts of the run say enough if this one cannot be read.
	if cases, err := s.Store.SummarizeCases(ctx, run.ID); err == nil {
		news.OpenCases, news.Offsetting = cases.Open, cases.Offsetting
		news.OpenMoney = append(news.OpenMoney, cases.Totals...)
	}
	s.Announce(ctx, EventCompleted, news)
}
