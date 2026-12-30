package reconciliation

// What the pieces of a line in a PDF statement are: amounts, dates, labels and text.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	pdfStyleBR = "br"
	pdfStyleUS = "us"
)

// pdfAmount is an amount as printed. Only what has two decimals is one: they are what
// tells the decimal mark from the thousands mark without guessing.
type pdfAmount struct {
	cents  int64
	style  string
	signed bool
	// marked is set when D or C says the direction.
	marked bool
}

var (
	pdfAmountBR = regexp.MustCompile(`^(\d{1,3}(?:\.\d{3})+|\d+),(\d{2})$`)
	pdfAmountUS = regexp.MustCompile(`^(\d{1,3}(?:,\d{3})+|\d+)\.(\d{2})$`)
	pdfAmountAt = regexp.MustCompile(`^([-+]?)(?:R\$)?([-+]?)(\(?)(?:R\$)?([\d.,]+)(\)?)([-+]|\([-+]\))?(D|C|DB|CR)?$`)
	// pdfSeparators drops all that is not a digit or a sign.
	pdfSeparators = strings.NewReplacer(".", "", ",", "", "(", "", ")", "")
	pdfDashes     = strings.NewReplacer("−", "-", "–", "-", "—", "-", "\u00a0", "", "\u2009", "", "\u202f", "")
)

// parsePDFAmount reads an amount written with no spaces. One with two signs, or with a
// sign that contradicts its D or C, is not an amount.
func parsePDFAmount(text string) (pdfAmount, bool) {
	m := pdfAmountAt.FindStringSubmatch(pdfDashes.Replace(text))
	if m == nil || (m[3] == "") != (m[5] == "") {
		return pdfAmount{}, false
	}
	a := pdfAmount{style: pdfStyleBR}
	number := pdfAmountBR.FindStringSubmatch(m[4])
	if number == nil {
		a.style = pdfStyleUS
		if number = pdfAmountUS.FindStringSubmatch(m[4]); number == nil {
			return pdfAmount{}, false
		}
	}
	digits := pdfSeparators.Replace(number[1]) + number[2]
	cents, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || len(digits) > 13 {
		return pdfAmount{}, false
	}
	signs := pdfSeparators.Replace(m[1] + m[2] + m[6])
	if m[3] != "" {
		signs += "-"
	}
	if len(signs) > 1 {
		return pdfAmount{}, false
	}
	debit := strings.HasPrefix(m[7], "D")
	a.marked = m[7] != ""
	if a.marked && signs != "" && debit != (signs == "-") {
		return pdfAmount{}, false
	}
	a.signed = signs != "" || a.marked
	if debit || signs == "-" {
		cents = -cents
	}
	a.cents = cents
	return a, true
}

// plainCents writes an amount as the CSV the parser reads.
func plainCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// pdfCell is a piece of a line that stands on its own.
type pdfCell struct {
	text   string
	x0, x1 float64
	amount *pdfAmount
}

// pdfJoin is the widest space between two words of one text, in letter sizes. A
// typewriter font has the widest one, 0.6.
const pdfJoin = 0.65

// pdfMaxAmountText is longer than any amount with its sign and currency.
const pdfMaxAmountText = 40

type pdfAmountSpan struct {
	from, to int // words
	x0, x1   float64
	amount   pdfAmount
}

// amountsIn finds the amounts of a line, with the sign, the currency and the D or C that
// may stand apart from the number.
func amountsIn(words []pdfWord) []pdfAmountSpan {
	var out []pdfAmountSpan
	for i := 0; i < len(words); {
		if !strings.ContainsAny(words[i].text[:1], "0123456789-+(R\xe2") {
			i++ // no amount begins like this
			continue
		}
		found := pdfAmountSpan{to: i}
		text := ""
		for j := i; j < min(i+5, len(words)); j++ {
			if j > i {
				gap := (words[j].x0 - words[j-1].x1) / words[j].size
				near := gap <= pdfJoin
				currency := strings.HasSuffix(words[j-1].text, "R$")
				direction := slices.Contains([]string{"D", "C", "DB", "CR"}, words[j].text)
				if isPDFDigit(words[j-1].text[len(words[j-1].text)-1]) && isPDFDigit(words[j].text[0]) {
					break // a number is never two words
				}
				if !near && !(currency && gap <= 12) && !(direction && gap <= 8) {
					break
				}
			}
			if text += words[j].text; len(text) > pdfMaxAmountText {
				break
			}
			if a, ok := parsePDFAmount(text); ok {
				x1 := words[j].x1
				if a.marked && found.to > i {
					// The mark may have a column of its own.
					x1 = found.x1
				}
				found = pdfAmountSpan{from: i, to: j + 1, x0: words[i].x0, x1: x1, amount: a}
			}
		}
		if found.to == i {
			i++
			continue
		}
		out = append(out, found)
		i = found.to
	}
	return out
}

func isPDFDigit(c byte) bool { return c >= '0' && c <= '9' }

func wordsText(words []pdfWord) string {
	texts := make([]string, len(words))
	for i, w := range words {
		texts[i] = w.text
	}
	return strings.Join(texts, " ")
}

// cells splits a line of a table. A text also ends where a column begins, given by
// starts. An amount beside a word is part of the text: "TARIFA 12,50 NO MÊS".
func (l pdfLine) cells(starts []float64) []pdfCell {
	var out []pdfCell
	amounts := l.amounts
	near := func(i int) bool {
		return i > 0 && i < len(l.words) && l.words[i].x0-l.words[i-1].x1 <= pdfJoin*l.words[i].size
	}
	taken := make([]bool, len(l.words))
	for _, a := range amounts {
		for i := a.from; i < a.to; i++ {
			taken[i] = true
		}
	}
	inAmount := func(i int) bool { return taken[i] }
	begins := func(i int) bool {
		return slices.ContainsFunc(starts, func(x float64) bool { return x-1.5 < l.words[i].x0 && l.words[i].x0 < x+1.5 })
	}
	standing := map[int]pdfAmountSpan{}
	for _, a := range amounts {
		if near(a.from) && !inAmount(a.from-1) && !begins(a.from) || near(a.to) && !inAmount(a.to) && !begins(a.to) {
			continue
		}
		standing[a.from] = a
	}
	for i, open := 0, false; i < len(l.words); {
		if a, ok := standing[i]; ok {
			out = append(out, pdfCell{text: wordsText(l.words[a.from:a.to]), x0: a.x0, x1: a.x1, amount: &a.amount})
			i, open = a.to, false
			continue
		}
		w := l.words[i]
		if open && near(i) && !begins(i) && !(i == 1 && isPDFDate(l.words[0].text)) {
			last := &out[len(out)-1]
			last.text, last.x1 = last.text+" "+w.text, w.x1
		} else {
			out = append(out, pdfCell{text: w.text, x0: w.x0, x1: w.x1})
		}
		i, open = i+1, true
	}
	return out
}

func isPDFDash(text string) bool { return strings.Trim(pdfDashes.Replace(text), "- ") == "" }

var (
	pdfDateText = regexp.MustCompile(`^(0[1-9]|[12]\d|3[01])(?:/(0[1-9]|1[0-2])(?:/(\d{4}|\d{2}))?|[.-](0[1-9]|1[0-2])[.-](\d{4}))$|^(\d{4})-(\d{2})-(\d{2})$`)
	// pdfDateStart is a date with anything after it.
	pdfDateStart = regexp.MustCompile(`^\d{2}[/.-]\d{2}`)
	pdfTimeText  = regexp.MustCompile(`^\d{2}:\d{2}(:\d{2})?h?$`)
	pdfPeriod    = regexp.MustCompile(`(\d{2}/\d{2}/\d{4})\s*(?:a|à|até|-|–)\s*(\d{2}/\d{2}/\d{4})`)
)

func isPDFDate(text string) bool { return pdfDateText.MatchString(text) }

// startsWithDate reports whether a line opens as a movement does.
func (l pdfLine) startsWithDate() bool { return len(l.words) > 0 && isPDFDate(l.words[0].text) }

// pdfYears gives a year to the dates printed without one.
type pdfYears struct{ from, to time.Time }

var (
	pdfPeriodNames = wordSet("periodo extrato movimentacao movimentacoes lancamentos")
	pdfPeriodWords = wordSet("periodo extrato movimentacao movimentacoes lancamentos conta corrente consulta consultado referencia data mes por no na do da de entre")
)

// namesPeriod reports whether a text only announces the period of the statement. That of
// a comparison, or of a year accumulated, is another.
func namesPeriod(text string) bool {
	if len(text) > 200 {
		return false
	}
	words := strings.FieldsFunc(balanceAccentReplacer.Replace(strings.ToLower(text)), func(r rune) bool { return !unicode.IsLetter(r) })
	return slices.ContainsFunc(words, func(w string) bool { return pdfPeriodNames[w] }) &&
		!slices.ContainsFunc(words, func(w string) bool { return !pdfPeriodWords[w] })
}

// pdfPeriodOf finds the one period the file says it covers.
func pdfPeriodOf(pages []pdfPage) (years pdfYears) {
	for _, page := range pages {
		for _, line := range page.lines {
			text := wordsText(line.words)
			for _, at := range pdfPeriod.FindAllStringSubmatchIndex(text, -1) {
				if !namesPeriod(text[:at[0]]) {
					continue
				}
				from, err1 := time.Parse("02/01/2006", text[at[2]:at[3]])
				to, err2 := time.Parse("02/01/2006", text[at[4]:at[5]])
				if err1 != nil || err2 != nil || to.Before(from) || !to.Before(from.AddDate(1, 0, 0)) {
					continue
				}
				if !years.from.IsZero() && (!years.from.Equal(from) || !years.to.Equal(to)) {
					return pdfYears{}
				}
				years = pdfYears{from, to}
			}
		}
	}
	return years
}

// date reads the text of a date column: a date, and the time some banks put beside it.
func (y pdfYears) date(text string) (time.Time, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || len(fields) > 2 || len(fields) == 2 && !pdfTimeText.MatchString(fields[1]) {
		return time.Time{}, false
	}
	m := pdfDateText.FindStringSubmatch(fields[0])
	if m == nil {
		return time.Time{}, false
	}
	day, month, year := m[1], m[2]+m[4], m[3]+m[5]
	if m[6] != "" {
		day, month, year = m[8], m[7], m[6]
	}
	switch len(year) {
	case 2:
		year = "20" + year
	case 0:
		for at := y.from.Year(); !y.from.IsZero() && at <= y.to.Year(); at++ {
			t, err := time.Parse("02/01/2006", fmt.Sprintf("%s/%s/%d", day, month, at))
			if err == nil && !t.Before(y.from) && !t.After(y.to) {
				return t, true
			}
		}
		return time.Time{}, false
	}
	t, err := time.Parse("02/01/2006", day+"/"+month+"/"+year)
	return t, err == nil
}

type pdfKind int

const (
	// pdfNone is a text that is no label.
	pdfNone pdfKind = iota
	pdfMovement
	// pdfPoint is the balance at one place of the statement.
	pdfPoint
	pdfOpening
	pdfFinal
	pdfCredits
	pdfDebits
	// pdfOther is the label of something else, such as the limit or a subtotal.
	pdfOther
	// pdfBreak is a header under rows of the same page.
	pdfBreak
)

var (
	pdfTotalWords  = wordSet("total totais geral de do da dos das no na periodo mes dia r$ credito creditos debito debitos entrada entradas saida saidas lancamentos")
	pdfCreditWords = []string{"creditos", "entradas"}
	pdfDebitWords  = []string{"debitos", "saidas"}
)

// labelKind says what the amount beside a text is, when the text is only a label.
func labelKind(text string) pdfKind {
	folded := balanceAccentReplacer.Replace(strings.ToLower(text))
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(folded, w) })
	}
	if isBalanceSummary(text) {
		switch {
		case has("anterior", "inicial", "abertura"):
			return pdfOpening
		case has(" dia"):
			return pdfPoint
		case has("final", "fechamento"):
			return pdfFinal
		case has("disponivel", "bloqueado", "total", "consolidado"):
			return pdfOther
		}
		return pdfPoint
	}
	words := strings.FieldsFunc(folded, func(r rune) bool { return strings.ContainsRune(" .:()+-=–−*", r) })
	total := slices.Contains(words, "total") || slices.Contains(words, "totais")
	credits := slices.ContainsFunc(words, func(w string) bool {
		return slices.Contains(pdfCreditWords, w) || total && (w == "credito" || w == "entrada")
	})
	debits := slices.ContainsFunc(words, func(w string) bool {
		return slices.Contains(pdfDebitWords, w) || total && (w == "debito" || w == "saida")
	})
	switch {
	case len(words) == 0, slices.ContainsFunc(words, func(w string) bool { return !pdfTotalWords[w] }), !total && !credits && !debits:
		return pdfNone
	case credits == debits, slices.Contains(words, "dia"):
		return pdfOther
	case credits:
		return pdfCredits
	}
	return pdfDebits
}
