package reconciliation

// The names above the columns of a PDF statement.

import (
	"cmp"
	"slices"
	"strings"
)

// pdfHeaderNames are names seen in printed statements that files do not use.
var pdfHeaderNames = map[string]string{
	"lancamentos": "lancamento", "historicos": "historico", "movimentacao": "historico", "movimentacoes": "historico", "movimento": "historico",
	"valor_do": "valor", "valor_do_lancamento": "valor", "valor_lancamento": "valor", "valor_da_operacao": "valor", "data_do": "data", "data_da": "data",
	"data_mov": "data", "data_movimentacao": "data", "docto": "documento", "n_docto": "documento", "nr_documento": "documento",
}

// pdfHeader is a header that begins at a line, and how many it takes.
type pdfHeader struct {
	columns []pdfColumn
	lines   int
}

// headersOf finds the headers of a page. The names of narrow columns may wrap, and the
// others are then centered between their lines.
func (t *pdfTable) headersOf(lines []pdfLine) []pdfHeader {
	out := make([]pdfHeader, len(lines))
	for i := 0; i < len(lines); i++ {
		t.mustGoOn()
		var cells []pdfCell
		for n := 1; n <= 4 && i+n <= len(lines); n++ {
			line := lines[i+n-1]
			if n > 1 && lines[i+n-2].y-line.y > pdfLeading*line.words[0].size || len(line.amounts) > 0 {
				break
			}
			cells = stackCells(cells, line.cells(nil))
			if columns := t.columnsOf(cells); columns != nil {
				// A title close above is not part of it, and with it the header would
				// not be the same on the next page.
				if n > 1 && t.columnsOf(stackLines(lines[i+1:i+n])) != nil {
					break
				}
				out[i] = pdfHeader{columns, n}
				i += n - 1
				break
			}
		}
	}
	return out
}

func stackLines(lines []pdfLine) (cells []pdfCell) {
	for _, line := range lines {
		cells = stackCells(cells, line.cells(nil))
	}
	return cells
}

// stackCells adds a line to the names above it.
func stackCells(names, line []pdfCell) []pdfCell {
	names = slices.Clone(names)
	for _, cell := range line {
		over := slices.IndexFunc(names, func(n pdfCell) bool { return min(n.x1, cell.x1)-max(n.x0, cell.x0) > 0.5 })
		if over < 0 {
			names = append(names, cell)
			continue
		}
		n := &names[over]
		n.text, n.x0, n.x1 = n.text+" "+cell.text, min(n.x0, cell.x0), max(n.x1, cell.x1)
	}
	slices.SortFunc(names, func(a, b pdfCell) int { return cmp.Compare(a.x0, b.x0) })
	return names
}

// columnsOf reads cells as the names of the columns, or returns nil. They need a date, a
// description and an amount.
func (t *pdfTable) columnsOf(cells []pdfCell) []pdfColumn {
	if len(cells) < 3 {
		return nil
	}
	names := make([]string, len(cells))
	columns := make([]pdfColumn, len(cells))
	balance := -1
	for i, cell := range cells {
		name := normalizeHeader(cell.text)
		names[i] = cell.text
		for _, suffix := range []string{"_em_reais", "_em_r", "_r", "_rs"} {
			if short, ok := strings.CutSuffix(name, suffix); ok {
				name, names[i] = short, short
				break
			}
		}
		if known, ok := pdfHeaderNames[name]; ok && !mapsPDFColumn(t.fieldMap, cell.text) {
			names[i] = known
		}
		if name == "saldo" || name == "balance" || strings.HasPrefix(name, "saldo_") && balance < 0 {
			if balance >= 0 && columns[balance].name == "saldo" {
				return nil
			}
			balance = i
		}
		columns[i] = pdfColumn{name: name, x0: cell.x0, x1: cell.x1}
	}
	index, _ := resolveCSVHeader(names, t.fieldMap)
	set := func(field string, role pdfRole) bool {
		i, ok := index[field]
		if ok {
			columns[i].role = role
		}
		return ok
	}
	if !set(FieldDate, roleDate) || !set(FieldDescription, roleDescription) {
		return nil
	}
	if !set(FieldReference, roleDocument) {
		set(FieldExternalID, roleDocument)
	}
	if !set(FieldAmount, roleValue) {
		credit, debit, ok := creditDebitColumns(names, t.fieldMap)
		if !ok {
			return nil
		}
		columns[credit].role, columns[debit].role = roleCredit, roleDebit
	}
	if balance >= 0 && columns[balance].role == roleOther {
		columns[balance].role = roleBalance
	}
	return columns
}

func mapsPDFColumn(fieldMap map[string]string, text string) bool {
	for _, column := range fieldMap {
		if normalizeHeader(column) == normalizeHeader(text) {
			return true
		}
	}
	return false
}
