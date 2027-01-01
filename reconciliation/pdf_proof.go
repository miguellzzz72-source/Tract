package reconciliation

import "slices"

// prove checks the movements against the balances, and answers them only when every balance
// is reached. The movements may be printed from the newest to the oldest.
func (r *pdfReader) prove() ([]pdfMove, error) {
	r.join(nil)
	if len(r.moves) == 0 {
		if r.noYear {
			return nil, &PDFError{Reason: PDFNoYear}
		}
		return nil, &PDFError{Reason: PDFNoTable}
	}
	if r.two {
		return nil, &PDFError{Reason: PDFAccounts}
	}
	// A page that is only a picture may have movements nobody read, unless the last balance
	// came before it.
	for i, p := range r.pages {
		if p.Pictures > 0.4 && p.Letters < 300 && !slices.ContainsFunc(r.moves, func(m pdfMove) bool { return m.page == i+1 }) &&
			!slices.ContainsFunc(r.points, func(b pdfPoint) bool { return b.last && b.page <= i+1 }) {
			return nil, &PDFError{Reason: PDFPages, Page: i + 1}
		}
	}
	// Where the same day is written on one line after the other, it is written on all of them,
	// and a line without it lost its own.
	repeats := false
	for i := 1; i < len(r.moves); i++ {
		a, b := r.moves[i-1], r.moves[i]
		repeats = repeats || a.dated && b.dated && a.date.Equal(b.date)
	}
	if i := slices.IndexFunc(r.moves, func(m pdfMove) bool { return !m.dated }); repeats && i >= 0 {
		r.unclear = append(r.unclear, pdfPoint{page: r.moves[i].page})
	}
	if len(r.unclear) > 0 {
		return nil, &PDFError{Reason: PDFUnclear, Page: r.unclear[0].page, Date: r.unclear[0].day}
	}
	backwards := slices.Clone(r.moves)
	slices.Reverse(backwards)
	first, last := r.moves[0], r.moves[len(r.moves)-1]
	orders := []bool{false, true}
	if last.date.Before(first.date) {
		orders = []bool{true, false}
	}
	var failure error
	for _, reversed := range orders {
		moves := r.moves
		if reversed {
			moves = backwards
		}
		proved, err := r.proveIn(slices.Clone(moves), reversed)
		if err == nil {
			return proved, nil
		}
		if failure == nil {
			failure = err
		}
	}
	return nil, failure
}

func (r *pdfReader) proveIn(moves []pdfMove, reversed bool) ([]pdfMove, error) {
	opening, ok := r.openingOf(moves)
	if !ok || !r.reachesTheEnd(moves) {
		return nil, &PDFError{Reason: PDFNoBalance}
	}
	// Where no amount says what it is, the balance beside it does.
	if slices.ContainsFunc(moves, func(m pdfMove) bool { return m.unsigned }) && !slices.ContainsFunc(moves, func(m pdfMove) bool { return !m.unsigned && m.cents < 0 }) {
		at := opening
		for i := range moves {
			m := &moves[i]
			if m.unsigned && m.balance != nil && at-m.cents == *m.balance && at+m.cents != *m.balance {
				m.cents = -m.cents
			}
			at += m.cents
		}
	}

	at := opening
	sums := make([]int64, len(moves)+1)
	sums[0] = opening
	for i, m := range moves {
		at += m.cents
		sums[i+1] = at
		if m.balance != nil && *m.balance != at {
			return nil, &PDFError{Reason: PDFMismatch, Page: m.page, Date: m.date, Cents: *m.balance - at}
		}
	}
	for _, p := range r.points {
		want, when := at, moves[len(moves)-1].date
		switch {
		case p.last:
		case !p.day.IsZero():
			when, want = p.day, opening
			for _, m := range moves {
				if !m.date.After(p.day) {
					want += m.cents
				}
			}
		default:
			n := p.after
			if reversed {
				n = len(moves) - n
			}
			if want = sums[n]; n > 0 {
				when = moves[n-1].date
			}
		}
		if p.cents != want {
			return nil, &PDFError{Reason: PDFMismatch, Page: p.page, Date: when, Cents: p.cents - want}
		}
	}
	if in, out := inAndOut(moves); r.totals[0] != nil && *r.totals[0] != in || r.totals[1] != nil && *r.totals[1] != out {
		m := moves[len(moves)-1]
		off := in - out
		for i, total := range r.totals {
			if total != nil {
				off -= int64(1-2*i) * *total
			}
		}
		return nil, &PDFError{Reason: PDFMismatch, Page: m.page, Date: m.date, Cents: -off}
	}
	for i, g := range r.groups {
		to := len(r.moves)
		if i+1 < len(r.groups) {
			to = r.groups[i+1].after
		}
		left := g.cents
		for _, m := range r.moves[g.after:to] {
			left -= m.cents
		}
		if left != 0 {
			return nil, &PDFError{Reason: PDFMismatch, Page: g.page, Date: g.day, Cents: left}
		}
	}
	return moves, nil
}

func inAndOut(moves []pdfMove) (in, out int64) {
	for _, m := range moves {
		in, out = in+max(0, m.cents), out+max(0, -m.cents)
	}
	return in, out
}

// openingOf is the balance before the first movement. When the file does not print it, it can
// be worked out from the first balance, but then nothing proves the first amount, unless the
// file says how much came in and how much went out.
func (r *pdfReader) openingOf(moves []pdfMove) (int64, bool) {
	if r.opening != nil {
		return *r.opening, true
	}
	// "Saldo em 30/11", before the first movement of December.
	for _, p := range r.points {
		if !p.day.IsZero() && p.after == 0 && p.day.Before(moves[0].date) && !slices.ContainsFunc(moves, func(m pdfMove) bool { return !m.date.After(p.day) }) {
			return p.cents, true
		}
	}
	if moves[0].balance == nil || moves[0].unsigned || r.totals[0] == nil || r.totals[1] == nil {
		return 0, false
	}
	in, out := inAndOut(moves)
	return *moves[0].balance - moves[0].cents, in == *r.totals[0] && out == *r.totals[1]
}

// reachesTheEnd says whether there is a balance at or after the last movement. Without one
// the last of them would go in with nothing to prove them.
func (r *pdfReader) reachesTheEnd(moves []pdfMove) bool {
	last := moves[len(moves)-1]
	if last.balance != nil {
		return true
	}
	newest := last.date
	for _, m := range moves {
		if m.date.After(newest) {
			newest = m.date
		}
	}
	return slices.ContainsFunc(r.points, func(p pdfPoint) bool {
		return p.last || !p.day.IsZero() && !p.day.Before(newest) || p.day.IsZero() && p.after == len(moves)
	})
}
