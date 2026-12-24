package reconciliation

// The pilot report turns signed closes into the evidence a pilot is supposed
// to produce. The playbook promises three things — most of the statement
// matched automatically, the daily close under an hour, at least one real
// divergence found in the first week — and this file measures them instead of
// remembering them. It reads what is already stored (closes and their runs),
// so the report can be reproduced after a restart and cannot drift from the
// numbers an operator signed.

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Pilot thresholds. They are constants because they are a promise made to the
// customer, not a preference of the report.
const (
	// PilotMatchTargetBPS is 95% in basis points.
	PilotMatchTargetBPS = 9500
	// PilotCloseTargetMinutes is the "daily close under an hour" target.
	PilotCloseTargetMinutes = 60
	// PilotFirstWeekDays is the window in which a divergence must appear.
	PilotFirstWeekDays = 7
)

// Verdicts a report can carry.
const (
	PilotOnTrack          = "on_track"
	PilotAtRisk           = "at_risk"
	PilotInsufficientData = "insufficient_data"
)

// PilotClose is a signed close together with the moment its run finished. The
// lag between the two is the closest thing to an operator's close time that
// the data holds: it measures how long the signed record waited after the
// matching run was ready, without asking anyone to time themselves.
type PilotClose struct {
	*Close
	RunFinishedAt *time.Time
}

// PilotCriterion is one promise rendered as a measured fact.
type PilotCriterion struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Target string `json:"target"`
	Actual string `json:"actual"`
	Pass   bool   `json:"pass"`
	Note   string `json:"note,omitempty"`
}

// PilotReport is the answer to "did this pilot work?" in rows rather than in
// prose. Counts are raw; rates are basis points so no float touches them.
type PilotReport struct {
	SourceID string `json:"source_id,omitempty"`
	// From and To are calendar dates (YYYY-MM-DD), not instants: a pilot is
	// measured in days and a timezone shift must not move its boundaries.
	From string `json:"from"`
	To   string `json:"to"`

	PeriodDays  int `json:"period_days"`
	Closes      int `json:"closes"`
	DaysCovered int `json:"days_covered"`

	Matched     int `json:"matched"`
	AutoMatched int `json:"auto_matched"`
	Review      int `json:"review"`
	Ambiguous   int `json:"ambiguous"`
	Unmatched   int `json:"unmatched"`

	AutoMatchBPS int `json:"auto_match_bps"`

	CloseLagSamples       int `json:"close_lag_samples"`
	CloseLagMedianMinutes int `json:"close_lag_median_minutes"`

	// DivergencesFirstWeek counts high and medium findings: a late posting is
	// a real finding too, but "we found real money problems" should not be
	// carried by date mismatches alone.
	DivergencesFirstWeek int `json:"divergences_first_week"`
	ExceptionsTotal      int `json:"exceptions_total"`
	ExceptionsHigh       int `json:"exceptions_high"`

	Criteria []PilotCriterion `json:"criteria"`
	Verdict  string           `json:"verdict"`
	Caveats  []string         `json:"caveats,omitempty"`
}

// ComputePilotReport derives the report from the closes that overlap the
// period. It is pure: same closes, same period, same report.
func ComputePilotReport(closes []*PilotClose, from, to time.Time) *PilotReport {
	from = dateOnly(from)
	to = dateOnly(to)

	r := &PilotReport{
		From:       from.Format("2006-01-02"),
		To:         to.Format("2006-01-02"),
		PeriodDays: int(to.Sub(from).Hours()/24) + 1,
		Criteria:   []PilotCriterion{},
	}

	days := map[string]bool{}
	firstWeekEnd := from.AddDate(0, 0, PilotFirstWeekDays)
	var lags []time.Duration
	for _, pc := range closes {
		if pc == nil || pc.Close == nil {
			continue
		}
		c := pc.Close
		r.Closes++
		r.Matched += c.Matched
		r.AutoMatched += c.AutoMatched
		r.Review += c.Review
		r.Ambiguous += c.Ambiguous
		r.Unmatched += c.Unmatched
		r.ExceptionsTotal += c.ExceptionsTotal
		r.ExceptionsHigh += c.ExceptionsHigh

		// A close covers every day from PeriodStart to PeriodEnd, clipped to the
		// report period; counting only the end date would understate coverage
		// for a multi-day close and can fall outside [from, to].
		start, end := dateOnly(c.PeriodStart), dateOnly(c.PeriodEnd)
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
			days[day.Format("2006-01-02")] = true
		}

		if c.PeriodStart.Before(firstWeekEnd) {
			r.DivergencesFirstWeek += c.ExceptionsHigh + c.ExceptionsMedium
		}

		if pc.RunFinishedAt == nil {
			continue
		}
		lag := c.ClosedAt.Sub(*pc.RunFinishedAt)
		if lag < 0 {
			// A close before its run finished is a clock or data problem;
			// folding it into the median would hide that, so it is skipped.
			continue
		}
		lags = append(lags, lag)
	}
	r.DaysCovered = len(days)
	r.CloseLagSamples = len(lags)
	if len(lags) > 0 {
		sort.Slice(lags, func(i, j int) bool { return lags[i] < lags[j] })
		mid := len(lags) / 2
		median := lags[mid]
		if len(lags)%2 == 0 {
			median = (lags[mid-1] + lags[mid]) / 2
		}
		// Ceiling to the minute keeps the displayed number consistent with the
		// "<= 60 min" criterion: 60m30s is 61 min and does not pass as 60.
		r.CloseLagMedianMinutes = int((median + time.Minute - 1) / time.Minute)
	}

	total := r.Matched + r.Review + r.Ambiguous + r.Unmatched
	if total > 0 {
		// Only the pairs the matcher accepted without a human count as automatic;
		// human-confirmed pairs are in Matched (the denominator) but not here.
		r.AutoMatchBPS = (r.AutoMatched*10000 + total/2) / total
	}

	match := PilotCriterion{
		ID:     "auto_match",
		Label:  "Automatic match rate",
		Target: ">= 95%",
		Actual: formatBPS(r.AutoMatchBPS),
		Pass:   total > 0 && r.AutoMatchBPS >= PilotMatchTargetBPS,
	}
	if total == 0 {
		match.Actual = "n/a"
		match.Note = "no matched/review/ambiguous/unmatched counts in the period"
	}

	closeTime := PilotCriterion{
		ID:     "close_time",
		Label:  "Median close time",
		Target: "<= 60 min",
		Actual: fmt.Sprintf("%d min", r.CloseLagMedianMinutes),
		Pass:   r.CloseLagSamples > 0 && r.CloseLagMedianMinutes <= PilotCloseTargetMinutes,
	}
	if r.CloseLagSamples == 0 {
		closeTime.Actual = "n/a"
		closeTime.Note = "no run finished_at to measure the lag from"
	}

	divergence := PilotCriterion{
		ID:     "first_week_divergence",
		Label:  "Real divergences in the first week",
		Target: ">= 1",
		Actual: fmt.Sprintf("%d", r.DivergencesFirstWeek),
		Pass:   r.DivergencesFirstWeek >= 1,
		Note:   "counts high and medium findings, not date-only mismatches",
	}

	r.Criteria = []PilotCriterion{match, closeTime, divergence}

	switch {
	case r.Closes == 0:
		r.Verdict = PilotInsufficientData
		r.Caveats = append(r.Caveats, "no signed closes overlap the period; there is nothing to measure yet")
	default:
		r.Verdict = PilotOnTrack
		for _, c := range r.Criteria {
			if !c.Pass {
				r.Verdict = PilotAtRisk
				break
			}
		}
	}
	if r.PeriodDays < PilotFirstWeekDays {
		r.Caveats = append(r.Caveats,
			fmt.Sprintf("period is shorter than the %d-day first-week window", PilotFirstWeekDays))
	}
	if r.Closes > 0 && r.DaysCovered < r.PeriodDays {
		r.Caveats = append(r.Caveats,
			fmt.Sprintf("%d of %d days have a signed close; the rest are not measured", r.DaysCovered, r.PeriodDays))
	}
	return r
}

// Markdown renders the report as the artifact a pilot customer or an
// accelerator reads: the table first, the caveats last, no numbers typed by
// hand.
func (r *PilotReport) Markdown() string {
	var b strings.Builder
	b.WriteString("# Pilot report\n\n")
	if r.SourceID != "" {
		fmt.Fprintf(&b, "Source: `%s`\n\n", r.SourceID)
	}
	fmt.Fprintf(&b, "Period: %s to %s (%d days)\n\n", r.From, r.To, r.PeriodDays)
	fmt.Fprintf(&b, "Signed closes: %d (%d days covered)\n\n", r.Closes, r.DaysCovered)

	b.WriteString("| Criterion | Target | Actual | Status |\n")
	b.WriteString("|---|---|---|---|\n")
	for _, c := range r.Criteria {
		status := "PASS"
		if !c.Pass {
			status = "FAIL"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", c.Label, c.Target, c.Actual, status)
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "Pairs: %d matched (%d automatic), %d review, %d ambiguous, %d unmatched.\n",
		r.Matched, r.AutoMatched, r.Review, r.Ambiguous, r.Unmatched)
	fmt.Fprintf(&b, "Findings: %d total, %d high.\n\n", r.ExceptionsTotal, r.ExceptionsHigh)
	fmt.Fprintf(&b, "Verdict: **%s**\n\n", r.Verdict)
	if len(r.Caveats) > 0 {
		b.WriteString("Caveats:\n")
		for _, c := range r.Caveats {
			fmt.Fprintf(&b, "- %s\n", c)
		}
		b.WriteString("\n")
	}
	b.WriteString("Generated from signed closes; no number in this report was typed by hand.\n")
	return b.String()
}

// dateOnly drops time of day, keeping the calendar date in UTC. Periods are
// days, and comparing a day to an instant is how off-by-one reports happen.
func dateOnly(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// formatBPS renders basis points as a percentage with one decimal, rounded to
// nearest, e.g. 9929 -> "99.3%". Basis points keep the arithmetic integral end
// to end.
func formatBPS(bps int) string {
	tenths := (bps + 5) / 10
	return fmt.Sprintf("%d.%d%%", tenths/10, tenths%10)
}
