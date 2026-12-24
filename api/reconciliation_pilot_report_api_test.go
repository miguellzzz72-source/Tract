package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPilotReportRouteIsRegistered pins the route: a report nobody can call is
// not evidence.
func TestPilotReportRouteIsRegistered(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})

	got := map[string]bool{}
	for _, route := range router.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	assert.True(t, got["GET /reconciliation/pilot-report"])
}

// pilotReportFixture seeds three signed closes, one per day, each 95% matched
// and closed thirty minutes after its run.
func pilotReportFixture(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	store := reconciliation.NewMemoryStore()
	ctx := context.Background()

	src := &reconciliation.Source{
		Name: "acme", Kind: reconciliation.KindFile, Currency: "BRL", Precision: 100, Active: true,
	}
	require.NoError(t, store.SaveSource(ctx, src))

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		day := from.AddDate(0, 0, i)
		finished := day.Add(10 * time.Hour)
		runID := fmt.Sprintf("run_%d", i)
		require.NoError(t, store.CreateRun(ctx, &reconciliation.Run{
			ID: runID, SourceID: src.ID, Status: reconciliation.RunCompleted, FinishedAt: &finished,
		}))
		zero := big.NewInt(0)
		require.NoError(t, store.CreateClose(ctx, &reconciliation.Close{
			ID: fmt.Sprintf("cls_%d", i), RunID: runID, SourceID: src.ID,
			Currency: "BRL", Precision: 100,
			PeriodStart: day, PeriodEnd: day,
			StatementTotal: zero, LedgerTotal: big.NewInt(0), Difference: big.NewInt(0),
			AdjustmentTotal: big.NewInt(0), Residual: big.NewInt(0),
			Matched: 95, AutoMatched: 95, Unmatched: 5,
			ExceptionsTotal: 1, ExceptionsHigh: 1,
			ClosedBy: "davi", ClosedAt: finished.Add(30 * time.Minute),
		}))
	}

	return reconMatchRouter(store, stubCandidates{}), src.ID
}

func TestPilotReportEndpointReturnsMeasuredEvidence(t *testing.T) {
	router, sourceID := pilotReportFixture(t)

	rec := reconDo(t, router, http.MethodGet,
		"/reconciliation/pilot-report?source_id="+sourceID+"&from=2026-01-01&to=2026-01-03", nil, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var report reconciliation.PilotReport
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &report), rec.Body.String())

	assert.Equal(t, sourceID, report.SourceID)
	assert.Equal(t, "2026-01-01", report.From)
	assert.Equal(t, "2026-01-03", report.To)
	assert.Equal(t, 3, report.Closes)
	assert.Equal(t, 3, report.DaysCovered)
	assert.Equal(t, 9500, report.AutoMatchBPS)
	assert.Equal(t, 30, report.CloseLagMedianMinutes)
	assert.Equal(t, 3, report.DivergencesFirstWeek)
	assert.Equal(t, reconciliation.PilotOnTrack, report.Verdict)
}

func TestPilotReportEndpointServesMarkdown(t *testing.T) {
	router, sourceID := pilotReportFixture(t)

	rec := reconDo(t, router, http.MethodGet,
		"/reconciliation/pilot-report?source_id="+sourceID+"&from=2026-01-01&to=2026-01-03&format=markdown", nil, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/markdown")
	assert.Contains(t, rec.Body.String(), "# Pilot report")
	assert.Contains(t, rec.Body.String(), "Verdict: **on_track**")
}

func TestPilotReportRejectsMalformedDates(t *testing.T) {
	router, sourceID := pilotReportFixture(t)

	rec := reconDo(t, router, http.MethodGet,
		"/reconciliation/pilot-report?source_id="+sourceID+"&from=01-01-2026", nil, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
}

func TestPilotReportRejectsUnknownSource(t *testing.T) {
	router, _ := pilotReportFixture(t)

	rec := reconDo(t, router, http.MethodGet,
		"/reconciliation/pilot-report?source_id=src_missing", nil, "")
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}
