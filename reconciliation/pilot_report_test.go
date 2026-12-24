package reconciliation

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pilotClose builds a close whose arithmetic is valid, so the report is tested
// on the numbers and not on the close validator.
func pilotClose(day time.Time, matched, review, ambiguous, unmatched, high, medium int, finished, closed time.Time) *PilotClose {
	zero := big.NewInt(0)
	return &PilotClose{
		Close: &Close{
			ID:               "cls_" + day.Format("20060102"),
			RunID:            "run_" + day.Format("20060102"),
			SourceID:         "src_1",
			Currency:         "BRL",
			Precision:        100,
			PeriodStart:      day,
			PeriodEnd:        day,
			StatementTotal:   zero,
			LedgerTotal:      zero,
			Difference:       zero,
			AdjustmentTotal:  zero,
			Residual:         zero,
			Matched:          matched,
			AutoMatched:      matched,
			Review:           review,
			Ambiguous:        ambiguous,
			Unmatched:        unmatched,
			ExceptionsTotal:  high + medium,
			ExceptionsHigh:   high,
			ExceptionsMedium: medium,
			ClosedBy:         "davi",
			ClosedAt:         closed,
			Status:           CloseClosed,
		},
		RunFinishedAt: &finished,
	}
}

func TestPilotReportMeasuresTheThreePromises(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 7, 0, 0, 0, 0, time.UTC)

	closes := []*PilotClose{
		pilotClose(from, 95, 3, 1, 1, 1, 0,
			from.Add(10*time.Hour), from.Add(10*time.Hour+30*time.Minute)),
		pilotClose(from.AddDate(0, 0, 1), 100, 0, 0, 0, 0, 0,
			from.AddDate(0, 0, 1).Add(10*time.Hour), from.AddDate(0, 0, 1).Add(10*time.Hour+30*time.Minute)),
		pilotClose(from.AddDate(0, 0, 2), 100, 0, 0, 0, 0, 0,
			from.AddDate(0, 0, 2).Add(10*time.Hour), from.AddDate(0, 0, 2).Add(10*time.Hour+30*time.Minute)),
		pilotClose(from.AddDate(0, 0, 3), 100, 0, 0, 0, 0, 0,
			from.AddDate(0, 0, 3).Add(10*time.Hour), from.AddDate(0, 0, 3).Add(10*time.Hour+30*time.Minute)),
		pilotClose(from.AddDate(0, 0, 4), 100, 0, 0, 0, 0, 0,
			from.AddDate(0, 0, 4).Add(10*time.Hour), from.AddDate(0, 0, 4).Add(10*time.Hour+30*time.Minute)),
		pilotClose(from.AddDate(0, 0, 5), 100, 0, 0, 0, 0, 0,
			from.AddDate(0, 0, 5).Add(10*time.Hour), from.AddDate(0, 0, 5).Add(10*time.Hour+30*time.Minute)),
		pilotClose(from.AddDate(0, 0, 6), 100, 0, 0, 0, 0, 0,
			from.AddDate(0, 0, 6).Add(10*time.Hour), from.AddDate(0, 0, 6).Add(10*time.Hour+30*time.Minute)),
	}

	r := ComputePilotReport(closes, from, to)

	assert.Equal(t, 7, r.Closes)
	assert.Equal(t, 7, r.PeriodDays)
	assert.Equal(t, 7, r.DaysCovered)
	assert.Equal(t, 7, r.Closes)
	// (95 + 6*100) / 700 = 695/700 = 99.29%, so 9929 basis points.
	assert.Equal(t, 695, r.Matched)
	assert.Equal(t, 9929, r.AutoMatchBPS)
	assert.Equal(t, 30, r.CloseLagMedianMinutes)
	assert.Equal(t, 7, r.CloseLagSamples)
	assert.Equal(t, 1, r.DivergencesFirstWeek)
	assert.Equal(t, PilotOnTrack, r.Verdict)
	require.Len(t, r.Criteria, 3)
	for _, c := range r.Criteria {
		assert.True(t, c.Pass, "%s should pass: %s", c.ID, c.Actual)
	}
	assert.Empty(t, r.Caveats)
}

func TestPilotReportFlagsWeakMatchRate(t *testing.T) {
	day := time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)
	r := ComputePilotReport([]*PilotClose{
		pilotClose(day, 90, 0, 0, 10, 1, 0, day.Add(time.Hour), day.Add(2*time.Hour)),
	}, day, day.AddDate(0, 0, 6))

	assert.Equal(t, 9000, r.AutoMatchBPS)
	assert.False(t, r.Criteria[0].Pass)
	assert.Equal(t, "90.0%", r.Criteria[0].Actual)
	assert.Equal(t, PilotAtRisk, r.Verdict)
}

func TestPilotReportWithoutClosesSaysSo(t *testing.T) {
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	r := ComputePilotReport(nil, from, from.AddDate(0, 0, 6))

	assert.Equal(t, PilotInsufficientData, r.Verdict)
	assert.Equal(t, "n/a", r.Criteria[0].Actual)
	assert.Equal(t, "n/a", r.Criteria[1].Actual)
	assert.NotEmpty(t, r.Caveats)
}

func TestPilotReportMedianWithEvenSamples(t *testing.T) {
	day := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	var closes []*PilotClose
	for i, minutes := range []int{10, 20, 30, 200} {
		d := day.AddDate(0, 0, i)
		closes = append(closes, pilotClose(d, 10, 0, 0, 0, 1, 0,
			d.Add(9*time.Hour), d.Add(9*time.Hour+time.Duration(minutes)*time.Minute)))
	}

	r := ComputePilotReport(closes, day, day.AddDate(0, 0, 3))
	assert.Equal(t, 25, r.CloseLagMedianMinutes)
	assert.True(t, r.Criteria[1].Pass)
}

func TestPilotMarkdownIsAnArtifact(t *testing.T) {
	day := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	r := ComputePilotReport([]*PilotClose{
		pilotClose(day, 99, 0, 0, 1, 2, 0, day.Add(time.Hour), day.Add(2*time.Hour)),
	}, day, day)

	md := r.Markdown()
	assert.Contains(t, md, "# Pilot report")
	assert.Contains(t, md, "| Automatic match rate | >= 95% |")
	assert.Contains(t, md, "| Median close time | <= 60 min |")
	assert.Contains(t, md, "Verdict: **on_track**")
	assert.Contains(t, md, "no number in this report was typed by hand")
}

func TestMemoryPilotClosesFiltersByPeriodAndSource(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()
	require.NoError(t, store.SaveSource(ctx, &Source{ID: "src_a", Name: "a", Kind: KindFile, Currency: "BRL", Precision: 100}))
	require.NoError(t, store.SaveSource(ctx, &Source{ID: "src_b", Name: "b", Kind: KindFile, Currency: "BRL", Precision: 100}))

	jan1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	jan5 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	finished := jan1.Add(10 * time.Hour)

	run := &Run{ID: "run_a", SourceID: "src_a", Status: RunCompleted, FinishedAt: &finished}
	require.NoError(t, store.CreateRun(ctx, run))
	require.NoError(t, store.CreateClose(ctx, &Close{
		ID: "cls_a", RunID: "run_a", SourceID: "src_a", Currency: "BRL", Precision: 100,
		PeriodStart: jan1, PeriodEnd: jan1,
		StatementTotal: big.NewInt(0), LedgerTotal: big.NewInt(0), Difference: big.NewInt(0),
		AdjustmentTotal: big.NewInt(0), Residual: big.NewInt(0),
		ClosedBy: "davi", ClosedAt: finished.Add(time.Minute),
	}))
	require.NoError(t, store.CreateClose(ctx, &Close{
		ID: "cls_b", RunID: "run_b", SourceID: "src_b", Currency: "BRL", Precision: 100,
		PeriodStart: jan5, PeriodEnd: jan5,
		StatementTotal: big.NewInt(0), LedgerTotal: big.NewInt(0), Difference: big.NewInt(0),
		AdjustmentTotal: big.NewInt(0), Residual: big.NewInt(0),
		ClosedBy: "davi", ClosedAt: jan5.Add(time.Hour),
	}))

	got, err := store.PilotCloses(ctx, "src_a", jan1, jan5)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "cls_a", got[0].ID)
	require.NotNil(t, got[0].RunFinishedAt)
	assert.True(t, got[0].RunFinishedAt.Equal(finished))

	all, err := store.PilotCloses(ctx, "", jan1.AddDate(0, 0, 1), jan5.AddDate(0, 0, -1))
	require.NoError(t, err)
	assert.Empty(t, all, "a close outside the requested window must not appear")
}

func TestPilotReportMeasuresLagAcrossTheWholePeriod(t *testing.T) {
	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	day1 := from
	day10 := from.AddDate(0, 0, 9)
	closes := []*PilotClose{
		pilotClose(day1, 100, 0, 0, 0, 1, 0, day1.Add(9*time.Hour), day1.Add(9*time.Hour+10*time.Minute)),
		pilotClose(day10, 100, 0, 0, 0, 2, 0, day10.Add(9*time.Hour), day10.Add(9*time.Hour+30*time.Minute)),
	}
	r := ComputePilotReport(closes, from, from.AddDate(0, 0, 13))
	assert.Equal(t, 2, r.CloseLagSamples, "closes after the first week still contribute a lag sample")
	assert.Equal(t, 20, r.CloseLagMedianMinutes)
	assert.Equal(t, 1, r.DivergencesFirstWeek, "only the first-week close contributes to first-week divergences")
}

func TestPilotReportAutoMatchRateExcludesHumanConfirmedPairs(t *testing.T) {
	day := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	pc := pilotClose(day, 100, 0, 0, 0, 1, 0, day.Add(time.Hour), day.Add(2*time.Hour))
	pc.AutoMatched = 40 // the other 60 were confirmed by an operator after review
	r := ComputePilotReport([]*PilotClose{pc}, day, day.AddDate(0, 0, 6))
	assert.Equal(t, 100, r.Matched)
	assert.Equal(t, 40, r.AutoMatched)
	assert.Equal(t, 4000, r.AutoMatchBPS)
	assert.False(t, r.Criteria[0].Pass)
	assert.Equal(t, "40.0%", r.Criteria[0].Actual)
}

func TestPilotReportCountsEveryCoveredDayOfAMultiDayClose(t *testing.T) {
	from := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	pc := pilotClose(from, 100, 0, 0, 0, 0, 0, from.Add(time.Hour), from.Add(2*time.Hour))
	pc.PeriodEnd = from.AddDate(0, 0, 2) // covers Aug 1..3
	r := ComputePilotReport([]*PilotClose{pc}, from, from.AddDate(0, 0, 4))
	assert.Equal(t, 3, r.DaysCovered)
	assert.Equal(t, 5, r.PeriodDays)
	// A close that extends past the report period must not count days outside it.
	pc.PeriodEnd = from.AddDate(0, 0, 10)
	r = ComputePilotReport([]*PilotClose{pc}, from, from.AddDate(0, 0, 4))
	assert.Equal(t, 5, r.DaysCovered)
}

func TestPilotReportMedianBoundaryIsNotRoundedDown(t *testing.T) {
	day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	// Lags of 60 and 61 minutes have a median of 60m30s, which must not pass as 60.
	closes := []*PilotClose{
		pilotClose(day, 100, 0, 0, 0, 1, 0, day.Add(9*time.Hour), day.Add(10*time.Hour)),
		pilotClose(day.AddDate(0, 0, 1), 100, 0, 0, 0, 0, 0, day.AddDate(0, 0, 1).Add(9*time.Hour), day.AddDate(0, 0, 1).Add(10*time.Hour+time.Minute)),
	}
	r := ComputePilotReport(closes, day, day.AddDate(0, 0, 6))
	assert.Equal(t, 61, r.CloseLagMedianMinutes)
	assert.False(t, r.Criteria[1].Pass)
}

func TestFormatBPSRounds(t *testing.T) {
	assert.Equal(t, "99.3%", formatBPS(9929))
	assert.Equal(t, "95.0%", formatBPS(9500))
	assert.Equal(t, "100.0%", formatBPS(10000))
}
