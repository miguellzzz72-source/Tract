package reconciliation

// What a statement as a whole must not have. The balances would still add up.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func checkPDFSize(pages []pdfPage) error {
	words := 0
	for i, page := range pages {
		if len(page.lines) > pdfMaxLines {
			return noPDFTable(i+1, "it has too much text")
		}
		for _, line := range page.lines {
			words += len(line.words)
			if len(line.words) > pdfMaxWords || slices.ContainsFunc(line.words, func(w pdfWord) bool { return len(w.text) > pdfMaxWordText }) {
				return noPDFTable(i+1, "it has too much text")
			}
		}
	}
	if words > pdfMaxAllWords {
		return ErrPDFTooLarge
	}
	return nil
}

var pdfPageNumber = regexp.MustCompile(`(?i)\b(?:p[áa]g(?:ina)?|page|folha|fls?)\b\s*\.?\s*:?\s*(\d{1,4})\s*(?:de|of|/)\s*(\d{1,4})\b`)

// checkPDFNumbering refuses a file that says it has pages which are not in it, or that
// has one of them twice.
func checkPDFNumbering(pages []pdfPage) error {
	at, total := map[int]int{}, 0
	numbered := 0
	for i, page := range pages {
		seen := 0
		for _, line := range page.lines {
			m := pdfPageNumber.FindStringSubmatch(wordsText(line.words))
			if m == nil {
				continue
			}
			number, _ := strconv.Atoi(m[1])
			of, _ := strconv.Atoi(m[2])
			if seen == number {
				continue
			}
			if seen != 0 || at[number] != 0 || total != 0 && of != total || number < 1 || number > of {
				return noPDFTable(i+1, "the numbers of the pages do not follow")
			}
			seen, total, at[number] = number, of, i+1
		}
		if seen != 0 {
			numbered++
		}
	}
	// Some pages may have no number, as a first one often does.
	if total-numbered > len(pages)-numbered {
		return noPDFTable(len(pages), fmt.Sprintf("the file has %d pages and says it has %d", len(pages), total))
	}
	return nil
}

var pdfAccount = regexp.MustCompile(`(?:\bconta|\bc/c|\bcc)\b(?:[\s:/.\-]|\b(?:corrente|poupanca|pagamento|digital|pj|pf|de|no|n|numero|e|agencia|ag)\b|º|°)*` +
	`(\d[\d.\-x]*(?:\s*/\s*\d[\d.\-x]*)*)`)

// sameAccount refuses the pages of another account. It looks at what is around the
// table: a description may name the account of someone else.
func (t *pdfTable) sameAccount(page int, line pdfLine) error {
	text := balanceAccentReplacer.Replace(strings.ToLower(wordsText(line.words)))
	for _, m := range pdfAccount.FindAllStringSubmatch(text, -1) {
		if pdfDateStart.MatchString(m[1]) {
			continue
		}
		parts := strings.Split(m[1], "/")
		number := strings.TrimLeft(strings.NewReplacer(".", "", "-", "", " ", "").Replace(parts[len(parts)-1]), "0")
		if len(number) < 4 {
			continue
		}
		if t.account != "" && t.account != number {
			return noPDFTable(page, "it has another account")
		}
		t.account = number
	}
	return nil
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
			ended = ended || moved
		case e.kind == pdfOpening:
			// At the top of a page it may be the balance carried from the last one. An
			// account that ended empty and one that begins empty look the same.
			ended = ended || moved && (t.entries[i-1].page == e.page || e.amount == 0)
		}
	}
	if !moved {
		return fmt.Errorf("%w: it has no movements", ErrPDFNoTable)
	}
	return nil
}

// noPageTwice refuses a page that is in the file twice. When its movements cancel out,
// the balances do not tell.
func (t *pdfTable) noPageTwice() error {
	seen := map[string]bool{}
	for _, region := range t.regions {
		var text strings.Builder
		rows := 0
		for _, line := range region.lines {
			if len(line.amounts) > 0 {
				rows++
				text.WriteString(wordsText(line.words) + "\n")
			}
		}
		if rows < 2 {
			continue
		}
		if seen[text.String()] {
			return noPDFTable(region.page, "it repeats the rows of another page")
		}
		seen[text.String()] = true
	}
	return nil
}

// sureDates refuses rows whose date is not certain. A statement may print each date only
// once, and then a row with none has the date above it, but only if the date is on the
// first row of its day. One centered beside the rows of the day is not, and no balance
// would tell. What shows it is a balance at the end of each day.
func (t *pdfTable) sureDates() error {
	var day []pdfEntry // the movements since the last date printed
	balanced := false  // whether a balance came after them
	repeats, undated := false, 0
	for _, e := range t.entries {
		if e.kind == pdfPoint && !e.outside {
			balanced = true
		}
		if e.kind != pdfMovement {
			continue
		}
		if e.undated {
			if balanced {
				return noPDFTable(e.page, "the first row of a day has no date")
			}
			if undated == 0 {
				undated = e.page
			}
			day = append(day, e)
			continue
		}
		if n := len(day); n > 0 {
			last := day[n-1]
			// Every page may begin with the date, whatever the last one ended with.
			repeats = repeats || last.page == e.page && e.date.Equal(last.date)
			closes := last.balance != nil && !slices.ContainsFunc(day[:n-1], func(d pdfEntry) bool { return d.balance != nil })
			if n > 1 && !e.date.Equal(last.date) && !balanced && !closes {
				return noPDFTable(e.page, "it is not clear on which row each date is")
			}
		}
		day, balanced = []pdfEntry{e}, false
	}
	if repeats && undated > 0 {
		return noPDFTable(undated, "a row has no date")
	}
	return nil
}

// sameNotation refuses a file that writes its amounts in two ways. One amount with no D
// or C among others that have it has no known direction. Amounts written as in dollars
// may come with the month before the day.
func (t *pdfTable) sameNotation() error {
	all := append(slices.Clone(t.values), t.balances...)
	for _, a := range all {
		if a.style != all[0].style {
			return fmt.Errorf("%w: the amounts are written in two ways", ErrPDFNoTable)
		}
	}
	if len(all) > 0 && all[0].style == pdfStyleUS && t.slashed && !t.dayFirst {
		return fmt.Errorf("%w: no date tells the day from the month", ErrPDFNoTable)
	}
	for _, column := range [][]pdfAmount{t.values, t.balances} {
		marked := slices.ContainsFunc(column, func(a pdfAmount) bool { return a.marked })
		if marked && slices.ContainsFunc(column, func(a pdfAmount) bool { return !a.marked && a.cents != 0 }) {
			return fmt.Errorf("%w: some amounts have D or C and others do not", ErrPDFNoTable)
		}
	}
	return nil
}
