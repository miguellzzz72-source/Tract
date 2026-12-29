package reconciliation

// Finding the table of a PDF statement and its columns.
//
// A PDF has no table, only words with a place. The header says which columns there are,
// and where the words of the rows are says where each one is. Anything that could be a
// movement and does not fit refuses the file.

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// ErrPDFNoTable refuses a PDF whose movements could not be told from the rest.
var ErrPDFNoTable = errors.New("reconciliation: the table of movements in the PDF was not recognised")

func noPDFTable(page int, why string) error {
	return fmt.Errorf("%w (page %d: %s)", ErrPDFNoTable, page, why)
}

// No printed page comes near these. They keep a made-up one from costing hours.
const (
	pdfMaxLines = 1000
	pdfMaxWords = 200
)

type pdfRole int

const (
	roleOther pdfRole = iota
	roleDate
	roleDescription
	roleDocument
	roleValue
	roleCredit
	roleDebit
	roleBalance
)

func (r pdfRole) money() bool { return r >= roleValue }

// pdfColumn is a name of the header, or the space the contents of a column take.
type pdfColumn struct {
	role   pdfRole
	name   string
	x0, x1 float64
}

func (c pdfColumn) overlaps(x0, x1 float64) bool { return min(c.x1, x1)-max(c.x0, x0) > 0.5 }

func (c pdfColumn) distance(x0, x1 float64) float64 { return max(c.x0-x1, x0-c.x1, 0) }

// pdfLayout is a header and the rows printed under it, on every page where it has the
// same place.
type pdfLayout struct {
	header []pdfColumn
	starts []float64
	// money and text are where the contents of the rows were found to be.
	money, text []pdfColumn
	regions     []*pdfRegion
}

// pdfRegion is what one page has of the table.
type pdfRegion struct {
	page   int
	layout *pdfLayout
	// headed is false on a page that goes on with no header of its own.
	headed bool
	lines  []pdfLine
	labels []pdfLabel
}

// pdfLabel is a line that only says a balance or a total.
type pdfLabel struct {
	y     float64
	entry pdfEntry
}

// pdfEntry is a movement, or an amount the movements have to agree with.
type pdfEntry struct {
	kind pdfKind
	page int
	date time.Time
	// amount is that of the movement, or the balance or total printed.
	amount int64
	// balance is the one on the line of a movement.
	balance               *int64
	description, document string
	// outside marks what was printed above the table.
	outside bool
}

type pdfStatement struct{ entries []pdfEntry }

// readPDFTable reads the statement printed in the pages. fieldMap names columns the
// aliases do not cover, as for any other file.
func readPDFTable(pages [][]pdfLine, fieldMap map[string]string) (*pdfStatement, error) {
	t := &pdfTable{years: pdfPeriodOf(pages), fieldMap: fieldMap}
	for i, lines := range pages {
		if err := t.divide(i+1, lines); err != nil {
			return nil, err
		}
	}
	if len(t.layouts) == 0 {
		return nil, ErrPDFNoTable
	}
	for _, layout := range t.layouts {
		if err := layout.locate(); err != nil {
			return nil, err
		}
	}
	for _, region := range t.regions {
		if err := t.readRegion(region); err != nil {
			return nil, err
		}
	}
	if err := t.oneAccount(); err != nil {
		return nil, err
	}
	if err := t.sameNotation(); err != nil {
		return nil, err
	}
	return &pdfStatement{entries: t.entries}, nil
}

type pdfTable struct {
	years    pdfYears
	fieldMap map[string]string
	layouts  []*pdfLayout
	current  *pdfLayout
	regions  []*pdfRegion
	// closed is set by a total or a final balance under the movements, and reopened by a
	// header after it.
	closed, reopened bool
	entries          []pdfEntry
	// values and balances are how the amounts of each column were written.
	values, balances []pdfAmount
}

// divide separates the lines of a page into those of the table and the others.
func (t *pdfTable) divide(page int, lines []pdfLine) error {
	if len(lines) > pdfMaxLines || slices.ContainsFunc(lines, func(l pdfLine) bool { return len(l.words) > pdfMaxWords }) {
		return noPDFTable(page, "it has too much text")
	}
	headerAt := slices.IndexFunc(lines, func(l pdfLine) bool { return t.headerOf(l) != nil })
	var region *pdfRegion
	open := func(headed bool) {
		region = &pdfRegion{page: page, layout: t.current, headed: headed}
		t.current.regions = append(t.current.regions, region)
		t.regions = append(t.regions, region)
	}
	if headerAt < 0 && t.current != nil {
		open(false)
	}
	rows := false
	for i, line := range lines {
		if header := t.headerOf(line); header != nil {
			if err := t.enter(page, header); err != nil {
				return err
			}
			open(true)
			t.reopened = t.closed
			continue
		}
		outside := region == nil || i < headerAt
		labels := t.labelsOf(page, line, outside)
		if len(labels) > 0 {
			for _, label := range labels {
				if outside {
					if label.entry.kind != pdfPoint {
						t.entries = append(t.entries, label.entry)
					}
					continue
				}
				if t.closed && label.entry.kind == pdfPoint {
					continue
				}
				region.labels = append(region.labels, label)
				t.closed = t.closed || rows && label.entry.kind != pdfPoint && label.entry.kind != pdfOther
			}
			continue
		}
		if outside || t.closed {
			if (line.startsWithDate() || t.reopened) && len(amountsIn(line.words)) > 0 || t.closed && !rows && t.current.fits(line) {
				return noPDFTable(page, "there are movements outside the table")
			}
			continue
		}
		region.lines = append(region.lines, line)
		rows = rows || len(amountsIn(line.words)) > 0
	}
	return nil
}

// enter starts the table, or goes on with it under a repeated header.
func (t *pdfTable) enter(page int, header []pdfColumn) error {
	if len(t.layouts) > 0 {
		names := func(columns []pdfColumn) (out []string) {
			for _, c := range columns {
				out = append(out, c.name)
			}
			return out
		}
		if !slices.Equal(names(t.layouts[0].header), names(header)) {
			return noPDFTable(page, "there is a second table, with other columns")
		}
	}
	for _, layout := range t.layouts {
		if slices.EqualFunc(layout.header, header, func(a, b pdfColumn) bool { return math.Abs(a.x0-b.x0) < 3 && math.Abs(a.x1-b.x1) < 3 }) {
			t.current = layout
			return nil
		}
	}
	t.current = &pdfLayout{header: header}
	for _, column := range header {
		t.current.starts = append(t.current.starts, column.x0)
	}
	t.layouts = append(t.layouts, t.current)
	return nil
}

// pdfHeaderNames are names seen in printed statements that files do not use.
var pdfHeaderNames = map[string]string{
	"lancamentos": "lancamento", "historicos": "historico", "movimentacao": "historico", "movimentacoes": "historico", "movimento": "historico",
	"data_mov": "data", "data_movimentacao": "data", "docto": "documento", "n_docto": "documento", "nr_documento": "documento",
}

// headerOf reads a line as the names of the columns, or returns nil. It needs a date, a
// description and an amount.
func (t *pdfTable) headerOf(line pdfLine) []pdfColumn {
	if len(line.words) < 3 {
		return nil
	}
	cells := line.cells(nil)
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

// labelsOf reads a line made only of labels and their amounts. Outside the table each
// amount belongs to the text beside it; in the table, the whole line is one row.
func (t *pdfTable) labelsOf(page int, line pdfLine, outside bool) []pdfLabel {
	amounts := amountsIn(line.words)
	if len(amounts) == 0 || !outside && len(amounts) > 1 {
		return nil
	}
	var out []pdfLabel
	from := 0
	for _, a := range amounts {
		words := line.words[from:a.from]
		from = a.to
		if outside {
			for i := len(words) - 1; i > 0; i-- {
				if words[i].x0-words[i-1].x1 > pdfJoin*words[i].size {
					words = words[i:]
					break
				}
			}
		}
		var entry pdfEntry
		if len(words) > 0 && isPDFDate(words[0].text) && (outside || t.closed) {
			entry.date, _ = t.years.date(words[0].text)
			words = words[1:]
		}
		kind := labelKind(wordsText(words))
		if kind == pdfNone {
			if outside {
				continue
			}
			return nil
		}
		if !entry.date.IsZero() && kind >= pdfCredits {
			// With a date it may be a movement called "ENTRADAS".
			return nil
		}
		entry.kind, entry.page, entry.amount, entry.outside = kind, page, a.amount.cents, outside
		out = append(out, pdfLabel{y: line.y, entry: entry})
	}
	return out
}

// locate finds the space each column takes, from all the rows under the header. Two
// columns never share a place, so the words of one are apart from those of the others.
func (l *pdfLayout) locate() error {
	var money, text []pdfColumn
	page := l.regions[0].page
	for _, region := range l.regions {
		for _, line := range region.lines {
			cells := line.cells(l.starts)
			if !slices.ContainsFunc(cells, func(c pdfCell) bool { return c.amount != nil }) {
				continue
			}
			for _, c := range cells {
				switch {
				case c.amount != nil:
					money = append(money, pdfColumn{x0: c.x0, x1: c.x1})
				case !isPDFDash(c.text) && !l.underMoney(c):
					text = append(text, pdfColumn{x0: c.x0, x1: c.x1})
				}
			}
		}
	}
	for _, space := range joinPDFColumns(money) {
		over := l.headersOver(space)
		if len(over) > 1 {
			over = slices.DeleteFunc(over, func(c pdfColumn) bool { return !c.role.money() })
		}
		if len(over) != 1 {
			return noPDFTable(page, "the amounts are not under one column each")
		}
		if space.role = over[0].role; !space.role.money() {
			// Numbers that belong to a text, such as a document "12.34".
			text = append(text, space)
			continue
		}
		if slices.ContainsFunc(l.money, func(c pdfColumn) bool { return c.role == space.role }) {
			return noPDFTable(page, "the amounts are not under one column each")
		}
		l.money = append(l.money, space)
	}
	for _, column := range l.header {
		if !column.role.money() {
			text = append(text, pdfColumn{x0: column.x0, x1: column.x1})
		}
	}
	for _, space := range joinPDFColumns(text) {
		var over []pdfColumn
		for _, column := range l.headersOver(space) {
			if !column.role.money() {
				over = append(over, column)
			}
		}
		if len(over) != 1 {
			return noPDFTable(page, "two columns of text run into each other")
		}
		space.role = over[0].role
		l.text = append(l.text, space)
	}
	return nil
}

// headersOver returns the names above a space, or the nearest one.
func (l *pdfLayout) headersOver(space pdfColumn) []pdfColumn {
	var over []pdfColumn
	nearest := l.header[0]
	for _, column := range l.header {
		if column.overlaps(space.x0, space.x1) {
			over = append(over, column)
		}
		if column.distance(space.x0, space.x1) < nearest.distance(space.x0, space.x1) {
			nearest = column
		}
	}
	if len(over) == 0 {
		over = append(over, nearest)
	}
	return over
}

func (l *pdfLayout) underMoney(c pdfCell) bool {
	return slices.ContainsFunc(l.header, func(h pdfColumn) bool { return h.role.money() && h.overlaps(c.x0, c.x1) }) ||
		slices.ContainsFunc(l.money, func(m pdfColumn) bool { return m.overlaps(c.x0, c.x1) })
}

// fits reports whether a line has an amount under one of the columns of amounts.
func (l *pdfLayout) fits(line pdfLine) bool {
	return slices.ContainsFunc(line.cells(l.starts), func(c pdfCell) bool { return c.amount != nil && l.underMoney(c) })
}

// joinPDFColumns merges the spaces that overlap.
func joinPDFColumns(spaces []pdfColumn) []pdfColumn {
	slices.SortFunc(spaces, func(a, b pdfColumn) int {
		if a.x0 < b.x0 {
			return -1
		}
		return 1
	})
	var out []pdfColumn
	for _, s := range spaces {
		if n := len(out); n > 0 && s.x0 < out[n-1].x1 {
			out[n-1].x1 = max(out[n-1].x1, s.x1)
			continue
		}
		out = append(out, s)
	}
	return out
}

// oneAccount refuses a file with no movements, or with more of them after the line that
// ended the statement: that is another account, or a table of something else.
func (t *pdfTable) oneAccount() error {
	moved, ended := false, false
	for i, e := range t.entries {
		switch {
		case e.outside:
		case e.kind == pdfMovement && ended:
			return noPDFTable(e.page, "there are movements after the end of the statement")
		case e.kind == pdfMovement:
			moved = true
		case e.kind == pdfFinal, e.kind == pdfCredits, e.kind == pdfDebits:
			ended = moved
		case e.kind == pdfOpening && t.entries[max(i-1, 0)].page == e.page:
			// At the top of a page it is the balance carried from the last one.
			ended = moved
		}
	}
	if !moved {
		return fmt.Errorf("%w: it has no movements", ErrPDFNoTable)
	}
	return nil
}

// sameNotation refuses a file that writes its amounts in two ways. One amount with no D
// or C among others that have it has no known direction.
func (t *pdfTable) sameNotation() error {
	all := append(slices.Clone(t.values), t.balances...)
	for _, a := range all {
		if a.style != all[0].style {
			return fmt.Errorf("%w: the amounts are written in two ways", ErrPDFNoTable)
		}
	}
	for _, column := range [][]pdfAmount{t.values, t.balances} {
		marked := slices.ContainsFunc(column, func(a pdfAmount) bool { return a.marked })
		if marked && slices.ContainsFunc(column, func(a pdfAmount) bool { return !a.marked && a.cents != 0 }) {
			return fmt.Errorf("%w: some amounts have D or C and others do not", ErrPDFNoTable)
		}
	}
	return nil
}
