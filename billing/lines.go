package billing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Lines over the plan. They are counted as they arrive, at the price of that moment, and
// charged by Pix in the month after, apart from the plan: a plan paid by the year has no
// charge to add them to.

const (
	// linesDueIn is how long the customer has to pay for the lines of a month. After
	// linesLateFor more the plan stops at its limit, until they pay.
	linesDueIn   = 10 * 24 * time.Hour
	linesLateFor = 10 * 24 * time.Hour
	// leastLines is the smallest amount worth a Pix. Less than that waits for the next month.
	leastLinesCents = 1000
)

// Allowance is what the account may use without paying more, and the price of a line over it.
// Zero cents means that nothing is charged.
type Allowance struct {
	Included     int64
	PerLineCents int64
}

// over is how many of the lines that arrived now, after the first before, are over it.
func (a Allowance) over(before, now int64) int64 {
	if a.PerLineCents <= 0 {
		return 0
	}
	return max(0, before+now-a.Included) - max(0, before-a.Included)
}

// LinesStore keeps what went over the plan and its charges.
type LinesStore interface {
	// StartCounting forgets, for the plan that begins now, the lines already used this month.
	StartCounting(ctx context.Context, ownerID, period string, at time.Time) error
	// Owing lists the accounts with lines to charge of months before this one.
	Owing(ctx context.Context, before string) ([]string, error)
	// ChargeLines puts what the account owes of the months before this one in the charge, and
	// stores it with the amount and the lines filled in. It answers false, and changes
	// nothing, when that is less than least or the account never had a recurrence.
	ChargeLines(ctx context.Context, ownerID, before string, least int64, charge *Charge) (bool, error)
	// LineReceipts lists the charges for lines of an account, or of all when it is empty,
	// the newest first.
	LineReceipts(ctx context.Context, ownerID string) ([]Receipt, error)
}

// chargeLines issues the charge for what the account used over its plan until last month.
func (s *Service) chargeLines(ctx context.Context, ownerID string) error {
	if s.cfg.Pix == nil {
		return nil
	}
	now := s.now()
	charge := newCharge(&Recurrence{}, dayOf(now).Add(linesDueIn))
	charge.Kind = KindLines
	if _, err := s.store.ChargeLines(ctx, ownerID, PeriodOf(now), leastLinesCents, charge); err != nil {
		return fmt.Errorf("charge lines: %w", err)
	}
	return nil
}

// LineCharges are the charges for lines over the plan, the newest first.
func (s *Service) LineCharges(ctx context.Context, ownerID string) ([]Charge, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return nil, ErrOwnerRequired
	}
	if err := s.chargeLines(ctx, ownerID); err != nil {
		return nil, err
	}
	receipts, err := s.store.LineReceipts(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	charges := make([]Charge, len(receipts))
	for i, r := range receipts {
		charges[i] = r.Charge
	}
	return charges, nil
}

// linesLate says whether the account let a charge for lines go by. One they said they paid
// waits for the operator.
func (s *Service) linesLate(ctx context.Context, ownerID string) (bool, error) {
	receipts, err := s.store.LineReceipts(ctx, ownerID)
	if err != nil {
		return false, err
	}
	for _, r := range receipts {
		if r.Status == ChargeOpen && r.ClaimedAt == nil && s.now().After(endOfDay(r.Due).Add(linesLateFor)) {
			return true, nil
		}
	}
	return false, nil
}

// checkLines issues the charges of every account that owes for lines and sends each once.
func (s *Service) checkLines(ctx context.Context) error {
	owners, err := s.store.Owing(ctx, PeriodOf(s.now()))
	if err != nil {
		return err
	}
	var failures []error
	for _, owner := range owners {
		failures = append(failures, s.chargeLines(ctx, owner))
	}
	if s.cfg.Remind == nil {
		return errors.Join(failures...)
	}
	receipts, err := s.store.LineReceipts(ctx, "")
	if err != nil {
		return errors.Join(append(failures, err)...)
	}
	for _, r := range receipts {
		if r.Status != ChargeOpen || r.ClaimedAt != nil || r.RemindedAt != nil {
			continue
		}
		if err := s.cfg.Remind(ctx, &r.Recurrence, r.Charge); err != nil {
			failures = append(failures, fmt.Errorf("send charge %s: %w", r.ID, err))
			continue
		}
		failures = append(failures, s.store.MarkReminded(ctx, r.ID, s.now()))
	}
	return errors.Join(failures...)
}
