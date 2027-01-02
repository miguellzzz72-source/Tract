package reconciliation

// Files exported from a provider's own dashboard, where they differ from a bank
// statement. Column names come from the providers' published documentation:
//
//   - Mercado Pago, "Relatório de liberações": the balance, subtotal and total rows sit
//     among the movements and are told apart only by RECORD_TYPE. GROSS_AMOUNT is signed.
//   - Pagar.me, "Extrato": the gross amount is split in "Entrada bruta" and
//     "Saída bruta" (see creditDebitHeaders), next to the same pair after fees.
//
// Both sides of a sale are compared gross, as the API connectors do. What the provider
// kept is added up and stated in the report, never dropped in silence.

import (
	"fmt"
	"math/big"
	"strings"
)

// balanceRecordTypes are the RECORD_TYPE values of rows that repeat a balance. Any other
// value, known or not, is read as a movement: a row must never vanish for being new.
var balanceRecordTypes = map[string]bool{
	"initial_available_balance": true, "available_balance": true, "subtotal": true, "total": true,
}

// grossColumns are the names that hold an amount before fees, and netColumns the
// credit and debit pairs after them.
var (
	grossColumns = map[string]bool{"gross_amount": true, "entrada_bruta": true}
	netColumns   = [][2]string{{"net_credit_amount", "net_debit_amount"}, {"entrada_liquida", "saida_liquida"}}
)

// providerExport holds the positions of the columns no canonical field covers; -1 when
// the file has none.
type providerExport struct {
	recordType, sourceID, netCredit, netDebit int
}

func newProviderExport(header []string, index map[string]int) providerExport {
	at := make(map[string]int, len(header))
	for i, cell := range header {
		at[normalizeHeader(cell)] = i
	}
	find := func(name string) int {
		if i, ok := at[name]; ok {
			return i
		}
		return -1
	}
	p := providerExport{recordType: -1, sourceID: -1, netCredit: -1, netDebit: -1}
	if find("record_type") >= 0 && (find("net_credit_amount") >= 0 || find("gross_amount") >= 0) {
		p.recordType, p.sourceID = find("record_type"), find("source_id")
	}
	amount, ok := index[FieldAmount]
	if !ok {
		amount, ok = index[columnCredit]
	}
	if !ok || !grossColumns[normalizeHeader(header[amount])] {
		return p
	}
	for _, pair := range netColumns {
		if credit, debit := find(pair[0]), find(pair[1]); credit >= 0 && debit >= 0 {
			p.netCredit, p.netDebit = credit, debit
		}
	}
	return p
}

func cellAt(line []string, i int) string {
	if i < 0 || i >= len(line) {
		return ""
	}
	return strings.TrimSpace(line[i])
}

func (p providerExport) isBalance(line []string) bool {
	return balanceRecordTypes[strings.ToLower(cellAt(line, p.recordType))]
}

// describe adds the provider's own id to the description, where the matcher can find it
// when the book recorded that id instead of the order. It is not used as the row's
// identity: the documentation does not say it is unique per row.
func (p providerExport) describe(description string, line []string) string {
	return strings.TrimSpace(description + " " + cellAt(line, p.sourceID))
}

// deductions adds up what a file with gross and net columns says the provider kept.
// unread counts the rows whose net amount could not be read.
type deductions struct {
	total  *big.Int
	unread int
}

// add ignores a file without net columns.
func (d *deductions) add(p providerExport, line []string, gross *big.Int, opts ParseOptions) {
	if d == nil || p.netCredit < 0 {
		return
	}
	net := new(big.Int)
	for _, side := range []struct {
		at   int
		sign int64
	}{{p.netCredit, 1}, {p.netDebit, -1}} {
		raw := cellAt(line, side.at)
		if raw == "" || sanitizeNumeric(raw) == "-" {
			continue
		}
		value, err := ParseAmount(raw, opts.Precision, opts.AmountFormat)
		if err != nil {
			d.unread++
			return
		}
		value.Abs(value)
		net.Add(net, value.Mul(value, big.NewInt(side.sign)))
	}
	if d.total == nil {
		d.total = new(big.Int)
	}
	d.total.Add(d.total, new(big.Int).Sub(gross, net))
}

// note is the sentence for the report, or "" when there is nothing to say.
func (d *deductions) note(precision int, currency string, l Language) string {
	if d == nil || (d.unread == 0 && (d.total == nil || d.total.Sign() == 0)) {
		return ""
	}
	total := d.total
	if total == nil {
		total = new(big.Int)
	}
	text := fmt.Sprintf(l.T("Os valores deste arquivo foram lidos brutos. Tarifas e descontos do provedor somam %s e não entram na comparação."),
		l.Money(FormatAmount(total, precision), currency))
	if d.unread > 0 {
		text += l.T(" Em parte das linhas o valor líquido não pôde ser lido, então essa soma está incompleta.")
	}
	return text
}
