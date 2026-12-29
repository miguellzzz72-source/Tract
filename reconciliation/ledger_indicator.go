package reconciliation

// The column of a ledger file that marks each amount as debit or credit, which says
// which side of an account was written and not where the money went.

import (
	"slices"
	"strings"
)

// debitCreditWords are the marks an accounting indicator uses. "Entrada" and "+" are
// not among them: they mean the same on either side.
var debitCreditWords = map[string]bool{
	"d": true, "dr": true, "db": true, "deb": true, "debit": true, "debits": true, "debito": true, "debitos": true,
	"c": true, "cr": true, "cred": true, "credit": true, "credits": true, "credito": true, "creditos": true,
}

// isDebitCredit reports whether a cell says debit or credit and nothing else:
// "D", "Déb." and "D - Débito" do, "Cartão de crédito" does not.
func isDebitCredit(cell string) bool {
	words := strings.FieldsFunc(normalizeHeader(cell), func(r rune) bool { return r == '_' })
	for _, word := range words {
		if !debitCreditWords[word] {
			return false
		}
	}
	return len(words) > 0
}

// saysWhereMoneyWent reports whether a direction means the same in the books and
// on the bank's statement.
func saysWhereMoneyWent(direction string) bool {
	marker := strings.ToLower(strings.TrimSpace(direction))
	return (debitMarkers[marker] || creditMarkers[marker]) && !isDebitCredit(direction)
}

// ledgerIndicatorHeaders name an indicator column that has no alias, without the
// separators. An alias would change how statements are read, but ignoring the column
// in a ledger file stores every unsigned amount as money in.
var ledgerIndicatorHeaders = map[string]bool{
	"cd": true, "drcr": true, "crdr": true, "debcred": true, "creddeb": true,
	"debitocredito": true, "creditodebito": true, "debitcredit": true, "creditdebit": true,
	"indicador": true, "indicadordc": true, "naturezalancamento": true, "naturezadolancamento": true,
	"tipodelancamento": true, "tipodemovimento": true, "tipodetransacao": true,
}

// ledgerIndicator finds the rows of a ledger file whose direction is only told by a
// debit or credit mark.
type ledgerIndicator struct {
	// columns are all that may hold the mark. There can be more than the one read as
	// the direction: "Tipo" may say "Pix" beside a "D/C".
	columns []int
	// direction is the column read as the direction, or -1.
	direction int
}

// newLedgerIndicator returns one that finds nothing when the direction is mapped: that
// is the caller's word on how to read it, as long as it names a column the file has.
func newLedgerIndicator(header []string, index map[string]int, fieldMap map[string]string) ledgerIndicator {
	direction, found := index[FieldDirection]
	if _, mapped := fieldMap[FieldDirection]; mapped && found {
		return ledgerIndicator{}
	}
	if !found {
		direction = -1
	}
	var columns []int
	for i, cell := range header {
		name := normalizeHeader(cell)
		if slices.Contains(fieldAliases[FieldDirection], name) || ledgerIndicatorHeaders[strings.ReplaceAll(name, "_", "")] {
			columns = append(columns, i)
		}
	}
	return ledgerIndicator{columns: columns, direction: direction}
}

func (l ledgerIndicator) marks(line []string) bool {
	if l.direction >= 0 && l.direction < len(line) && saysWhereMoneyWent(line[l.direction]) {
		return false
	}
	return slices.ContainsFunc(l.columns, func(i int) bool { return i < len(line) && isDebitCredit(line[i]) })
}
