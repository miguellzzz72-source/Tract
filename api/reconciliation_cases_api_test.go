package api

import (
	"net/http"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type caseAnswer struct {
	CaseID       string   `json:"case_id"`
	Status       string   `json:"status"`
	Title        string   `json:"title"`
	ExceptionIDs []string `json:"exception_ids"`
	Ledger       []struct {
		ID         string `json:"id"`
		ExternalID string `json:"external_id"`
	} `json:"ledger"`
	Decision *reconciliation.CaseDecision `json:"decision"`
}

type caseSummaryAnswer struct {
	RunID   string `json:"run_id"`
	Open    int    `json:"open"`
	Decided int    `json:"decided"`
	Known   int    `json:"explained"`
	Totals  []struct {
		Label string `json:"label"`
	} `json:"totals"`
}

// TestCasesFollowTheirFindings: the cases of a run cover every finding, name the entries
// by the client's own identifier, and close with the last finding.
func TestCasesFollowTheirFindings(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	op := w.operator(t, "9449")
	b := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleFinance)
	path := "/reconciliation/runs/" + op.run
	get := func(suffix string) []byte {
		t.Helper()
		rec := b.do(http.MethodGet, path+suffix, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return rec.Body.Bytes()
	}

	findings := readJSON[[]map[string]any](t, get("/exceptions?limit=100"))
	require.NotEmpty(t, findings)
	cases := readJSON[[]caseAnswer](t, get("/cases"))
	covered := map[string]int{}
	for _, c := range cases {
		assert.Equal(t, "open", c.Status)
		assert.NotEmpty(t, c.Title)
		assert.Nil(t, c.Decision)
		for _, id := range c.ExceptionIDs {
			covered[id]++
		}
		for _, e := range c.Ledger {
			assert.NotEmpty(t, e.ExternalID, "entry %s has no name of the client's", e.ID)
		}
	}
	for _, f := range findings {
		assert.Equal(t, 1, covered[f["exception_id"].(string)])
	}
	assert.Len(t, covered, len(findings))

	summary := readJSON[caseSummaryAnswer](t, get("/cases/summary"))
	assert.Equal(t, op.run, summary.RunID)
	assert.Equal(t, len(cases), summary.Open)
	assert.NotEmpty(t, summary.Totals)

	rec := b.do(http.MethodPost, path+"/exceptions/resolve", bulkBody("resolved", "lançado", cases[0].ExceptionIDs...))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	decided := readJSON[[]caseAnswer](t, get("/cases?status=decided"))
	require.Len(t, decided, 1)
	assert.Equal(t, cases[0].CaseID, decided[0].CaseID)
	require.NotNil(t, decided[0].Decision)
	assert.Equal(t, "lançado", decided[0].Decision.Resolution)
	assert.Equal(t, "Nome de bia@empresa.com", decided[0].Decision.ResolvedBy)
	assert.Len(t, readJSON[[]caseAnswer](t, get("/cases?status=open")), len(cases)-1)

	assertErrorCode(t, b.do(http.MethodGet, path+"/cases?status=resolved", ""), http.StatusBadRequest, apierror.ErrGenValidation)
	for _, missing := range []string{"/cases", "/cases/summary"} {
		assertErrorCode(t, b.do(http.MethodGet, "/reconciliation/runs/run_missing"+missing, ""), http.StatusNotFound, apierror.ErrReconNotFound)
	}
}

// A deposit that pays two sales is one story told by three cases. The answer says so, with the
// sales named by the client's own identifiers, and one request closes them all.
func TestACauseComesWithItsProofAndClosesTheOthers(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	post := func(path, body string) []byte {
		t.Helper()
		rec := w.do(http.MethodPost, path, isolationMasterKey, body, "", nil)
		require.Less(t, rec.Code, 300, rec.Body.String())
		return rec.Body.Bytes()
	}
	type caused struct {
		caseAnswer
		Causes []reconciliation.Cause `json:"causes"`
	}
	source := w.createSource(t, isolationMasterKey, "banco")
	post("/reconciliation/ledger/entries", `{"currency":"BRL","precision":100,"entries":[
		{"external_id":"PED-70","amount":"150.17","occurred_at":"2026-01-04T00:00:00Z","reference":"70"},
		{"external_id":"PED-71","amount":"1210.33","occurred_at":"2026-01-05T00:00:00Z","reference":"71"},
		{"external_id":"PED-72","amount":"2380.27","occurred_at":"2026-01-05T00:00:00Z","reference":"72"},
		{"external_id":"PED-73","amount":"990.41","occurred_at":"2026-01-06T00:00:00Z","reference":"73"}]}`)
	ingest := stringField(t, post("/reconciliation/sources/"+source+"/records",
		`[{"external_id":"TX-0","amount":"150.17","date":"2026-01-04","occurred_at":"2026-01-04T00:00:00Z","reference":"70"},
		{"external_id":"TX-1","amount":"4581.01","date":"2026-01-08","occurred_at":"2026-01-08T00:00:00Z","reference":"","description":"REPASSE"}]`), "ingest_id")
	run := "/reconciliation/runs/" + stringField(t, post("/reconciliation/sources/"+source+"/match", `{"ingest_id":"`+ingest+`"}`), "run_id")

	cases := func() []caused {
		rec := w.do(http.MethodGet, run+"/cases?status=open", isolationMasterKey, "", "", nil)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return readJSON[[]caused](t, rec.Body.Bytes())
	}
	rec := w.do(http.MethodGet, run+"/cases/summary", isolationMasterKey, "", "", nil)
	assert.Equal(t, 4, readJSON[caseSummaryAnswer](t, rec.Body.Bytes()).Known, "the deposit and each of its sales")

	var ids []string
	for _, c := range cases() {
		if len(c.Ledger) > 0 {
			continue
		}
		require.Len(t, c.Causes, 1)
		cause := c.Causes[0]
		assert.Equal(t, reconciliation.CausePaidTogether, cause.Kind)
		assert.Equal(t, reconciliation.CauseProved, cause.Certainty)
		var names []string
		for _, e := range cause.Ledger {
			names = append(names, e.ExternalID)
		}
		assert.ElementsMatch(t, []string{"PED-71", "PED-72", "PED-73"}, names)
		ids = append(c.ExceptionIDs, cause.Findings...)
	}
	require.Len(t, ids, 4, "the deposit and its three sales")
	post(run+"/exceptions/resolve", bulkBody("resolved", "pago junto", ids...))
	assert.Empty(t, cases())
}
