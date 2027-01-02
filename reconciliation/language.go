package reconciliation

// The language of what is written for a person: the local report, its cases and the reasons
// a file is refused. The API has its own words, in English, and they do not change here.

import (
	"math/big"
	"strconv"
	"strings"
	"time"
)

// Language is the language of a local report. The zero value is Portuguese.
type Language string

const (
	Portuguese Language = ""
	English    Language = "en"
)

// ParseLanguage reads the name of a language. ok is false for one the report does not have.
func ParseLanguage(name string) (l Language, ok bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "pt", "pt-br":
		return Portuguese, true
	case "en":
		return English, true
	}
	return Portuguese, false
}

// known is the language itself, or Portuguese when a report names one that does not exist.
func (l Language) known() Language {
	if l == English {
		return English
	}
	return Portuguese
}

// T says in this language what the code says in Portuguese. A sentence that was never
// translated comes back as it is; TestEverySentenceHasEnglish finds those.
func (l Language) T(text string) string {
	if l == English {
		if translated, ok := english[text]; ok {
			return translated
		}
	}
	return text
}

// count writes "1 caso" and "2 casos".
func (l Language) count(n int, one, many string) string {
	if n == 1 {
		return "1 " + l.T(one)
	}
	return strconv.Itoa(n) + " " + l.T(many)
}

var englishSymbols = map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "BRL": "R$"}

// Money writes a decimal amount with the separators of the language and the currency. It
// works on the exact string FormatAmount produced, so no float ever touches the value.
func (l Language) Money(amount, currency string) string {
	amount = strings.TrimSpace(amount)
	if amount == "" {
		return "–"
	}
	sign := ""
	if strings.HasPrefix(amount, "-") {
		sign = "-"
	}
	number := l.number(strings.TrimLeft(amount, "+-"))
	symbol := strings.ToUpper(strings.TrimSpace(currency))
	if l == English {
		if short, ok := englishSymbols[symbol]; ok {
			return sign + short + number
		}
	} else if symbol == "BRL" {
		symbol = "R$"
	}
	if symbol != "" {
		number = symbol + " " + number
	}
	return sign + number
}

// FormatLocalMoney is Money in Portuguese.
func FormatLocalMoney(amount, currency string) string { return Portuguese.Money(amount, currency) }

// number turns "1250.00" into "1.250,00", or into "1,250.00" in English.
func (l Language) number(s string) string {
	thousands, decimal := ".", ","
	if l == English {
		thousands, decimal = ",", "."
	}
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	b.WriteString(sign)
	for i := range len(whole) {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(thousands)
		}
		b.WriteByte(whole[i])
	}
	if hasFrac {
		b.WriteString(decimal + frac)
	}
	return b.String()
}

// percent writes basis points: 299 is 2,99%.
func (l Language) percent(bps int) string {
	return l.number(FormatAmount(big.NewInt(int64(bps)), 100)) + "%"
}

// dayLayout spells the month in English, where 04/01 is two different days.
func (l Language) dayLayout() string {
	if l == English {
		return "2 Jan 2006"
	}
	return "02/01/2006"
}

func (l Language) day(t time.Time) string { return t.UTC().Format(l.dayLayout()) }

// date shows the calendar day, adding the time only when the file actually carried one.
// Date-only statement lines parse to midnight UTC.
func (l Language) date(t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	t = t.UTC()
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
		return l.day(t)
	}
	return t.Format(l.dayLayout() + " 15:04")
}

func (l Language) dateTime(t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	return t.UTC().Format(l.dayLayout()+" 15:04") + " UTC"
}

// calendarDay writes a YYYY-MM-DD boundary of the report's period.
func (l Language) calendarDay(value string) string {
	if t, err := time.Parse(time.DateOnly, strings.TrimSpace(value)); err == nil {
		return l.day(t)
	}
	return value
}

// window writes a Go duration as the window an operator set.
func (l Language) window(value string) string {
	d, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil || d <= 0 {
		return value
	}
	if d%(24*time.Hour) == 0 {
		return l.count(int(d/(24*time.Hour)), "dia", "dias")
	}
	return d.String()
}
