package billing

import (
	"errors"
	"testing"
)

func TestPlanPriceWithExtras(t *testing.T) {
	starter, pro := MustPlan(PlanStarter), MustPlan(PlanPro)
	for _, c := range []struct {
		plan     Plan
		interval string
		extras   Extras
		want     int64
	}{
		{starter, IntervalMonthly, Extras{}, 49700},
		{starter, IntervalMonthly, Extras{Users: 2, Connections: 1}, 49700 + 2*2900 + 4900},
		{starter, IntervalYearly, Extras{Users: 2, Connections: 1}, 10 * (49700 + 2*2900 + 4900)},
		{pro, IntervalYearly, Extras{Users: 1}, 10 * (149700 + 2900)},
	} {
		if got := c.plan.PriceCents(c.interval, c.extras); got != c.want {
			t.Errorf("%s %s %+v costs %d, want %d", c.plan.ID, c.interval, c.extras, got, c.want)
		}
	}
	for _, refused := range []error{
		(Extras{Users: -1}).check(starter), (Extras{Users: maxExtras + 1}).check(starter),
		(Extras{Connections: 1}).check(pro), // It has no limit to add to.
		(Extras{Users: 1}).check(MustPlan(PlanFree)),
	} {
		if !errors.Is(refused, ErrInvalidRequest) {
			t.Errorf("accepted: %v", refused)
		}
	}
}

// TestPixExtras: what is bought on top of a plan is charged with it, counts from the moment
// it is paid, and ends with it.
func TestPixExtras(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		extras := Extras{Users: 3, Connections: 2}
		if _, err := w.CreateCheckout(t.Context(), "acct_a", PlanStarter, IntervalMonthly, "", extras, payer); err != nil {
			t.Fatal(err)
		}
		users := func() int {
			t.Helper()
			ent, err := w.Entitlement(t.Context(), "acct_a")
			if err != nil {
				t.Fatal(err)
			}
			return ent.Limits.Users
		}
		if got := users(); got != 2 {
			t.Fatalf("%d users before paying, want the 2 of the free plan", got)
		}
		rec, charges, err := w.Invoices(t.Context(), "acct_a")
		if err != nil || rec.AmountCents != 49700+3*2900+2*4900 || rec.Extras != extras {
			t.Fatalf("recurrence %+v, %v", rec, err)
		}
		if _, err := w.Settle(t.Context(), charges[0].ID, ChargePaid, "operator"); err != nil {
			t.Fatal(err)
		}
		if got := users(); got != 8 {
			t.Fatalf("%d users after paying, want 5 and 3 more", got)
		}
		// Another number of people is another charge, and the paid one stays until then.
		if _, err := w.CreateCheckout(t.Context(), "acct_a", PlanStarter, IntervalMonthly, "", Extras{Users: 1}, payer); err != nil {
			t.Fatal(err)
		}
		if rec, _, err = w.Invoices(t.Context(), "acct_a"); err != nil || rec.AmountCents != 49700+2900 {
			t.Fatalf("recurrence %+v, %v", rec, err)
		}
		if got := users(); got != 8 {
			t.Fatalf("%d users before the change is paid, want 8", got)
		}
		w.at("2027-04-30")
		if got := users(); got != 2 {
			t.Fatalf("%d users long after the plan ended, want 2", got)
		}
	})
}

func TestTaxIDs(t *testing.T) {
	for id, want := range map[string]bool{
		"52998224725": true, "52998224724": false, "11111111111": false,
		"11222333000181": true, "11222333000180": false, "00000000000000": false,
		"12ABC34501DE35": true, "12ABC34501DE36": false, // The example Brazil's revenue service gives.
		"": false, "123": false,
	} {
		if got := id != "" && (validCPF(id) || validCNPJ(id)); got != want {
			t.Errorf("%q valid: %v, want %v", id, got, want)
		}
	}
}

func TestProfile(t *testing.T) {
	eachBillingWorld(t, func(w *billingWorld) {
		blank, err := w.Profile(t.Context(), "acct_a")
		if err != nil || blank.Complete() {
			t.Fatalf("%+v, %v", blank, err)
		}
		good := Profile{Company: " Loja Azul ", Country: "br", TaxID: "11.222.333/0001-81", Phone: "(81) 99999-0000", Segment: "shop", Customers: "101-1000"}
		if _, err := w.SaveProfile(t.Context(), "acct_a", good); err != nil {
			t.Fatal(err)
		}
		got, err := w.Profile(t.Context(), "acct_a")
		if err != nil || !got.Complete() || got.Company != "Loja Azul" || got.Country != "BR" || got.TaxID != "11222333000181" || got.Phone != "+5581999990000" {
			t.Fatalf("%+v, %v", got, err)
		}
		abroad := Profile{Company: "Blue", Country: "PT", TaxID: "PT 501 964 843", Phone: "+351 912 345 678"}
		if got, err = w.SaveProfile(t.Context(), "acct_b", abroad); err != nil || got.TaxID != "PT501964843" || got.Phone != "+351912345678" {
			t.Fatalf("%+v, %v", got, err)
		}
		for name, spoil := range map[string]func(p *Profile){
			"company": func(p *Profile) { p.Company = " " }, "country": func(p *Profile) { p.Country = "Brasil" },
			"tax id": func(p *Profile) { p.TaxID = "11222333000180" }, "phone": func(p *Profile) { p.Phone = "99999" },
			"segment": func(p *Profile) { p.Segment = "banco" }, "customers": func(p *Profile) { p.Customers = "muitos" },
		} {
			bad := good
			spoil(&bad)
			if _, err := w.SaveProfile(t.Context(), "acct_a", bad); !errors.Is(err, ErrInvalidRequest) {
				t.Errorf("a bad %s was accepted: %v", name, err)
			}
		}
		w.buy("acct_a", PlanStarter)
		receipts, err := w.Receipts(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range receipts {
			if r.Recurrence.OwnerID == "acct_a" && (r.Customer == nil || r.Customer.TaxID != "11222333000181") {
				t.Fatalf("the operator does not see who pays: %+v", r.Customer)
			}
		}
	})
}
