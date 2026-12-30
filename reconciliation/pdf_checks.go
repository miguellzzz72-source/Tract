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
	words, text := 0, 0
	for i, page := range pages {
		if len(page.lines) > pdfMaxLines {
			return noPDFTable(i+1, "it has too much text")
		}
		for _, line := range page.lines {
			words += len(line.words)
			if len(line.words) > pdfMaxWords {
				return noPDFTable(i+1, "it has too much text")
			}
			for _, w := range line.words {
				if text += len(w.text); len(w.text) > pdfMaxWordText {
					return noPDFTable(i+1, "it has too much text")
				}
			}
		}
	}
	if words > pdfMaxAllWords || text > pdfMaxAllText {
		return ErrPDFTooLarge
	}
	return nil
}

var (
	pdfPageNumber = regexp.MustCompile(`(?i)\b(?:p[áa]g(?:ina)?|page|folha|fls?)\b\s*\.?\s*:?\s*(\d{1,4})\s*(?:de|of|/)\s*(\d{1,4})\b`)
	// pdfOnlyNumber is a line that is nothing but the number of the page.
	pdfOnlyNumber = regexp.MustCompile(`(?i)^(?:p[áa]gina|page)\s*:?\s*\d{1,4}\s*(?:de|of)\s*\d{1,4}$`)
)

// pdfNumbering is what the pages say of their numbers.
type pdfNumbering struct {
	at              map[int]int // the page each number is on
	total, numbered int
	last            int // the page that had the last number
}

// read looks for the number of the page in a line that is not of the table: "PAG 05/11"
// in a description is a payment.
func (n *pdfNumbering) read(page int, line pdfLine) error {
	m := pdfPageNumber.FindStringSubmatch(wordsText(line.words))
	if m == nil {
		return nil
	}
	number, _ := strconv.Atoi(m[1])
	of, _ := strconv.Atoi(m[2])
	if n.at[number] == page {
		return nil
	}
	if n.last == page || n.at[number] != 0 || n.total != 0 && of != n.total || number < 1 || number > of {
		return noPDFTable(page, "the numbers of the pages do not follow")
	}
	n.total, n.at[number], n.last = of, page, page
	n.numbered++
	return nil
}

// complete refuses a file that says it has pages which are not in it. Some may have no
// number, as a first one often does.
func (n *pdfNumbering) complete(pages int) error {
	if n.total-n.numbered > pages-n.numbered {
		return noPDFTable(pages, fmt.Sprintf("the file has %d pages and says it has %d", pages, n.total))
	}
	return nil
}

var (
	pdfAccountLabels = wordSet("conta contas cc conta-corrente")
	pdfAgencyLabels  = wordSet("ag agencia agencias")
	pdfAccountFiller = wordSet("corrente poupanca pagamento digital pj pf de no n nº n° numero - :")
	pdfAccountText   = regexp.MustCompile(`^\d[\d.\-]*x?$`)
)

// accountsIn finds the account numbers of a line. Each number is of the label before it,
// and in "Agência / Conta: 0001 / 12345-6" they come in the order of the labels.
func accountsIn(line pdfLine) (accounts []string) {
	text := strings.ReplaceAll(balanceAccentReplacer.Replace(strings.ToLower(wordsText(line.words))), "c/c", " cc ")
	var labels []bool // whether each label waiting for a number is of an account
	joined := false
	for _, word := range strings.Fields(strings.ReplaceAll(text, "/", " / ")) {
		word = strings.Trim(word, ".:;,()")
		account := pdfAccountLabels[word]
		switch {
		case account || pdfAgencyLabels[word]:
			if !joined {
				labels = nil
			}
			labels = append(labels, account)
		case pdfAccountText.MatchString(word):
			if len(labels) > 0 {
				if labels[0] && len(word) >= 4 {
					accounts = append(accounts, word)
				}
				labels = labels[1:]
			}
		case word != "" && word != "/" && word != "e" && !pdfAccountFiller[word]:
			labels = nil
		}
		joined = word == "/" || word == "e"
	}
	return accounts
}

// samePDFAccount compares two numbers, of which one may lack the check digit.
func samePDFAccount(a, b string) bool {
	plain := func(s string) string {
		return strings.TrimLeft(strings.NewReplacer(".", "", "-", "").Replace(s), "0")
	}
	short := func(s string) string {
		if i := strings.LastIndexByte(s, '-'); i > 0 && len(s)-i <= 3 {
			s = s[:i]
		}
		return plain(s)
	}
	return plain(a) == plain(b) || short(a) == plain(b) || plain(a) == short(b)
}

// sameAccount compares the accounts named above a table with those above the others. A
// page may name a savings account too; one of them has to be in all.
func (t *pdfTable) sameAccount(page int, lines []pdfLine) error {
	var named []string
	for _, line := range lines {
		if len(line.amounts) == 0 && len(named) < 20 {
			named = append(named, accountsIn(line)...)
		}
	}
	if len(named) == 0 {
		return nil
	}
	if t.accounts == nil {
		t.accounts = named
		return nil
	}
	t.accounts = slices.DeleteFunc(slices.Clone(t.accounts), func(a string) bool {
		return !slices.ContainsFunc(named, func(b string) bool { return samePDFAccount(a, b) })
	})
	if len(t.accounts) == 0 {
		return noPDFTable(page, "it has another account")
	}
	return nil
}

var (
	pdfLimitText = regexp.MustCompile(`^(limites?|cet|custo efetivo|cheque especial|taxas? de juros)\b`)
	pdfFeesText  = regexp.MustCompile(`^(tarifas|juros|encargos)\b`)
)

// informs reports whether a line under the end of the statement is one of those banks
// add to it: the limit of the account, its rates, the fees of the year. "Tarifas" and
// "Juros" are also names of movements, so not in the column of the movements.
func (l *pdfLayout) informs(line pdfLine) bool {
	if len(line.amounts) != 1 || line.startsWithDate() {
		return false
	}
	a := line.amounts[0]
	text := balanceAccentReplacer.Replace(strings.ToLower(wordsText(line.words[:a.from])))
	if pdfLimitText.MatchString(text) {
		return true
	}
	return pdfFeesText.MatchString(text) && !slices.ContainsFunc(l.headersOver(pdfColumn{x0: a.x0, x1: a.x1}), func(c pdfColumn) bool {
		return c.role.money() && c.role != roleBalance
	})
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
