package reconciliation

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Columns of a file that has no single amount column. They are not canonical
// fields: a field map cannot name them, and a record never carries them.
const (
	columnCredit = "credit"
	columnDebit  = "debit"
)

// creditDebitHeaders are the header pairs, credit first, that split the amount
// in two columns. Each word is only trusted next to its own counterpart:
// "Entrada" on its own may be a date or a document.
var creditDebitHeaders = [][2]string{
	{"credito", "debito"}, {"creditos", "debitos"}, {"valor_credito", "valor_debito"},
	{"entrada", "saida"}, {"entradas", "saidas"}, {"valor_entrada", "valor_saida"},
	{"credit", "debit"}, {"credits", "debits"}, {"credit_amount", "debit_amount"},
	// Mercado Pago without its gross column, and Pagar.me: see provider_export.go.
	{"net_credit_amount", "net_debit_amount"}, {"entrada_bruta", "saida_bruta"},
}

// creditDebitColumns finds the pair in a header that has no amount column. It
// needs exactly one pair and nothing else that could be part of one: with two
// credit columns, picking either would be a guess about money. A field map that
// names the amount rules the pair out, even when its column is missing.
func creditDebitColumns(header []string, fieldMap map[string]string) (credit, debit int, ok bool) {
	if _, mapped := fieldMap[FieldAmount]; mapped {
		return 0, 0, false
	}
	credit, debit = -1, -1
	var creditPair, debitPair int
	for i, cell := range header {
		// "Crédito R$" is "Crédito (R$)", as "valor_r" is for the amount.
		name := strings.TrimSuffix(normalizeHeader(cell), "_r")
		for pair, names := range creditDebitHeaders {
			switch name {
			case names[0]:
				if credit >= 0 {
					return 0, 0, false
				}
				credit, creditPair = i, pair
			case names[1]:
				if debit >= 0 {
					return 0, 0, false
				}
				debit, debitPair = i, pair
			}
		}
	}
	return credit, debit, credit >= 0 && debit >= 0 && creditPair == debitPair
}

// isAccountingCredit reports whether a credit column is named by the accounting
// word, whose direction depends on whose books it is in, and not by "Entrada",
// which is money in on either side.
func isAccountingCredit(header string) bool {
	return strings.Contains(normalizeHeader(header), "credit")
}

// amountColumns lists the columns that hold money: the amount or, without one,
// the credit and debit pair. It is empty when the header has neither.
func amountColumns(header []string, fieldMap map[string]string) []int {
	if i, ok := mapCSVHeader(header, fieldMap)[FieldAmount]; ok {
		return []int{i}
	}
	if credit, debit, ok := creditDebitColumns(header, fieldMap); ok {
		return []int{credit, debit}
	}
	return nil
}

// parseCreditDebit reads the amount of a row that has a credit and a debit
// column: credit is money in, debit is money out. Exactly one must hold a value;
// the zero or dash some banks write in the other one is not a value. A bank may or
// may not sign the debit, so its sign changes nothing; a negative credit has no
// such reading and is refused.
func parseCreditDebit(get func(field string) (string, bool), opts ParseOptions) (*big.Int, error) {
	// parse returns an empty raw for a cell that holds no value.
	parse := func(column string) (raw string, amount *big.Int, err error) {
		raw, _ = get(column)
		raw = strings.TrimSpace(raw)
		if raw == "" || sanitizeNumeric(raw) == "-" {
			return "", nil, nil
		}
		amount, err = ParseAmount(raw, opts.Precision, opts.AmountFormat)
		if err == nil && amount.Sign() == 0 {
			return "", nil, nil
		}
		return raw, amount, err
	}
	rawCredit, credit, creditErr := parse(columnCredit)
	rawDebit, debit, debitErr := parse(columnDebit)

	// Ahead of anything else about the row: it condemns the file.
	for _, err := range []error{creditErr, debitErr} {
		var mismatch *AmountFormatError
		if errors.As(err, &mismatch) {
			return nil, err
		}
	}

	switch {
	case rawCredit == "" && rawDebit == "":
		return nil, fmt.Errorf("%w: credit and debit are both empty or zero", ErrEmptyValue)
	case rawCredit != "" && rawDebit != "":
		return nil, fmt.Errorf("%w: credit %q and debit %q are both filled", ErrAmountSign, rawCredit, rawDebit)
	case rawDebit != "":
		if debitErr != nil {
			return nil, debitErr
		}
		return debit.Neg(debit.Abs(debit)), nil
	case creditErr != nil:
		return nil, creditErr
	case credit.Sign() < 0:
		return nil, fmt.Errorf("%w: credit %q is negative", ErrAmountSign, rawCredit)
	default:
		return credit, nil
	}
}
