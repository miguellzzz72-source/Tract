package reconciliation

// The calendar of a contract: which day a line happened and when it was due.

import "time"

// calendarDays is the day a record happened, as midnight UTC, read in UTC and in
// Brazilian time. They differ only in a BRL run and only when the file carries
// times: a file may write local time without an offset, which we parse as UTC,
// so neither reading is certain by itself.
func calendarDays(t time.Time, currency string, timed bool) (utc, local time.Time) {
	const day = 24 * time.Hour
	t = t.UTC()
	utc, local = t.Truncate(day), t.Truncate(day)
	if currency == "BRL" && timed {
		local = t.Add(-3 * time.Hour).Truncate(day)
	}
	return utc, local
}

// carriesTimes reports whether a file has times and not only dates. One row is
// enough: 21:00 in Brazil is midnight UTC, which alone looks like a bare date.
// It needs the records as parsed, before their zone is dropped.
func carriesTimes(records []*Record) bool {
	midnight := func(t time.Time) bool {
		return t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0
	}
	for _, rec := range records {
		if !midnight(rec.OccurredAt) || !midnight(rec.OccurredAt.UTC()) {
			return true
		}
	}
	return false
}

// payoutDueDate is the last day on which a sale made on sold is paid on time.
// A due date that is not a business day rolls to the next one, whatever the
// unit of the term.
func payoutDueDate(sold time.Time, term int, business bool, holidays map[string]bool) time.Time {
	due := sold
	if business {
		for counted := 0; counted < term; {
			due = due.AddDate(0, 0, 1)
			if isBusinessDay(due, holidays) {
				counted++
			}
		}
	} else {
		due = due.AddDate(0, 0, term)
	}
	for !isBusinessDay(due, holidays) {
		due = due.AddDate(0, 0, 1)
	}
	return due
}

func isBusinessDay(d time.Time, holidays map[string]bool) bool {
	wd := d.Weekday()
	return wd != time.Saturday && wd != time.Sunday && !holidays[calendarDate(d)]
}

// paymentDelayDays counts the days after the sale up to and including the
// payout, by UTC calendar date; zero when the payout is not after the sale.
// Business days skip Saturdays, Sundays and holidays ("2006-01-02").
func paymentDelayDays(sold, paid time.Time, business bool, holidays map[string]bool) int {
	const day = 24 * time.Hour
	from, to := sold.UTC().Truncate(day), paid.UTC().Truncate(day)
	if !to.After(from) {
		return 0
	}
	if !business {
		return int(to.Sub(from) / day)
	}
	days := 0
	for d := from.Add(day); !d.After(to); d = d.Add(day) {
		if isBusinessDay(d, holidays) {
			days++
		}
	}
	return days
}
