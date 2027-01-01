package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/miguellzzz72-source/tract/internal/apierror"
	"github.com/miguellzzz72-source/tract/reconciliation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostgresStatementAgainstOwnLedger compares statements with what customers recorded in
// their own ledgers, through the real engine. Two of them, and the operator, call everything by the same names.
func TestPostgresStatementAgainstOwnLedger(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	w := newIsolationWorld(t, db, true)
	ana, bia := w.issueKey(t, "acct_ana"+w.tag), w.issueKey(t, "acct_bia"+w.tag)

	call := func(key, method, path, body, kind string, want int) json.RawMessage {
		t.Helper()
		rec := w.do(method, path, key, body, kind, nil)
		require.Equal(t, want, rec.Code, "%s %s: %s", method, path, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), w.tag+":", "%s %s shows how names are stored", method, path)
		return rec.Body.Bytes()
	}
	// The operator's names are not an account's alone, so they carry the run.
	bank := func(key string) string {
		if key == isolationMasterKey {
			return "@banco-" + w.tag
		}
		return "@banco"
	}
	move := func(key, from, to, reference, amount, extra string) string {
		t.Helper()
		body := fmt.Sprintf(`{"source":%q,"destination":%q,"reference":%q,"amount":%s,"precision":100,"currency":"BRL","description":"x","allow_overdraft":true,"skip_queue":true%s}`,
			from, to, reference, amount, extra)
		return stringField(t, call(key, http.MethodPost, "/transactions", body, "", http.StatusCreated), "transaction_id")
	}
	source := func(key, balance string, want int) json.RawMessage {
		t.Helper()
		return call(key, http.MethodPost, "/reconciliation/sources",
			fmt.Sprintf(`{"name":"banco","kind":"file","currency":"BRL","precision":100,"config":{"balance_id":%q}}`, balance), "", want)
	}
	// At night the bank is still on the day that has ended in UTC.
	day := reconciliation.DayAtTheBank(time.Now()).Format(time.DateOnly)
	compare := func(key, src, lines string) (run string, found []string) {
		t.Helper()
		body, kind := form("extrato.csv", "date;amount;reference;description\n"+strings.ReplaceAll(lines, "HOJE", day), nil)
		ingest := stringField(t, call(key, http.MethodPost, "/reconciliation/sources/"+src+"/upload", body, kind, http.StatusCreated), "ingest_id")
		run = stringField(t, call(key, http.MethodPost, "/reconciliation/sources/"+src+"/match", `{"ingest_id":"`+ingest+`"}`, "", http.StatusCreated), "run_id")
		var findings []struct {
			Kind, Amount string
			Entries      []struct{ Reference string } `json:"ledger_entries"`
		}
		require.NoError(t, json.Unmarshal(call(key, http.MethodGet, "/reconciliation/runs/"+run+"/exceptions?limit=100", "", "", http.StatusOK), &findings))
		for _, f := range findings {
			reference := ""
			if len(f.Entries) > 0 {
				reference = " " + f.Entries[0].Reference
			}
			found = append(found, f.Kind+" "+f.Amount+reference)
		}
		slices.Sort(found)
		return run, found
	}

	for _, key := range []string{ana, bia, isolationMasterKey} {
		b := bank(key)
		tag := ""
		if key == isolationMasterKey {
			tag = w.tag
		}
		move(key, "@clientes"+tag, b, "1001"+tag, "150.25", "")
		move(key, "@clientes"+tag, b, "1002"+tag, "80", "")
	}
	// Only Ana: a fee that left, money held and then taken, a reservation still held, and one
	// given up. The bank knows of the first two.
	move(ana, "@banco", "@tarifas", "tarifa-1", "3.50", "")
	taken := move(ana, "@banco", "@fornecedor", "nota-88", "40", `,"inflight":true`)
	call(ana, http.MethodPut, "/transactions/inflight/"+taken, `{"status":"commit","skip_queue":true}`, "", http.StatusOK)
	move(ana, "@banco", "@fornecedor", "nota-89", "60", `,"inflight":true`)
	undone := move(ana, "@banco", "@fornecedor", "nota-90", "70", `,"inflight":true`)
	call(ana, http.MethodPut, "/transactions/inflight/"+undone, `{"status":"void","skip_queue":true}`, "", http.StatusOK)

	saved := source(ana, "@banco", http.StatusCreated)
	src := stringField(t, saved, "source_id")
	assert.Regexp(t, `"balance_id":"bln_`, string(saved), "a name is kept as the balance it is today")

	const statement = "HOJE;150.25;1001;Pix\nHOJE;80.00;1002;Pix\nHOJE;-3.50;tarifa-1;Tarifa\nHOJE;-40.00;nota-88;Boleto\n"
	run, found := compare(ana, src, statement)
	assert.Empty(t, found, "everything the bank did is in the ledger")
	var pairs []struct {
		Status  string
		Entries []struct{ Reference string } `json:"ledger_entries"`
	}
	require.NoError(t, json.Unmarshal(call(ana, http.MethodGet, "/reconciliation/runs/"+run+"/pairs?limit=100", "", "", http.StatusOK), &pairs))
	require.Len(t, pairs, 4)
	var named []string
	for _, p := range pairs {
		require.Len(t, p.Entries, 1)
		named = append(named, p.Entries[0].Reference)
	}
	assert.Subset(t, named, []string{"1001", "1002", "tarifa-1"})

	// What is wrong is found, on both sides, and the sign counts: a fee is not a sale.
	other := stringField(t, source(ana, "@banco", http.StatusCreated), "source_id")
	_, found = compare(ana, other, "HOJE;150.25;1001;Pix\nHOJE;-80.00;1002;Pix\nHOJE;-3.50;tarifa-1;Tarifa\nHOJE;-9.90;x;Tarifa nova\nHOJE;-40.00;nota-88;Boleto\n")
	assert.Equal(t, []string{"missing_in_ledger -80.00", "missing_in_ledger -9.90", "orphan_in_ledger 80.00 1002"}, found)

	// The same names and amounts of the others are theirs, and nobody can point at a balance
	// that is not their own.
	balanceOf := func(key string) string {
		t.Helper()
		return stringField(t, call(key, http.MethodGet, "/balances/indicator/"+bank(key)+"/currency/BRL", "", "", http.StatusOK), "balance_id")
	}
	hers := balanceOf(ana)
	_, found = compare(bia, stringField(t, source(bia, "@banco", http.StatusCreated), "source_id"), "HOJE;150.25;1001;Pix\n")
	assert.Equal(t, []string{"orphan_in_ledger 80.00 1002"}, found)
	for _, key := range []string{bia, isolationMasterKey} {
		assertErrorCode(t, w.do(http.MethodPost, "/reconciliation/sources", key, `{"name":"x","kind":"file","currency":"BRL","precision":100,"config":{"balance_id":"`+hers+`"}}`, "", nil),
			http.StatusNotFound, apierror.ErrBalNotFound)
		assertErrorCode(t, w.do(http.MethodPost, "/reconciliation/connect/stripe", key, `{"token":"sk","balance_id":"`+hers+`"}`, "", nil), http.StatusNotFound, apierror.ErrBalNotFound)
	}
	assertErrorCode(t, w.do(http.MethodPut, "/reconciliation/sources/"+src, ana, `{"name":"x","kind":"file","currency":"BRL","precision":100,"config":{"balance_id":"`+balanceOf(bia)+`"}}`, "", nil),
		http.StatusNotFound, apierror.ErrBalNotFound)
	source(ana, "@nao-existe", http.StatusNotFound)
	assertErrorCode(t, w.do(http.MethodPost, "/reconciliation/sources", ana, `{"name":"x","kind":"file","currency":"USD","precision":100,"config":{"balance_id":"`+hers+`"}}`, "", nil),
		http.StatusBadRequest, apierror.ErrGenValidation)

	// The operator's own ledger is read the same way, in cents.
	_, found = compare(isolationMasterKey, stringField(t, source(isolationMasterKey, bank(isolationMasterKey), http.StatusCreated), "source_id"),
		"HOJE;150.25;1001"+w.tag+";Pix\nHOJE;80.00;1002"+w.tag+";Pix\n")
	assert.Empty(t, found)

	// A sale at ten at night is of that day, though in UTC the next one has begun.
	night := "@noite"
	move(ana, "@clientes", night, "1004", "10", `,"effective_date":"2026-02-11T01:00:00Z"`)
	move(ana, "@clientes", night, "1005", "20", `,"effective_date":"2026-02-11T01:30:00Z"`)
	evening := stringField(t, source(ana, night, http.StatusCreated), "source_id")
	_, found = compare(ana, evening, "2026-02-10;10.00;1004;Pix\n")
	assert.Equal(t, []string{"orphan_in_ledger 20.00 1005"}, found)

	// A sale recorded late counts on the day it was made.
	late := "@antigo"
	move(ana, "@clientes", late, "1003", "10", `,"effective_date":"2026-03-10T12:00:00Z"`)
	_, found = compare(ana, stringField(t, source(ana, late, http.StatusCreated), "source_id"), "2026-03-10;10.00;1003;Pix\n")
	assert.Empty(t, found)
}
