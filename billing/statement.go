package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Confirming payments from the operator's bank statement. The statement only suggests: the
// operator still says which ones arrived, now all at once.

// BankLine is one line of a statement. Day is at midnight UTC, and money in is positive.
type BankLine struct {
	// ID is a fingerprint that is the same when the line is read again.
	ID          string    `json:"id"`
	Day         time.Time `json:"day"`
	AmountCents int64     `json:"amount_cents"`
	Text        string    `json:"text"`
}

// StatementDay is the day of a statement line. A line with only a day has it at midnight UTC,
// and one with a time has the day it was in Brazil: a Pix at 22h is not of the next day.
func StatementDay(at time.Time) time.Time {
	if at = at.UTC(); at.Equal(at.Truncate(24 * time.Hour)) {
		return at
	}
	return dayOf(at)
}

// Confidence is how much a line says about a charge.
type Confidence string

const (
	// Certain lines carry the identifier inside the charge's Pix code.
	Certain Confidence = "certain"
	// Likely lines have the amount and the name of who pays.
	Likely Confidence = "likely"
	// Possible lines have the amount and nothing else.
	Possible Confidence = "possible"
	// WrongAmount lines carry the identifier of the charge and another amount.
	WrongAmount Confidence = "wrong_amount"
)

// Suggestion is a line that may have paid a charge.
type Suggestion struct {
	Line       BankLine   `json:"line"`
	Receipt    Receipt    `json:"receipt"`
	Confidence Confidence `json:"confidence"`
}

// SuggestPayments looks for the open charges in a statement. Each line is suggested for one
// charge at most, and each charge gets one line at most. One already used is left out.
// unsure are the charges whose amount is there, but where it is not clear in which line.
func (s *Service) SuggestPayments(ctx context.Context, lines []BankLine) (found []Suggestion, unsure []Receipt, err error) {
	all, err := s.store.Receipts(ctx, maxReceipts)
	if err != nil {
		return nil, nil, err
	}
	used, err := s.store.UsedLines(ctx)
	if err != nil {
		return nil, nil, err
	}
	fingerprint(lines)
	lines = slices.DeleteFunc(slices.Clone(lines), func(l BankLine) bool { return l.AmountCents <= 0 || used[l.ID] })
	open := slices.DeleteFunc(all, func(r Receipt) bool { return r.Status != ChargeOpen })
	slices.SortStableFunc(open, func(a, b Receipt) int { return a.Due.Compare(b.Due) })

	found, unsure = []Suggestion{}, []Receipt{}
	// take pairs what is left, with the best evidence first, so that a line whose identifier
	// names one charge is never offered to another with the same amount.
	take := func(confidence Confidence, matches func(BankLine, Receipt) bool, alone bool) {
		for i := 0; i < len(open); i++ {
			fits := func(l BankLine) bool { return matches(l, open[i]) }
			at := slices.IndexFunc(lines, fits)
			if at < 0 {
				continue
			}
			if alone && (count(lines, fits) > 1 || count(open, func(r Receipt) bool { return matches(lines[at], r) }) > 1) {
				continue // Two of the same amount: guessing which is which would be worse than not saying.
			}
			found = append(found, Suggestion{Line: lines[at], Receipt: open[i], Confidence: confidence})
			lines, open = slices.Delete(lines, at, at+1), slices.Delete(open, i, i+1)
			i--
		}
	}
	names := func(l BankLine, r Receipt) bool { return strings.Contains(plainText(l.Text), r.ID) }
	pays := func(l BankLine, r Receipt) bool {
		return l.AmountCents == r.AmountCents && !l.Day.Before(r.issued())
	}
	take(Certain, func(l BankLine, r Receipt) bool { return names(l, r) && l.AmountCents == r.AmountCents }, false)
	take(WrongAmount, names, false)
	take(Likely, func(l BankLine, r Receipt) bool { return pays(l, r) && sameName(l.Text, r.Recurrence.Payer.Name) }, true)
	take(Possible, pays, true)
	for _, r := range open {
		if count(lines, func(l BankLine) bool { return pays(l, r) }) > 0 {
			unsure = append(unsure, r)
		}
	}
	return found, unsure, nil
}

func count[T any](items []T, match func(T) bool) (n int) {
	for _, item := range items {
		if match(item) {
			n++
		}
	}
	return n
}

// issued is the first day the charge could have been paid.
func (r Receipt) issued() time.Time {
	if r.Kind == KindLines {
		return r.Due.Add(-linesDueIn)
	}
	if r.Due.Equal(r.Recurrence.FirstDue) {
		return dayOf(r.Recurrence.CreatedAt)
	}
	return r.Due.Add(-issuedBefore)
}

// fingerprint names each line by what it says. Two equal lines of a day are the first and
// the second, whatever else the file has.
func fingerprint(lines []BankLine) {
	seen := map[string]int{}
	for i := range lines {
		l := &lines[i]
		key := fmt.Sprintf("%s|%d|%s", l.Day.Format(time.DateOnly), l.AmountCents, plainText(l.Text))
		seen[key]++
		sum := sha256.Sum256(fmt.Appendf(nil, "%s|%d", key, seen[key]))
		l.ID = hex.EncodeToString(sum[:])
	}
}

// plainText is only the letters and digits, in upper case and without accents.
func plainText(text string) string {
	return strings.Map(func(r rune) rune {
		if r = unicode.ToUpper(r); (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, norm.NFD.String(text))
}

// companyWords say what a company is and not which one.
var companyWords = map[string]bool{"LTDA": true, "EIRELI": true, "COMERCIO": true, "SERVICOS": true, "EMPRESA": true, "LOJA": true,
	"LOJAS": true, "BRASIL": true, "INDUSTRIA": true, "TECNOLOGIA": true, "DIGITAL": true, "ONLINE": true, "GRUPO": true, "PAGAMENTOS": true}

// sameName reports whether every telling word of a name is in the line. Banks cut names
// short, so the first two are enough.
func sameName(line, name string) bool {
	in := map[string]bool{}
	for _, word := range words(line) {
		in[word] = true
	}
	telling := slices.DeleteFunc(words(name), func(w string) bool { return len(w) < 3 || companyWords[w] })
	if len(telling) == 0 {
		return false
	}
	for _, word := range telling[:min(len(telling), 2)] {
		if !in[word] {
			return false
		}
	}
	return true
}

func words(text string) []string {
	fields := strings.FieldsFunc(norm.NFC.String(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i := range fields {
		fields[i] = plainText(fields[i])
	}
	return fields
}

// Confirmation is a charge the operator says was paid by a line.
type Confirmation struct {
	ChargeID string `json:"charge_id"`
	Line     string `json:"line"`
}

// Confirmed is what became of a Confirmation.
type Confirmed struct {
	ChargeID string   `json:"charge_id"`
	Receipt  *Receipt `json:"receipt,omitempty"`
	Error    error    `json:"-"`
}

// ConfirmPayments settles several charges. One that cannot be settled does not stop the
// others, and says why.
func (s *Service) ConfirmPayments(ctx context.Context, items []Confirmation, by string) ([]Confirmed, error) {
	if len(items) == 0 || len(items) > maxReceipts {
		return nil, fmt.Errorf("%w: confirm from 1 to %d payments at a time", ErrInvalidRequest, maxReceipts)
	}
	out := make([]Confirmed, len(items))
	for i, item := range items {
		out[i].ChargeID = item.ChargeID
		if raw, err := hex.DecodeString(item.Line); err != nil || len(raw) != sha256.Size {
			out[i].Error = fmt.Errorf("%w: the line is not one of a statement", ErrInvalidRequest)
			continue
		}
		out[i].Receipt, out[i].Error = s.settle(ctx, item.ChargeID, ChargePaid, by, item.Line)
	}
	return out, nil
}
