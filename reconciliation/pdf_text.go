package reconciliation

// The text of a PDF with the place of every word.
//
// The library reads the objects and splits the content of a page into operators; what
// the operators mean is decided here, because the library skips over what it does not
// know. A part of a page that cannot be followed refuses the file: text left out in
// silence is a movement left out in silence.

import (
	"bytes"
	"cmp"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

var (
	ErrPDFEncrypted = errors.New("reconciliation: the PDF is protected by a password; save a copy without it")
	ErrPDFNoText    = errors.New("reconciliation: the PDF has no text to read, as when a page was scanned")
	ErrPDFTooLarge  = errors.New("reconciliation: the PDF is too large or takes too long to read")
	ErrPDFInvalid   = errors.New("reconciliation: the PDF is damaged or built in a way that cannot be read safely")
)

const (
	pdfMaxPages  = 200
	pdfMaxGlyphs = 1 << 20
	pdfMaxForms  = 5000
	// pdfMaxDepth bounds the page tree and drawings inside drawings.
	pdfMaxDepth = 32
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
}

// readPDFText returns the lines of each page from top to bottom, or the reason why the
// file cannot be read. It never returns part of a file.
func readPDFText(data []byte) (pages [][]pdfLine, err error) {
	deadline := time.Now().Add(pdfTimeLimit)
	select {
	case pdfReaders <- struct{}{}:
		defer func() { <-pdfReaders }()
	case <-time.After(pdfTimeLimit):
		return nil, ErrPDFTooLarge
	}

	var meter *pdfMeter
	defer func() {
		if cause := recover(); cause != nil {
			pages, err = nil, pdfRefusal(meter, cause)
		}
	}()
	if bytes.Contains(data, []byte("/Encrypt")) {
		return nil, ErrPDFEncrypted
	}
	// Mail gateways and downloads pad the end, which the library does not accept. More
	// than padding means the file is not whole.
	const mark = "%%EOF"
	if end := bytes.LastIndex(data, []byte(mark)); end >= 0 && len(data)-end < 1024 {
		data = data[:end+len(mark)]
	}
	if meter, err = newPDFMeter(data, deadline); err != nil {
		return nil, err
	}
	file, err := pdf.NewReader(meter, int64(len(data)))
	if err != nil {
		return nil, pdfRefusal(meter, err)
	}
	if !file.Trailer().Key("Encrypt").IsNull() {
		return nil, ErrPDFEncrypted
	}
	meter.budget = pdfMaxUnpacked

	r := &pdfTextReader{meter: meter, fonts: map[string]*pdfFont{}}
	r.collect(file.Trailer().Key("Root").Key("Pages"), pdf.Value{}, 0, 0)
	var readable, unreadable int
	for i, page := range r.pages {
		lines := r.page(page)
		if len(lines) == 0 && r.image || r.unreadable > r.readable {
			return nil, &pdfPageError{ErrPDFNoText, i + 1, "it has only an image, or a font that does not say what its characters are"}
		}
		pages = append(pages, lines)
		readable, unreadable = readable+r.readable, unreadable+r.unreadable
	}
	if meter.err != nil {
		return nil, meter.err
	}
	if readable <= unreadable {
		return nil, ErrPDFNoText
	}
	return pages, nil
}

func popPDFArgs(stack *pdf.Stack) []pdf.Value {
	args := make([]pdf.Value, stack.Len())
	for i := len(args) - 1; i >= 0; i-- {
		args[i] = stack.Pop()
	}
	return args
}

type pdfPageNode struct {
	dict, resources pdf.Value
	rotate          int64
}

// pdfTextReader follows the operators of the pages.
type pdfTextReader struct {
	meter *pdfMeter
	pages []pdfPageNode
	nodes int
	fonts map[string]*pdfFont
	drawn int // glyphs so far
	forms int

	// Of the page being read.
	glyphs               []pdfWord
	sideways             strings.Builder
	readable, unreadable int
	image                bool
}

func refusePDF(err error) { panic(errPDFAbort{err}) }

func (r *pdfTextReader) collect(node, resources pdf.Value, rotate int64, depth int) {
	if r.nodes++; depth > pdfMaxDepth || r.nodes > 10*pdfMaxPages {
		refusePDF(ErrPDFTooLarge)
	}
	if node.Kind() != pdf.Dict {
		refusePDF(ErrPDFInvalid)
	}
	if own := node.Key("Resources"); !own.IsNull() {
		resources = own
	}
	if own := node.Key("Rotate"); !own.IsNull() {
		rotate = own.Int64()
	}
	kids := node.Key("Kids")
	if kids.Kind() != pdf.Array {
		if r.pages = append(r.pages, pdfPageNode{node, resources, rotate}); len(r.pages) > pdfMaxPages {
			refusePDF(ErrPDFTooLarge)
		}
		return
	}
	before := len(r.pages)
	if node.Key("Count").Int64() > pdfMaxPages {
		refusePDF(ErrPDFTooLarge)
	}
	for i := 0; i < kids.Len(); i++ {
		r.collect(kids.Index(i), resources, rotate, depth+1)
	}
	if int64(len(r.pages)-before) != node.Key("Count").Int64() {
		refusePDF(ErrPDFInvalid)
	}
}

// looksLikeMoney is an amount with cents, wherever it is.
var looksLikeMoney = regexp.MustCompile(`\d[.,]\d{2}(\D|$)`)

func (r *pdfTextReader) page(node pdfPageNode) []pdfLine {
	r.glyphs, r.image, r.readable, r.unreadable = nil, false, 0, 0
	r.sideways.Reset()

	// Seen upright, whatever way the page is turned. Where the origin falls does not
	// matter, only what is above and beside what.
	turn, ok := map[int64]pdfMatrix{
		0: {1, 0, 0, 1, 0, 0}, 90: {0, -1, 1, 0, 0, 0}, 180: {-1, 0, 0, -1, 0, 0}, 270: {0, 1, -1, 0, 0, 0},
	}[((node.rotate%360)+360)%360]
	if !ok {
		refusePDF(ErrPDFInvalid)
	}
	drawing := &pdfDrawing{reader: r, resources: node.resources, state: pdfState{ctm: turn, scale: 1}}
	switch contents := node.dict.Key("Contents"); contents.Kind() {
	case pdf.Null:
	case pdf.Array:
		// One by one: read as a single stream, the last operator of a part would be
		// glued to the first of the next.
		for i := 0; i < contents.Len(); i++ {
			drawing.run(contents.Index(i))
		}
	default:
		drawing.run(contents)
	}
	if looksLikeMoney.MatchString(r.sideways.String()) {
		refusePDF(ErrPDFInvalid)
	}
	return joinPDFLines(r.glyphs)
}

type pdfMatrix [6]float64

// mul applies m first and then n.
func (m pdfMatrix) mul(n pdfMatrix) pdfMatrix {
	return pdfMatrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

type pdfState struct {
	ctm                  pdfMatrix
	font                 *pdfFont
	size, scale          float64
	charSpace, wordSpace float64
	leading, rise        float64
	hidden               bool
}

// pdfDrawing is a page, or a drawing used by one.
type pdfDrawing struct {
	reader     *pdfTextReader
	resources  pdf.Value
	state      pdfState
	saved      []pdfState
	text, line pdfMatrix
	depth      int
}

// pdfIgnored are the operators that draw no text and move none.
var pdfIgnored = wordSet("b B b* B* BDC BMC BT BX c CS cs d d0 d1 DP EMC ET EX f F f* G g gs h i j J K k l m M MP n " +
	"re RG rg ri s S SC sc SCN scn sh v w W W* y")

func (d *pdfDrawing) run(stream pdf.Value) {
	if stream.Kind() != pdf.Stream || stream.Key("Length").Kind() != pdf.Integer {
		refusePDF(ErrPDFInvalid)
	}
	pdf.Interpret(stream, func(stack *pdf.Stack, op string) {
		if d.reader.meter.check() != nil {
			refusePDF(ErrPDFTooLarge)
		}
		d.do(op, popPDFArgs(stack))
	})
}

func (d *pdfDrawing) do(op string, args []pdf.Value) {
	// operand is the one n places from the end. A missing one means that the content was
	// not understood.
	operand := func(n int, kinds ...pdf.ValueKind) pdf.Value {
		if n > len(args) || !slices.Contains(kinds, args[len(args)-n].Kind()) {
			refusePDF(ErrPDFInvalid)
		}
		return args[len(args)-n]
	}
	number := func(n int) float64 {
		v := operand(n, pdf.Integer, pdf.Real).Float64()
		if math.IsNaN(v) || math.Abs(v) > 1e9 {
			refusePDF(ErrPDFInvalid)
		}
		return v
	}
	matrix := func() pdfMatrix {
		return pdfMatrix{number(6), number(5), number(4), number(3), number(2), number(1)}
	}
	newLine := func(x, y float64) {
		d.line = pdfMatrix{1, 0, 0, 1, x, y}.mul(d.line)
		d.text = d.line
	}
	s := &d.state

	switch op {
	case "q":
		if d.saved = append(d.saved, *s); len(d.saved) > 1000 {
			refusePDF(ErrPDFInvalid)
		}
	case "Q":
		if n := len(d.saved); n > 0 {
			*s, d.saved = d.saved[n-1], d.saved[:n-1]
		}
	case "cm":
		s.ctm = matrix().mul(s.ctm)
	case "BT":
		d.text, d.line = pdfMatrix{1, 0, 0, 1, 0, 0}, pdfMatrix{1, 0, 0, 1, 0, 0}
	case "Tf":
		s.font, s.size = d.font(operand(2, pdf.Name).Name()), number(1)
	case "Tc":
		s.charSpace = number(1)
	case "Tw":
		s.wordSpace = number(1)
	case "Tz":
		s.scale = number(1) / 100
	case "TL":
		s.leading = number(1)
	case "Ts":
		s.rise = number(1)
	case "Tr":
		mode := number(1)
		s.hidden = mode == 3 || mode == 7
	case "Td":
		newLine(number(2), number(1))
	case "TD":
		s.leading = -number(1)
		newLine(number(2), number(1))
	case "Tm":
		d.line = matrix()
		d.text = d.line
	case "T*":
		newLine(0, -s.leading)
	case "\"":
		s.wordSpace, s.charSpace = number(3), number(2)
		newLine(0, -s.leading)
		d.show(operand(1, pdf.String).RawString())
	case "'":
		newLine(0, -s.leading)
		d.show(operand(1, pdf.String).RawString())
	case "Tj":
		d.show(operand(1, pdf.String).RawString())
	case "TJ":
		list := operand(1, pdf.Array)
		for i := 0; i < list.Len(); i++ {
			switch item := list.Index(i); item.Kind() {
			case pdf.String:
				d.show(item.RawString())
			case pdf.Integer, pdf.Real:
				d.advance(-item.Float64() / 1000 * s.size * s.scale)
			default:
				refusePDF(ErrPDFInvalid)
			}
		}
	case "Do":
		d.draw(operand(1, pdf.Name).Name())
	default:
		// An image written among the operators cannot be told from them, and what is
		// not an operator may be two with nothing between.
		if !pdfIgnored[op] {
			refusePDF(ErrPDFInvalid)
		}
	}
}

func (d *pdfDrawing) font(name string) *pdfFont {
	dict := d.resources.Key("Font").Key(name)
	if dict.Kind() != pdf.Dict {
		return nil
	}
	// The dictionary written out names the objects it uses, so equal ones are one font.
	key := dict.String()
	font, ok := d.reader.fonts[key]
	if !ok {
		font = newPDFFont(dict)
		d.reader.fonts[key] = font
	}
	return font
}

func (d *pdfDrawing) advance(x float64) { d.text = pdfMatrix{1, 0, 0, 1, x, 0}.mul(d.text) }

func (d *pdfDrawing) show(raw string) {
	s, r := &d.state, d.reader
	if s.font == nil {
		refusePDF(ErrPDFInvalid)
	}
	step := 1
	if s.font.wide {
		step = 2
	}
	if len(raw)%step != 0 {
		refusePDF(ErrPDFInvalid)
	}
	for i := 0; i < len(raw); i += step {
		code := uint32(raw[i])
		if step == 2 {
			code = code<<8 | uint32(raw[i+1])
		}
		text, width := s.font.show(code)
		if r.drawn++; r.drawn > pdfMaxGlyphs || len(text) > 64 {
			refusePDF(ErrPDFTooLarge)
		}
		place := pdfMatrix{s.size * s.scale, 0, 0, s.size, 0, s.rise}.mul(d.text).mul(s.ctm)
		if !s.hidden {
			r.place(text, place, width, s.font.height)
		}
		space := s.charSpace
		if step == 1 && code == ' ' {
			space += s.wordSpace
		}
		d.advance((width*s.size + space) * s.scale)
	}
}

func (r *pdfTextReader) place(text string, at pdfMatrix, width, height float64) {
	if text == pdfUnreadable {
		r.unreadable++
	} else if strings.TrimSpace(text) != "" {
		r.readable++
	}
	size := math.Hypot(at[2], at[3]) * height
	if !(size > 0) {
		return
	}
	if at[0] <= 0 || at[3] <= 0 || math.Abs(at[1]) > 0.05*at[0] {
		r.sideways.WriteString(text)
		return
	}
	x0, x1 := at[4], at[4]+width*at[0]
	r.glyphs = append(r.glyphs, pdfWord{text: text, x0: x0, x1: max(x0, x1), y: at[5], size: size})
}

// draw follows a drawing kept apart from the page.
func (d *pdfDrawing) draw(name string) {
	object := d.resources.Key("XObject").Key(name)
	switch object.Key("Subtype").Name() {
	case "Image":
		d.reader.image = true
	case "Form":
		if d.reader.forms++; d.depth >= pdfMaxDepth || d.reader.forms > pdfMaxForms {
			refusePDF(ErrPDFTooLarge)
		}
		inner := &pdfDrawing{reader: d.reader, resources: d.resources, state: d.state, depth: d.depth + 1}
		if own := object.Key("Resources"); !own.IsNull() {
			inner.resources = own
		}
		if m := object.Key("Matrix"); m.Len() == 6 {
			var matrix pdfMatrix
			for i := range matrix {
				matrix[i] = m.Index(i).Float64()
			}
			inner.state.ctm = matrix.mul(inner.state.ctm)
		}
		inner.run(object)
	default:
		refusePDF(ErrPDFInvalid)
	}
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
