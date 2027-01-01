package billing

import "time"

// Subscription statuses as providers report them. The provider status is kept
// verbatim in the store; entitlement resolution decides what it grants today.
type SubscriptionStatus string

const (
	StatusTrialing SubscriptionStatus = "trialing"
	StatusActive   SubscriptionStatus = "active"
	StatusPastDue  SubscriptionStatus = "past_due"
	StatusPaused   SubscriptionStatus = "paused"
	StatusCanceled SubscriptionStatus = "canceled"
)

// GraceWindow is how long a paid plan keeps working after its period ends
// without a renewal webhook, or while a payment is past due. Providers retry
// billing for days; cutting a paying client off during a card retry is worse
// than carrying a few hours of unpaid usage.
const GraceWindow = 72 * time.Hour

// Effective entitlement statuses, which are not the same as provider statuses.
const (
	EffectiveFree     = "free"
	EffectiveTrialing = "trialing"
	EffectiveActive   = "active"
	EffectiveGrace    = "grace"
	EffectiveExpired  = "expired"
)

// BlockReasonQuotaExceeded is set on an entitlement that cannot take more
// billable work until the period rolls over or the plan changes.
const BlockReasonQuotaExceeded = "quota_exceeded"

// BlockReasonLinesUnpaid is set when a charge for lines over the plan is late, and the plan
// stops at its limit until it is paid.
const BlockReasonLinesUnpaid = "lines_unpaid"

// Subscription is one account's billing relationship.
//
// SubscriptionID is the internal identifier; ProviderRef is the provider's own
// subscription id. OwnerID is the account key (the API key owner, or the
// deployment's default owner for master-key traffic).
type Subscription struct {
	OwnerID            string             `json:"owner_id"`
	SubscriptionID     string             `json:"subscription_id"`
	PlanID             string             `json:"plan_id"`
	Interval           string             `json:"interval"`
	Status             SubscriptionStatus `json:"status"`
	Provider           string             `json:"provider,omitempty"`
	ProviderRef        string             `json:"provider_ref,omitempty"`
	TrialEndsAt        *time.Time         `json:"trial_ends_at,omitempty"`
	CurrentPeriodStart *time.Time         `json:"current_period_start,omitempty"`
	CurrentPeriodEnd   *time.Time         `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd  bool               `json:"cancel_at_period_end"`
	ManageURL          string             `json:"manage_url,omitempty"`
	// Extras was bought with the plan, and ends with it.
	Extras    Extras    `json:"extras"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Entitlement is what an account is allowed to do right now, computed from its
// subscription and the usage of the current month.
type Entitlement struct {
	OwnerID               string     `json:"owner_id"`
	PlanID                string     `json:"plan_id"`
	PlanName              string     `json:"plan_name"`
	Status                string     `json:"status"`
	Period                string     `json:"period"`
	IncludedLines         int64      `json:"included_lines"`
	UsedLines             int64      `json:"used_lines"`
	RemainingLines        int64      `json:"remaining_lines"`
	OverageAllowed        bool       `json:"overage_allowed"`
	OveragePerLineCents   int64      `json:"overage_per_line_cents"`
	OverageLines          int64      `json:"overage_lines"`
	EstimatedOverageCents int64      `json:"estimated_overage_cents"`
	Blocked               bool       `json:"blocked"`
	BlockReason           string     `json:"block_reason,omitempty"`
	CanStartTrial         bool       `json:"can_start_trial"`
	TrialDays             int        `json:"trial_days"`
	TrialEndsAt           *time.Time `json:"trial_ends_at,omitempty"`
	CurrentPeriodEnd      *time.Time `json:"current_period_end,omitempty"`
	// Limits is what the plan includes, with the extras of the account.
	Limits Limits `json:"limits"`
}

// PeriodOf is the usage period key for an instant: UTC calendar month. UTC is
// deliberate - a local month would give an owner in UTC-3 a different reset hour
// than the usage table it is compared against.
func PeriodOf(t time.Time) string {
	return t.UTC().Format("2006-01")
}

// resolveEntitlement is the pure rule table. Every edge a customer notices -
// trial expiry, renewal lag, past-due grace, cancel at period end, overage -
// is decided here and nowhere else, so it can be tested without a store.
func resolveEntitlement(ownerID string, sub *Subscription, usage Usage, now time.Time, trialDays int) Entitlement {
	now = now.UTC()
	free := MustPlan(PlanFree)
	ent := Entitlement{
		OwnerID:   ownerID,
		Period:    PeriodOf(now),
		UsedLines: usage.Lines,
		// What went over a plan is owed, whatever became of the plan since.
		OverageLines:          usage.OverLines,
		EstimatedOverageCents: usage.OverCents,
		TrialDays:             trialDays,
		CanStartTrial:         sub == nil,
	}
	if sub == nil {
		return finishEntitlement(ent, free, EffectiveFree)
	}

	switch sub.Status {
	case StatusTrialing:
		if sub.TrialEndsAt != nil && now.Before(*sub.TrialEndsAt) {
			plan, ok := PlanByID(sub.PlanID)
			if !ok {
				plan = free
			}
			ent.TrialEndsAt = sub.TrialEndsAt
			ent.CurrentPeriodEnd = sub.CurrentPeriodEnd
			return finishEntitlement(ent, plan, EffectiveTrialing)
		}
		// Trial over: back to the free plan. CanStartTrial stays false because
		// a subscription row exists, which is what "once per account" means.
		return finishEntitlement(ent, free, EffectiveExpired)

	case StatusActive, StatusPastDue, StatusPaused:
		plan, ok := PlanByID(sub.PlanID)
		if !ok {
			plan = free
		}
		ent.CurrentPeriodEnd = sub.CurrentPeriodEnd
		// A manual subscription may carry no period at all; it is active until
		// someone changes it.
		// The grace is for a renewal that is late. Who cancelled is not renewing.
		grace := GraceWindow
		if sub.CancelAtPeriodEnd {
			grace = 0
		}
		if sub.CurrentPeriodEnd == nil || !now.After(sub.CurrentPeriodEnd.Add(grace)) {
			status := EffectiveActive
			if sub.Status != StatusActive || (sub.CurrentPeriodEnd != nil && now.After(*sub.CurrentPeriodEnd)) {
				status = EffectiveGrace
			}
			if plan.ID == PlanFree {
				status = EffectiveFree
			}
			if status != EffectiveFree {
				ent.UsedLines = usage.Lines - usage.BeforePlan
			}
			ent = finishEntitlement(ent, plan, status)
			ent.Limits = plan.Limits.with(sub.Extras)
			return ent
		}
		// The renewal webhook never arrived and the grace window is over. The
		// account falls back to free rather than staying unlimited forever.
		return finishEntitlement(ent, free, EffectiveExpired)

	case StatusCanceled:
		return finishEntitlement(ent, free, EffectiveExpired)
	}

	return finishEntitlement(ent, free, EffectiveFree)
}

// finishEntitlement applies the plan's quota rules to an already-chosen plan.
func finishEntitlement(ent Entitlement, plan Plan, status string) Entitlement {
	ent.PlanID = plan.ID
	ent.PlanName = plan.Name
	ent.Status = status
	ent.Limits = plan.Limits

	if plan.Unlimited {
		ent.IncludedLines = -1
		ent.RemainingLines = -1
		return ent
	}

	ent.IncludedLines = plan.IncludedLines
	hardCap := status == EffectiveFree || status == EffectiveTrialing || status == EffectiveExpired
	if hardCap {
		remaining := plan.IncludedLines - ent.UsedLines
		if remaining < 0 {
			remaining = 0
		}
		ent.RemainingLines = remaining
		ent.OverageAllowed = false
		if ent.UsedLines >= plan.IncludedLines {
			ent.Blocked = true
			ent.BlockReason = BlockReasonQuotaExceeded
		}
		return ent
	}

	// Paid, active or in grace: overage is allowed and charged later, never blocked here.
	ent.RemainingLines = -1
	ent.OverageAllowed = plan.OveragePerLineCents > 0
	ent.OveragePerLineCents = plan.OveragePerLineCents
	return ent
}
