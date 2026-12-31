package reconciliation

// Payments of every provider, in one shape.
//
// A payment is not stored: it is the sum of the lines the provider sent about it, the
// same ones reconciliation compares with the book. So a payment can never say one thing
// and the reconciliation another, and a refund that arrives a month later changes it by
// just being there.
//
// What moved no money yet, like an unpaid boleto, comes from open_payments.go.

import (
	"cmp"
	"math/big"
	"slices"
	"strings"
	"time"
)

// Payment statuses.
const (
	PaymentPaid              = "paid"
	PaymentPartiallyRefunded = "partially_refunded"
	PaymentRefunded          = "refunded"
	PaymentDisputed          = "disputed"
	// PaymentCharges is a payment that only cost money so far: the provider charged for
	// it, and it was not paid or was paid before the first line Tract has.
	PaymentCharges = "charges_only"
)

var paymentStatuses = []string{PaymentPaid, PaymentPartiallyRefunded, PaymentRefunded, PaymentDisputed, PaymentCharges,
	PaymentPending, PaymentOverdue, PaymentReceivable, PaymentFailed}

// What the book says about a line, from the latest run that saw it.
const (
	BookRecorded  = "recorded"
	BookReview    = "review"
	BookMissing   = "missing"
	BookUnchecked = "unchecked"
)

// Payment adds up the lines of one payment. Fee, Refunded and Disputed are what left, so
// they are positive when money left. Net is the sum of every line:
// Gross − Fee − Refunded − Disputed + Other.
type Payment struct {
	SourceID    string
	PaymentID   string
	Provider    string
	Reference   string
	Description string
	Method      string
	Status      string
	Currency    string
	Precision   int
	Gross       *big.Int
	Fee         *big.Int
	Refunded    *big.Int
	Disputed    *big.Int
	Other       *big.Int
	Net         *big.Int
	// Open is what did not arrive yet: all of a payment that moved nothing, or the
	// instalments still to come of one that did. DueAt is when, if the provider says, and
	// AsOf when it said so. Net does not have it.
	Open  *big.Int
	DueAt time.Time
	AsOf  time.Time
	// OccurredAt is when it was paid, or the first line when there is no payment.
	OccurredAt time.Time
	UpdatedAt  time.Time
	Movements  []PaymentMovement

	// texts is what a search in memory looks at.
	texts []string
}

// PaymentMovement is one line of a payment.
type PaymentMovement struct {
	RecordID    string
	Kind        string
	Description string
	Amount      *big.Int
	OccurredAt  time.Time
	// Book is what the latest run found, and InternalIDs the entries it paired.
	Book        string
	InternalIDs []string
}

// Book is what the book says about the whole payment. Fees are left out: many books
// record them once a month, and every payment would look wrong. When there is nothing
// but fees, they are what is asked about.
func (p *Payment) Book() string {
	rank := map[string]int{BookRecorded: 0, BookUnchecked: 1, BookReview: 2, BookMissing: 3}
	onlyFees := !slices.ContainsFunc(p.Movements, func(m PaymentMovement) bool { return m.Kind != MovementFee })
	worst := BookUnchecked
	if len(p.Movements) > 0 {
		worst = BookRecorded
	}
	for _, m := range p.Movements {
		if (m.Kind != MovementFee || onlyFees) && rank[m.Book] > rank[worst] {
			worst = m.Book
		}
	}
	return worst
}

// PaymentFilter chooses payments. The zero value chooses all of them.
type PaymentFilter struct {
	SourceID, Status, Method string
	// Search is part of the identifier, the reference or the description of any line, or
	// the amount paid or still open.
	Search string
	// From and To bound the day of the payment, To not included.
	From, To      time.Time
	Limit, Offset int
}

// PaymentTotal adds up the chosen payments of one currency. Count is how many moved
// money. Pending, Overdue and Receivable are what did not arrive, and Net has none of it.
type PaymentTotal struct {
	Currency                              string
	Precision                             int
	Count                                 int
	Gross, Fee, Refunded, Disputed, Other *big.Int
	Net                                   *big.Int
	Pending, Overdue, Receivable          *big.Int
}

// paymentStatus reads the amounts. The PostgreSQL store has the same rule in SQL.
func paymentStatus(gross, refunded, disputed *big.Int) string {
	switch {
	case disputed.Sign() > 0:
		return PaymentDisputed
	case refunded.Sign() > 0 && refunded.Cmp(gross) >= 0:
		return PaymentRefunded
	case refunded.Sign() > 0:
		return PaymentPartiallyRefunded
	case gross.Sign() > 0:
		return PaymentPaid
	}
	return PaymentCharges
}

// bookState turns the status of a pair into what it says about the book.
func bookState(pairStatus string) string {
	switch pairStatus {
	case PairMatched, PairConfirmed:
		return BookRecorded
	case PairReview, PairAmbiguous:
		return BookReview
	case PairUnmatched, PairRejected:
		return BookMissing
	}
	return BookUnchecked
}

// searchedAmount reads a search as money, in the way people write it here.
func searchedAmount(text string, precision int) (*big.Int, bool) {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "R$"))
	if !strings.ContainsAny(text, "0123456789") {
		return nil, false
	}
	format := FormatPlain
	if strings.Contains(text, ",") {
		format = FormatBR
	}
	amount, err := ParseAmount(text, precision, format)
	return amount, err == nil
}

// paymentLess is the order of the list: the newest first.
func paymentLess(a, b *Payment) int {
	return cmp.Or(b.OccurredAt.Compare(a.OccurredAt), cmp.Compare(a.SourceID, b.SourceID),
		cmp.Compare(a.PaymentID, b.PaymentID), cmp.Compare(a.Currency, b.Currency))
}

// groupPayments adds lines up into payments. Records of a bank are ignored.
func groupPayments(records []*Record) []*Payment {
	type key struct {
		source, payment, currency string
		precision                 int
	}
	groups := map[key][]*Record{}
	for _, r := range records {
		if r.PaymentID != "" {
			k := key{r.SourceID, r.PaymentID, r.Currency, r.Precision}
			groups[k] = append(groups[k], r)
		}
	}
	out := make([]*Payment, 0, len(groups))
	for k, lines := range groups {
		slices.SortFunc(lines, func(a, b *Record) int {
			return cmp.Or(a.OccurredAt.Compare(b.OccurredAt), cmp.Compare(a.ID, b.ID))
		})
		p := &Payment{
			SourceID: k.source, PaymentID: k.payment, Currency: k.currency, Precision: k.precision,
			Gross: new(big.Int), Fee: new(big.Int), Refunded: new(big.Int), Disputed: new(big.Int), Other: new(big.Int), Net: new(big.Int),
			Open: new(big.Int), UpdatedAt: lines[len(lines)-1].OccurredAt,
		}
		// The line of the payment itself names it; without one, the first line does.
		named := lines[0]
		if i := slices.IndexFunc(lines, func(r *Record) bool { return r.Movement == MovementPayment }); i >= 0 {
			named = lines[i]
		}
		p.Reference, p.Description, p.Method, p.OccurredAt = named.Reference, named.Description, named.Method, named.OccurredAt
		for _, r := range lines {
			p.texts = append(p.texts, r.Reference, r.Description)
			p.Net.Add(p.Net, r.Amount)
			switch r.Movement {
			case MovementPayment:
				p.Gross.Add(p.Gross, r.Amount)
			case MovementFee:
				p.Fee.Sub(p.Fee, r.Amount)
			case MovementRefund:
				p.Refunded.Sub(p.Refunded, r.Amount)
			case MovementDispute:
				p.Disputed.Sub(p.Disputed, r.Amount)
			default:
				p.Other.Add(p.Other, r.Amount)
			}
			p.Movements = append(p.Movements, PaymentMovement{
				RecordID: r.ID, Kind: r.Movement, Description: r.Description,
				Amount: new(big.Int).Set(r.Amount), OccurredAt: r.OccurredAt, Book: BookUnchecked,
			})
		}
		p.Status = paymentStatus(p.Gross, p.Refunded, p.Disputed)
		out = append(out, p)
	}
	slices.SortFunc(out, paymentLess)
	return out
}

// matches applies the filter to a payment that groupPayments made.
func (f PaymentFilter) matches(p *Payment) bool {
	if (f.SourceID != "" && p.SourceID != f.SourceID) || (f.Status != "" && p.Status != f.Status) ||
		(f.Method != "" && p.Method != f.Method) ||
		(!f.From.IsZero() && p.OccurredAt.Before(f.From)) || (!f.To.IsZero() && !p.OccurredAt.Before(f.To)) {
		return false
	}
	search := strings.ToLower(strings.TrimSpace(f.Search))
	if search == "" {
		return true
	}
	if amount, ok := searchedAmount(f.Search, p.Precision); ok && (amount.Cmp(p.Gross) == 0 || (amount.Sign() > 0 && amount.Cmp(p.Open) == 0)) {
		return true
	}
	return slices.ContainsFunc(append([]string{p.PaymentID}, p.texts...), func(text string) bool {
		return strings.Contains(strings.ToLower(text), search)
	})
}

func (t *PaymentTotal) add(p *Payment) {
	switch p.Status {
	case PaymentPending:
		t.Pending.Add(t.Pending, p.Open)
	case PaymentOverdue:
		t.Overdue.Add(t.Overdue, p.Open)
	case PaymentFailed:
	default:
		t.Receivable.Add(t.Receivable, p.Open)
	}
	if len(p.Movements) > 0 {
		t.Count++
	}
	for _, side := range []struct{ sum, part *big.Int }{
		{t.Gross, p.Gross}, {t.Fee, p.Fee}, {t.Refunded, p.Refunded}, {t.Disputed, p.Disputed}, {t.Other, p.Other}, {t.Net, p.Net},
	} {
		side.sum.Add(side.sum, side.part)
	}
}

func newPaymentTotal(currency string, precision int) *PaymentTotal {
	return &PaymentTotal{Currency: currency, Precision: precision, Gross: new(big.Int), Fee: new(big.Int),
		Refunded: new(big.Int), Disputed: new(big.Int), Other: new(big.Int), Net: new(big.Int),
		Pending: new(big.Int), Overdue: new(big.Int), Receivable: new(big.Int)}
}

// KnownPaymentStatus says whether a filter names a status.
func KnownPaymentStatus(status string) bool {
	return status == "" || slices.Contains(paymentStatuses, status)
}
