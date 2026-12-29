package reconciliation

// From the lines of a table to its rows. The amounts say where the rows are. The text of
// a row may take several lines, below the amounts or centered on them.

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// pdfRow is a row being put together.
type pdfRow struct {
	y, size float64
	amounts map[pdfRole]pdfAmount
	texts   map[pdfRole][]string
}

// pdfText is one line of one column.
type pdfText struct {
	y, size float64
	text    string
	row     int // the one it is level with, or -1
}

const (
	// pdfLevel is how far apart two baselines of one line may be, in letter sizes.
	pdfLevel = 0.35
	// pdfLeading is the widest distance between two lines of one text.
	pdfLeading = 1.65
	// pdfApart is the widest distance to a line that still goes on with the text above.
	pdfApart = 2.2
)

func (t *pdfTable) readRegion(region *pdfRegion) error {
	layout, page := region.layout, region.page
	type parts struct {
		line  pdfLine
		cells []pdfCell
	}
	lines := make([]parts, len(region.lines))
	var rows []*pdfRow
	for i, line := range region.lines {
		lines[i] = parts{line, line.cells(layout.starts)}
		if !slices.ContainsFunc(lines[i].cells, layout.isMoney) {
			continue
		}
		size := line.words[0].size
		if n := len(rows); n == 0 || rows[n-1].y-line.y > pdfLevel*size {
			rows = append(rows, &pdfRow{y: line.y, size: size, amounts: map[pdfRole]pdfAmount{}, texts: map[pdfRole][]string{}})
		}
	}

	columns := map[pdfRole][]pdfText{}
	for _, l := range lines {
		size := l.line.words[0].size
		level := slices.IndexFunc(rows, func(r *pdfRow) bool { return math.Abs(r.y-l.line.y) <= pdfLevel*max(size, r.size) })
		if level < 0 {
			if err := layout.looseLine(page, l.line, l.cells, columns); err != nil {
				return err
			}
			continue
		}
		row := rows[level]
		for _, cell := range l.cells {
			switch role, ok := layout.roleOf(cell); {
			case isPDFDash(cell.text):
			case !ok, role.money() && cell.amount == nil:
				return noPDFTable(page, "a row has something under the amounts, or between two columns, that was not understood")
			case role.money():
				if _, twice := row.amounts[role]; twice {
					return noPDFTable(page, "a row has two amounts in one column")
				}
				row.amounts[role] = *cell.amount
			case role == roleDate:
				row.texts[role] = append(row.texts[role], cell.text)
			default:
				columns[role] = append(columns[role], pdfText{l.line.y, size, cell.text, level})
			}
		}
	}
	for _, role := range []pdfRole{roleDescription, roleDocument} {
		above, err := joinPDFTexts(page, columns[role], rows, role)
		if err != nil {
			return err
		}
		if role == roleDescription && region.headed {
			t.continueText(above)
		}
	}
	return t.addEntries(region, rows)
}

func (l *pdfLayout) isMoney(c pdfCell) bool {
	role, ok := l.roleOf(c)
	return c.amount != nil && ok && role.money()
}

// roleOf is the column a cell is in. It is not ok in none, or across two.
func (l *pdfLayout) roleOf(c pdfCell) (pdfRole, bool) {
	var found []pdfRole
	for _, columns := range [][]pdfColumn{l.money, l.text} {
		for _, column := range columns {
			if column.overlaps(c.x0, c.x1) {
				found = append(found, column.role)
			}
		}
	}
	if len(found) == 0 && l.underMoney(c) {
		return roleValue, true
	}
	if len(found) != 1 {
		return roleOther, false
	}
	return found[0], true
}

// looseLine reads a line that has no amounts: more text of a row, or something that is
// not of the table.
func (l *pdfLayout) looseLine(page int, line pdfLine, cells []pdfCell, columns map[pdfRole][]pdfText) error {
	type piece struct {
		role pdfRole
		text string
	}
	var pieces []piece
	foreign := false
	for _, cell := range cells {
		role, ok := l.roleOf(cell)
		switch {
		case isPDFDash(cell.text), role == roleDate && pdfTimeText.MatchString(cell.text):
		case !ok, role.money(), role == roleDate:
			foreign = true
		default:
			pieces = append(pieces, piece{role, cell.text})
		}
	}
	// What is left aside must not be a row that was not understood.
	text := wordsText(line.words)
	amounts := len(amountsIn(line.words))
	if foreign && (amounts > 0 || looksLikeMoney.MatchString(text) || strings.Contains(text, pdfUnreadable)) ||
		amounts > 1 || amounts > 0 && pdfDateStart.MatchString(text) {
		return noPDFTable(page, "a line with an amount was not understood")
	}
	if !foreign {
		for _, p := range pieces {
			columns[p.role] = append(columns[p.role], pdfText{line.y, line.words[0].size, p.text, -1})
		}
		return nil
	}
	if role, ok := l.roleOf(cells[0]); line.startsWithDate() && (role == roleDate || !ok) {
		return noPDFTable(page, "there is a date with no amount beside it")
	}
	return nil
}

// joinPDFTexts gives the lines of a column to the rows. It returns those above the first
// row, which may go on with the last row of the page before.
func joinPDFTexts(page int, texts []pdfText, rows []*pdfRow, role pdfRole) (above []string, err error) {
	give := func(row int, lines ...pdfText) {
		for _, line := range lines {
			rows[row].texts[role] = append(rows[row].texts[role], line.text)
		}
	}
	unclear := noPDFTable(page, "it is not clear to which row a text belongs")
	last := math.Inf(1)
	for len(texts) > 0 {
		n := 1
		for n < len(texts) && texts[n-1].y-texts[n].y <= pdfLeading*texts[n].size {
			n++
		}
		block := texts[:n]
		texts = texts[n:]
		top, bottom := block[0], block[n-1]
		before := last
		last = bottom.y

		// The rows beside the block, and which of them have a line of it.
		var beside, level []int
		for i, row := range rows {
			if slices.ContainsFunc(block, func(t pdfText) bool { return t.row == i }) {
				level = append(level, i)
			} else if row.y < top.y && row.y > bottom.y {
				beside = append(beside, i)
			}
		}
		switch {
		case len(level) == 0 && len(beside) == 1:
			give(beside[0], block...)
		case len(level) == 1 && len(beside) == 0:
			give(level[0], block...)
		case len(level) > 1 && len(beside) == 0:
			current := -1
			for _, line := range block {
				if line.row >= 0 {
					current = line.row
				}
				if current < 0 {
					return nil, unclear
				}
				give(current, line)
			}
		case len(level)+len(beside) > 0:
			return nil, unclear
		default:
			previous := -1
			for i, row := range rows {
				if row.y > top.y {
					previous = i
				}
			}
			if previous < 0 && len(above) == 0 {
				for _, line := range block {
					above = append(above, line.text)
				}
			} else if previous >= 0 && before-top.y <= pdfApart*top.size {
				give(previous, block...)
			}
		}
	}
	return above, nil
}

// continueText adds to the last movement the text that crossed to the next page.
func (t *pdfTable) continueText(texts []string) {
	if n := len(t.entries); n > 0 && len(texts) > 0 && t.entries[n-1].kind == pdfMovement {
		e := &t.entries[n-1]
		e.description = strings.Join(append([]string{e.description}, texts...), " ")
	}
}

// addEntries turns the rows and the labels of a page into entries, from top to bottom.
func (t *pdfTable) addEntries(region *pdfRegion, rows []*pdfRow) error {
	labels := region.labels
	for _, row := range rows {
		for len(labels) > 0 && labels[0].y > row.y {
			t.entries = append(t.entries, labels[0].entry)
			labels = labels[1:]
		}
		entry, err := t.entryOf(region.page, row)
		if err != nil {
			return err
		}
		t.entries = append(t.entries, entry)
	}
	for _, label := range labels {
		t.entries = append(t.entries, label.entry)
	}
	return nil
}

func (t *pdfTable) entryOf(page int, row *pdfRow) (pdfEntry, error) {
	entry := pdfEntry{page: page,
		description: strings.Join(row.texts[roleDescription], " "), document: strings.Join(row.texts[roleDocument], " ")}
	printed := strings.Join(row.texts[roleDate], " ")
	var dated bool
	entry.date, dated = t.years.date(printed)
	balance, hasBalance := row.amounts[roleBalance]
	if hasBalance {
		t.balances = append(t.balances, balance)
	}
	value, hasValue := row.amounts[roleValue]

	kind := pdfNone
	if isBalanceSummary(entry.description) {
		kind = labelKind(entry.description)
	} else if entry.description == "" && hasBalance && len(row.amounts) == 1 {
		kind = pdfPoint
	}
	if len(row.texts[roleDate]) > 1 && !dated {
		return entry, noPDFTable(page, "a row has two dates")
	}
	if kind != pdfNone {
		// The balance may be in its own column or in that of the movements.
		switch {
		case hasBalance && (!hasValue || value.cents == 0 || value.cents == balance.cents):
			entry.amount = balance.cents
		case hasValue && !hasBalance:
			entry.amount = value.cents
		default:
			return entry, noPDFTable(page, "a balance line has two amounts")
		}
		entry.kind = kind
		return entry, nil
	}

	entry.kind = pdfMovement
	if entry.description == "" || strings.Contains(entry.description+entry.document, pdfUnreadable) {
		return entry, noPDFTable(page, "a row has no description that can be read")
	}
	if !dated && printed != "" {
		return entry, noPDFTable(page, "a date was not understood")
	}
	if !dated {
		date, ok := t.lastDate()
		if !ok {
			return entry, noPDFTable(page, "a row has no date")
		}
		entry.date, entry.undated = date, true
	}
	if hasBalance {
		entry.balance = &balance.cents
	}
	if hasValue {
		t.values = append(t.values, value)
		entry.amount = value.cents
		return entry, nil
	}
	// A dash or a zero fills the column that does not apply.
	for _, role := range []pdfRole{roleCredit, roleDebit} {
		if amount, ok := row.amounts[role]; ok {
			t.values = append(t.values, amount)
		}
	}
	credit, debit := row.amounts[roleCredit].cents, row.amounts[roleDebit].cents
	switch {
	case credit > 0 && debit == 0:
		entry.amount = credit
	case credit == 0 && debit != 0:
		entry.amount = -max(debit, -debit)
	default:
		return entry, noPDFTable(page, "a row does not have one amount")
	}
	return entry, nil
}

// lastDate is that of the row above, for statements that print each date once. The date
// of an opening balance is of the day before.
func (t *pdfTable) lastDate() (time.Time, bool) {
	for i := len(t.entries) - 1; i >= 0; i-- {
		if e := t.entries[i]; !e.outside && !e.date.IsZero() {
			return e.date, e.kind != pdfOpening
		}
	}
	return time.Time{}, false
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

// sameDating refuses a row with no date in a file that repeats the date on every row:
// there it was lost, and no balance would tell.
func (t *pdfTable) sameDating() error {
	var last *pdfEntry
	repeats, undated := false, 0
	for i := range t.entries {
		e := &t.entries[i]
		if e.kind != pdfMovement {
			continue
		}
		if e.undated && undated == 0 {
			undated = e.page
		}
		// Every page may begin with the date, whatever the last one ended with.
		repeats = repeats || last != nil && last.page == e.page && !e.undated && e.date.Equal(last.date)
		last = e
	}
	if repeats && undated > 0 {
		return noPDFTable(undated, "a row has no date")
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
