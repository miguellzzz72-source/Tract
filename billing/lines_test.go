package billing

import (
	"slices"
	"sync"
	"testing"
	"time"
)

func (w *billingWorld) use(owner string, lines int64) {
	w.t.Helper()
	if _, err := w.RecordUsage(w.t.Context(), owner, lines); err != nil {
		w.t.Fatal(err)
	}
}

// owes checks what the account sees of its charges for lines, the newest first.
func (w *billingWorld) owes(owner string, cents ...int64) []Charge {
	w.t.Helper()
	charges, err := w.LineCharges(w.t.Context(), owner)
	if err != nil {
		w.t.Fatal(err)
	}
	got := make([]int64, len(charges))
	for i, c := range charges {
		got[i] = c.AmountCents
	}
	if !slices.Equal(got, cents) {
		w.t.Fatalf("%s: charges for lines %v, want %v", w.now.Format(time.DateOnly), got, cents)
	}
	return charges
}

func (w *billingWorld) start(owner, plan, interval string) {
	w.t.Helper()
	if _, err := w.CreateCheckout(w.t.Context(), owner, plan, interval, "", Extras{}, payer); err != nil {
		w.t.Fatal(err)
	}
	_, charges, err := w.Invoices(w.t.Context(), owner)
	if err != nil {
		w.t.Fatal(err)
	}
	w.settle(charges[0], ChargePaid)
}

func TestLinesOverThePlanAreChargedTheMonthAfter(t *testing.T) {
	for _, interval := range []string{IntervalMonthly, IntervalYearly} {
		t.Run(interval, func(t *testing.T) {
			eachBillingWorld(t, func(w *billingWorld) {
				w.at("2027-02-01")
				w.start("acct_a", PlanStarter, interval)
				w.use("acct_a", 4_900)
				w.use("acct_a", 300)
				w.use("acct_a", 800)
				ent, err := w.Entitlement(t.Context(), "acct_a")
				if err != nil || ent.OverageLines != 1_000 || ent.EstimatedOverageCents != 5_000 || ent.Blocked || ent.OveragePerLineCents != 5 {
					t.Fatalf("%+v %v", ent, err)
				}
				w.at("2027-02-28")
				w.owes("acct_a") // The month is not over.

				w.at("2027-03-01")
				c := w.owes("acct_a", 5_000)[0]
				if c.Lines != 1_000 || c.Kind != KindLines || c.Due.Format(time.DateOnly) != "2027-03-11" || w.PixCode(c) == "" {
					t.Fatalf("%+v", c)
				}
				w.check("2027-03-02", 0)
				w.owes("acct_a", 5_000) // Once, whoever asks.
				if ent, _ := w.Entitlement(t.Context(), "acct_a"); ent.UsedLines != 0 || ent.OverageLines != 0 {
					t.Fatalf("the new month starts clean: %+v", ent)
				}
				if _, err := w.ClaimPaid(t.Context(), "acct_b", c.ID); err == nil {
					t.Fatal("somebody else's charge")
				}
				before, _ := w.Subscription(t.Context(), "acct_a")
				w.settle(c, ChargePaid)
				w.settle(c, ChargeReturned)
				after, _ := w.Subscription(t.Context(), "acct_a")
				if !before.CurrentPeriodEnd.Equal(*after.CurrentPeriodEnd) || after.Status != StatusActive || after.CancelAtPeriodEnd {
					t.Fatalf("a charge for lines changed the plan: %+v, then %+v", before, after)
				}
			})
		})
	}
}

func TestWhatCameBeforeThePlanIsNotCharged(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.at("2027-02-01")
		if _, _, err := w.StartTrial(t.Context(), "acct_a"); err != nil {
			t.Fatal(err)
		}
		w.use("acct_a", 30_000)
		w.at("2027-02-10")
		w.start("acct_a", PlanStarter, IntervalMonthly)
		w.use("acct_a", 5_000)
		ent, err := w.Entitlement(t.Context(), "acct_a")
		if err != nil || ent.UsedLines != 5_000 || ent.OverageLines != 0 {
			t.Fatalf("the trial is being charged: %+v %v", ent, err)
		}
		w.use("acct_a", 1_000)
		w.at("2027-03-01")
		w.owes("acct_a", 5_000)
	})
}

func TestTrialAndFreeNeverOwe(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.at("2027-02-01")
		if _, _, err := w.StartTrial(t.Context(), "acct_trial"); err != nil {
			t.Fatal(err)
		}
		w.use("acct_trial", 90_000)
		w.use("acct_free", 90_000)
		w.at("2027-04-01")
		w.owes("acct_trial")
		w.owes("acct_free")
	})
}

func TestSmallAmountsWaitAndAreAddedUp(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.at("2027-02-01")
		w.start("acct_a", PlanStarter, IntervalYearly)
		w.use("acct_a", 5_100) // R$ 5,00
		w.at("2027-03-01")
		w.owes("acct_a")
		w.use("acct_a", 5_150) // R$ 7,50
		w.at("2027-04-01")
		if c := w.owes("acct_a", 1_250)[0]; c.Lines != 250 {
			t.Fatalf("%+v", c)
		}
	})
}

// Cancelling does not erase what was used, and not paying stops the lines over the plan and
// nothing else.
func TestUnpaidLinesStopThePlanAtItsLimit(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.at("2027-02-01")
		w.start("acct_a", PlanStarter, IntervalYearly)
		w.use("acct_a", 6_000)
		if _, err := w.CancelRenewal(t.Context(), "acct_a"); err != nil {
			t.Fatal(err)
		}
		w.check("2027-03-01", 0)
		if !slices.Equal(w.sent, []string{"acct_a 2027-03-11"}) {
			t.Fatalf("sent %v", w.sent)
		}
		c := w.owes("acct_a", 5_000)[0]

		blocked := func(want string) {
			t.Helper()
			if ent, err := w.Entitlement(t.Context(), "acct_a"); err != nil || ent.BlockReason != want || ent.Blocked != (want != "") {
				t.Fatalf("%s: %+v %v, want %q", w.now.Format(time.DateOnly), ent, err, want)
			}
		}
		w.at("2027-03-21")
		w.use("acct_a", 5_000)
		blocked("")
		w.at("2027-03-22")
		blocked(BlockReasonLinesUnpaid)
		w.use("acct_a", 400) // A file that was already on its way is not charged either.
		if _, err := w.ClaimPaid(t.Context(), "acct_a", c.ID); err != nil {
			t.Fatal(err)
		}
		blocked("") // The operator takes as long as they need.
		w.settle(c, ChargeOpen)
		blocked(BlockReasonLinesUnpaid)
		w.settle(c, ChargePaid)
		blocked("")
		w.at("2027-04-01")
		w.owes("acct_a", 5_000)
		if w.check("2027-04-02", 0); len(w.sent) != 1 {
			t.Fatalf("sent %v", w.sent)
		}
	})
}

func TestTwoFilesAtOnceAreCountedAndChargedOnce(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.at("2027-02-01")
		w.start("acct_a", PlanStarter, IntervalMonthly)
		together := func(do func()) {
			var wait sync.WaitGroup
			for range 10 {
				wait.Go(do)
			}
			wait.Wait()
		}
		together(func() { _, _ = w.RecordUsage(t.Context(), "acct_a", 1_000) })
		w.at("2027-03-01")
		together(func() { _, _ = w.LineCharges(t.Context(), "acct_a") })
		w.owes("acct_a", 25_000)
	})
}

func TestStatementFindsAChargeForLines(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		w.at("2027-02-01")
		w.start("acct_a", PlanStarter, IntervalMonthly)
		w.use("acct_a", 6_240)
		w.at("2027-03-01")
		c := w.owes("acct_a", 6_200)[0]
		found, _, err := w.SuggestPayments(t.Context(), []BankLine{{Day: dayOf(w.now), AmountCents: 6_200, Text: "Pix recebido " + c.ID}})
		if err != nil || len(found) != 1 || found[0].Confidence != Certain || found[0].Receipt.ID != c.ID {
			t.Fatalf("%+v %v", found, err)
		}
	})
}
