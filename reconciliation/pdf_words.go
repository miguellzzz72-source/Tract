package reconciliation

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/miguellzzz72-source/tract/internal/pdftext"
	"golang.org/x/text/unicode/norm"
)

// pdfAmount is an amount written on a line, in cents. sign is zero when the file does not say.
type pdfAmount struct {
	cents       int64
	sign        int64
	left, right float64
}

// pdfDay is a date written on a line. year is zero when it is not there.
type pdfDay struct {
	day, month, year int
}

// pdfLine is a line with its dates and amounts taken apart from the rest of its words.
type pdfLine struct {
	pdftext.Line
	// plain is the whole line without accents, in lower case and with single spaces.
	plain   string
	amounts []pdfAmount
	// days are the dates at the beginning, and mentions all of them.
	days     []pdfDay
	mentions []pdfDay
	rest     []pdftext.Word
}

var (
	pdfNumber = regexp.MustCompile(`^([-−–+(]*)(?:R\$)?([-−–+]?)(\d{1,3}(?:\.\d{3})+|\d{1,12}),(\d{2})([-−–+)]*)([CDcd]?)\*?$`)
	// pdfLikeAmount is a number with cents that pdfNumber did not take.
	pdfLikeAmount = regexp.MustCompile(`\d[.,]\d{2}(?:\D|$)`)
	// pdfGlued is a date with the next word stuck to it.
	pdfGlued   = regexp.MustCompile(`^\d{2}[/.-]\d{2}[/.-]\d{2,4}[A-Za-z]`)
	pdfSign    = regexp.MustCompile(`^(?:\(?([-−–+])\)?(?:R\$)?|R\$([-−–+])?|([CDcd]))$`)
	pdfFull    = regexp.MustCompile(`^(\d{1,2})[/.-](\d{1,2})[/.-](\d{4}|\d{2})[,:]?$`)
	pdfISO     = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	pdfShort   = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})$`)
	pdfNamed   = regexp.MustCompile(`^(\d{1,2})[/.-]?([a-z]{3,9})\.?(?:[/.-]?(\d{4}|\d{2}))?[,:]?$`)
	pdfOrdinal = regexp.MustCompile(`^(\d{1,2})[oº°]?$`)
	pdfYear    = regexp.MustCompile(`^(\d{4})[,:]?$`)
)

var pdfMonths = map[string]int{"jan": 1, "fev": 2, "mar": 3, "abr": 4, "mai": 5, "jun": 6, "jul": 7, "ago": 8, "set": 9, "out": 10, "nov": 11, "dez": 12,
	"janeiro": 1, "fevereiro": 2, "marco": 3, "abril": 4, "maio": 5, "junho": 6, "julho": 7, "agosto": 8, "setembro": 9, "outubro": 10, "novembro": 11, "dezembro": 12}

func pdfPlain(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(text))
	return strings.Join(strings.Fields(text), " ")
}

func pdfWords(lines []pdftext.Line) []pdfLine {
	out := make([]pdfLine, len(lines))
	for i, l := range lines {
		out[i] = takeApart(l)
	}
	return out
}

func takeApart(l pdftext.Line) pdfLine {
	out := pdfLine{Line: l, plain: pdfPlain(l.Text())}
	// What is this close is one thing, like the sign and its number.
	near := func(a, b pdftext.Word) bool { return b.Left-a.Right < 1.2*l.Size }
	leading := true
	for i := 0; i < len(l.Words); {
		if day, n := readDay(l.Words[i:]); n > 0 {
			out.mentions = append(out.mentions, day)
			if leading {
				out.days = append(out.days, day)
			} else {
				out.rest = append(out.rest, l.Words[i:i+n]...)
			}
			i += n
			continue
		}
		if a, ok := readPDFAmount(l.Words[i].Text); ok {
			a.left, a.right = l.Words[i].Left, l.Words[i].Right
			for before := i - 1; before >= max(0, i-2) && a.sign == 0 && len(out.rest) > 0 && out.rest[len(out.rest)-1] == l.Words[before]; before-- {
				w := l.Words[before]
				m := pdfSign.FindStringSubmatch(w.Text)
				if m == nil || m[3] != "" || !near(w, l.Words[before+1]) {
					break
				}
				a.sign, a.left = signOf(m[1]+m[2]), w.Left
				out.rest = out.rest[:len(out.rest)-1]
			}
			if i++; i < len(l.Words) && a.sign == 0 && near(l.Words[i-1], l.Words[i]) {
				if m := pdfSign.FindStringSubmatch(l.Words[i].Text); m != nil && signOf(m[1]+m[3]) != 0 && !belongsToNext(l.Words, i) {
					a.sign, a.right = signOf(m[1]+m[3]), l.Words[i].Right
					i++
				}
			}
			out.amounts = append(out.amounts, a)
			leading = false
			continue
		}
		leading = leading && len(out.days) == 0 && len(out.rest) == 0 && isWeekday(l.Words[i].Text)
		if !leading {
			out.rest = append(out.rest, l.Words[i])
		}
		i++
	}
	return out
}

// belongsToNext says whether the sign at i is nearer to the amount after it than to the one
// before it.
func belongsToNext(words []pdftext.Word, i int) bool {
	if i+1 >= len(words) {
		return false
	}
	_, ok := readPDFAmount(words[i+1].Text)
	return ok && words[i+1].Left-words[i].Right < words[i].Left-words[i-1].Right
}

func isWeekday(w string) bool {
	switch strings.Trim(pdfPlain(w), ".,-") {
	case "seg", "ter", "qua", "qui", "sex", "sab", "dom", "segunda", "terca", "quarta", "quinta", "sexta", "sabado", "domingo",
		"segunda-feira", "terca-feira", "quarta-feira", "quinta-feira", "sexta-feira":
		return true
	}
	return false
}

func signOf(mark string) int64 {
	switch {
	case strings.ContainsAny(mark, "-−–(Dd"):
		return -1
	case strings.ContainsAny(mark, "+Cc"):
		return 1
	}
	return 0
}

func readPDFAmount(w string) (a pdfAmount, ok bool) {
	m := pdfNumber.FindStringSubmatch(w)
	if m == nil {
		return a, false
	}
	cents, err := strconv.ParseInt(strings.ReplaceAll(m[3], ".", "")+m[4], 10, 64)
	return pdfAmount{cents: cents, sign: signOf(m[1] + m[2] + m[5] + m[6])}, err == nil
}

// readDay reads a date at the beginning of words, and says how many it takes.
func readDay(words []pdftext.Word) (d pdfDay, n int) {
	number := func(s string) int {
		v, _ := strconv.Atoi(s)
		return v
	}
	year := func(s string) int {
		if len(s) == 2 {
			return 2000 + number(s)
		}
		return number(s)
	}
	first := pdfPlain(words[0].Text)
	if m := pdfFull.FindStringSubmatch(first); m != nil {
		d, n = pdfDay{number(m[1]), number(m[2]), year(m[3])}, 1
	} else if m := pdfISO.FindStringSubmatch(first); m != nil {
		d, n = pdfDay{number(m[3]), number(m[2]), number(m[1])}, 1
	} else if m := pdfShort.FindStringSubmatch(first); m != nil {
		d, n = pdfDay{day: number(m[1]), month: number(m[2])}, 1
	} else if m := pdfNamed.FindStringSubmatch(first); m != nil && pdfMonths[m[2]] > 0 {
		d, n = pdfDay{number(m[1]), pdfMonths[m[2]], year(m[3])}, 1
	} else if m := pdfOrdinal.FindStringSubmatch(first); m != nil {
		at := 1
		if at < len(words) && pdfPlain(words[at].Text) == "de" {
			at++
		}
		if at < len(words) {
			if month := pdfMonths[strings.Trim(pdfPlain(words[at].Text), ".,")]; month > 0 {
				d, n = pdfDay{day: number(m[1]), month: month}, at+1
			}
		}
	}
	if n > 0 && d.year == 0 {
		at := n
		if at < len(words) && pdfPlain(words[at].Text) == "de" {
			at++
		}
		if at < len(words) {
			if m := pdfYear.FindStringSubmatch(words[at].Text); m != nil && number(m[1]) > 1990 && number(m[1]) < 2100 {
				d.year, n = number(m[1]), at+1
			}
		}
	}
	// A day that does not exist, like 31/02, is not a date. Without a year, 29/02 may be one.
	check := d.year
	if check == 0 {
		check = 2024
	}
	if at := time.Date(check, time.Month(d.month), d.day, 0, 0, 0, 0, time.UTC); n == 0 || at.Day() != d.day || int(at.Month()) != d.month || check < 1990 || check > 2100 {
		return pdfDay{}, 0
	}
	return d, n
}

// pdfRange is the days a statement is about, from the dates with a year that it has.
type pdfRange struct{ from, to time.Time }

func (d pdfDay) in(year int) time.Time {
	return time.Date(year, time.Month(d.month), d.day, 0, 0, 0, 0, time.UTC)
}

func pdfPeriod(lines []pdfLine) pdfRange {
	span := func(only func(pdfLine) bool) (r pdfRange) {
		for _, l := range lines {
			if !only(l) {
				continue
			}
			for _, d := range l.mentions {
				if d.year == 0 {
					continue
				}
				if at := d.in(d.year); r.from.IsZero() {
					r = pdfRange{at, at}
				} else if at.Before(r.from) {
					r.from = at
				} else if at.After(r.to) {
					r.to = at
				}
			}
		}
		return r
	}
	named := span(func(l pdfLine) bool {
		return len(l.mentions) > 1 && (strings.Contains(l.plain, "periodo") || strings.Contains(l.plain, " a ") || strings.Contains(l.plain, " ate "))
	})
	if !named.from.IsZero() {
		return named
	}
	return span(func(pdfLine) bool { return true })
}

// date gives the day its year. With a period of over a year there are two, and no way to tell.
func (r pdfRange) date(d pdfDay) (time.Time, bool) {
	if d.year > 0 {
		return d.in(d.year), true
	}
	var found time.Time
	for year := r.from.Year(); !r.from.IsZero() && year <= r.to.Year(); year++ {
		at := d.in(year)
		if at.Month() != time.Month(d.month) || at.Before(r.from) || at.After(r.to) {
			continue
		}
		if !found.IsZero() {
			return time.Time{}, false
		}
		found = at
	}
	// The only date with a year may be the day the file was printed, a little after the
	// movements.
	if found.IsZero() && !r.to.IsZero() {
		for _, year := range []int{r.to.Year(), r.to.Year() - 1} {
			if at := d.in(year); !at.After(r.to) && r.to.Sub(at) < 200*24*time.Hour {
				return at, true
			}
		}
	}
	return found, !found.IsZero()
}

var pdfPageNumber = regexp.MustCompile(`^(?:.* )?(?:pagina|pag\.?|folha|fl\.?)[: ]*(\d{1,3}) ?(?:de|/) ?(\d{1,3})$`)

// missingPage is the first page that is not in a file whose pages say "1 de 3", or zero. It
// takes the number only from a line that has nothing else after it, and when each page has one,
// so that "PAG 2/3" in a payment is not one.
func missingPage(lines []pdfLine, pages int) int {
	printed := map[int][2]int{}
	for i, l := range lines {
		if i > 0 && lines[i-1].Page == l.Page && l.Top-lines[i-1].Top < 1.9*l.Size {
			continue // It is part of what is above it.
		}
		if i+1 < len(lines) && lines[i+1].Page == l.Page && lines[i+1].Top-l.Top < 1.9*l.Size {
			continue // Or of what is under it.
		}
		if m := pdfPageNumber.FindStringSubmatch(l.plain); m != nil && len(l.amounts) == 0 && len(l.days) == 0 {
			n, _ := strconv.Atoi(m[1])
			of, _ := strconv.Atoi(m[2])
			if n >= 1 && n <= of {
				printed[l.Page] = [2]int{n, of}
			}
		}
	}
	if pages == 0 || len(printed) != pages {
		return 0
	}
	have := map[int]bool{}
	for _, p := range printed {
		if p[1] != printed[1][1] {
			return 0
		}
		have[p[0]] = true
	}
	for n := 1; n <= printed[1][1]; n++ {
		if !have[n] {
			return n
		}
	}
	return 0
}
