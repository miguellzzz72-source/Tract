package billing

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type billingWorld struct {
	*Service
	now  time.Time
	sent []string
	t    *testing.T
}

func newBillingWorld(t *testing.T, store Store) *billingWorld {
	t.Helper()
	w := &billingWorld{t: t}
	w.at("2027-01-31")
	w.Service = NewService(store, Config{Now: func() time.Time { return w.now },
		Pix: &PixReceiver{Key: "chave@exemplo.com", Name: "João da Silva", City: "São Paulo"},
		Remind: func(_ context.Context, rec *Recurrence, c Charge) error {
			w.sent = append(w.sent, rec.OwnerID+" "+c.Due.Format(time.DateOnly))
			return nil
		}})
	return w
}

func eachBillingWorld(t *testing.T, test func(w *billingWorld)) {
	t.Run("memory", func(t *testing.T) { test(newBillingWorld(t, NewMemoryStore())) })
	t.Run("postgres", func(t *testing.T) { test(newBillingWorld(t, testPostgresStore(t))) })
}

var payer = Payer{Name: "Loja Exemplo", Email: "Financeiro@loja.com"}

func (w *billingWorld) at(day string) {
	w.t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, day, saoPaulo)
	if err != nil {
		w.t.Fatal(err)
	}
	w.now = d.Add(12 * time.Hour)
}

func (w *billingWorld) buy(owner, plan string) {
	w.t.Helper()
	if _, err := w.CreateCheckout(w.t.Context(), owner, plan, IntervalMonthly, "", Extras{}, payer); err != nil {
		w.t.Fatal(err)
	}
}

// newest is the last charge of the account, which has to be due on a day.
func (w *billingWorld) newest(owner, due string) Charge {
	w.t.Helper()
	_, charges, err := w.Invoices(w.t.Context(), owner)
	if err != nil || len(charges) == 0 {
		w.t.Fatalf("%d charges, %v", len(charges), err)
	}
	if got := charges[0].Due.Format(time.DateOnly); got != due {
		w.t.Fatalf("the newest charge is due on %s, want %s", got, due)
	}
	return charges[0]
}

func (w *billingWorld) settle(c Charge, status ChargeStatus) {
	w.t.Helper()
	if got, err := w.Settle(w.t.Context(), c.ID, status, "usr_x"); err != nil || got.Status != status {
		w.t.Fatalf("%+v %v", got, err)
	}
}

func (w *billingWorld) expect(owner, plan, status, until string) {
	w.t.Helper()
	ent, err := w.Entitlement(w.t.Context(), owner)
	if err != nil {
		w.t.Fatal(err)
	}
	end := ""
	if ent.CurrentPeriodEnd != nil {
		end = ent.CurrentPeriodEnd.Add(-time.Second).In(saoPaulo).Format(time.DateOnly)
	}
	if ent.PlanID != plan || ent.Status != status || (until != "" && end != until) {
		w.t.Fatalf("got %s %s until %s, want %s %s until %s", ent.PlanID, ent.Status, end, plan, status, until)
	}
}

func (w *billingWorld) check(day string, want int) {
	w.t.Helper()
	w.at(day)
	if ended, err := w.CheckRenewals(w.t.Context()); err != nil || ended != want {
		w.t.Fatalf("%s: ended %d, %v; want %d", day, ended, err, want)
	}
}

func TestPixRenewsMonthAfterMonth(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.buy("acct_a", PlanStarter)
		first := w.newest("acct_a", "2027-01-31")

		// Saying so is not paying.
		if _, err := w.ClaimPaid(t.Context(), "acct_a", first.ID); err != nil {
			t.Fatal(err)
		}
		w.expect("acct_a", PlanFree, EffectiveFree, "")
		w.settle(first, ChargePaid)
		w.settle(first, ChargePaid)
		w.expect("acct_a", PlanStarter, EffectiveActive, "2027-02-28")

		// The next one comes 10 days before, and only once.
		w.at("2027-02-17")
		w.newest("acct_a", "2027-01-31")
		w.at("2027-02-20")
		w.newest("acct_a", "2027-02-28")
		next := w.newest("acct_a", "2027-02-28")
		w.at("2027-03-02")
		w.expect("acct_a", PlanStarter, EffectiveGrace, "2027-02-28")
		w.settle(next, ChargePaid)
		// After February the 31st comes back.
		w.expect("acct_a", PlanStarter, EffectiveActive, "2027-03-31")

		// The money went back, and with it what it had paid for. The charges stop.
		w.settle(next, ChargeReturned)
		w.at("2027-03-10")
		w.expect("acct_a", PlanFree, EffectiveExpired, "")
		if rec, _, err := w.Invoices(t.Context(), "acct_a"); err != nil || rec != nil {
			t.Fatalf("%+v %v", rec, err)
		}
	})
}

func TestPixNeverChargesTwice(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.buy("acct_a", PlanStarter)
		w.buy("acct_a", PlanStarter)
		first := w.newest("acct_a", "2027-01-31")
		if all, err := w.Receipts(t.Context()); err != nil || countOf(all, "acct_a") != 1 {
			t.Fatalf("%+v %v", all, err)
		}
		// While a payment is being confirmed the plan does not change under it.
		if _, err := w.ClaimPaid(t.Context(), "acct_a", first.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := w.CreateCheckout(t.Context(), "acct_a", PlanPro, "", "", Extras{}, payer); !errors.Is(err, ErrClaimWaiting) {
			t.Fatalf("err = %v", err)
		}
		w.settle(first, ChargePaid)

		// The new plan starts when what was paid ends.
		w.at("2027-02-10")
		w.buy("acct_a", PlanPro)
		w.expect("acct_a", PlanStarter, EffectiveActive, "2027-02-28")
		w.settle(w.newest("acct_a", "2027-02-28"), ChargePaid)
		w.expect("acct_a", PlanPro, EffectiveActive, "2027-03-28")
		// Confirming the old one again does not bring it back.
		w.settle(first, ChargePaid)
		w.expect("acct_a", PlanPro, EffectiveActive, "2027-03-28")
	})
}

func countOf(all []Receipt, owner string) (n int) {
	for _, r := range all {
		if r.Recurrence.OwnerID == owner {
			n++
		}
	}
	return n
}

func TestPixOpenRecurrenceIsOne(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		results := make(chan error, 8)
		for range cap(results) {
			go func() {
				_, err := w.CreateCheckout(context.Background(), "acct_a", PlanStarter, "", "", Extras{}, payer)
				results <- err
			}()
		}
		for range cap(results) {
			if err := <-results; err != nil {
				t.Error(err)
			}
		}
		if all, err := w.Receipts(t.Context()); err != nil || countOf(all, "acct_a") != 1 {
			t.Fatalf("%d charges, %v", countOf(all, "acct_a"), err)
		}
	})
}

func TestPixKeepsTheTrial(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		if _, _, err := w.StartTrial(t.Context(), "acct_a"); err != nil {
			t.Fatal(err)
		}
		w.at("2027-02-02")
		w.buy("acct_a", PlanStarter)
		charge := w.newest("acct_a", "2027-02-14")
		w.expect("acct_a", PlanPro, EffectiveTrialing, "")
		w.settle(charge, ChargePaid)
		w.expect("acct_a", PlanStarter, EffectiveActive, "2027-03-14")
	})
}

func TestPixCancel(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		if _, err := w.CancelRenewal(t.Context(), "acct_a"); !errors.Is(err, ErrNoRecurrence) {
			t.Fatalf("err = %v", err)
		}
		w.buy("acct_a", PlanStarter)
		w.settle(w.newest("acct_a", "2027-01-31"), ChargePaid)
		w.at("2027-02-25")
		w.newest("acct_a", "2027-02-28")
		sub, err := w.CancelRenewal(t.Context(), "acct_a")
		if err != nil || sub == nil || !sub.CancelAtPeriodEnd {
			t.Fatalf("%+v %v", sub, err)
		}
		if all, _ := w.Receipts(t.Context()); countOf(all, "acct_a") != 1 {
			t.Fatal("a charge nobody will pay stayed")
		}
		w.at("2027-02-28")
		w.expect("acct_a", PlanStarter, EffectiveActive, "2027-02-28")
		w.at("2027-03-01")
		w.expect("acct_a", PlanFree, EffectiveExpired, "")

		// Paid, said so, and cancelled before anybody confirmed: the month is still theirs.
		w.buy("acct_a", PlanPro)
		claimed := w.newest("acct_a", "2027-03-01")
		if _, err := w.ClaimPaid(t.Context(), "acct_a", claimed.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := w.CancelRenewal(t.Context(), "acct_a"); err != nil {
			t.Fatal(err)
		}
		w.settle(claimed, ChargePaid)
		w.expect("acct_a", PlanPro, EffectiveActive, "2027-04-01")
	})
}

func TestPixDailyCheck(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.buy("acct_never", PlanStarter)
		w.buy("acct_a", PlanStarter)
		w.buy("acct_paid", PlanStarter)
		waiting := w.newest("acct_a", "2027-01-31")
		if _, err := w.ClaimPaid(t.Context(), "acct_a", waiting.ID); err != nil {
			t.Fatal(err)
		}
		w.settle(w.newest("acct_paid", "2027-01-31"), ChargePaid)
		w.check("2027-02-03", 0)
		w.check("2027-02-04", 1)

		// The operator took nine days to look, and the customer does not lose them.
		w.at("2027-02-09")
		w.settle(waiting, ChargePaid)
		w.expect("acct_a", PlanStarter, EffectiveActive, "2027-03-09")

		w.sent = nil
		w.check("2027-02-20", 0) // issued, and still too early to write
		w.check("2027-02-21", 0)
		w.check("2027-02-22", 0)
		if got := strings.Join(w.sent, ", "); got != "acct_paid 2027-02-28" {
			t.Fatalf("sent %q", got)
		}
		w.check("2027-03-10", 0)
		w.check("2027-03-11", 1)
		w.check("2027-03-12", 0)
		w.expect("acct_paid", PlanFree, EffectiveExpired, "")
	})
}

func TestPixClaims(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.buy("acct_a", PlanStarter)
		w.buy("acct_b", PlanStarter)
		mine, theirs := w.newest("acct_a", "2027-01-31"), w.newest("acct_b", "2027-01-31")
		for _, id := range []string{theirs.ID, "TRACTX", ""} {
			if _, err := w.ClaimPaid(t.Context(), "acct_a", id); !errors.Is(err, ErrNoCharge) {
				t.Fatalf("%q: %v", id, err)
			}
		}
		if _, err := w.ClaimPaid(t.Context(), "acct_a", mine.ID); err != nil {
			t.Fatal(err)
		}
		all, err := w.Receipts(t.Context())
		if err != nil || len(all) == 0 || all[0].ID != mine.ID || all[0].Recurrence.Payer.Email != "financeiro@loja.com" {
			t.Fatalf("%+v %v", all, err)
		}
		// The money is not there.
		w.settle(mine, ChargeOpen)
		if got := w.newest("acct_a", "2027-01-31"); got.ClaimedAt != nil {
			t.Fatal("the claim stayed")
		}
		if _, err := w.Settle(t.Context(), mine.ID, "free", "x"); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("err = %v", err)
		}
		if _, err := w.Settle(t.Context(), "TRACTX", ChargePaid, "x"); !errors.Is(err, ErrNoCharge) {
			t.Fatalf("err = %v", err)
		}
		for _, who := range []Payer{{}, {Name: "x"}, {Name: "x", Email: "y"}, {Name: strings.Repeat("x", 121), Email: "a@b.co"}} {
			if _, err := w.CreateCheckout(t.Context(), "acct_never", PlanPro, "", "", Extras{}, who); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("%+v: %v", who, err)
			}
		}
	})
}

func TestDueDates(t *testing.T) {
	for _, c := range []struct{ first, interval, after, want string }{
		{"2027-01-31", IntervalMonthly, "2027-01-31", "2027-02-28"},
		{"2027-01-31", IntervalMonthly, "2027-02-28", "2027-03-31"},
		{"2027-12-15", IntervalMonthly, "2027-12-15", "2028-01-15"},
		{"2028-02-29", IntervalYearly, "2028-02-29", "2029-02-28"},
		{"2028-02-29", IntervalYearly, "2031-02-28", "2032-02-29"},
	} {
		first, _ := time.Parse(time.DateOnly, c.first)
		after, _ := time.Parse(time.DateOnly, c.after)
		if got := (&Recurrence{FirstDue: first, Interval: c.interval}).dueAfter(after).Format(time.DateOnly); got != c.want {
			t.Errorf("%+v = %s", c, got)
		}
	}
	if got := dayOf(time.Date(2027, 2, 1, 2, 0, 0, 0, time.UTC)).Format(time.DateOnly); got != "2027-01-31" {
		t.Errorf("two in the morning in London is still yesterday in São Paulo, not %s", got)
	}
}

func TestBRCode(t *testing.T) {
	// The example in the Central Bank's manual.
	const manual = "00020126580014br.gov.bcb.pix0136123e4567-e12b-12d1-a456-4266554400005204000053039865802BR5913Fulano de Tal6008BRASILIA62070503***6304"
	if got := crc16(manual); got != 0x1D3D {
		t.Fatalf("crc = %04X, want 1D3D", got)
	}
	pix := PixReceiver{Key: "chave@exemplo.com", Name: "  João  Conceição da Silva Sauro ", City: "São José dos Campos"}
	got := pix.BRCode("TRACTABCDEFGHIJ", 149700)
	want := "00020126390014br.gov.bcb.pix0117chave@exemplo.com52040000530398654071497.005802BR" +
		"5925Joao Conceicao da Silva S6015Sao Jose dos Ca62190515TRACTABCDEFGHIJ6304"
	if !strings.HasPrefix(got, want) || len(got) != len(want)+4 {
		t.Fatalf("code = %s", got)
	}
	if err := pix.Check(); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]PixReceiver{
		"no key": {Name: "a", City: "b"}, "no name": {Key: "k", City: "b"}, "no city": {Key: "k", Name: "a", City: "日本"},
		"spaces": {Key: "11 99999", Name: "a", City: "b"}, "endless": {Key: strings.Repeat("k", 78), Name: "a", City: "b"},
	} {
		if p.Check() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if id := newCharge(&Recurrence{}, time.Now()).ID; len(id) != 25 {
		t.Errorf("%s does not fit in a Pix code", id)
	}
}
