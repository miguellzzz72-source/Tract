package reconciliation

// From the lines of a table to its rows. The amounts say where the rows are. The text of
// a row may take several lines, below the amounts or centered on them.

import (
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
	line    int // of the region
}

const (
	// pdfLevel is how far apart two baselines of one line may be, in letter sizes.
	pdfLevel = 0.35
	// pdfLeading is the widest distance between two lines of one text.
	pdfLeading = 1.65
	// pdfApart is the widest distance to a line that still goes on with the text above.
	pdfApart = 2.2
)

// findRows finds the rows of a page and the text beside each one.
func (t *pdfTable) findRows(region *pdfRegion) error {
	layout, page := region.layout, region.page
	type parts struct {
		line  pdfLine
		cells []pdfCell
	}
	lines := make([]parts, len(region.lines))
	var rows []*pdfRow
	for i, line := range region.lines {
		t.mustGoOn()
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
	region.used = make([]bool, len(lines))
	for i, l := range lines {
		size := l.line.words[0].size
		level := slices.IndexFunc(rows, func(r *pdfRow) bool { return math.Abs(r.y-l.line.y) <= pdfLevel*max(size, r.size) })
		if level < 0 {
			if err := layout.looseLine(page, i, l.line, l.cells, columns); err != nil {
				return err
			}
			continue
		}
		row := rows[level]
		region.used[i] = true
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
				columns[role] = append(columns[role], pdfText{l.line.y, size, cell.text, level, i})
			}
		}
	}
	region.rows, region.columns = rows, columns
	for role, texts := range columns {
		for len(texts) > 0 {
			block := textBlock(texts)
			texts = texts[len(block):]
			if len(block) > 1 && slices.ContainsFunc(block, func(t pdfText) bool { return t.row >= 0 }) {
				if block[0].row < 0 {
					layout.above[role]++
				}
				if block[len(block)-1].row < 0 {
					layout.below[role]++
				}
			}
		}
	}
	return nil
}

// readRows puts the text of a page in its rows and the rows among the entries.
func (t *pdfTable) readRows(region *pdfRegion) error {
	t.mustGoOn()
	for _, role := range []pdfRole{roleDescription, roleDocument} {
		above, err := region.joinTexts(role)
		if err != nil {
			return err
		}
		if role == roleDescription && region.headed {
			t.continueText(above)
		}
	}
	for i, line := range region.lines {
		if !region.used[i] && len(line.amounts) == 0 {
			if err := t.numbering.read(region.page, line); err != nil {
				return err
			}
		}
	}
	if region.again {
		t.entries = append(t.entries, pdfEntry{kind: pdfBreak, page: region.page})
	}
	return t.addEntries(region, region.rows)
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
func (l *pdfLayout) looseLine(page, number int, line pdfLine, cells []pdfCell, columns map[pdfRole][]pdfText) error {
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
	amounts := len(line.amounts)
	if foreign && (amounts > 0 || looksLikeMoney.MatchString(text) || strings.Contains(text, pdfUnreadable)) ||
		amounts > 1 || amounts > 0 && pdfDateStart.MatchString(text) {
		return noPDFTable(page, "a line with an amount was not understood")
	}
	if !foreign {
		for _, p := range pieces {
			columns[p.role] = append(columns[p.role], pdfText{line.y, line.words[0].size, p.text, -1, number})
		}
		return nil
	}
	if role, ok := l.roleOf(cells[0]); line.startsWithDate() && (role == roleDate || !ok) {
		return noPDFTable(page, "there is a date with no amount beside it")
	}
	return nil
}

// textBlock is the lines at the start of a column that are close enough to be one text.
func textBlock(texts []pdfText) []pdfText {
	n := 1
	for n < len(texts) && texts[n-1].y-texts[n].y <= pdfLeading*texts[n].size {
		n++
	}
	return texts[:n]
}

// joinTexts gives the lines of a column to the rows. It returns those above the first
// row, which may go on with the last row of the page before.
func (region *pdfRegion) joinTexts(role pdfRole) (above []string, err error) {
	texts, rows := region.columns[role], region.rows
	give := func(row int, lines ...pdfText) {
		for _, line := range lines {
			rows[row].texts[role] = append(rows[row].texts[role], line.text)
			region.used[line.line] = true
		}
	}
	unclear := noPDFTable(region.page, "it is not clear to which row a text belongs")
	// nearer says whether what is between two lines goes with the upper one: the one it
	// is closer to or, at the same distance, the one the rest of the table points to.
	nearer := func(up, down float64) (upper, ok bool) {
		below, above := region.layout.below[role], region.layout.above[role]
		switch {
		case up < 0.9*down:
			return true, true
		case down < 0.9*up:
			return false, true
		}
		return below > 0, (below > 0) != (above > 0)
	}
	last := math.Inf(1)
	for len(texts) > 0 {
		block := textBlock(texts)
		texts = texts[len(block):]
		top, bottom := block[0], block[len(block)-1]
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
			for i := 0; i < len(block); {
				if block[i].row >= 0 {
					give(block[i].row, block[i])
					i++
					continue
				}
				end := i
				for end < len(block) && block[end].row < 0 {
					end++
				}
				// The lines of i to end are level with no row.
				to := 0
				switch {
				case i == 0:
					to = block[end].row
				case end == len(block):
					to = block[i-1].row
				default:
					upper, ok := nearer(block[i-1].y-block[i].y, block[end-1].y-block[end].y)
					if !ok {
						return nil, unclear
					}
					if to = block[end].row; upper {
						to = block[i-1].row
					}
				}
				give(to, block[i:end]...)
				i = end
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
					region.used[line.line] = true
				}
				continue
			}
			up := before - top.y
			if previous < 0 || up > pdfApart*top.size {
				continue
			}
			if previous+1 < len(rows) && bottom.y-rows[previous+1].y <= pdfApart*top.size {
				upper, ok := nearer(up, bottom.y-rows[previous+1].y)
				if !ok {
					return nil, unclear
				}
				if !upper {
					previous++
				}
			}
			give(previous, block...)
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
	for _, label := range labels {
		// A balance that is not of the account, in the column of the movements, may be one.
		role, _ := region.layout.roleOf(label.amount)
		if label.entry.kind == pdfOther && label.entry.amount != 0 && role != roleBalance && role.money() && (label.dated || !t.closed) {
			return noPDFTable(region.page, "a line may be a movement or a balance")
		}
	}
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
	if kind == pdfOther && slices.ContainsFunc([]pdfRole{roleValue, roleCredit, roleDebit}, func(r pdfRole) bool { return row.amounts[r].cents != 0 }) {
		return entry, noPDFTable(page, "a line may be a movement or a balance")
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

	if printed == "" && !slices.ContainsFunc([]pdfRole{roleValue, roleCredit, roleDebit, roleBalance}, func(r pdfRole) bool { return row.amounts[r].cents != 0 }) {
		// "Juros 0,00", among the rows or under them. There is no money in it.
		entry.kind = pdfOther
		return entry, nil
	}
	if m := pdfDateText.FindStringSubmatch(printed); m != nil && m[6] == "" {
		t.slashed, t.dayFirst = true, t.dayFirst || m[1] > "12"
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
