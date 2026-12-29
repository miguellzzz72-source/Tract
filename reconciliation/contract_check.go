package reconciliation

import (
	"math/big"
	"strings"
	"time"
)

// Which agreement a line could not be checked against.
const (
	checkFee  = "taxa"
	checkTerm = "prazo"
)

// Why a line was not checked, as the report shows it.
const (
	reasonNoReference   = "sem referência"
	reasonManySales     = "mais de uma venda na mesma referência"
	reasonFeeReversal   = "estorno de taxa"
	reasonUnknownMethod = "meio de pagamento não reconhecido"
	reasonNoFeeLine     = "sem linha de taxa"
	reasonOtherCurrency = "outra moeda"
	reasonNoPair        = "par não confirmado"
	reasonLedgerSale    = "livro sem um único lançamento positivo"
)

// feeToleranceMinor absorbs the PSP rounding differently from us.
const feeToleranceMinor = 1

// ContractReport is what the PSP charged and when it paid, against the
// contract. A line that cannot be checked with certainty is in Unchecked and
// never in the other lists.
type ContractReport struct {
	SalesChecked int             `json:"sales_checked"`     // sales whose fee was checked
	Overcharged  string          `json:"overcharged_total"` // charged minus expected, over Over only
	LateTotal    string          `json:"late_total"`        // gross of the late sales
	Methods      []MethodSummary `json:"methods"`           // every contract method, in contract order
	Over         []FeeFinding    `json:"over"`
	Under        []FeeFinding    `json:"under"`
	Late         []LateFinding   `json:"late"`
	Unchecked    []UncheckedLine `json:"unchecked"`
}

// MethodSummary counts the sales recognized as a method, checked or not. Zero
// usually means a mistyped term in the contract.
type MethodSummary struct {
	Name  string `json:"name"`
	Sales int    `json:"sales"`
}

// FeeFinding is a sale whose fee differs from the contract. Difference is
// charged minus expected, so it is negative for an undercharge.
type FeeFinding struct {
	RecordID   string `json:"record_id"`
	Reference  string `json:"reference"`
	Method     string `json:"method"`
	Gross      string `json:"gross"`
	Charged    string `json:"charged"`
	Expected   string `json:"expected"`
	Difference string `json:"difference"`
}

// LateFinding is a sale paid out after the agreed term. Dates are YYYY-MM-DD.
type LateFinding struct {
	RecordID  string `json:"record_id"`
	Reference string `json:"reference"`
	Method    string `json:"method"`
	Gross     string `json:"gross"`
	SoldOn    string `json:"sold_on"`
	PaidOn    string `json:"paid_on"`
	Days      int    `json:"days"`
	TermDays  int    `json:"term_days"`
}

// UncheckedLine is one check that could not be done. The same line appears
// twice when neither its fee nor its term could be checked.
type UncheckedLine struct {
	RecordID    string `json:"record_id"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Check       string `json:"check"` // "taxa" or "prazo"
	Reason      string `json:"reason"`
}

// referenceGroup is what the statement says under one reference.
type referenceGroup struct {
	sales         int
	fee           *big.Int // sum of the fee lines, positive; nil without one
	reversal      bool
	otherCurrency bool // a fee line is not in the contract's currency
}

// checkContract compares prepared statement records, and the pairs the matcher
// already chose, with the contract. It changes neither. Lists follow the
// statement's order.
func checkContract(c *Contract, statement []*Record, ledgerByID map[string]*Record, pairs []*Pair, precision int, currency string) *ContractReport {
	report := &ContractReport{
		Methods:   make([]MethodSummary, len(c.Methods)),
		Over:      []FeeFinding{},
		Under:     []FeeFinding{},
		Late:      []LateFinding{},
		Unchecked: []UncheckedLine{},
	}
	anyTerm := false
	for i, m := range c.Methods {
		report.Methods[i].Name = m.Name
		anyTerm = anyTerm || m.TermDays != nil
	}
	pairByRecord := make(map[string]*Pair, len(pairs))
	for _, pair := range pairs {
		pairByRecord[pair.ExternalID] = pair
	}
	groups := groupByReference(c, statement, currency)
	overcharged, late := new(big.Int), new(big.Int)

	for _, rec := range statement {
		if rec.Amount.Sign() <= 0 {
			continue
		}
		ref := strings.TrimSpace(rec.Reference)
		group := groups[ref] // nil without a reference
		unchecked := func(check, reason string) {
			report.Unchecked = append(report.Unchecked, UncheckedLine{
				RecordID: rec.ID, Reference: ref, Description: rec.Description, Check: check, Reason: reason,
			})
		}
		if c.isFee(rec.Description) {
			// With a sale in the group, the sale is the line reported.
			if group == nil || group.sales == 0 {
				unchecked(checkFee, reasonFeeReversal)
			}
			continue
		}

		var method ContractMethod
		index := c.methodIndex(rec.Description)
		known := index >= 0
		if known {
			method = c.Methods[index]
			report.Methods[index].Sales++
		}
		gross := FormatAmount(rec.Amount, precision)

		if charged, expected, reason := saleFee(rec, group, method, known, currency); reason != "" {
			unchecked(checkFee, reason)
		} else {
			report.SalesChecked++
			diff := new(big.Int).Sub(charged, expected)
			finding := FeeFinding{
				RecordID: rec.ID, Reference: ref, Method: method.Name, Gross: gross,
				Charged:    FormatAmount(charged, precision),
				Expected:   FormatAmount(expected, precision),
				Difference: FormatAmount(diff, precision),
			}
			if diff.CmpAbs(big.NewInt(feeToleranceMinor)) > 0 {
				if diff.Sign() > 0 {
					report.Over = append(report.Over, finding)
					overcharged.Add(overcharged, diff)
				} else {
					report.Under = append(report.Under, finding)
				}
			}
		}

		// An unknown method may have a term; a known one without it does not.
		if !anyTerm || known && method.TermDays == nil {
			continue
		}
		sold, reason := saleDate(rec, group, known, pairByRecord[rec.ID], ledgerByID, currency)
		if reason != "" {
			unchecked(checkTerm, reason)
			continue
		}
		days := paymentDelayDays(sold, rec.OccurredAt, method.BusinessDays, c.Holidays)
		if days > *method.TermDays {
			report.Late = append(report.Late, LateFinding{
				RecordID: rec.ID, Reference: ref, Method: method.Name, Gross: gross,
				SoldOn: calendarDate(sold), PaidOn: calendarDate(rec.OccurredAt),
				Days: days, TermDays: *method.TermDays,
			})
			late.Add(late, rec.Amount)
		}
	}
	report.Overcharged = FormatAmount(overcharged, precision)
	report.LateTotal = FormatAmount(late, precision)
	return report
}

// isFee reports whether the description carries one of the contract's fee terms.
func (c *Contract) isFee(description string) bool {
	text := foldText(description)
	for _, term := range c.FeeTerms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func groupByReference(c *Contract, statement []*Record, currency string) map[string]*referenceGroup {
	groups := make(map[string]*referenceGroup)
	for _, rec := range statement {
		ref := strings.TrimSpace(rec.Reference)
		if ref == "" {
			continue
		}
		group := groups[ref]
		if group == nil {
			group = &referenceGroup{}
			groups[ref] = group
		}
		positive := rec.Amount.Sign() > 0
		switch {
		case !c.isFee(rec.Description):
			if positive {
				group.sales++
			}
		case positive, strings.Contains(foldText(rec.Description), "estorn"):
			// Money returned, or a fee charged for a refund: either way the
			// lines no longer add up to the fee of the sale.
			group.reversal = true
		default:
			if group.fee == nil {
				group.fee = new(big.Int)
			}
			group.fee.Sub(group.fee, rec.Amount)
			group.otherCurrency = group.otherCurrency || rec.Currency != currency
		}
	}
	return groups
}

// saleFee returns the fee charged and the fee agreed, or the reason they cannot
// be compared.
func saleFee(rec *Record, group *referenceGroup, method ContractMethod, known bool, currency string) (charged, expected *big.Int, reason string) {
	switch {
	case rec.Currency != currency:
		return nil, nil, reasonOtherCurrency
	case group == nil:
		return nil, nil, reasonNoReference
	case group.sales > 1:
		return nil, nil, reasonManySales
	case group.reversal:
		return nil, nil, reasonFeeReversal
	case !known:
		return nil, nil, reasonUnknownMethod
	case group.otherCurrency:
		return nil, nil, reasonOtherCurrency
	}
	expected = method.ExpectedFee(rec.Amount)
	if group.fee != nil {
		return group.fee, expected, ""
	}
	// Netted or batched payouts carry no fee line, which is not a free sale.
	if expected.Cmp(big.NewInt(feeToleranceMinor)) > 0 {
		return nil, nil, reasonNoFeeLine
	}
	return new(big.Int), expected, ""
}

// saleDate returns the ledger date of the sale behind a statement line, or the
// reason it is not certain.
func saleDate(rec *Record, group *referenceGroup, known bool, pair *Pair, ledgerByID map[string]*Record, currency string) (time.Time, string) {
	switch {
	case rec.Currency != currency:
		return time.Time{}, reasonOtherCurrency
	case group != nil && group.sales > 1:
		// Installments: nothing says which of them the ledger entry is.
		return time.Time{}, reasonManySales
	case !known:
		return time.Time{}, reasonUnknownMethod
	case pair == nil || pair.Status != PairMatched:
		return time.Time{}, reasonNoPair
	}
	var sale *Record
	for _, id := range pair.InternalIDs {
		entry := ledgerByID[id]
		if entry == nil || entry.Amount.Sign() <= 0 {
			continue
		}
		if sale != nil {
			return time.Time{}, reasonLedgerSale
		}
		sale = entry
	}
	if sale == nil {
		return time.Time{}, reasonLedgerSale
	}
	return sale.OccurredAt, ""
}

// paymentDelayDays counts the days after the sale up to and including the
// payout, by UTC calendar date; zero when the payout is not after the sale.
// Business days skip Saturdays, Sundays and holidays ("2006-01-02").
func paymentDelayDays(sold, paid time.Time, business bool, holidays map[string]bool) int {
	const day = 24 * time.Hour
	from, to := sold.UTC().Truncate(day), paid.UTC().Truncate(day)
	if !to.After(from) {
		return 0
	}
	if !business {
		return int(to.Sub(from) / day)
	}
	days := 0
	for d := from.Add(day); !d.After(to); d = d.Add(day) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday && !holidays[calendarDate(d)] {
			days++
		}
	}
	return days
}
