package reconciliation

// Which rows of a statement could not be read, and why. A count tells an operator that
// something is missing; only the row and the reason let them fix the file.

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// maxRejectedLines bounds what an ingest keeps. RejectedCount still says how many
	// there were.
	maxRejectedLines = 100
	// maxRejectedReason bounds one reason, in characters: it quotes the cell.
	maxRejectedReason = 300
)

// RowError is what went wrong with one row of a file.
type RowError struct {
	// Row is the number the operator sees when the file is open, counted from 1.
	Row int
	Err error
}

func (e *RowError) Error() string { return fmt.Sprintf("row %d: %v", e.Row, e.Err) }
func (e *RowError) Unwrap() error { return e.Err }

// RejectedLine is one row of a statement that was not stored.
type RejectedLine struct {
	// Row is zero when what arrived has no rows, as with a provider or an OFX file. The
	// reason then names the movement.
	Row    int    `json:"row,omitempty"`
	Reason string `json:"reason"`
}

// rejectedLines turns row errors into what an ingest keeps.
func rejectedLines(errs []error) []RejectedLine {
	if len(errs) == 0 {
		return nil
	}
	out := make([]RejectedLine, 0, min(len(errs), maxRejectedLines))
	for _, err := range errs[:min(len(errs), maxRejectedLines)] {
		line := RejectedLine{Reason: err.Error()}
		var at *RowError
		if errors.As(err, &at) {
			line.Row, line.Reason = at.Row, at.Err.Error()
		}
		line.Reason = storableText(line.Reason, maxRejectedReason)
		out = append(out, line)
	}
	return out
}

// storableText cuts a text at a number of characters and drops what PostgreSQL refuses
// to store: NUL and bytes that are not UTF-8.
func storableText(text string, limit int) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "")
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}
