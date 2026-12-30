package reconciliation

// Terms that change over time or with the number of installments.
//
// One payment method may then have several lines in the contract. Which one
// applies to a sale depends on when it was made and in how many parts, and when
// either is not certain the sale is left unchecked.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	reasonNoSaleDate     = "sem a data da venda para saber a vigência"
	reasonOutOfTerm      = "fora da vigência do contrato"
	reasonNoInstallments = "número de parcelas não informado"
	reasonInstallmentOut = "parcelamento fora do contrato"
)

// maxInstallments stands for "no upper limit".
const maxInstallments = 99

var (
	// parcela 2/6, parc. 2 de 6
	parcelOf = regexp.MustCompile(`\bparc(?:ela)?\.?\s*(\d{1,2})\s*(?:/|de)\s*(\d{1,2})\b`)
	// 6x, 6 vezes, em 6 parcelas
	parcelTimes = regexp.MustCompile(`\b(\d{1,2})\s*(?:x|vezes|parcelas)\b`)
	upfront     = regexp.MustCompile(`\ba vista\b`)
)

func (m *ContractMethod) setRange(from, to string, minN, maxN *int) error {
	for _, day := range []string{from, to} {
		if _, err := time.Parse("2006-01-02", day); day != "" && err != nil {
			return fmt.Errorf("vigência: %q não é uma data AAAA-MM-DD", day)
		}
	}
	if from != "" && to != "" && from > to {
		return fmt.Errorf("vigência: o início é depois do fim")
	}
	m.From, m.To = from, to
	if minN == nil && maxN == nil {
		return nil
	}
	m.MinInstallments, m.MaxInstallments = 1, maxInstallments
	if minN != nil {
		m.MinInstallments = *minN
	}
	if maxN != nil {
		m.MaxInstallments = *maxN
	}
	if m.MinInstallments < 1 || m.MaxInstallments > maxInstallments || m.MinInstallments > m.MaxInstallments {
		return fmt.Errorf("parcelas: use um intervalo entre 1 e %d", maxInstallments)
	}
	return nil
}

func (m ContractMethod) ranged() bool {
	return m.From != "" || m.To != "" || m.MinInstallments > 0
}

// clashes reports whether two lines of one method could both apply to a sale.
// Lines without any range are left as they were: they tie, and nothing is checked.
func (m ContractMethod) clashes(o ContractMethod) bool {
	if foldText(m.Name) != foldText(o.Name) || !m.ranged() && !o.ranged() {
		return false
	}
	dates := (m.To == "" || o.From == "" || o.From <= m.To) && (o.To == "" || m.From == "" || m.From <= o.To)
	parts := m.MinInstallments == 0 || o.MinInstallments == 0 ||
		o.MinInstallments <= m.MaxInstallments && m.MinInstallments <= o.MaxInstallments
	return dates && parts
}

// variantsFor lists the lines of the one method a description names: those
// tied on the longest term, if they are all of the same name and ranged.
func (c *Contract) variantsFor(description string) []int {
	text := foldText(description)
	var found []int
	length := 0
	for i, m := range c.Methods {
		longest := 0
		for _, term := range m.Terms {
			if n := utf8.RuneCountInString(term); n > longest && strings.Contains(text, term) {
				longest = n
			}
		}
		switch {
		case longest == 0 || longest < length:
		case longest > length:
			found, length = []int{i}, longest
		default:
			found = append(found, i)
		}
	}
	for _, i := range found {
		if len(found) > 1 && (!c.Methods[i].ranged() || foldText(c.Methods[i].Name) != foldText(c.Methods[found[0]].Name)) {
			return nil
		}
	}
	return found
}

// installmentsOf reads the number of installments, and whether the line is one
// of them rather than the whole sale.
func installmentsOf(description string) (total int, oneParcel bool) {
	text := foldText(description)
	if match := parcelOf.FindStringSubmatch(text); match != nil {
		total, _ = strconv.Atoi(match[2])
		return total, true
	}
	if match := parcelTimes.FindStringSubmatch(text); match != nil {
		total, _ = strconv.Atoi(match[1])
		return total, false
	}
	if upfront.MatchString(text) {
		return 1, false
	}
	return 0, false
}

// methodForSale picks the line that applies to one statement line. index is -1
// with a reason when the method is known but the line is not certain, and -1
// without one when the description names no method.
func (c *Contract) methodForSale(rec *Record, group *referenceGroup, pair *Pair, ledgerByID map[string]*Record,
	currency string, quality sourceQuality) (index int, variants []int, reason string) {
	variants = c.variantsFor(rec.Description)
	if len(variants) == 0 {
		return -1, nil, ""
	}
	if len(variants) == 1 && !c.Methods[variants[0]].ranged() {
		return variants[0], variants, ""
	}

	var sale *Record
	if pair != nil && pair.Status == PairMatched && (group == nil || group.sales <= 1) {
		sales := 0
		for _, id := range pair.InternalIDs {
			if entry := ledgerByID[id]; entry != nil && entry.Amount.Sign() > 0 {
				sale, sales = entry, sales+1
			}
		}
		if sales != 1 {
			sale = nil
		}
	}
	total, oneParcel := installmentsOf(rec.Description)
	if total == 0 && sale != nil {
		total, _ = installmentsOf(sale.Description)
	}

	var byParts []int
	for _, i := range variants {
		m := c.Methods[i]
		switch {
		case m.MinInstallments == 0:
		case total == 0:
			return -1, variants, reasonNoInstallments
		case total < m.MinInstallments || total > m.MaxInstallments:
			continue
		}
		byParts = append(byParts, i)
	}
	if len(byParts) == 0 {
		return -1, variants, reasonInstallmentOut
	}

	index = byParts[0]
	if len(byParts) > 1 || c.Methods[index].From != "" || c.Methods[index].To != "" {
		if sale == nil {
			return -1, variants, reasonNoSaleDate
		}
		onDay := func(day string) int {
			for _, i := range byParts {
				m := c.Methods[i]
				if (m.From == "" || day >= m.From) && (m.To == "" || day <= m.To) {
					return i
				}
			}
			return -1
		}
		utc, local := calendarDays(sale.OccurredAt, currency, quality.ledgerTimed)
		index = onDay(calendarDate(local))
		switch {
		case index != onDay(calendarDate(utc)):
			return -1, variants, reasonAmbiguousTime
		case index < 0:
			return -1, variants, reasonOutOfTerm
		}
	}
	// A fixed or minimum fee is per sale, so it cannot be split over one part.
	if m := c.Methods[index]; oneParcel && (m.Fixed.Sign() > 0 || m.Min.Sign() > 0) {
		return -1, variants, reasonInstallment
	}
	return index, variants, ""
}

func (c *Contract) anyTerm(variants []int) bool {
	for _, i := range variants {
		if c.Methods[i].TermDays != nil {
			return true
		}
	}
	return false
}
