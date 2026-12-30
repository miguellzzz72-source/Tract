package reconciliation

// The proof that a PDF statement was read right: the printed balances have to follow
// from the movements. It catches a line lost, an amount misread and a sign turned. It
// does not catch a wrong date or description, nor two errors that cancel out between two
// balances.

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// ErrPDFNoBalance refuses a statement that cannot be proven.
var ErrPDFNoBalance = errors.New("reconciliation: the PDF does not print the opening balance and a balance after the last movement, so what was read cannot be checked")

// PDFBalanceError is where a statement does not add up. The amounts are plain decimals.
type PDFBalanceError struct {
	// What is what was printed: "balance", "opening balance", "total of credits" or
	// "total of debits".
	What string
	Page int
	// Date is that of the line, or of the last movement before it.
	Date                          time.Time
	Printed, Computed, Difference string
}

func (e *PDFBalanceError) Error() string {
	return fmt.Sprintf("reconciliation: the PDF does not add up: on page %d (%s) the %s is %s, but the movements read give %s, a difference of %s",
		e.Page, e.Date.Format("2006-01-02"), e.What, e.Printed, e.Computed, e.Difference)
}

// check proves the statement, whichever way its lines are ordered.
func (s *pdfStatement) check() error {
	var dates []time.Time
	for _, e := range s.entries {
		if e.kind == pdfMovement {
			dates = append(dates, e.date)
		}
	}
	oldestFirst := slices.IsSortedFunc(dates, time.Time.Compare)
	newestFirst := slices.IsSortedFunc(dates, func(a, b time.Time) int { return b.Compare(a) })
	if !oldestFirst && !newestFirst {
		return fmt.Errorf("%w: the dates are out of order", ErrPDFNoTable)
	}
	var err error
	if oldestFirst {
		if err = proveBalance(s.entries); err == nil {
			return nil
		}
	}
	if newestFirst {
		reversed := slices.Clone(s.entries)
		slices.Reverse(reversed)
		if reversedErr := proveBalance(reversed); reversedErr == nil || !oldestFirst {
			return reversedErr
		}
	}
	return err
}

func proveBalance(entries []pdfEntry) error {
	opening := slices.IndexFunc(entries, func(e pdfEntry) bool { return e.kind == pdfOpening })
	if opening < 0 {
		return ErrPDFNoBalance
	}
	start := entries[opening].amount
	running, credits, debits := start, int64(0), int64(0)
	var date time.Time
	differs := func(e pdfEntry, what string, printed, computed int64) error {
		if printed == computed {
			return nil
		}
		if !e.date.IsZero() {
			date = e.date
		}
		return &PDFBalanceError{What: what, Page: e.page, Date: date,
			Printed: plainCents(printed), Computed: plainCents(computed), Difference: plainCents(printed - computed)}
	}

	proven := true
	lastMovement := 0
	for i, e := range entries {
		if e.kind == pdfMovement {
			lastMovement = i
		}
	}
	for i, e := range entries {
		switch e.kind {
		case pdfMovement:
			running += e.amount
			date, proven = e.date, false
			if e.amount > 0 {
				credits += e.amount
			} else {
				debits += e.amount
			}
			if e.balance != nil {
				if err := differs(e, "balance", *e.balance, running); err != nil {
					return err
				}
				proven = true
			}
		case pdfBreak:
			// Only a balance that goes on tells the same account from another. From zero,
			// every account goes on.
			if running == 0 && i > 0 && i < lastMovement && !date.IsZero() {
				return noPDFTable(e.page, "a table begins again, and it may be of another account")
			}
		case pdfPoint:
			if err := differs(e, "balance", e.amount, running); err != nil {
				return err
			}
			proven = true
		case pdfOpening:
			// A page may open with the balance the last one ended with. Above the table, or
			// after the last movement, it is the first of the statement again.
			expected := running
			if e.outside || i > lastMovement {
				expected = start
			}
			if err := differs(e, "opening balance", e.amount, expected); err != nil {
				return err
			}
		}
	}
	for _, e := range entries {
		var err error
		switch e.kind {
		case pdfFinal:
			err = differs(e, "balance", e.amount, running)
			proven = true
		case pdfCredits:
			err = differs(e, "total of credits", max(e.amount, -e.amount), credits)
		case pdfDebits:
			err = differs(e, "total of debits", max(e.amount, -e.amount), -debits)
		}
		if err != nil {
			return err
		}
	}
	if !proven {
		return ErrPDFNoBalance
	}
	return nil
}
