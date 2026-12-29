package reconciliation

// Column names made of two, as in "Histórico / Descrição" and "Documento / ID". They
// are read for the description, the reference and the date. A name with anything about
// money in it is not split: half of "Débito/Crédito" would be a guess about a sign.

import (
	"slices"
	"strings"
)

// timeWords may stand beside a date in a composite name.
var timeWords = map[string]bool{"hora": true, "horario": true, "time": true}

// resolveCSVHeader is mapCSVHeader plus the composite names, for the fields that
// neither the field map nor a plain name settled. composite holds the fields found that
// way.
func resolveCSVHeader(header []string, fieldMap map[string]string) (index map[string]int, composite map[string]bool) {
	index = mapCSVHeader(header, fieldMap)
	composite = map[string]bool{}
	taken := make(map[int]bool, len(index))
	for _, i := range index {
		taken[i] = true
	}
	for i, cell := range header {
		field := compositeField(cell)
		if field == "" || taken[i] {
			continue
		}
		if _, mapped := fieldMap[field]; mapped {
			continue
		}
		if _, found := index[field]; found {
			continue
		}
		index[field], composite[field] = i, true
	}
	return index, composite
}

// compositeField is the field a composite name stands for, or "". The id in "Documento
// / ID" is the document's: a transaction id is never taken from half a name.
func compositeField(cell string) string {
	parts := strings.Split(withoutQualifiers(cell), "/")
	if len(parts) < 2 {
		return ""
	}
	field, dates, others := "", 0, 0
	for _, part := range parts {
		name := normalizeHeader(part)
		switch {
		case isMoneyHeader(name):
			return ""
		case slices.Contains(fieldAliases[FieldDate], name):
			dates++
		case timeWords[name]:
		default:
			others++
			for _, candidate := range []string{FieldDescription, FieldReference} {
				if field == "" && slices.Contains(fieldAliases[candidate], name) {
					field = candidate
				}
			}
		}
	}
	if dates == 0 {
		return field
	}
	if others > 0 {
		return ""
	}
	return FieldDate
}

// isMoneyHeader reports whether a normalized name says how much, in what currency or in
// which direction.
func isMoneyHeader(name string) bool {
	for _, field := range []string{FieldAmount, FieldCurrency, FieldDirection} {
		if slices.Contains(fieldAliases[field], name) {
			return true
		}
	}
	return debitCreditWords[name] || ledgerIndicatorHeaders[strings.ReplaceAll(name, "_", "")] ||
		slices.ContainsFunc(creditDebitHeaders, func(pair [2]string) bool { return name == pair[0] || name == pair[1] })
}
