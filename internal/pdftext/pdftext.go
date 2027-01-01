package pdftext

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Word is a piece of text with no space in it.
type Word struct {
	Text        string
	Left, Right float64
}

// Line is a row of words, from left to right. Top grows down the page.
type Line struct {
	Page  int
	Top   float64
	Size  float64
	Words []Word
}

// Text is the line as one text.
func (l Line) Text() string {
	words := make([]string, len(l.Words))
	for i, w := range l.Words {
		words[i] = w.Text
	}
	return strings.Join(words, " ")
}

// Read answers the lines of a PDF, page after page and from top to bottom.
func Read(data []byte) (lines []Line, err error) {
	// The limits are what protects from a hostile file. This is for a mistake in this code.
	defer func() {
		if recover() != nil {
			lines, err = nil, ErrInvalid
		}
	}()
	d, err := open(data)
	if err != nil {
		return nil, err
	}
	pages, err := d.pages()
	if err != nil {
		return nil, err
	}
	known, unknown := 0, 0
	for i, p := range pages {
		marks, lost, err := d.draw(p)
		if err != nil {
			return nil, err
		}
		known, unknown = known+len(marks), unknown+lost
		lines = append(lines, group(marks, i+1)...)
	}
	if len(lines) == 0 || unknown > known/4 {
		return nil, ErrNoText
	}
	return lines, nil
}

// group puts the letters of a page in lines, and those in words.
func group(marks []mark, page int) []Line {
	slices.SortStableFunc(marks, func(a, b mark) int { return cmp.Compare(a.line, b.line) })
	var out []Line
	for from := 0; from < len(marks); {
		// Letters whose baselines are close are on the same line, even if it was drawn in
		// pieces of slightly different heights.
		to, last := from+1, marks[from].line
		for to < len(marks) && marks[to].line-last < 0.25*min(marks[to].size, marks[to-1].size) && marks[to].line-marks[from].line < 0.6*marks[from].size {
			last = marks[to].line
			to++
		}
		if line := words(marks[from:to]); len(line.Words) > 0 {
			line.Page = page
			out = append(out, line)
		}
		from = to
	}
	return out
}

func words(marks []mark) Line {
	row := slices.Clone(marks)
	slices.SortStableFunc(row, func(a, b mark) int { return cmp.Compare(a.left, b.left) })
	line := Line{Top: row[0].line}
	var text strings.Builder
	var word Word
	flush := func() {
		if text.Len() > 0 {
			word.Text = text.String()
			line.Words = append(line.Words, word)
			text.Reset()
		}
	}
	var before mark
	for _, m := range row {
		if strings.TrimFunc(m.text, blank) == "" {
			flush()
			before = mark{}
			continue
		}
		line.Size = max(line.Size, m.size)
		// Bold is sometimes the same letter drawn twice, a hair apart.
		if m.text == before.text && math.Abs(m.left-before.left) < 0.15*m.size {
			continue
		}
		if text.Len() > 0 && m.left-word.Right > 0.2*m.size {
			flush()
		}
		if text.Len() == 0 {
			word = Word{Left: m.left}
		}
		text.WriteString(strings.TrimFunc(m.text, blank))
		word.Right, before = max(word.Right, m.right), m
	}
	flush()
	return line
}

func blank(r rune) bool { return unicode.IsSpace(r) || r == '\u200b' || r == '\ufeff' || r == '\u00ad' }
