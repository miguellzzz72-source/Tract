package reconciliation

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pieces is a source whose statement arrives a bit at a time, and a book of sales.
type pieces struct {
	t     *testing.T
	store Store
	svc   *Service
	src   *Source
}

func newPieces(t *testing.T, store Store, sales ...string) *pieces {
	t.Helper()
	p := &pieces{t: t, store: store, svc: &Service{Store: store}}
	p.src = &Source{ID: newID("src_"), Name: "Pagamentos", Kind: KindPush, Currency: "BRL", Precision: 100, Active: true}
	require.NoError(t, store.SaveSource(context.Background(), p.src))
	_, err := p.svc.ImportLedgerEntries(context.Background(),
		strings.NewReader("data;valor;referencia;descricao\n"+strings.Join(sales, "\n")+"\n"), "csv", ImportOptions{Currency: "BRL", Precision: 100})
	require.NoError(t, err)
	return p
}

// sale is a row of the book. pieceLine is a row of the statement, as JSON.
func sale(day, ref, amount string) string {
	return fmt.Sprintf("%s;%s;%s;Venda %s", day, amount, ref, ref)
}

func pieceLine(id, day, ref, amount string) string {
	return fmt.Sprintf(`{"external_id":%q,"date":%q,"reference":%q,"amount":%q,"description":"Pix"}`, id, day, ref, amount)
}

func (p *pieces) arrive(lines ...string) *Run {
	p.t.Helper()
	ctx := context.Background()
	ing, err := p.svc.IngestPush(ctx, p.src, []byte("["+strings.Join(lines, ",")+"]"))
	require.NoError(p.t, err)
	return p.match(ing.ID)
}

func (p *pieces) match(ingestID string) *Run {
	p.t.Helper()
	run, err := p.svc.MatchRun(context.Background(), p.src, ingestID, RunConfig{}, ERPCandidates{Store: p.store})
	require.NoError(p.t, err)
	return run
}

// open lists the open cases of some runs, by what they are about.
func (p *pieces) open(runs ...*Run) []string {
	p.t.Helper()
	out := []string{}
	for _, run := range runs {
		cases, err := p.store.Cases(context.Background(), run.ID, CaseOpen, 100, 0)
		require.NoError(p.t, err)
		for _, c := range cases {
			what := c.Kind
			for _, e := range c.Ledger {
				what += " " + e.Reference
			}
			for _, l := range c.Statement {
				what += " " + l.Amount
			}
			out = append(out, what)
		}
	}
	return out
}

func testPieces(t *testing.T, newStore func(t *testing.T) Store) {
	const day = "2026-12-05"
	three := []string{sale(day, "AAA1", "10.00"), sale(day, "BBB2", "20.00"), sale(day, "CCC3", "30.00")}

	t.Run("a sale that was paid is not missing from the next piece", func(t *testing.T) {
		p := newPieces(t, newStore(t), three...)
		first := p.arrive(pieceLine("1", day, "AAA1", "10.00"))
		assert.ElementsMatch(t, []string{"not_in_statement BBB2", "not_in_statement CCC3"}, p.open(first))
		second := p.arrive(pieceLine("2", day, "BBB2", "20.00"))
		assert.Equal(t, []string{"not_in_statement CCC3"}, p.open(first, second), "what nobody paid is said once")
	})

	t.Run("what arrived late says so", func(t *testing.T) {
		p := newPieces(t, newStore(t), three...)
		first := p.arrive(pieceLine("1", day, "AAA1", "10.00"))
		p.arrive(pieceLine("2", day, "BBB2", "20.00"), pieceLine("3", day, "CCC3", "30.00"))
		assert.Empty(t, p.open(first))
		decided, err := p.store.Cases(context.Background(), first.ID, CaseDecided, 10, 0)
		require.NoError(t, err)
		require.Len(t, decided, 2)
		assert.Equal(t, settledWhy, decided[0].Decision.Resolution)
		assert.Equal(t, settledBy, decided[0].Decision.ResolvedBy)
	})

	t.Run("one sale does not explain two payments", func(t *testing.T) {
		p := newPieces(t, newStore(t), sale(day, "AAA1", "10.00"))
		p.arrive(pieceLine("1", day, "AAA1", "10.00"))
		again := p.arrive(pieceLine("2", "2026-12-06", "", "10.00"))
		assert.Equal(t, []string{"not_in_ledger 10.00"}, p.open(again))
	})

	t.Run("the same statement in another format still reconciles", func(t *testing.T) {
		p := newPieces(t, newStore(t), three...)
		all := func(prefix string) []string {
			return []string{pieceLine(prefix+"1", day, "AAA1", "10.00"), pieceLine(prefix+"2", day, "BBB2", "20.00"), pieceLine(prefix+"3", day, "CCC3", "30.00")}
		}
		first, second := p.arrive(all("ofx-")...), p.arrive(all("csv-")...)
		assert.Empty(t, p.open(first, second))
		assert.Equal(t, 3, second.Matched)
	})

	t.Run("a second pass over a piece, or over everything, finds the same", func(t *testing.T) {
		p := newPieces(t, newStore(t), three...)
		first := p.arrive(pieceLine("1", day, "AAA1", "10.00"))
		second := p.arrive(pieceLine("2", day, "BBB2", "20.00"))
		again := p.match(first.IngestID)
		assert.Equal(t, 1, again.Matched)
		whole := p.match("")
		assert.Equal(t, 2, whole.Matched)
		assert.Equal(t, []string{"not_in_statement CCC3"}, p.open(whole))
		after := p.match(second.IngestID)
		assert.Equal(t, 1, after.Matched, "the pass over everything does not take the line's own sale from it")
	})

	t.Run("a decision made by a person stays", func(t *testing.T) {
		p := newPieces(t, newStore(t), three...)
		first := p.arrive(pieceLine("1", day, "AAA1", "10.00"))
		ctx := context.Background()
		found, err := p.store.Exceptions(ctx, first.ID, "", ExcOrphanInLedger, 10, 0)
		require.NoError(t, err)
		for _, e := range found {
			_, err := p.store.ResolveException(ctx, e.ID, ExcIgnored, "venda cancelada", Actor{Name: "Ana"}, time.Now())
			require.NoError(t, err)
		}
		second := p.arrive(pieceLine("2", day, "BBB2", "20.00"))
		assert.Empty(t, p.open(first, second), "nobody is asked twice")
		e, err := p.store.Exception(ctx, found[0].ID)
		require.NoError(t, err)
		assert.Equal(t, "Ana", e.ResolvedBy)
	})

	t.Run("the account adds up once", func(t *testing.T) {
		ctx, began := context.Background(), time.Now().Add(-time.Minute)
		p := newPieces(t, newStore(t), three...)
		today := func(since time.Time) *Today {
			got, err := p.store.Today(ctx, since)
			require.NoError(t, err)
			return got
		}
		assert.False(t, today(began).Anything(), "nothing happened yet")

		p.arrive(pieceLine("1", day, "AAA1", "10.00"))
		p.arrive(pieceLine("2", day, "BBB2", "20.00"), pieceLine("3", day, "", "7.50"))
		got := today(began)
		assert.Equal(t, 3, got.Lines)
		assert.Equal(t, 2, got.Matched)
		want := CaseMoney{2, []Money{{"37.50", "BRL"}}}
		assert.Equal(t, want, got.Open, "the 30.00 nobody paid, and the 7.50 nobody knows")
		assert.Equal(t, want, got.New)
		assert.Equal(t, want, got.Found, "what came late was never lost")
		assert.Zero(t, got.Settled.Cases)
		require.NotNil(t, got.Since)

		later := today(time.Now().Add(time.Minute))
		assert.Zero(t, later.Lines)
		assert.Zero(t, later.New.Cases)
		assert.Equal(t, want, later.Open)

		// Somebody settles one and says that the other is nothing.
		runs, err := p.store.Runs(ctx, p.src.ID, RunCompleted, 10, 0)
		require.NoError(t, err)
		for _, run := range runs {
			open, err := p.store.Exceptions(ctx, run.ID, ExcOpen, "", 10, 0)
			require.NoError(t, err)
			for _, e := range open {
				status := ExcResolved
				if e.Kind == ExcMissingInLedger {
					status = ExcIgnored
				}
				_, err := p.store.ResolveException(ctx, e.ID, status, "x", Actor{Name: "Ana"}, time.Now())
				require.NoError(t, err)
			}
		}
		got = today(began)
		assert.Zero(t, got.Open.Cases)
		assert.Equal(t, CaseMoney{1, []Money{{"30.00", "BRL"}}}, got.Found)
		assert.Equal(t, got.Found, got.Settled)

		// The newest pass is the one that counts, and a coarse clock may give two the same time.
		time.Sleep(20 * time.Millisecond)
		p.match("")
		got = today(began)
		assert.Equal(t, 2, got.Found.Cases, "a pass over everything takes the place of the pieces")
		assert.Equal(t, 3, got.Lines)
	})

	t.Run("the sample and the sources that answer are left out", func(t *testing.T) {
		ctx, began := context.Background(), time.Now().Add(-time.Minute)
		p := newPieces(t, newStore(t), three...)
		p.src.Name = SampleSourceName
		require.NoError(t, p.store.UpdateSource(ctx, p.src))
		p.arrive(pieceLine("1", day, "AAA1", "10.00"))
		got, err := p.store.Today(ctx, began)
		require.NoError(t, err)
		assert.Zero(t, got.Open.Cases+got.Lines)

		shop := &Source{ID: newID("src_"), Name: "Loja na Stripe", Kind: KindStripe, Currency: "BRL", Precision: 100, Active: true}
		require.NoError(t, p.store.SaveSource(ctx, shop))
		fetch := func(status string) {
			now := time.Now()
			require.NoError(t, p.store.CreateIngest(ctx, &Ingest{ID: newID("ing_"), SourceID: shop.ID, Status: status, CreatedAt: now, FinishedAt: &now}))
		}
		fetch(IngestFailed)
		got, err = p.store.Today(ctx, began)
		require.NoError(t, err)
		assert.Equal(t, []string{"Loja na Stripe"}, got.Failed)
		assert.True(t, got.Anything())
		fetch(IngestCompleted)
		got, err = p.store.Today(ctx, began)
		require.NoError(t, err)
		assert.Empty(t, got.Failed, "it answered again")
	})

	t.Run("another source of the account has its own view", func(t *testing.T) {
		p := newPieces(t, newStore(t), three...)
		p.arrive(pieceLine("1", day, "AAA1", "10.00"))
		bank := &pieces{t: t, store: p.store, svc: p.svc, src: &Source{ID: newID("src_"), Name: "Banco", Kind: KindPush, Currency: "BRL", Precision: 100, Active: true}}
		require.NoError(t, p.store.SaveSource(context.Background(), bank.src))
		assert.Equal(t, 1, bank.arrive(pieceLine("1", day, "AAA1", "10.00")).Matched)
	})
}

func TestStatementInPieces(t *testing.T) {
	testPieces(t, func(*testing.T) Store { return NewMemoryStore() })
}

// TestPostgresStatementInPieces needs a migrated database, like TestPostgresStoresIsolation.
func TestPostgresStatementInPieces(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	stores := NewPostgresStores(db)
	testPieces(t, func(t *testing.T) Store {
		owner := "acct_pieces" + newID("_")
		t.Cleanup(func() {
			for _, table := range []string{"reconciliation_sources", "reconciliation_candidates"} {
				_, err := db.Exec(`DELETE FROM tract.`+table+` WHERE owner_id = $1`, owner)
				assert.NoError(t, err)
			}
		})
		return stores.For(owner)
	})

	t.Run("nobody else reads or closes them", func(t *testing.T) {
		ctx, owner := context.Background(), "acct_pieces"+newID("_")
		t.Cleanup(func() {
			for _, table := range []string{"reconciliation_sources", "reconciliation_candidates"} {
				_, err := db.Exec(`DELETE FROM tract.`+table+` WHERE owner_id = $1`, owner)
				assert.NoError(t, err)
			}
		})
		p := newPieces(t, stores.For(owner), sale("2026-12-05", "AAA1", "10.00"), sale("2026-12-05", "BBB2", "20.00"))
		run := p.arrive(pieceLine("1", "2026-12-05", "AAA1", "10.00"))
		from, to := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
		missing, err := p.store.Exceptions(ctx, run.ID, ExcOpen, ExcOrphanInLedger, 10, 0)
		require.NoError(t, err)
		require.Len(t, missing, 1)

		mine, err := p.store.OtherPieces(ctx, p.src.ID, "another", from, to)
		require.NoError(t, err)
		assert.Len(t, mine.Taken, 1)
		assert.Equal(t, missing[0].InternalIDs, mine.Reported)

		stranger := stores.For("acct_stranger" + newID("_"))
		theirs, err := stranger.OtherPieces(ctx, p.src.ID, "another", from, to)
		require.NoError(t, err)
		assert.Empty(t, theirs.Taken)
		assert.Empty(t, theirs.Reported)
		n, err := stranger.SettleMissing(ctx, p.src.ID, "", missing[0].InternalIDs, "x", "x", time.Now())
		require.NoError(t, err)
		assert.Zero(t, n)
		assert.Len(t, p.open(run), 1)
	})
}

// The console makes the sample, and the sums leave it out by its name.
func TestTheSampleHasTheSameNameInTheConsole(t *testing.T) {
	js, err := os.ReadFile("../console/src/sample.js")
	require.NoError(t, err)
	assert.Contains(t, string(js), "SAMPLE_NAME = '"+SampleSourceName+"'")
}
