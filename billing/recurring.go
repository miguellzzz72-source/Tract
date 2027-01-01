package billing

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Plans sold by Pix straight to the operator's key. No payment company is in between, so
// nobody tells this server that the money arrived: the customer says they paid, and the
// operator confirms it after looking at the bank.
//
// What the account may use is always worked out from its charges. A claim alone gives
// nothing: only a confirmation does.

const (
	// issuedBefore is how long before its due date the next charge appears, and
	// remindedBefore when it is sent by email.
	issuedBefore   = 10 * 24 * time.Hour
	remindedBefore = 7 * 24 * time.Hour
	// unpaidFor is how long after its due date a first charge can wait, and lapsedFor a
	// renewal, before the recurrence ends. Charges nobody will pay must not pile up.
	unpaidFor = 3 * 24 * time.Hour
	lapsedFor = 10 * 24 * time.Hour

	pixProvider = "pix"
	// maxReceipts is how many charges the operator sees, and confirms, at a time.
	maxReceipts = 500
)

// saoPaulo is where due dates are. Brazil has had no daylight saving time since 2019.
var saoPaulo = time.FixedZone("BRT", -3*60*60)

// Payer is who a charge is for.
type Payer struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// ChargeStatus is what became of a charge.
type ChargeStatus string

const (
	ChargeOpen     ChargeStatus = "open"
	ChargePaid     ChargeStatus = "paid"
	ChargeReturned ChargeStatus = "returned"
)

// Recurrence is a plan being charged period after period.
type Recurrence struct {
	ID          string     `json:"recurrence_id"`
	OwnerID     string     `json:"owner_id"`
	PlanID      string     `json:"plan_id"`
	Interval    string     `json:"interval"`
	AmountCents int64      `json:"amount_cents"`
	Extras      Extras     `json:"extras"`
	Payer       Payer      `json:"payer"`
	FirstDue    time.Time  `json:"first_due"`
	CreatedAt   time.Time  `json:"created_at"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
}

// ChargeKind is what a charge is for.
type ChargeKind string

const (
	KindPlan ChargeKind = "plan"
	// KindLines is for the lines over the plan. It gives and takes nothing by itself.
	KindLines ChargeKind = "lines"
)

// Charge is one period of a recurrence, or the lines over the plan of a month. Due is a day,
// at midnight UTC.
type Charge struct {
	ID           string     `json:"charge_id"`
	RecurrenceID string     `json:"-"`
	Kind         ChargeKind `json:"kind"`
	AmountCents  int64      `json:"amount_cents"`
	// Lines is how many lines over the plan it is for.
	Lines     int64        `json:"lines,omitempty"`
	Due       time.Time    `json:"due"`
	Status    ChargeStatus `json:"status"`
	ClaimedAt *time.Time   `json:"claimed_at,omitempty"`
	SettledAt *time.Time   `json:"settled_at,omitempty"`
	SettledBy string       `json:"-"`
	// BankLine is the fingerprint of the statement line that paid it, if one was named.
	BankLine   string     `json:"-"`
	RemindedAt *time.Time `json:"-"`
}

func (c Charge) waiting() bool { return c.Status == ChargeOpen && c.ClaimedAt != nil }

// Receipt is a charge as the operator sees it, with who has to pay it.
type Receipt struct {
	Charge
	Recurrence Recurrence `json:"recurrence"`
	// Customer is what the operator needs to issue an invoice or to call them. It is nil
	// until they fill it in.
	Customer *Profile `json:"customer,omitempty"`
}

// RecurrenceStore keeps the recurrences and their charges.
type RecurrenceStore interface {
	// StartRecurrence stores a recurrence with its first charge, or answers
	// ErrRecurrenceOpen if the account already has one.
	StartRecurrence(ctx context.Context, rec *Recurrence, first *Charge) error
	// OpenRecurrence answers nil when the account has none.
	OpenRecurrence(ctx context.Context, ownerID string) (*Recurrence, error)
	OpenRecurrences(ctx context.Context) ([]*Recurrence, error)
	// EndRecurrence closes it and forgets the charges of the plan nobody said they paid.
	EndRecurrence(ctx context.Context, id string, at time.Time) error
	// AddCharge stores a charge of the plan once: another for the same day changes nothing.
	AddCharge(ctx context.Context, charge *Charge) error
	// Charges lists the charges of the plan of a recurrence, the newest first.
	Charges(ctx context.Context, recurrenceID string) ([]Charge, error)
	// Receipt finds a charge of any account, or answers ErrNoCharge.
	Receipt(ctx context.Context, chargeID string) (*Receipt, error)
	// Receipts lists the charges of every account: what was claimed first, then what is
	// open, then what was settled last.
	Receipts(ctx context.Context, limit int) ([]Receipt, error)
	// ClaimCharge records that the customer said they paid, or answers ErrNoCharge unless
	// it is an open charge of that account.
	ClaimCharge(ctx context.Context, ownerID, chargeID string, at time.Time) error
	// SettleCharge records what the operator found: the status, who, when and the bank line.
	// A first charge confirmed late moves to due, and the recurrence with it. It answers
	// ErrLineUsed when the line already paid another charge.
	SettleCharge(ctx context.Context, found Charge, due *time.Time) error
	// UsedLines are the bank lines that already paid a charge.
	UsedLines(ctx context.Context) (map[string]bool, error)
	MarkReminded(ctx context.Context, chargeID string, at time.Time) error
}

// SellsByPix reports whether a checkout starts charges to the operator's key.
func (s *Service) SellsByPix() bool { return s.cfg.Pix != nil }

// PixCode is what the customer pastes in their bank to pay a charge.
func (s *Service) PixCode(charge Charge) string {
	if s.cfg.Pix == nil || charge.Status != ChargeOpen {
		return ""
	}
	return s.cfg.Pix.BRCode(charge.ID, charge.AmountCents)
}

// subscribe starts charging for a plan. The first charge is due when what the account
// already has ends: a trial, or the period paid under another plan.
func (s *Service) subscribe(ctx context.Context, ownerID string, plan Plan, interval string, extras Extras, payer Payer) (Checkout, error) {
	open, err := s.store.OpenRecurrence(ctx, ownerID)
	if err != nil {
		return Checkout{}, err
	}
	if open != nil {
		if open.PlanID == plan.ID && open.Interval == interval && open.Extras == extras {
			return Checkout{Provider: pixProvider, Reference: open.ID}, nil
		}
		charges, err := s.sync(ctx, open)
		if err != nil {
			return Checkout{}, err
		}
		for _, c := range charges {
			if c.waiting() {
				return Checkout{}, ErrClaimWaiting
			}
		}
	}
	payer.Name, payer.Email = strings.TrimSpace(payer.Name), NormalizeEmail(payer.Email)
	if payer.Name == "" || len(payer.Name) > MaxSignupTextLen || !ValidEmail(payer.Email) {
		return Checkout{}, fmt.Errorf("%w: say who pays, with a name of at most %d characters and a valid email", ErrInvalidRequest, MaxSignupTextLen)
	}
	if open != nil {
		if err := s.end(ctx, open); err != nil {
			return Checkout{}, err
		}
	}
	now := s.now()
	due := now
	if sub, err := s.store.Subscription(ctx, ownerID); err != nil {
		return Checkout{}, err
	} else if sub != nil && sub.Status != StatusCanceled && sub.CurrentPeriodEnd != nil && sub.CurrentPeriodEnd.After(now) {
		due = sub.CurrentPeriodEnd.Add(-time.Second)
	}
	rec := &Recurrence{ID: "rec_" + rand.Text(), OwnerID: ownerID, PlanID: plan.ID, Interval: interval,
		AmountCents: plan.PriceCents(interval, extras), Extras: extras, Payer: payer, FirstDue: dayOf(due), CreatedAt: now}
	err = s.store.StartRecurrence(ctx, rec, newCharge(rec, rec.FirstDue))
	if errors.Is(err, ErrRecurrenceOpen) {
		// Two clicks at once. The other one won, and it is the same person.
		if rec, err = s.store.OpenRecurrence(ctx, ownerID); err == nil && rec == nil {
			err = ErrRecurrenceOpen
		}
	}
	if err != nil {
		return Checkout{}, err
	}
	return Checkout{Provider: pixProvider, Reference: rec.ID}, nil
}

// newCharge names a charge with 20 random letters and digits, which fit in a Pix code.
func newCharge(rec *Recurrence, due time.Time) *Charge {
	return &Charge{ID: "TRACT" + rand.Text()[:20], RecurrenceID: rec.ID, Kind: KindPlan, AmountCents: rec.AmountCents, Due: due, Status: ChargeOpen}
}

// Invoices reads the charges of the account's current recurrence, which is nil when there is
// none.
func (s *Service) Invoices(ctx context.Context, ownerID string) (*Recurrence, []Charge, error) {
	rec, err := s.store.OpenRecurrence(ctx, strings.TrimSpace(ownerID))
	if err != nil || rec == nil {
		return nil, nil, err
	}
	charges, err := s.sync(ctx, rec)
	return rec, charges, err
}

// ClaimPaid records that the customer says they paid. It changes nothing in the plan; it
// puts the charge first in the operator's list and keeps it from expiring. It answers the
// receipt the first time, for the operator to be told, and nil when they said it before.
func (s *Service) ClaimPaid(ctx context.Context, ownerID, chargeID string) (*Receipt, error) {
	before, err := s.store.Receipt(ctx, chargeID)
	if err != nil {
		return nil, err
	}
	if err := s.store.ClaimCharge(ctx, strings.TrimSpace(ownerID), chargeID, s.now()); err != nil {
		return nil, err
	}
	if before.ClaimedAt != nil {
		return nil, nil
	}
	return before, nil
}

// Receipts lists the charges of every account, for the operator.
func (s *Service) Receipts(ctx context.Context) ([]Receipt, error) {
	receipts, err := s.store.Receipts(ctx, maxReceipts)
	if err != nil {
		return nil, err
	}
	owners := make([]string, len(receipts))
	for i, r := range receipts {
		owners[i] = r.Recurrence.OwnerID
	}
	customers, err := s.store.Profiles(ctx, owners)
	if err != nil {
		return nil, err
	}
	for i, owner := range owners {
		receipts[i].Customer = customers[owner]
	}
	return receipts, nil
}

// Settle records what the operator found in the bank: paid, returned, or open again when
// the money of a claim is not there. The caller must have checked that this is the operator.
func (s *Service) Settle(ctx context.Context, chargeID string, status ChargeStatus, by string) (*Receipt, error) {
	return s.settle(ctx, chargeID, status, by, "")
}

func (s *Service) settle(ctx context.Context, chargeID string, status ChargeStatus, by, line string) (*Receipt, error) {
	if status != ChargeOpen && status != ChargePaid && status != ChargeReturned {
		return nil, fmt.Errorf("%w: status must be paid, returned or open", ErrInvalidRequest)
	}
	receipt, err := s.store.Receipt(ctx, chargeID)
	if err != nil {
		return nil, err
	}
	if line != "" && receipt.Status != ChargeOpen {
		return nil, ErrNoCharge // Somebody settled it since the statement was read.
	}
	rec, now := &receipt.Recurrence, s.now()
	plan := receipt.Kind != KindLines
	var due *time.Time
	if today := dayOf(now); plan && status == ChargePaid && receipt.Status == ChargeOpen && receipt.Due.Equal(rec.FirstDue) && receipt.Due.Before(today) {
		// They had no plan until now, so the days it took to confirm are not theirs to lose.
		due, rec.FirstDue = &today, today
	}
	if line == "" && status != ChargeOpen {
		line = receipt.BankLine
	}
	if err := s.store.SettleCharge(ctx, Charge{ID: chargeID, Status: status, SettledBy: by, SettledAt: &now, BankLine: line}, due); err != nil {
		return nil, err
	}
	switch {
	case !plan: // It changes nothing in the plan.
	case status == ChargeReturned && rec.EndedAt == nil:
		err = s.end(ctx, rec) // Giving the money back is not something to charge again for.
	default:
		_, err = s.sync(ctx, rec)
	}
	if err != nil {
		return nil, err
	}
	return s.store.Receipt(ctx, chargeID)
}

// CancelRenewal stops the charges. What was paid stays usable until its period ends.
func (s *Service) CancelRenewal(ctx context.Context, ownerID string) (*Subscription, error) {
	ownerID = strings.TrimSpace(ownerID)
	rec, err := s.store.OpenRecurrence(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, ErrNoRecurrence
	}
	if err := s.end(ctx, rec); err != nil {
		return nil, err
	}
	return s.store.Subscription(ctx, ownerID)
}

func (s *Service) end(ctx context.Context, rec *Recurrence) error {
	at := s.now()
	if err := s.store.EndRecurrence(ctx, rec.ID, at); err != nil {
		return err
	}
	rec.EndedAt = &at
	_, err := s.sync(ctx, rec)
	return err
}

// sync issues the next charge when it is time and brings the plan up to date.
func (s *Service) sync(ctx context.Context, rec *Recurrence) ([]Charge, error) {
	charges, err := s.store.Charges(ctx, rec.ID)
	if err != nil {
		return nil, err
	}
	if rec.EndedAt == nil && len(charges) > 0 && charges[0].Status == ChargePaid {
		if next := rec.dueAfter(charges[0].Due); s.now().After(next.Add(-issuedBefore)) {
			if err := s.store.AddCharge(ctx, newCharge(rec, next)); err != nil {
				return nil, err
			}
			if charges, err = s.store.Charges(ctx, rec.ID); err != nil {
				return nil, err
			}
		}
	}
	return charges, s.apply(ctx, rec, rec.paidThrough(charges))
}

// paidThrough is when what was paid runs out: the end of the day the next charge is due.
func (r *Recurrence) paidThrough(charges []Charge) *time.Time {
	for _, c := range charges {
		if c.Status == ChargePaid {
			end := endOfDay(r.dueAfter(c.Due))
			return &end
		}
	}
	return nil
}

// dueAfter is the first due date after day. They all count from the first, so that a plan
// that starts on the 31st goes back to it after February.
func (r *Recurrence) dueAfter(day time.Time) time.Time {
	step := 1
	if r.Interval == IntervalYearly {
		step = 12
	}
	y, m, d := r.FirstDue.Date()
	for months := step; ; months += step {
		first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
		// The 31st of a month that has none is its last day.
		if due := first.AddDate(0, 0, min(d, first.AddDate(0, 1, -1).Day())-1); due.After(day) {
			return due
		}
	}
}

// apply turns how far a recurrence was paid into the account's subscription.
func (s *Service) apply(ctx context.Context, rec *Recurrence, through *time.Time) error {
	now := s.now()
	existing, err := s.store.Subscription(ctx, rec.OwnerID)
	if err != nil {
		return err
	}
	mine := existing != nil && existing.Provider == pixProvider && existing.ProviderRef == rec.ID
	next := Subscription{OwnerID: rec.OwnerID, SubscriptionID: newSubscriptionID(), PlanID: rec.PlanID, Interval: rec.Interval,
		Status: StatusActive, Provider: pixProvider, ProviderRef: rec.ID, CurrentPeriodStart: &now, CurrentPeriodEnd: through,
		CancelAtPeriodEnd: rec.EndedAt != nil, Extras: rec.Extras, CreatedAt: now, UpdatedAt: now}
	if existing != nil {
		next.SubscriptionID, next.CreatedAt = existing.SubscriptionID, existing.CreatedAt
	}
	switch {
	case through == nil && !mine:
		return nil // Never paid, so there is nothing to give or to take.
	case through == nil:
		// It was confirmed and then the money went back.
		if existing.Status == StatusCanceled {
			return nil
		}
		next.Status, next.CurrentPeriodEnd = StatusCanceled, &now
	case mine:
		if existing.Status == StatusActive && existing.CurrentPeriodEnd != nil && existing.CurrentPeriodEnd.Equal(*through) &&
			existing.CancelAtPeriodEnd == next.CancelAtPeriodEnd {
			return nil
		}
		next.CurrentPeriodStart = existing.CurrentPeriodStart
	case rec.EndedAt != nil && existing != nil && existing.Status != StatusCanceled &&
		existing.CurrentPeriodEnd != nil && !existing.CurrentPeriodEnd.Before(*through):
		return nil // An old recurrence does not take over what came after it.
	}
	if err := s.store.SaveSubscription(ctx, &next); err != nil || mine {
		return err
	}
	// What was used in a trial, or under another plan, is not charged as if it were this one's.
	return s.store.StartCounting(ctx, rec.OwnerID, PeriodOf(now), now)
}

// CheckRenewals issues the charges that are near and those for lines over the plan, sends each
// one once and ends the recurrences nobody pays. It returns how many ended. One that fails does not stop the others.
func (s *Service) CheckRenewals(ctx context.Context) (ended int, err error) {
	open, err := s.store.OpenRecurrences(ctx)
	if err != nil {
		return 0, err
	}
	var failures []error
	for _, rec := range open {
		gone, err := s.checkRenewal(ctx, rec)
		if err != nil {
			failures = append(failures, fmt.Errorf("recurrence %s: %w", rec.ID, err))
		}
		if gone {
			ended++
		}
	}
	failures = append(failures, s.checkLines(ctx))
	return ended, errors.Join(failures...)
}

func (s *Service) checkRenewal(ctx context.Context, rec *Recurrence) (ended bool, err error) {
	charges, err := s.sync(ctx, rec)
	if err != nil || len(charges) == 0 || charges[0].Status != ChargeOpen {
		return false, err
	}
	last, now := charges[0], s.now()
	patience := unpaidFor
	if !last.Due.Equal(rec.FirstDue) {
		patience = lapsedFor
	}
	// A claim waits for the operator, however long it takes them.
	if last.ClaimedAt == nil && now.After(endOfDay(last.Due).Add(patience)) {
		return true, s.end(ctx, rec)
	}
	if s.cfg.Remind == nil || last.RemindedAt != nil || last.ClaimedAt != nil || now.Before(last.Due.Add(-remindedBefore)) {
		return false, nil
	}
	if err := s.cfg.Remind(ctx, rec, last); err != nil {
		return false, fmt.Errorf("send the charge: %w", err)
	}
	return false, s.store.MarkReminded(ctx, last.ID, now)
}

// dayOf is the day an instant falls on in Brazil, at midnight UTC.
func dayOf(t time.Time) time.Time {
	y, m, d := t.In(saoPaulo).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// endOfDay is when a day at midnight UTC ends in Brazil.
func endOfDay(day time.Time) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, saoPaulo).UTC()
}
