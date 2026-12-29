package reconciliation

// The characters of a page put together in words and lines.

import (
	"cmp"
	"slices"
	"strings"
)

type pdfWord struct {
	text   string
	x0, x1 float64
	y      float64 // of the baseline, growing upwards
	size   float64
}

// pdfLine is the words on one baseline, from left to right.
type pdfLine struct {
	y     float64
	words []pdfWord
	// amounts are those amountsIn finds, once the table is being read.
	amounts []pdfAmountSpan
}

// joinPDFLines puts the characters of a page in lines and words.
func joinPDFLines(glyphs []pdfWord) []pdfLine {
	slices.SortStableFunc(glyphs, func(a, b pdfWord) int { return cmp.Compare(b.y, a.y) })
	var lines []pdfLine
	for len(glyphs) > 0 {
		n := 1
		for n < len(glyphs) && glyphs[0].y-glyphs[n].y <= 0.15*min(glyphs[0].size, glyphs[n].size) {
			n++
		}
		if words := joinPDFWords(glyphs[:n]); len(words) > 0 {
			lines = append(lines, pdfLine{y: words[0].y, words: words})
		}
		glyphs = glyphs[n:]
	}
	return lines
}

func joinPDFWords(glyphs []pdfWord) []pdfWord {
	slices.SortStableFunc(glyphs, func(a, b pdfWord) int { return cmp.Compare(a.x0, b.x0) })
	var words []pdfWord
	var text strings.Builder
	open := false
	flush := func() {
		if open {
			words[len(words)-1].text = text.String()
		}
		text.Reset()
		open = false
	}
	var before pdfWord
	for _, g := range glyphs {
		if strings.TrimSpace(g.text) == "" {
			flush()
			continue
		}
		// Bold is sometimes the same text drawn again, a hair to the side.
		shift := g.x0 - before.x0
		if open && g.text == before.text && shift < 0.1*g.size && shift < (g.x1-g.x0)/2 {
			continue
		}
		before = g
		if open && g.x0-words[len(words)-1].x1 > 0.18*g.size {
			flush()
		}
		if !open {
			words = append(words, g)
			open = true
		}
		last := &words[len(words)-1]
		last.x1 = max(last.x1, g.x1)
		text.WriteString(g.text)
	}
	flush()
	return words
}
