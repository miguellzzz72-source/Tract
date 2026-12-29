package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/internal/consoleauth"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUploadNamesTheRejectedRows: the upload, the list and a refused file all say which
// rows were left out.
func TestUploadNamesTheRejectedRows(t *testing.T) {
	router := reconMatchRouter(reconciliation.NewMemoryStore(), stubCandidates{})
	id := createReconSource(t, router, fileSourceBody)
	type ingest struct {
		Count    int                           `json:"rejected_count"`
		Rejected []reconciliation.RejectedLine `json:"rejected"`
	}
	upload := func(csv string, want int, out any) {
		t.Helper()
		body, contentType := reconUpload(t, "extrato.csv", csv)
		rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType)
		require.Equal(t, want, rec.Code, rec.Body.String())
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), out))
	}

	var good ingest
	upload("data;valor;id\n02/01/2026;10,00;A\n\n03/01/2026;oops;B\n", http.StatusCreated, &good)
	require.Equal(t, 1, good.Count)
	require.Len(t, good.Rejected, 1)
	assert.Equal(t, 4, good.Rejected[0].Row)
	assert.Contains(t, good.Rejected[0].Reason, `"oops"`)

	var refused struct {
		Ingest ingest `json:"ingest"`
	}
	upload("data;valor;id\n;10,00;C\n", http.StatusUnprocessableEntity, &refused)
	require.Len(t, refused.Ingest.Rejected, 1)
	assert.Equal(t, 2, refused.Ingest.Rejected[0].Row)

	var list []ingest
	rec := reconDo(t, router, http.MethodGet, "/reconciliation/ingests?source_id="+id, nil, "")
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	assert.Equal(t, []ingest{refused.Ingest, good}, list)

	upload("data;valor;id\n04/01/2026;10,00;D\n", http.StatusCreated, &map[string]any{})
	assert.Contains(t, reconDo(t, router, http.MethodGet, "/reconciliation/ingests?limit=1", nil, "").Body.String(), `"rejected_count":0`)
}

type namedEntry struct {
	ID          string `json:"internal_id"`
	ExternalID  string `json:"external_id"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
}

type namedSide struct {
	PairID      string       `json:"pair_id"`
	ExceptionID string       `json:"exception_id"`
	InternalIDs []string     `json:"internal_ids"`
	Entries     []namedEntry `json:"ledger_entries"`
}

func readJSON[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var out T
	require.NoError(t, json.Unmarshal(raw, &out), string(raw))
	return out
}

// TestPairsAndFindingsNameTheirEntries: both accounts imported the same order number, so
// the rows have the same internal id, and each has to read its own.
func TestPairsAndFindingsNameTheirEntries(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	for _, v := range []*tenant{w.signUp(t, "a", "7331"), w.signUp(t, "b", "2112"), w.operator(t, "9449")} {
		get := func(path string) []byte {
			t.Helper()
			rec := w.do(http.MethodGet, path, v.key, "", "", nil)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			return rec.Body.Bytes()
		}
		mine := v.markers[len(v.markers)-13] // the description of everything fill wrote
		require.True(t, strings.HasPrefix(mine, "segredo-"), mine)

		pairs := readJSON[[]namedSide](t, get("/reconciliation/runs/"+v.run+"/pairs?status=matched"))
		require.Len(t, pairs, 1)
		require.Len(t, pairs[0].Entries, 1, v.name)
		assert.Equal(t, namedEntry{pairs[0].InternalIDs[0], "PED-1-" + w.tag, "DOC-1", mine}, pairs[0].Entries[0])
		assert.Equal(t, pairs[0], readJSON[namedSide](t, get("/reconciliation/pairs/"+v.pair)))

		// An entry of the same day that no line explains is an orphan.
		rec := w.do(http.MethodPost, "/reconciliation/ledger/entries", v.key,
			`{"currency":"BRL","precision":100,"entries":[{"external_id":"NF-9-`+w.tag+`","amount":"55.00","occurred_at":"2026-01-05T00:00:00Z","description":"`+mine+` nota 9"}]}`, "", nil)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		rec = w.do(http.MethodPost, "/reconciliation/sources/"+v.source+"/match", v.key, `{"ingest_id":"`+v.ingest+`"}`, "", nil)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		orphans := readJSON[[]namedSide](t, get("/reconciliation/runs/"+stringField(t, rec.Body.Bytes(), "run_id")+"/exceptions?kind=orphan_in_ledger"))
		require.Len(t, orphans, 1)
		require.Len(t, orphans[0].Entries, 1)
		assert.Equal(t, namedEntry{orphans[0].InternalIDs[0], "NF-9-" + w.tag, "", mine + " nota 9"}, orphans[0].Entries[0])
		assert.Equal(t, orphans[0], readJSON[namedSide](t, get("/reconciliation/exceptions/"+orphans[0].ExceptionID)))
	}
}

// namedLedger is an internal ledger that can name its transactions.
type namedLedger struct {
	stubCandidates
	asked *[][]string
	err   error
}

func (l namedLedger) LedgerEntries(_ context.Context, ids []string) ([]*reconciliation.LedgerEntry, error) {
	*l.asked = append(*l.asked, ids)
	if l.err != nil {
		return nil, l.err
	}
	return []*reconciliation.LedgerEntry{{ID: "txn_1", Reference: "PIX-1", Description: "do livro interno"}}, nil
}

// TestInternalLedgerNamesItsTransactions: what was not imported is asked of the operator's
// own ledger, in one question, and a ledger that does not answer hides no pair.
func TestInternalLedgerNamesItsTransactions(t *testing.T) {
	for name, failure := range map[string]error{"answers": nil, "fails": fmt.Errorf("connection refused")} {
		t.Run(name, func(t *testing.T) {
			var asked [][]string
			ledger := namedLedger{stubCandidates{list: []*reconciliation.Candidate{
				{ID: "txn_1", Amount: matchMoney(t, "100.00"), Currency: "BRL", OccurredAt: midnightUTC, Reference: "PIX-1"},
			}}, &asked, failure}
			router := reconMatchRouter(reconciliation.NewMemoryStore(), ledger)
			id := createReconSource(t, router, fileSourceBody)
			body, contentType := reconUpload(t, "extrato.csv", "data;valor;documento;id\n05/01/2026;100,00;PIX-1;TX-1\n")
			require.Equal(t, http.StatusCreated, reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/upload", body, contentType).Code)
			rec := reconDo(t, router, http.MethodPost, "/reconciliation/sources/"+id+"/match", nil, "")
			require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

			rec = reconDo(t, router, http.MethodGet, "/reconciliation/runs/"+stringField(t, rec.Body.Bytes(), "run_id")+"/pairs", nil, "")
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			pairs := readJSON[[]namedSide](t, rec.Body.Bytes())
			require.Len(t, pairs, 1)
			assert.Equal(t, [][]string{{"txn_1"}}, asked)
			if failure != nil {
				assert.Empty(t, pairs[0].Entries)
				assert.NotContains(t, rec.Body.String(), "refused")
				return
			}
			assert.Equal(t, []namedEntry{{"txn_1", "", "PIX-1", "do livro interno"}}, pairs[0].Entries)
		})
	}
}

// TestLedgerCandidatesNameTransactions reads the real transactions table.
func TestLedgerCandidatesNameTransactions(t *testing.T) {
	router, core, _ := setupRouterWithConfig(t, nil)
	from := createTestBalanceWithLedger(t, core, "BRL", nil)
	to := createTestBalanceWithLedger(t, core, "BRL", nil)
	reference := "nomes-" + from.BalanceID
	rec := reconDo(t, router, http.MethodPost, "/transactions", []byte(fmt.Sprintf(
		`{"amount":10,"precision":100,"currency":"BRL","reference":%q,"description":"venda 1","source":%q,"destination":%q,"allow_overdraft":true,"skip_queue":true}`,
		reference, from.BalanceID, to.BalanceID)), "application/json")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	id := stringField(t, rec.Body.Bytes(), "transaction_id")

	entries, err := LedgerCandidates{Ledger: core}.LedgerEntries(t.Context(), []string{id, "txn_missing"})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, id, entries[0].ID)
	assert.Equal(t, reference, entries[0].Reference)
	assert.Equal(t, "venda 1", entries[0].Description)
	assert.False(t, entries[0].OccurredAt.IsZero())

	_, err = LedgerCandidates{}.LedgerEntries(t.Context(), []string{id})
	assert.Error(t, err)
}

type bulkAnswer struct {
	RunID         string `json:"run_id"`
	Status        string `json:"status"`
	Requested     int    `json:"requested"`
	Changed       int    `json:"changed"`
	Skipped       int    `json:"skipped"`
	ResolvedBy    string `json:"resolved_by"`
	ResolvedByKey string `json:"resolved_by_key"`
}

func bulkBody(status, note string, ids ...string) string {
	raw, _ := json.Marshal(map[string]any{"status": status, "resolution": note, "reviewer": "maria", "exception_ids": ids})
	return string(raw)
}

// TestBulkResolve decides as the person signed in, says what it left out, and touches
// nothing that was not asked for.
func TestBulkResolve(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	other := w.signUp(t, "a", "7331")
	op := w.operator(t, "9449")
	b := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleFinance)
	path := "/reconciliation/runs/" + op.run + "/exceptions/resolve"
	before := w.snapshot(t, other)

	// A repeated id is one finding.
	rec := b.do(http.MethodPost, path, bulkBody("resolved", " lançadas no ERP ", op.exception, op.exceptionTwo, op.exception, other.exception, "exc_missing"))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := readJSON[bulkAnswer](t, rec.Body.Bytes())
	assert.Equal(t, bulkAnswer{op.run, "resolved", 4, 2, 2, "Nome de bia@empresa.com", "console:bia@empresa.com"}, got)
	assert.NotContains(t, rec.Body.String(), other.exception)

	for _, id := range []string{op.exception, op.exceptionTwo} {
		e := readJSON[map[string]any](t, b.do(http.MethodGet, "/reconciliation/exceptions/"+id, "").Body.Bytes())
		assert.Equal(t, "resolved", e["status"])
		assert.Equal(t, "lançadas no ERP", e["resolution"])
		assert.Equal(t, "Nome de bia@empresa.com", e["resolved_by"], "a name in the body does not replace the session's")
		assert.Equal(t, "console:bia@empresa.com", e["resolved_by_key"])
		assert.NotEmpty(t, e["resolved_at"])
	}
	assert.Equal(t, before, w.snapshot(t, other), "another account's finding changed")

	// Twice is not an error, and it is not a success either.
	rec = b.do(http.MethodPost, path, bulkBody("ignored", "x", op.exception, op.exceptionTwo))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got = readJSON[bulkAnswer](t, rec.Body.Bytes())
	assert.Equal(t, [3]int{2, 0, 2}, [3]int{got.Requested, got.Changed, got.Skipped})
}

func TestBulkResolveRefusals(t *testing.T) {
	w := newIsolationWorld(t, nil, true)
	op := w.operator(t, "9449")
	path := "/reconciliation/runs/" + op.run + "/exceptions/resolve"
	before := w.snapshot(t, op)
	finance := w.signIn(t, reconciliation.DefaultOwner, "bia@empresa.com", consoleauth.RoleFinance)
	viewer := w.signIn(t, reconciliation.DefaultOwner, "leo@empresa.com", consoleauth.RoleViewer)
	many := make([]string, reconciliation.MaxBulkFindings+1)
	for i := range many {
		many[i] = fmt.Sprint("exc_", i)
	}
	good := bulkBody("resolved", "x", op.exception)

	assertErrorCode(t, viewer.do(http.MethodPost, path, good), http.StatusForbidden, apierror.ErrAuthInsufficientPermissions)
	forged := &browser{w: w, cookie: finance.cookie}
	assertErrorCode(t, forged.do(http.MethodPost, path, good), http.StatusForbidden, apierror.ErrAuthCSRFInvalid)
	assertErrorCode(t, finance.do(http.MethodPost, "/reconciliation/runs/run_missing/exceptions/resolve", good), http.StatusNotFound, apierror.ErrReconNotFound)
	for name, c := range map[string]struct {
		body string
		code apierror.ErrorCode
	}{
		"no findings":     {bulkBody("resolved", "x"), apierror.ErrGenValidation},
		"an empty id":     {bulkBody("resolved", "x", op.exception, " "), apierror.ErrGenValidation},
		"too many":        {bulkBody("resolved", "x", many...), apierror.ErrGenValidation},
		"blank note":      {bulkBody("resolved", "  ", op.exception), apierror.ErrGenValidation},
		"unknown status":  {bulkBody("open", "x", op.exception), apierror.ErrReconInvalidDecision},
		"not JSON":        {`{`, apierror.ErrGenMalformedRequest},
		"ids not in list": {`{"status":"resolved","resolution":"x","exception_ids":"exc_1"}`, apierror.ErrGenMalformedRequest},
	} {
		t.Run(name, func(t *testing.T) {
			assertErrorCode(t, finance.do(http.MethodPost, path, c.body), http.StatusBadRequest, c.code)
		})
	}
	// The master key names nobody, so somebody has to sign.
	rec := w.do(http.MethodPost, path, op.key, `{"status":"resolved","resolution":"x","exception_ids":["`+op.exception+`"]}`, "", nil)
	assertErrorCode(t, rec, http.StatusBadRequest, apierror.ErrGenValidation)
	assert.Equal(t, before, w.snapshot(t, op), "a refused request changed something")

	rec = finance.do(http.MethodPost, path, bulkBody("resolved", "x", many[:reconciliation.MaxBulkFindings]...))
	assert.Equal(t, http.StatusOK, rec.Code, "the limit itself is allowed: %s", rec.Body.String())
}
