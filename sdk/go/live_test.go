package tract

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

// TestLive runs against a real server when TRACT_URL and TRACT_API_KEY are set. The key is of
// an account.
func TestLive(t *testing.T) {
	if os.Getenv("TRACT_URL") == "" {
		t.Skip("TRACT_URL is not set")
	}
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, run := t.Context(), fmt.Sprintf("go-%d", time.Now().UnixMilli())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	move := func(reference string, cents int64) RecordTransaction {
		return RecordTransaction{PreciseAmount: Cents(cents), Precision: 100, Currency: "BRL", Source: "@" + run + "-clientes",
			Destination: "@" + run + "-caixa", Reference: run + "-" + reference, Description: "Venda", SkipQueue: true, AllowOverdraft: true}
	}
	holds := func(want int64) {
		t.Helper()
		b, err := c.Balances.ByName(ctx, "@"+run+"-caixa", "BRL")
		must(err)
		if b.Balance.Int64() != want {
			t.Fatalf("the balance is %v, want %d", b.Balance, want)
		}
	}

	made, err := c.Transactions.Create(ctx, move("a", 15000))
	must(err)
	if made.Status != "APPLIED" || made.PreciseAmount.Int64() != 15000 {
		t.Fatalf("%+v", made)
	}
	if _, err := c.Transactions.Create(ctx, move("a", 15000)); !IsCode(err, "TXN_DUPLICATE_REFERENCE") {
		t.Fatalf("the same reference again: %v", err)
	}
	holds(15000)
	_, err = c.Transactions.Refund(ctx, made.TransactionID, map[string]any{"skip_queue": true})
	must(err)
	holds(0)

	held := move("b", 2000)
	held.Inflight = true
	kept, err := c.Transactions.Create(ctx, held)
	must(err)
	_, err = c.Transactions.Settle(ctx, kept.TransactionID, InflightUpdate{Status: "commit", SkipQueue: true})
	must(err)
	holds(2000)

	want := []string{}
	for n := range 3 {
		m := move(fmt.Sprintf("c%d", n), 100)
		want = append(want, m.Reference)
		_, err := c.Transactions.Create(ctx, m)
		must(err)
	}
	var found []string
	for one, err := range c.Transactions.ListAll(ctx, TransactionsListQuery{Limit: 2, Filters: map[string]string{"reference_like": run + "-c%"}}) {
		must(err)
		found = append(found, one.Reference)
	}
	if slices.Sort(found); !slices.Equal(found, want) {
		t.Fatalf("listed %v", found)
	}

	const head = "date;amount;reference;description\n"
	sales := head + "2026-08-01;100.00;" + run + "-1;Venda 1\n2026-08-02;50.00;" + run + "-2;Venda 2\n"
	files := CheckInput{Account: run, AmountFormat: "plain", Sales: File{"vendas.csv", []byte(sales)},
		Statement: File{"extrato.csv", []byte(sales + "2026-08-03;-3.50;" + run + "-t;Tarifa\n")}}
	for range 2 { // The same files change nothing.
		out, err := c.Check(ctx, files)
		must(err)
		if out.Balanced() || len(out.Findings) != 1 || out.Findings[0].Kind != "missing_in_ledger" || out.Findings[0].Amount != "-3.50" {
			t.Fatalf("%+v", out.Findings)
		}
	}
}
