package reconciliation

// The text of a PDF with the place of every word.
//
// The library reads the objects and splits the content of a page into operators; what
// the operators mean is decided here, because the library skips over what it does not
// know. A part of a page that cannot be followed refuses the file: text left out in
// silence is a movement left out in silence.

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"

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
	// pdfMaxPageGlyphs is ten times a page of small print.
	pdfMaxPageGlyphs = 100000
	pdfMaxForms      = 5000
	// pdfMaxDepth bounds the page tree and drawings inside drawings.
	pdfMaxDepth = 32
)

// pdfPage is the text of a page.
type pdfPage struct {
	lines []pdfLine
	// picture is how much of the page is images, or curved shapes, which letters may be.
	picture float64
	// pictures are where they are, and area the size of the page.
	pictures []pdfRect
	area     float64
}

// readPDFText returns the lines of each page from top to bottom, or the reason why the
// file cannot be read. It never returns part of a file.
func readPDFText(clock pdfClock, data []byte) (pages []pdfPage, err error) {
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
	if meter, err = newPDFMeter(data, clock); err != nil {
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

	catalog := file.Trailer().Key("Root")
	r := &pdfTextReader{meter: meter, layers: newPDFLayers(catalog), fonts: map[[sha256.Size]byte]*pdfFont{}}
	r.collect(catalog.Key("Pages"), pdfPageNode{box: pdfEverywhere}, 0)
	for i, node := range r.pages {
		page := r.page(node)
		if len(page.lines) == 0 && r.image || r.unreadable > r.readable {
			return nil, &pdfPageError{ErrPDFNoText, i + 1, "it has only an image, or a font that does not say what its characters are"}
		}
		r.done = append(r.done, page)
	}
	if err := meter.check(); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(r.done, func(p pdfPage) bool { return len(p.lines) > 0 }) {
		return nil, ErrPDFNoText
	}
	return r.done, nil
}

func popPDFArgs(stack *pdf.Stack) []pdf.Value {
	args := make([]pdf.Value, stack.Len())
	for i := len(args) - 1; i >= 0; i-- {
		args[i] = stack.Pop()
	}
	return args
}

// pdfTextReader follows the operators of the pages.
type pdfTextReader struct {
	meter       *pdfMeter
	layers      pdfLayers
	pages       []pdfPageNode
	done        []pdfPage
	nodes       int
	fonts       map[[sha256.Size]byte]*pdfFont
	fontEntries int
	steps       int
	drawn       int // glyphs so far
	forms       int
	compared    int

	// Of the page being read.
	box                  pdfRect
	glyphs               []pdfWord
	marks                []pdfMark
	paints               []pdfPaint
	sideways             strings.Builder
	readable, unreadable int
	image                bool
	// inked is how much of the page is images and curved shapes.
	inked    float64
	pictures []pdfRect
	// layersOff is how many layers that do not show are open.
	layersOff int
}

// mustGoOn stops the reading when the time is over.
func (r *pdfTextReader) mustGoOn() {
	if err := r.meter.check(); err != nil {
		refusePDF(err)
	}
}

// spend counts what the fonts describe.
func (r *pdfTextReader) spend(entries int) {
	if r.fontEntries += entries; r.fontEntries > pdfMaxFontEntries {
		refusePDF(ErrPDFTooLarge)
	}
	if r.steps++; entries > 1000 || r.steps%1024 == 0 {
		r.mustGoOn()
	}
}

func refusePDF(err error) { panic(errPDFAbort{err}) }

// looksLikeMoney is an amount with cents, wherever it is.
var looksLikeMoney = regexp.MustCompile(`\d[.,]\d{2}(\D|$)`)

func (r *pdfTextReader) page(node pdfPageNode) pdfPage {
	r.glyphs, r.marks, r.paints, r.pictures, r.image, r.inked, r.layersOff = nil, nil, nil, nil, false, 0, 0
	r.readable, r.unreadable = 0, 0
	r.sideways.Reset()

	// Seen upright, whatever way the page is turned. Where the origin falls does not
	// matter, only what is above and beside what.
	turn, ok := map[int64]pdfMatrix{
		0: {1, 0, 0, 1, 0, 0}, 90: {0, -1, 1, 0, 0, 0}, 180: {-1, 0, 0, -1, 0, 0}, 270: {0, 1, -1, 0, 0, 0},
	}[((node.rotate%360)+360)%360]
	if !ok {
		refusePDF(ErrPDFInvalid)
	}
	r.box = pdfEverywhere
	if !math.IsInf(node.box.x0, 0) {
		r.box = turn.rect(node.box.x0-1, node.box.y0-1, node.box.x1+1, node.box.y1+1)
	}
	r.checkAnnotations(node.dict.Key("Annots"))
	drawing := &pdfDrawing{reader: r, resources: node.resources, state: pdfState{
		ctm: turn, scale: 1, clip: pdfEverywhere, fill: pdfGray(0), stroke: pdfGray(0), fillAlpha: 1, strokeAlpha: 1}}
	switch contents := node.dict.Key("Contents"); contents.Kind() {
	case pdf.Null:
		// A page with no content has no such key. This one points to what is not there.
		if slices.Contains(node.dict.Keys(), "Contents") {
			refusePDF(ErrPDFInvalid)
		}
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
	page := pdfPage{picture: r.inked / r.box.area(), pictures: r.pictures, area: r.box.area()}
	if math.IsInf(r.box.x0, 0) {
		page.area = 595 * 842
		if r.inked > 0 {
			page.picture = 1 // of a page that does not say its size
		}
	}
	if len(r.glyphs) > 0 && (!r.image || slices.ContainsFunc(r.marks, func(m pdfMark) bool { return !m.hidden })) {
		page.lines = joinPDFLines(r.visible())
	}
	return page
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
	// mode is how letters are drawn; 3 is not at all.
	mode int

	clip                   pdfRect
	fill, stroke           pdfColor
	fillSpace, strokeSpace pdfSpace
	fillAlpha, strokeAlpha float64
}

// pdfDrawing is a page, or a drawing used by one.
type pdfDrawing struct {
	reader     *pdfTextReader
	resources  pdf.Value
	state      pdfState
	saved      []pdfState
	text, line pdfMatrix
	depth      int
	fonts      map[string]*pdfFont // by the names the resources give them
	layers     map[string]bool     // whether each one is off
	path       []pdfSubpath
	// clipping is set when the path being made will cut what comes after it.
	clipping bool
	// marked says of each open part of the content whether it is on a layer that is off.
	marked []bool
}

// pdfIgnored are the operators that change nothing of what shows.
var pdfIgnored = wordSet("BX d d0 d1 DP ET EX h i j J M MP ri w")

func (d *pdfDrawing) run(stream pdf.Value) {
	if stream.Kind() != pdf.Stream || stream.Key("Length").Kind() != pdf.Integer {
		refusePDF(ErrPDFInvalid)
	}
	d.reader.meter.mustEnd(stream)
	pdf.Interpret(stream, func(stack *pdf.Stack, op string) {
		d.reader.mustGoOn()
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
		// From 4 on, letters also cut what comes after them.
		if s.mode = int(number(1)); s.mode < 0 || s.mode > 3 {
			refusePDF(ErrPDFInvalid)
		}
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
		if d.doPaint(op, args, number) {
			return
		}
		// An image written among the operators cannot be told from them, and what is
		// not an operator may be two with nothing between.
		if !pdfIgnored[op] {
			refusePDF(ErrPDFInvalid)
		}
	}
}

func (d *pdfDrawing) font(name string) *pdfFont {
	if font, ok := d.fonts[name]; ok {
		return font
	}
	dict := d.resources.Key("Font").Key(name)
	if dict.Kind() != pdf.Dict {
		return nil
	}
	// The dictionary written out names the objects it uses, so equal ones are one font.
	key := sha256.Sum256([]byte(dict.String()))
	font, ok := d.reader.fonts[key]
	if !ok {
		if len(d.reader.fonts) >= pdfMaxFonts {
			refusePDF(ErrPDFTooLarge)
		}
		font = newPDFFont(dict, d.reader.spend)
		d.reader.fonts[key] = font
	}
	if d.fonts == nil {
		d.fonts = map[string]*pdfFont{}
	}
	d.fonts[name] = font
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
		if r.drawn++; r.drawn > pdfMaxGlyphs || len(r.glyphs) > pdfMaxPageGlyphs {
			refusePDF(ErrPDFTooLarge)
		}
		if r.drawn%1024 == 0 {
			r.mustGoOn()
		}
		place := pdfMatrix{s.size * s.scale, 0, 0, s.size, 0, s.rise}.mul(d.text).mul(s.ctm)
		d.place(text, place, width)
		space := s.charSpace
		if step == 1 && code == ' ' {
			space += s.wordSpace
		}
		d.advance((width*s.size + space) * s.scale)
	}
}

func (d *pdfDrawing) place(text string, at pdfMatrix, width float64) {
	r := d.reader
	size := math.Hypot(at[2], at[3]) * d.state.font.height
	if !(size > 0) {
		return
	}
	if at[0] <= 0 || at[3] <= 0 || math.Abs(at[1]) > 0.05*at[0] {
		if d.state.mode != 3 {
			r.sideways.WriteString(text)
		}
		return
	}
	g := pdfWord{text: text, x0: at[4], x1: max(at[4], at[4]+width*at[0]), y: at[5], size: size}
	mark := d.mark(letterBox(g))
	if !mark.hidden {
		if text == pdfUnreadable {
			r.unreadable++
		} else if strings.TrimSpace(text) != "" {
			r.readable++
		}
	}
	r.glyphs, r.marks = append(r.glyphs, g), append(r.marks, mark)
}

// draw follows a drawing kept apart from the page.
func (d *pdfDrawing) draw(name string) {
	object := d.resources.Key("XObject").Key(name)
	if !object.Key("OC").IsNull() && d.hiddenLayer(object, "OC", name) {
		d.reader.layersOff++
		defer func() { d.reader.layersOff-- }()
	}
	switch object.Key("Subtype").Name() {
	case "Image":
		d.reader.image = true
		box := d.state.ctm.rect(0, 0, 1, 1).and(d.state.clip)
		d.reader.picture(box)
		solid := object.Key("SMask").IsNull() && object.Key("Mask").IsNull() && !object.Key("ImageMask").Bool()
		d.reader.paint(pdfPaint{box: box, hides: solid && d.state.fillAlpha >= pdfOpaque})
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
		if box := object.Key("BBox"); box.Len() == 4 {
			inner.state.clip = inner.state.clip.and(inner.state.ctm.rect(box.Index(0).Float64(), box.Index(1).Float64(), box.Index(2).Float64(), box.Index(3).Float64()))
		}
		inner.run(object)
		for range inner.marked {
			inner.closeMark()
		}
	default:
		refusePDF(ErrPDFInvalid)
	}
}
