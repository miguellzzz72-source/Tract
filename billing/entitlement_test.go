package billing

import (
	"testing"
	"time"
)

func tp(t time.Time) *time.Time { return &t }

func TestResolveEntitlementFree(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	ent := resolveEntitlement("acct", nil, Usage{Lines: 100}, now, 14)
	if ent.PlanID != PlanFree || ent.Status != EffectiveFree {
		t.Fatalf("no subscription = %s/%s, want free/free", ent.PlanID, ent.Status)
	}
	if !ent.CanStartTrial || ent.Blocked || ent.RemainingLines != 200 {
		t.Fatalf("free entitlement = %+v", ent)
	}

	// At the cap the account is blocked; one line below it is not.
	atCap := resolveEntitlement("acct", nil, Usage{Lines: 300}, now, 14)
	if !atCap.Blocked || atCap.BlockReason != BlockReasonQuotaExceeded || atCap.RemainingLines != 0 {
		t.Fatalf("at cap = %+v, want blocked", atCap)
	}
	over := resolveEntitlement("acct", nil, Usage{Lines: 301}, now, 14)
	if !over.Blocked || over.OverageLines != 0 || over.EstimatedOverageCents != 0 {
		t.Fatalf("free plan must never bill overage: %+v", over)
	}
}

func TestResolveEntitlementTrial(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	sub := &Subscription{
		OwnerID:     "acct",
		PlanID:      PlanPro,
		Status:      StatusTrialing,
		TrialEndsAt: tp(now.Add(24 * time.Hour)),
	}

	ent := resolveEntitlement("acct", sub, Usage{Lines: 1000}, now, 14)
	if ent.PlanID != PlanPro || ent.Status != EffectiveTrialing || ent.CanStartTrial {
		t.Fatalf("active trial = %+v", ent)
	}
	if ent.IncludedLines != 50000 || ent.Blocked {
		t.Fatalf("trial limits = %+v", ent)
	}
	// Trial is a hard cap: no overage is billed, it blocks at the cap.
	atCap := resolveEntitlement("acct", sub, Usage{Lines: 50000}, now, 14)
	if !atCap.Blocked || atCap.OverageAllowed {
		t.Fatalf("trial at cap = %+v, want blocked without overage", atCap)
	}

	// Once the clock passes trial_ends_at the account falls back to free and
	// cannot start another trial.
	after := now.Add(25 * time.Hour)
	expired := resolveEntitlement("acct", sub, Usage{Lines: 100}, after, 14)
	if expired.PlanID != PlanFree || expired.Status != EffectiveExpired || expired.CanStartTrial {
		t.Fatalf("expired trial = %+v", expired)
	}
}

func TestResolveEntitlementActiveAndGrace(t *testing.T) {
	periodEnd := time.Date(2027, 1, 27, 12, 0, 0, 0, time.UTC)
	sub := &Subscription{
		OwnerID:          "acct",
		PlanID:           PlanStarter,
		Status:           StatusActive,
		CurrentPeriodEnd: tp(periodEnd),
	}

	now := periodEnd.Add(-24 * time.Hour)
	ent := resolveEntitlement("acct", sub, Usage{Lines: 6000, OverLines: 1000, OverCents: 5000}, now, 14)
	if ent.Status != EffectiveActive || ent.PlanID != PlanStarter {
		t.Fatalf("active = %+v", ent)
	}
	if !ent.OverageAllowed || ent.OverageLines != 1000 || ent.EstimatedOverageCents != 5000 {
		t.Fatalf("overage = %+v, want 1000 lines = 5000 cents", ent)
	}
	if ent.Blocked || ent.RemainingLines != -1 {
		t.Fatalf("paid plan must not be blocked: %+v", ent)
	}

	// Inside the grace window the plan still works, flagged as grace.
	graceNow := periodEnd.Add(12 * time.Hour)
	grace := resolveEntitlement("acct", sub, Usage{Lines: 6000}, graceNow, 14)
	if grace.Status != EffectiveGrace || grace.PlanID != PlanStarter || grace.Blocked {
		t.Fatalf("grace = %+v", grace)
	}

	// Past due inside the period is also grace, with the same limits.
	pastDue := *sub
	pastDue.Status = StatusPastDue
	pd := resolveEntitlement("acct", &pastDue, Usage{Lines: 100}, now, 14)
	if pd.Status != EffectiveGrace || pd.PlanID != PlanStarter {
		t.Fatalf("past_due = %+v", pd)
	}

	// After period end + grace the subscription no longer grants its plan.
	expiredNow := periodEnd.Add(GraceWindow + time.Minute)
	expired := resolveEntitlement("acct", sub, Usage{Lines: 100}, expiredNow, 14)
	if expired.Status != EffectiveExpired || expired.PlanID != PlanFree || expired.CanStartTrial {
		t.Fatalf("expired = %+v", expired)
	}
}

func TestResolveEntitlementCanceledAndUnlimited(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	canceled := &Subscription{OwnerID: "acct", PlanID: PlanPro, Status: StatusCanceled}
	ent := resolveEntitlement("acct", canceled, Usage{Lines: 10}, now, 14)
	if ent.PlanID != PlanFree || ent.Status != EffectiveExpired || ent.CanStartTrial {
		t.Fatalf("canceled = %+v", ent)
	}

	entSub := &Subscription{OwnerID: "acct", PlanID: PlanEnterprise, Status: StatusActive}
	unl := resolveEntitlement("acct", entSub, Usage{Lines: 9_000_000}, now, 14)
	if unl.PlanID != PlanEnterprise || unl.IncludedLines != -1 || unl.RemainingLines != -1 {
		t.Fatalf("enterprise = %+v, want unlimited", unl)
	}
	if unl.Blocked || unl.EstimatedOverageCents != 0 {
		t.Fatalf("enterprise must never block or bill overage: %+v", unl)
	}
}

func TestCatalogInvariants(t *testing.T) {
	plans := Catalog()
	if len(plans) != 4 {
		t.Fatalf("catalog has %d plans, want 4", len(plans))
	}
	for _, p := range plans {
		if _, ok := PlanByID(p.ID); !ok {
			t.Errorf("plan %s missing from lookup", p.ID)
		}
		if p.Currency != CurrencyBRL {
			t.Errorf("plan %s currency = %q", p.ID, p.Currency)
		}
		if !p.Unlimited && p.IncludedLines <= 0 {
			t.Errorf("plan %s has no included lines", p.ID)
		}
		if p.SelfServe && p.MonthlyPriceCents > 0 && p.YearlyPriceCents >= p.MonthlyPriceCents*12 {
			t.Errorf("plan %s yearly price gives no discount", p.ID)
		}
	}
	// Mutating the returned catalog must not leak into the package.
	plans[1].Features[0] = "mutated"
	if again, _ := PlanByID(PlanStarter); again.Features[0] == "mutated" {
		t.Fatal("Catalog returned a shared slice")
	}
	if got := MustPlan(PlanStarter).YearlyMonthlyCents(); got != 49700*10/12 {
		t.Fatalf("yearly monthly equivalent = %d", got)
	}
	if _, err := NormalizeInterval("weekly"); err == nil {
		t.Fatal("weekly interval must be rejected")
	}
	if iv, err := NormalizeInterval(""); err != nil || iv != IntervalMonthly {
		t.Fatalf("empty interval = %q, %v", iv, err)
	}
}
