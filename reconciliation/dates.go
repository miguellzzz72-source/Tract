package reconciliation

// Dates written with slashes.
//
// 04/01/2026 is 4 January in Brazil and Europe and 1 April in the United States, and
// nothing in the value says which. The server reads the day first, and so does a report in
// Portuguese. A report in English looks at the whole file: one value above 12 settles the
// order, and when none does the file is refused with a question, never read by a guess.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// DateOrder says which number comes first in a date with slashes.
type DateOrder string

const (
	// DatesAuto reads the day first in Portuguese and finds out from the file in English.
	DatesAuto       DateOrder = ""
	DatesDayFirst   DateOrder = "dmy"
	DatesMonthFirst DateOrder = "mdy"
)

// ParseDateOrder reads the name of an order. ok is false for a name that is not one.
func ParseDateOrder(name string) (order DateOrder, ok bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto":
		return DatesAuto, true
	case "dmy":
		return DatesDayFirst, true
	case "mdy":
		return DatesMonthFirst, true
	}
	return DatesAuto, false
}

// ErrDateOrder is a file whose dates can be read in two ways.
var ErrDateOrder = errors.New("the order of the dates is not clear")

// slashDates reads the dates of one file in one order, and keeps what they prove about it.
type slashDates struct {
	monthFirst bool
	// The first value that only makes sense in each order.
	onlyDayFirst, onlyMonthFirst string
	// unclear is the first value that is a different day in each order.
	unclear string
}

var (
	slashDate      = regexp.MustCompile(`^(\d{1,2})([/.-])(\d{1,2})([/.-])(\d{4}|\d{2})(?:,?[ T]+(.+))?$`)
	slashDateTimes = []string{"15:04:05", "15:04", "3:04:05 PM", "3:04 PM", "3:04:05PM", "3:04PM"}
)

func (d *slashDates) parse(raw string) (time.Time, error) {
	value := strings.TrimSpace(raw)
	m := slashDate.FindStringSubmatch(value)
	if m == nil || m[2] != m[4] {
		return ParseTime(raw)
	}
	first, second, year, clock := m[1], m[3], m[5], m[6]
	d.witness(value, first, second)
	if d.monthFirst {
		first, second = second, first
	}
	layout := "2-1-2006"
	if len(year) == 2 {
		layout = "2-1-06"
	}
	day, err := time.Parse(layout, first+"-"+second+"-"+year)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %q is not a recognised date", ErrEmptyValue, raw)
	}
	if clock == "" {
		return day, nil
	}
	for _, layout := range slashDateTimes {
		if at, err := time.Parse(layout, strings.ToUpper(strings.TrimSpace(clock))); err == nil {
			return day.Add(time.Duration(at.Hour())*time.Hour + time.Duration(at.Minute())*time.Minute + time.Duration(at.Second())*time.Second), nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: %q is not a recognised date", ErrEmptyValue, raw)
}

func (d *slashDates) witness(value, first, second string) {
	above := func(n string) bool { return len(n) == 2 && n > "12" }
	keep := func(at *string) {
		if *at == "" {
			*at = value
		}
	}
	switch {
	case above(first) && above(second):
	case above(first):
		keep(&d.onlyDayFirst)
	case above(second):
		keep(&d.onlyMonthFirst)
	case strings.TrimPrefix(first, "0") != strings.TrimPrefix(second, "0"):
		keep(&d.unclear)
	}
}

// settle decides the order from a file that was read once: again is true when it has to be
// read with the month first, and clear is false when the file does not say.
func (d *slashDates) settle() (again, clear bool) {
	if d.onlyDayFirst == "" && d.onlyMonthFirst == "" {
		return false, d.unclear == ""
	}
	return d.onlyMonthFirst != "", d.onlyDayFirst == "" || d.onlyMonthFirst == ""
}

// dateOrderError is ErrDateOrder in the words of the report.
type dateOrderError struct{ text string }

func (e *dateOrderError) Error() string { return e.text }
func (e *dateOrderError) Unwrap() error { return ErrDateOrder }

// explain asks the order from whoever chose the file.
func (d *slashDates) explain(l Language, label, name string) error {
	if d.onlyDayFirst != "" {
		return &dateOrderError{fmt.Sprintf(l.T("%s %s: a data %q só existe com o dia primeiro e a data %q só existe com o mês primeiro; corrija o arquivo"),
			label, name, d.onlyDayFirst, d.onlyMonthFirst)}
	}
	return &dateOrderError{fmt.Sprintf(l.T("%s %s: a data %q pode ser dois dias diferentes, e nenhuma outra data do arquivo diz qual; informe a ordem (no comando, --dates dmy ou mdy)"),
		label, name, d.unclear)}
}
