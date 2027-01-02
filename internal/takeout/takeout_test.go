package takeout

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSafeCell(t *testing.T) {
	for in, want := range map[string]string{
		"-29,90": "-29,90", "+55": "+55", "": "", "Venda": "Venda", `=HYPERLINK("x")`: `'=HYPERLINK("x")`, "-1+1": "'-1+1", "@SUM(A1)": "'@SUM(A1)",
	} {
		assert.Equal(t, want, safeCell(in), in)
	}
}

// The account is the first argument of every query, and nothing that is a secret is asked for.
func TestEverySheetIsOfOneAccount(t *testing.T) {
	secret := regexp.MustCompile(`(?i)password|secret|factor_|token|config|credential`)
	seen := map[string]bool{}
	for _, s := range sheets {
		assert.Contains(t, s.query, "owner_id = $1", s.file)
		assert.Equal(t, s.sinceActivity, strings.Contains(s.query, "$2"), s.file)
		assert.NotRegexp(t, secret, strings.ReplaceAll(s.query, "second_factor_at", ""), s.file)
		assert.NotEmpty(t, s.what, s.file)
		assert.False(t, seen[s.file], s.file)
		seen[s.file] = true
	}
}

func postgres(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestPostgresEveryTableIsTakenOrExcused(t *testing.T) {
	rows, err := postgres(t).Query(`SELECT table_name FROM information_schema.columns WHERE table_schema = 'tract' AND column_name = 'owner_id'`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	tables := 0
	for rows.Next() {
		var table string
		require.NoError(t, rows.Scan(&table))
		tables++
		taken := false
		for _, s := range sheets {
			taken = taken || strings.Contains(s.query, "FROM tract."+table+" ")
		}
		why, excused := leftOut[table]
		assert.True(t, taken != excused, "%s belongs to an account: put it in sheets, or say in leftOut why not (%s)", table, why)
	}
	require.NoError(t, rows.Err())
	assert.Greater(t, tables, 20)
}

func TestPostgresAccountTakesItsData(t *testing.T) {
	db := postgres(t)
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	mine, other := "acct_take-a"+tag, "acct_take-b"+tag
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		for _, table := range []string{"reconciliation_candidates", "reconciliation_sources", "console_users", "balances", "ledgers"} {
			_, err := db.Exec(`DELETE FROM tract.`+table+` WHERE owner_id IN ($1, $2)`, mine, other)
			assert.NoError(t, err)
		}
	})
	for i, owner := range []string{mine, other} {
		id := fmt.Sprintf("%s_%d", tag, i)
		exec(`INSERT INTO tract.reconciliation_sources (id, name, kind, config, currency, precision, active, created_at, updated_at, owner_id)
			VALUES ($1, $2, 'file', '{"api_key":"nao-pode-sair"}', 'BRL', 100, true, now(), now(), $3)`, "src_"+id, "Banco de "+owner, owner)
		exec(`INSERT INTO tract.reconciliation_ingests (id, source_id, status, created_at, owner_id) VALUES ($1, $2, 'completed', now(), $3)`, "ing_"+id, "src_"+id, owner)
		exec(`INSERT INTO tract.reconciliation_records (id, ingest_id, source_id, external_id, reference, amount_minor, precision, currency, description, occurred_at, raw, created_at, owner_id)
			VALUES ($1, $2, $3, 'x', 'PED-1', -2990, 100, 'BRL', $4, '2026-12-03T00:00:00Z', '{}', now(), $5)`, "rec_"+id, "ing_"+id, "src_"+id, `=CMD("ação; `+owner+`")`, owner)
		exec(`INSERT INTO tract.reconciliation_candidates (id, external_id, amount_minor, currency, precision, occurred_at, reference, description, import_label, imported_at, owner_id)
			VALUES ($1, $1, 18010, 'BRL', 100, '2026-12-03T00:00:00Z', 'PED-2', 'Venda', 'vendas.csv', now(), $2)`, "cand_"+id, owner)
		exec(`INSERT INTO tract.ledgers (ledger_id, name, owner_id, meta_data) VALUES ($1, 'Livro', $2, '{}')`, "ldg_"+owner+"_"+id, owner)
		exec(`INSERT INTO tract.balances (balance_id, indicator, ledger_id, currency, balance, credit_balance, debit_balance, owner_id, created_at, meta_data)
			VALUES ($1, '@' || $2::text || ':caixa', $3, 'BRL', 18010, 18010, 0, $2, now(), '{}')`, "bln_"+id, owner, "ldg_"+owner+"_"+id)
		exec(`INSERT INTO tract.console_users (user_id, email, name, password_hash, role, owner_id, created_at, updated_at)
			VALUES ($1, $2, 'Ana', 'hash-que-nao-pode-sair', 'owner', $3, now(), now())`, "usr_"+id, id+"@cliente.com", owner)
	}

	var file bytes.Buffer
	now := time.Date(2027, 1, 2, 15, 4, 0, 0, time.UTC)
	require.NoError(t, New(db).Write(context.Background(), &file, Options{OwnerID: mine, Now: now}))
	got := open(t, file.Bytes())
	require.Len(t, got, len(sheets)+1)

	line := got["conferencia/linhas-do-extrato.csv"]
	assert.True(t, strings.HasPrefix(line, "\ufefflinha;fonte;extrato;data;valor;moeda;"), line)
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(line, "\ufeff")))
	reader.Comma = ';'
	rows, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, []string{"2026-12-03", "-29,90", "BRL", "PED-1", `'=CMD("ação; ` + mine + `")`}, rows[1][3:8])
	assert.Contains(t, got["conferencia/vendas.csv"], ";180,10;BRL;PED-2;")
	assert.Contains(t, got["livro/saldos.csv"], ";'@caixa;", "without the account in the name, and as a text")
	assert.Contains(t, got["LEIA-ME.txt"], "como estavam em 02/01/2027 15:04 UTC")
	assert.Contains(t, got["LEIA-ME.txt"], "conferencia/linhas-do-extrato.csv (1)")
	assert.Contains(t, got["LEIA-ME.txt"], "livro/transacoes.csv (0)")
	for name, text := range got {
		assert.NotContains(t, text, other, name)
		assert.NotContains(t, text, "nao-pode-sair", name)
	}
	assert.Error(t, New(db).Write(context.Background(), io.Discard, Options{}), "nobody's data is not everybody's")
}

func open(t *testing.T, data []byte) map[string]string {
	t.Helper()
	file, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	out := map[string]string{}
	for _, f := range file.File {
		r, err := f.Open()
		require.NoError(t, err)
		text, err := io.ReadAll(r)
		require.NoError(t, err)
		out[f.Name] = string(text)
	}
	return out
}
