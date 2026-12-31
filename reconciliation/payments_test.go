package reconciliation

import (
	"database/sql"
	"fmt"
	"math/big"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// describePayment is a payment in one line, for comparing.
func describePayment(p *Payment) string {
	amount := func(v *big.Int) string { return FormatAmount(v, p.Precision) }
	line := ""
	if p.Open.Sign() != 0 || !p.AsOf.IsZero() {
		line = fmt.Sprintf(" open=%s due=%s as_of=%s", amount(p.Open), p.DueAt.UTC().Format("2006-01-02"), p.AsOf.UTC().Format("2006-01-02"))
	}
	return fmt.Sprintf("%s %s %s ref=%s %s gross=%s fee=%s refunded=%s disputed=%s other=%s net=%s %s book=%s lines=%d",
		p.PaymentID, p.Status, p.Method, p.Reference, p.Currency, amount(p.Gross), amount(p.Fee), amount(p.Refunded),
		amount(p.Disputed), amount(p.Other), amount(p.Net), p.OccurredAt.UTC().Format("2006-01-02"), p.Book(), len(p.Movements)) + line
}

func describePayments(records []*Record) []string {
	var out []string
	for _, p := range groupPayments(records) {
		out = append(out, describePayment(p))
	}
	return out
}

func wantLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Each provider names the same things its own way.
func TestProvidersBecomePayments(t *testing.T) {
	opts := ParseOptions{SourceID: "src", Currency: "BRL", Precision: 100}
	t.Run("asaas", func(t *testing.T) {
		page, err := ParseAsaasTransactions(strings.NewReader(`{"data":[
			{"id":"f1","value":100.00,"type":"PAYMENT_RECEIVED","date":"2026-12-01","paymentId":"pay_1"},
			{"id":"f2","value":-1.99,"type":"PAYMENT_FEE","date":"2026-12-01","paymentId":"pay_1"},
			{"id":"f3","value":-40.00,"type":"PAYMENT_REVERSAL","date":"2026-12-03","paymentId":"pay_1"},
			{"id":"f4","value":80.00,"type":"PAYMENT_RECEIVED","date":"2026-12-02","paymentId":"pay_2"},
			{"id":"f5","value":-80.00,"type":"CHARGEBACK","date":"2026-12-04","paymentId":"pay_2"},
			{"id":"f6","value":50.00,"type":"PIX_TRANSACTION_CREDIT","date":"2026-12-05"},
			{"id":"f7","value":-0.99,"type":"PAYMENT_MESSAGING_NOTIFICATION_FEE","date":"2026-11-30","paymentId":"pay_3"},
			{"id":"f8","value":-30.00,"type":"TRANSFER","date":"2026-12-06","transferId":"tr_1"}]}`), opts)
		if err != nil || len(page.RowErrs) != 0 {
			t.Fatal(err, page.RowErrs)
		}
		wantLines(t, describePayments(page.Records),
			"f6 paid  ref=f6 BRL gross=50.00 fee=0.00 refunded=0.00 disputed=0.00 other=0.00 net=50.00 2026-12-05 book=unchecked lines=1",
			"pay_2 disputed  ref=pay_2 BRL gross=80.00 fee=0.00 refunded=0.00 disputed=80.00 other=0.00 net=0.00 2026-12-02 book=unchecked lines=2",
			"pay_1 partially_refunded  ref=pay_1 BRL gross=100.00 fee=1.99 refunded=40.00 disputed=0.00 other=0.00 net=58.01 2026-12-01 book=unchecked lines=3",
			"pay_3 charges_only  ref=pay_3 BRL gross=0.00 fee=0.99 refunded=0.00 disputed=0.00 other=0.00 net=-0.99 2026-11-30 book=unchecked lines=1")
		if got := page.Records[7].Movement; got != MovementPayout {
			t.Errorf("a withdrawal is %q", got)
		}
	})
	t.Run("mercado pago", func(t *testing.T) {
		page, err := ParseMercadoPagoPayments(strings.NewReader(`{"paging":{"total":2},"results":[
			{"id":11,"status":"approved","external_reference":"PED-1","transaction_amount":200,"currency_id":"BRL","date_created":"2026-12-01T10:00:00Z",
			 "payment_method_id":"pix","payment_type_id":"bank_transfer","fee_details":[{"amount":1.98,"fee_payer":"collector"}],
			 "refunds":[{"id":9,"amount":200,"date_created":"2026-12-09T10:00:00Z","status":"approved"}],"transaction_amount_refunded":200},
			{"id":12,"status":"charged_back","external_reference":"PED-2","transaction_amount":90,"transaction_amount_refunded":90,"currency_id":"BRL",
			 "date_created":"2026-12-02T10:00:00Z","payment_method_id":"visa","payment_type_id":"credit_card"}]}`), opts)
		if err != nil || len(page.RowErrs) != 0 {
			t.Fatal(err, page.RowErrs)
		}
		wantLines(t, describePayments(page.Records),
			"12 disputed credit_card ref=PED-2 BRL gross=90.00 fee=0.00 refunded=0.00 disputed=90.00 other=0.00 net=0.00 2026-12-02 book=unchecked lines=2",
			"11 refunded pix ref=PED-1 BRL gross=200.00 fee=1.98 refunded=200.00 disputed=0.00 other=0.00 net=-1.98 2026-12-01 book=unchecked lines=3")
	})
	t.Run("pagar.me", func(t *testing.T) {
		page, err := ParsePagarMePayables(strings.NewReader(`{"data":[
			{"id":"1","status":"paid","amount":5000,"fee":100,"type":"credit","charge_id":"ch_1","payment_method":"credit_card","payment_date":"2026-12-01"},
			{"id":"2","status":"paid","amount":5000,"fee":100,"type":"credit","charge_id":"ch_1","payment_method":"credit_card","payment_date":"2027-01-01"},
			{"id":"3","status":"paid","amount":-10000,"type":"chargeback","originator_model":"chargeback","charge_id":"ch_1","payment_date":"2027-01-05"},
			{"id":"4","status":"paid","amount":10000,"type":"chargeback_refund","originator_model":"chargeback","charge_id":"ch_1","payment_date":"2027-01-20"},
			{"id":"5","status":"paid","amount":700,"type":"credit","originator_model":"financial_adjustment","payment_date":"2026-12-07"}]}`), opts)
		if err != nil || len(page.RowErrs) != 0 {
			t.Fatal(err, page.RowErrs)
		}
		// Two instalments are one payment, and a dispute that was won leaves it paid.
		wantLines(t, describePayments(page.Records),
			"ch_1 paid credit_card ref=ch_1 BRL gross=100.00 fee=2.00 refunded=0.00 disputed=0.00 other=0.00 net=98.00 2026-12-01 book=unchecked lines=6")
	})
	t.Run("stripe", func(t *testing.T) {
		records, rowErrs, _, err := ParseStripeBalanceTransactions(strings.NewReader(`{"data":[
			{"id":"t1","amount":10000,"fee":399,"currency":"brl","created":1796083200,"type":"charge",
			 "source":{"id":"ch_1","object":"charge","payment_method_details":{"type":"card"}}},
			{"id":"t2","amount":-2500,"fee":0,"currency":"brl","created":1796169600,"type":"refund","source":{"id":"re_1","object":"refund","charge":"ch_1"}},
			{"id":"t3","amount":-7000,"fee":1500,"currency":"brl","created":1796256000,"type":"adjustment","source":{"id":"dp_1","object":"dispute","charge":"ch_2"}},
			{"id":"t4","amount":7000,"fee":0,"currency":"brl","created":1796000000,"type":"charge","source":"ch_2"},
			{"id":"t5","amount":-100,"fee":0,"currency":"brl","created":1796256000,"type":"refund","source":"re_9"},
			{"id":"t6","amount":-9000,"fee":0,"currency":"brl","created":1796256000,"type":"payout","source":"po_1"}],"has_more":false}`), opts)
		if err != nil || len(rowErrs) != 0 {
			t.Fatal(err, rowErrs)
		}
		if records[0].Reference != "ch_1" || records[2].Reference != "re_1" {
			t.Errorf("references changed: %q, %q", records[0].Reference, records[2].Reference)
		}
		wantLines(t, describePayments(records),
			"ch_1 partially_refunded card ref=ch_1 BRL gross=100.00 fee=3.99 refunded=25.00 disputed=0.00 other=0.00 net=71.01 2026-12-01 book=unchecked lines=3",
			"ch_2 disputed  ref=ch_2 BRL gross=70.00 fee=15.00 refunded=0.00 disputed=70.00 other=0.00 net=-15.00 2026-11-30 book=unchecked lines=3")
	})
	t.Run("abacatepay", func(t *testing.T) {
		records, rowErrs, _, err := ParseAbacatePayStatement(strings.NewReader(`{"success":true,"data":[
			{"id":"tran_1","currency":"BRL","createdAt":"2026-12-01T12:00:00Z","checkoutId":"bill_1","paymentIntentId":"char_1","movements":[
				{"amount":10000,"kind":"DEPOSIT","method":"PIX","category":"transaction","balanceEffect":"credit"},
				{"amount":80,"kind":"WITHDRAW","method":"INTERNAL","category":"fee","balanceEffect":"debit"}]},
			{"id":"tran_2","currency":"BRL","createdAt":"2026-12-02T12:00:00Z","paymentIntentId":"char_2","movements":[
				{"amount":5000,"kind":"CARD_APPROVED","method":"CARD","category":"transaction","balanceEffect":"none"}]},
			{"id":"tran_3","currency":"BRL","createdAt":"2026-12-03T12:00:00Z","referenceId":"saque-1","movements":[
				{"amount":3000,"kind":"WITHDRAW","method":"PIX","category":"withdrawal","balanceEffect":"debit"}]}]}`), opts)
		if err != nil || len(rowErrs) != 0 {
			t.Fatal(err, rowErrs)
		}
		if len(records) != 3 {
			t.Fatalf("%d lines; a sale without money yet is not one", len(records))
		}
		wantLines(t, describePayments(records),
			"char_1 paid pix ref=bill_1 BRL gross=100.00 fee=0.80 refunded=0.00 disputed=0.00 other=0.00 net=99.20 2026-12-01 book=unchecked lines=2")
	})
}

func seedPaymentSource(t *testing.T, s Store, name, kind string) (*Source, *Ingest) {
	t.Helper()
	src := &Source{ID: newID("src_"), Name: name, Kind: kind, Currency: "BRL", Precision: 100, Active: true,
		Config: SourceConfig{Headers: map[string]string{"access_token": "x"}}}
	wantErr(t, "source", s.SaveSource(t.Context(), src), nil)
	ing := &Ingest{ID: newID("ing_"), SourceID: src.ID, Status: IngestCompleted, CreatedAt: day0}
	wantErr(t, "ingest", s.CreateIngest(t.Context(), ing), nil)
	return src, ing
}

// testPaymentStore gives the same lines to a store and to groupPayments, and expects the
// same payments for every filter.
func testPaymentStore(t *testing.T, stores Stores, suffix string) {
	ctx := t.Context()
	s, other := stores.For("acct_a"+suffix), stores.For("acct_b"+suffix)
	asaas, ingA := seedPaymentSource(t, s, "asaas"+suffix, KindAsaas)
	pagarme, ingP := seedPaymentSource(t, s, "pagarme"+suffix, KindPagarMe)
	foreign, ingF := seedPaymentSource(t, other, "outro"+suffix, KindAsaas)

	rng := rand.New(rand.NewSource(7))
	kinds := []string{MovementPayment, MovementPayment, MovementPayment, MovementFee, MovementRefund, MovementDispute, MovementPayout, MovementOther}
	methods := []string{MethodPix, MethodBoleto, MethodCreditCard, ""}
	var mine, theirs []*Record
	for i := range 1500 {
		src, ing := asaas, ingA
		if i%3 == 0 {
			src, ing = pagarme, ingP
		}
		kind := kinds[rng.Intn(len(kinds))]
		cents := int64(rng.Intn(9)+1) * 1000
		if kind != MovementPayment && (kind != MovementOther || i%2 == 0) && rng.Intn(6) > 0 {
			cents = -cents
		}
		r := &Record{
			ID: fmt.Sprintf("rec_%s%05d", suffix, i), IngestID: ing.ID, SourceID: src.ID, ExternalID: fmt.Sprint("e", i),
			Reference: fmt.Sprintf("PED_%d", rng.Intn(400)), Description: []string{"Pix 100%", "Cartão", "Taxa"}[rng.Intn(3)],
			Amount: big.NewInt(cents), Precision: 100, Currency: []string{"BRL", "BRL", "BRL", "USD"}[rng.Intn(4)],
			OccurredAt: day0.Add(time.Duration(rng.Intn(60*24)) * time.Hour),
			PaymentID:  fmt.Sprint("pay_", rng.Intn(400)), Movement: kind, Method: methods[rng.Intn(len(methods))],
		}
		if i%50 == 0 {
			r.PaymentID, r.Movement, r.Method = "", "", "" // a line of a bank
		}
		mine = append(mine, r)
	}
	for i := range 20 {
		theirs = append(theirs, &Record{ID: fmt.Sprintf("rec_f%s%d", suffix, i), IngestID: ingF.ID, SourceID: foreign.ID, ExternalID: fmt.Sprint("e", i),
			Reference: "PED_1", Amount: big.NewInt(1000), Precision: 100, Currency: "BRL", OccurredAt: day0, PaymentID: "pay_1", Movement: MovementPayment})
	}
	for _, batch := range []struct {
		to   Store
		list []*Record
	}{{s, mine}, {other, theirs}} {
		if n, _, err := batch.to.AppendRecords(ctx, batch.list); err != nil || n != len(batch.list) {
			t.Fatalf("stored %d, %v", n, err)
		}
	}

	// Charges of three kinds: about payments with lines, about fees alone, and new ones.
	openKinds := []string{PaymentPending, PaymentOverdue, PaymentReceivable, PaymentFailed}
	all, asOf := groupPayments(mine), day0.AddDate(0, 3, 0)
	for _, src := range []*Source{asaas, pagarme} {
		var picture []*OpenPayment
		for i := range 300 {
			o := &OpenPayment{PaymentID: fmt.Sprint("pay_", i*2), Status: openKinds[rng.Intn(4)], Reference: fmt.Sprintf("PED_%d", rng.Intn(900)),
				Description: "Mensalidade", Method: methods[rng.Intn(4)], Currency: "BRL", Precision: 100, Amount: big.NewInt(int64(rng.Intn(9)+1) * 1000),
				CreatedAt: day0.AddDate(0, 0, rng.Intn(60))}
			if i%4 > 0 {
				o.DueAt = o.CreatedAt.AddDate(0, 0, 30)
			}
			picture = append(picture, o)
		}
		// The first picture must leave nothing behind.
		wantErr(t, "old picture", s.ReplaceOpenPayments(ctx, src.ID, []*OpenPayment{{PaymentID: "velho", Status: PaymentPending,
			Currency: "BRL", Precision: 100, Amount: big.NewInt(1), CreatedAt: day0}}, day0), nil)
		wantErr(t, "picture", s.ReplaceOpenPayments(ctx, src.ID, picture, asOf), nil)
		all = mergeOpen(all, src.ID, picture, asOf)
	}
	slices.SortFunc(all, paymentLess)
	filters := []PaymentFilter{
		{Search: "mensalidade"}, {Search: "ped_7", Status: PaymentOverdue}, {Search: "40,00", Status: PaymentPending}, {Search: "velho"},
		{}, {SourceID: asaas.ID}, {SourceID: foreign.ID}, {Method: MethodPix}, {Search: "ped_7"}, {Search: "pay_12"}, {Search: "100%"},
		{Search: "PEDx7"}, {Search: "R$ 40,00"}, {Search: "20.00"}, {Search: "cartão"}, {From: day0.AddDate(0, 0, 10), To: day0.AddDate(0, 0, 20)},
		{Status: PaymentPaid, Method: MethodBoleto, Search: "ped"},
	}
	for _, status := range paymentStatuses {
		filters = append(filters, PaymentFilter{Status: status})
	}
	for _, f := range filters {
		var want []string
		totals := map[string]*PaymentTotal{}
		for _, p := range all {
			if !f.matches(p) {
				continue
			}
			want = append(want, describePayment(p))
			if totals[p.Currency] == nil {
				totals[p.Currency] = newPaymentTotal(p.Currency, 100)
			}
			totals[p.Currency].add(p)
		}
		list, err := s.Payments(ctx, f)
		if err != nil {
			t.Fatalf("%+v: %v", f, err)
		}
		var got []string
		for _, p := range list {
			got = append(got, describePayment(p))
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%+v: %d payments, want %d\nfirst got  %q\nfirst want %q", f, len(got), len(want), slices.Concat(got, []string{"-"})[0], slices.Concat(want, []string{"-"})[0])
		}
		sums, err := s.SummarizePayments(ctx, f)
		if err != nil || len(sums) != len(totals) {
			t.Fatalf("%+v: %d totals, want %d, %v", f, len(sums), len(totals), err)
		}
		for _, sum := range sums {
			w := totals[sum.Currency]
			if sum.Count != w.Count || sum.Gross.Cmp(w.Gross) != 0 || sum.Fee.Cmp(w.Fee) != 0 || sum.Refunded.Cmp(w.Refunded) != 0 ||
				sum.Disputed.Cmp(w.Disputed) != 0 || sum.Other.Cmp(w.Other) != 0 || sum.Net.Cmp(w.Net) != 0 ||
				sum.Pending.Cmp(w.Pending) != 0 || sum.Overdue.Cmp(w.Overdue) != 0 || sum.Receivable.Cmp(w.Receivable) != 0 {
				t.Errorf("%+v: total %+v, want %+v", f, sum, w)
			}
		}
	}
	page, err := s.Payments(ctx, PaymentFilter{Limit: 5, Offset: 10})
	if err != nil || len(page) != 5 || describePayment(page[0]) != describePayment(all[10]) {
		t.Errorf("page = %d, %v", len(page), err)
	}
	if page[0].Provider != KindAsaas && page[0].Provider != KindPagarMe {
		t.Errorf("provider = %q", page[0].Provider)
	}

	// Lines stored before Tract knew about payments learn it when they come again.
	old := &Record{IngestID: ingA.ID, SourceID: asaas.ID, ExternalID: "old", Amount: big.NewInt(12345), Precision: 100, Currency: "BRL", OccurredAt: day0}
	again := *old
	again.PaymentID, again.Movement, again.Method, again.Amount = "pay_old", MovementPayment, MethodPix, big.NewInt(99999)
	for _, r := range []*Record{old, &again} {
		if _, _, err := s.AppendRecords(ctx, []*Record{r}); err != nil {
			t.Fatal(err)
		}
	}
	found, err := s.Payments(ctx, PaymentFilter{Search: "pay_old"})
	if err != nil || len(found) != 1 || found[0].Gross.Int64() != 12345 {
		t.Errorf("an old line = %+v, %v; it must appear, with the amount it was stored with", found, err)
	}
}

// testPaymentsFollowTheBook runs the matcher, twice, and reads what it said.
func testPaymentsFollowTheBook(t *testing.T, stores Stores, suffix string) {
	ctx := t.Context()
	s := stores.For("acct_a" + suffix)
	src, ing := seedPaymentSource(t, s, "livro"+suffix, KindAsaas)
	line := func(external, payment, kind, amount string) *Record {
		return &Record{ID: newID("rec_"), IngestID: ing.ID, SourceID: src.ID, ExternalID: external, Reference: payment, PaymentID: payment,
			Movement: kind, Amount: mustMoney(amount), Precision: 100, Currency: "BRL", OccurredAt: day0}
	}
	if _, _, err := s.AppendRecords(ctx, []*Record{
		line("a", "livro_1", MovementPayment, "100.00"), line("b", "livro_1", MovementFee, "-1.00"), line("c", "livro_2", MovementPayment, "70.00"),
		line("d", "livro_3", MovementFee, "-9.00"),
	}); err != nil {
		t.Fatal(err)
	}
	states := func() string {
		t.Helper()
		list, err := s.Payments(ctx, PaymentFilter{SourceID: src.ID})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range list {
			out = append(out, p.PaymentID+"="+p.Book())
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	if got := states(); got != "livro_1=unchecked livro_2=unchecked livro_3=unchecked" {
		t.Errorf("before a run: %s", got)
	}
	now := day0
	svc := &Service{Store: s, Now: func() time.Time { now = now.Add(time.Minute); return now }}
	first := casePool{{ID: "tx_1", Reference: "livro_1", Amount: mustMoney("100.00"), Currency: "BRL", OccurredAt: day0}}
	if _, err := svc.MatchRun(ctx, src, ing.ID, RunConfig{}, first); err != nil {
		t.Fatal(err)
	}
	// The fee is not in the book, and that alone does not mark the payment.
	if got := states(); got != "livro_1=recorded livro_2=missing livro_3=missing" {
		t.Errorf("after a run: %s", got)
	}
	second := append(first, &Candidate{ID: "tx_2", Reference: "livro_2", Amount: mustMoney("70.00"), Currency: "BRL", OccurredAt: day0})
	if _, err := svc.MatchRun(ctx, src, ing.ID, RunConfig{}, second); err != nil {
		t.Fatal(err)
	}
	if got := states(); got != "livro_1=recorded livro_2=recorded livro_3=missing" {
		t.Errorf("after the book was corrected: %s", got)
	}
}

func TestMemoryPayments(t *testing.T) {
	testPaymentStore(t, NewMemoryStores(), "")
	testPaymentsFollowTheBook(t, NewMemoryStores(), "")
}

// TestPostgresPayments needs a migrated database, like TestPostgresStoresIsolation.
func TestPostgresPayments(t *testing.T) {
	dsn := os.Getenv("TRACT_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TRACT_TEST_POSTGRES_DSN is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	suffix := newID("_")
	t.Cleanup(func() {
		defer func() { _ = db.Close() }()
		if _, err := db.Exec(`DELETE FROM tract.reconciliation_sources WHERE owner_id IN ($1, $2)`, "acct_a"+suffix, "acct_b"+suffix); err != nil {
			t.Errorf("clean: %v", err)
		}
	})
	testPaymentStore(t, NewPostgresStores(db), suffix)
	testPaymentsFollowTheBook(t, NewPostgresStores(db), suffix)
}
