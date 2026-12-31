package reconciliation

// Payments that moved no money yet.
//
// The statement cannot tell about them, so each provider is asked for its open charges
// after every pull. The answer is a picture: it replaces the last one whole, and a charge
// that was cancelled goes away by not being in it.
//
// The statement always wins. A charge that has a line of payment is what its lines say,
// however late the picture is; only what is still to come is added to it.

import (
	"context"
	"math/big"
	"time"

	"github.com/sirupsen/logrus"
)

// Statuses of a payment that did not move money.
const (
	// PaymentPending waits for the customer, or for the provider to accept it.
	PaymentPending = "pending"
	PaymentOverdue = "overdue"
	// PaymentReceivable was paid by the customer, and the provider still has the money.
	PaymentReceivable = "receivable"
	PaymentFailed     = "failed"
)

const (
	// MaxOpenPayments bounds one source. The newest come first, so what is left out is old.
	MaxOpenPayments = 5000
	// openPaymentsTimeout bounds what a pull waits for this, after the statement is safe.
	openPaymentsTimeout = 60 * time.Second
	// Charges older than these are not worth asking for: unpaid ones have expired, and
	// nobody is chasing a card that was refused last month.
	openPaymentDays   = 60
	failedPaymentDays = 7
)

// OpenPayment is one charge in the picture.
type OpenPayment struct {
	PaymentID   string
	Status      string
	Reference   string
	Description string
	Method      string
	Currency    string
	Precision   int
	Amount      *big.Int
	CreatedAt   time.Time
	// DueAt is when it should be paid, or when the money should arrive. Zero is unknown.
	DueAt time.Time
}

// KnownOpenStatus says whether a status is of a payment that moved no money.
func KnownOpenStatus(status string) bool {
	switch status {
	case PaymentPending, PaymentOverdue, PaymentReceivable, PaymentFailed:
		return true
	}
	return false
}

func (o *OpenPayment) clone() *OpenPayment {
	out := *o
	out.Amount = new(big.Int).Set(o.Amount)
	return &out
}

// tidyOpenPayments keeps the first of each payment and drops what cannot be one.
func tidyOpenPayments(list []*OpenPayment) []*OpenPayment {
	type key struct {
		payment, currency string
		precision         int
	}
	seen := map[key]bool{}
	out := make([]*OpenPayment, 0, len(list))
	for _, o := range list {
		if o.Precision <= 0 {
			o.Precision = 100
		}
		k := key{o.PaymentID, o.Currency, o.Precision}
		if o.PaymentID == "" || o.Amount == nil || o.Amount.Sign() <= 0 || o.CreatedAt.IsZero() || seen[k] {
			continue
		}
		seen[k] = true
		if out = append(out, o); len(out) == MaxOpenPayments {
			break
		}
	}
	return out
}

// refreshOpenPayments asks the provider for its open charges. A failure is logged and the
// last picture stays, with its date: the statement that was just stored must not be lost
// because a key cannot read charges.
func (s *Service) refreshOpenPayments(ctx context.Context, provider *HTTPProvider, src *Source) {
	if !hasOpenPayments(src.Kind) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, openPaymentsTimeout)
	defer cancel()
	now := s.now()
	list, err := provider.FetchOpenPayments(ctx, src, now)
	if err == nil {
		err = s.Store.ReplaceOpenPayments(ctx, src.ID, tidyOpenPayments(list), now)
	}
	if err != nil {
		logrus.WithError(err).WithField("source_id", src.ID).Warn("reconciliation: open payments were not refreshed")
	}
}

// mergeOpen adds the picture to the payments the statement made. asOf is its date.
func mergeOpen(payments []*Payment, sourceID string, open []*OpenPayment, asOf time.Time) []*Payment {
	type key struct {
		payment, currency string
		precision         int
	}
	known := map[key]*Payment{}
	for _, p := range payments {
		if p.SourceID == sourceID {
			known[key{p.PaymentID, p.Currency, p.Precision}] = p
		}
	}
	for _, o := range open {
		p := known[key{o.PaymentID, o.Currency, o.Precision}]
		if p == nil {
			p = &Payment{
				SourceID: sourceID, PaymentID: o.PaymentID, Currency: o.Currency, Precision: o.Precision,
				Status: PaymentCharges, Gross: new(big.Int), Fee: new(big.Int), Refunded: new(big.Int),
				Disputed: new(big.Int), Other: new(big.Int), Net: new(big.Int), Open: new(big.Int), UpdatedAt: asOf,
			}
			payments = append(payments, p)
		}
		p.texts = append(p.texts, o.Reference, o.Description)
		p.DueAt, p.AsOf = o.DueAt, asOf
		if p.Status == PaymentCharges {
			p.Status, p.OccurredAt = o.Status, o.CreatedAt
			p.Reference, p.Description, p.Method = o.Reference, o.Description, o.Method
			p.Open = new(big.Int).Set(o.Amount)
		} else if o.Status == PaymentReceivable {
			p.Open = new(big.Int).Set(o.Amount)
		}
	}
	return payments
}
