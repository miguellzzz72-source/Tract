package reconciliation

// What a person sees of a page. Text may be written and not show: in the color of the
// paper, under a box, outside the page, on a layer that is off. Read as if it showed, it
// would put in a statement movements nobody sees in it.

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/ledongthuc/pdf"
)

const (
	pdfMaxPaints   = 50000 // on one page
	pdfMaxSubpaths = 100000
	// pdfMaxCompared bounds how many times, in a file, a letter is held against a box.
	pdfMaxCompared = 1 << 30
	// pdfOpaque is how solid something has to be to hide what is under it.
	pdfOpaque = 0.95
	// pdfSmallest is the smallest letter anyone can read, in points.
	pdfSmallest = 1.0
)

type pdfRect struct{ x0, y0, x1, y1 float64 }

var pdfEverywhere = pdfRect{math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)}

func (r pdfRect) and(o pdfRect) pdfRect {
	return pdfRect{max(r.x0, o.x0), max(r.y0, o.y0), min(r.x1, o.x1), min(r.y1, o.y1)}
}

func (r pdfRect) has(x, y float64) bool { return x >= r.x0 && x <= r.x1 && y >= r.y0 && y <= r.y1 }

func (r pdfRect) holds(o pdfRect) bool {
	return o.x0 >= r.x0 && o.x1 <= r.x1 && o.y0 >= r.y0 && o.y1 <= r.y1
}

func (r pdfRect) area() float64 { return max(r.x1-r.x0, 0) * max(r.y1-r.y0, 0) }

// around is the rectangle that holds the points.
func (r *pdfRect) around(x, y float64) {
	*r = pdfRect{min(r.x0, x), min(r.y0, y), max(r.x1, x), max(r.y1, y)}
}

var pdfNowhere = pdfRect{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}

func (m pdfMatrix) point(x, y float64) (float64, float64) {
	return x*m[0] + y*m[2] + m[4], x*m[1] + y*m[3] + m[5]
}

// rect is where a rectangle falls.
func (m pdfMatrix) rect(x0, y0, x1, y1 float64) pdfRect {
	r := pdfNowhere
	for _, p := range [][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		r.around(m.point(p[0], p[1]))
	}
	return r
}

// pdfColor is what is painted with. One that is not known is a pattern, a gradient or an
// image, and is taken to tell itself from the text on it.
type pdfColor struct {
	rgb   [3]float64
	known bool
}

func pdfGray(g float64) pdfColor { return pdfColor{[3]float64{g, g, g}, true} }

func (c pdfColor) same(o pdfColor) bool {
	return c.known && o.known && math.Abs(c.rgb[0]-o.rgb[0]) < 0.06 && math.Abs(c.rgb[1]-o.rgb[1]) < 0.06 && math.Abs(c.rgb[2]-o.rgb[2]) < 0.06
}

// pdfSpace is how the numbers of a color are read.
type pdfSpace int

const (
	// spaceByCount goes by how many numbers there are: one is gray, three are red, green
	// and blue, four are the inks.
	spaceByCount pdfSpace = iota
	// spaceTint is an ink of its own. None of it is the color of the paper.
	spaceTint
	spaceUnknown
)

func (s pdfSpace) color(n []float64) pdfColor {
	switch {
	case s == spaceUnknown:
	case s == spaceTint:
		if !slices.ContainsFunc(n, func(v float64) bool { return v > 0.05 }) {
			return pdfGray(1)
		}
	case len(n) == 1:
		return pdfGray(n[0])
	case len(n) == 3:
		return pdfColor{[3]float64{n[0], n[1], n[2]}, true}
	case len(n) == 4:
		return pdfColor{[3]float64{(1 - n[0]) * (1 - n[3]), (1 - n[1]) * (1 - n[3]), (1 - n[2]) * (1 - n[3])}, true}
	}
	return pdfColor{}
}

func (d *pdfDrawing) space(name string) pdfSpace {
	switch name {
	case "DeviceGray", "DeviceRGB", "DeviceCMYK":
		return spaceByCount
	}
	space := d.resources.Key("ColorSpace").Key(name)
	kind := space.Name()
	if space.Kind() == pdf.Array {
		kind = space.Index(0).Name()
	}
	switch kind {
	case "DeviceGray", "DeviceRGB", "DeviceCMYK", "CalGray", "CalRGB", "ICCBased":
		return spaceByCount
	case "Separation", "DeviceN":
		return spaceTint
	}
	return spaceUnknown
}

// pdfSubpath is one closed shape of a path.
type pdfSubpath struct {
	box    pdfRect
	points [][2]float64 // up to five
	curved bool
}

// square reports whether the shape is its own box.
func (s pdfSubpath) square() bool {
	if s.curved || len(s.points) < 4 || len(s.points) > 5 {
		return false
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.1 }
	return !slices.ContainsFunc(s.points, func(p [2]float64) bool {
		return !near(p[0], s.box.x0) && !near(p[0], s.box.x1) || !near(p[1], s.box.y0) && !near(p[1], s.box.y1)
	})
}

func (d *pdfDrawing) begin() *pdfSubpath {
	if len(d.path) >= pdfMaxSubpaths {
		refusePDF(ErrPDFTooLarge)
	}
	d.path = append(d.path, pdfSubpath{box: pdfNowhere})
	return &d.path[len(d.path)-1]
}

func (d *pdfDrawing) extend(curved bool, numbers ...float64) {
	if len(d.path) == 0 {
		d.begin()
	}
	s := &d.path[len(d.path)-1]
	s.curved = s.curved || curved
	for i := 0; i+1 < len(numbers); i += 2 {
		x, y := d.state.ctm.point(numbers[i], numbers[i+1])
		s.box.around(x, y)
		if len(s.points) < 6 {
			s.points = append(s.points, [2]float64{x, y})
		}
	}
}

// finish ends a path: it is painted, or cuts what comes after, or both.
func (d *pdfDrawing) finish(fill bool) {
	s, r := &d.state, d.reader
	if fill {
		// A box inside another may be a hole in it, as in a frame.
		nested := len(d.path) > 200 || slices.ContainsFunc(d.path, func(outer pdfSubpath) bool {
			return slices.ContainsFunc(d.path, func(inner pdfSubpath) bool { return outer.box != inner.box && outer.box.holds(inner.box) })
		})
		for _, sub := range d.path {
			box := sub.box.and(s.clip)
			// Of any other shape only the box around it is known, not what it leaves out.
			p := pdfPaint{box: box}
			if !nested && sub.square() && s.fillAlpha >= pdfOpaque {
				p.color, p.hides = s.fill, true
			}
			r.paint(p)
			if sub.curved {
				r.picture(box)
			}
		}
	}
	if d.clipping && len(d.path) > 0 {
		all := pdfNowhere
		for _, sub := range d.path {
			all.around(sub.box.x0, sub.box.y0)
			all.around(sub.box.x1, sub.box.y1)
		}
		s.clip = s.clip.and(all)
	}
	d.path, d.clipping = nil, false
}

// pdfPaint is something painted over a part of the page.
type pdfPaint struct {
	box   pdfRect
	color pdfColor
	hides bool
	// after is how many characters were there before it.
	after int
}

func (r *pdfTextReader) paint(p pdfPaint) {
	if !(p.box.x1-p.box.x0 > 2 && p.box.y1-p.box.y0 > 2) {
		return // a line
	}
	if len(r.paints) >= pdfMaxPaints {
		refusePDF(ErrPDFTooLarge)
	}
	p.after = len(r.glyphs)
	r.paints = append(r.paints, p)
}

// picture takes note of an image, or of a curved shape.
func (r *pdfTextReader) picture(box pdfRect) {
	area := box.and(r.box).area()
	if area == 0 {
		return
	}
	if r.inked += area; len(r.pictures) >= pdfMaxPaints {
		refusePDF(ErrPDFTooLarge)
	}
	r.pictures = append(r.pictures, box.and(r.box))
}

// pdfMark is what decides whether a character shows.
type pdfMark struct {
	color  pdfColor
	hidden bool
}

func (d *pdfDrawing) mark(at pdfRect) pdfMark {
	s := &d.state
	x, y := (at.x0+at.x1)/2, (at.y0+at.y1)/2
	color, alpha := s.fill, s.fillAlpha
	if s.mode == 1 || s.mode == 2 && !color.known {
		color, alpha = s.stroke, s.strokeAlpha
	}
	return pdfMark{color: color, hidden: s.mode == 3 || alpha < 0.05 || d.reader.layersOff > 0 || at.y1-at.y0 < 0.6*pdfSmallest ||
		!s.clip.has(x, y) || !d.reader.box.has(x, y)}
}

// letterBox is about where a character has ink.
func letterBox(g pdfWord) pdfRect { return pdfRect{g.x0, g.y, g.x1, g.y + 0.6*g.size} }

// visible drops the characters that do not show, and refuses the page when they say an
// amount or a date: there it is not known which of the two readings is the statement.
func (r *pdfTextReader) visible() []pdfWord {
	if r.compared += len(r.glyphs) * len(r.paints); r.compared > pdfMaxCompared {
		refusePDF(ErrPDFTooLarge)
	}
	var out []pdfWord
	var unseen strings.Builder
	var last pdfWord
	for i, g := range r.glyphs {
		if i%256 == 0 {
			r.mustGoOn()
		}
		if !r.hides(i) {
			out = append(out, g)
			continue
		}
		if g.y != last.y || g.x0-last.x1 > 0.5*g.size || g.x0 < last.x0 {
			unseen.WriteByte(' ')
		}
		unseen.WriteString(g.text)
		last = g
	}
	if text := unseen.String(); looksLikeMoney.MatchString(text) || looksLikeDate.MatchString(text) {
		refusePDF(&pdfPageError{ErrPDFInvalid, len(r.done) + 1, "it has amounts or dates that do not show"})
	}
	return out
}

var looksLikeDate = regexp.MustCompile(`(^|\D)\d{2}[/.-]\d{2}([/.-]\d{2,4})?(\D|$)`)

func (r *pdfTextReader) hides(i int) bool {
	g, mark := r.glyphs[i], r.marks[i]
	if strings.TrimSpace(g.text) == "" {
		return false
	}
	if mark.hidden {
		return true
	}
	box := letterBox(g)
	x, y := (box.x0+box.x1)/2, (box.y0+box.y1)/2
	under := pdfGray(1)
	for _, p := range r.paints {
		if !p.box.has(x, y) {
			continue
		}
		if p.after <= i {
			under = p.color
		} else if p.hides {
			return true
		}
	}
	return mark.color.same(under)
}

// pdfLayers are the optional layers of a file and whether they show.
type pdfLayers struct {
	// all show unless there is something here.
	all bool
	// listed are the ones that differ from the rest, by the number of their object.
	listed  map[string]bool
	restOff bool
	// unsure is set when it depends on what the reader is doing.
	unsure bool
}

var pdfReference = regexp.MustCompile(`\d+ \d+ R`)

func newPDFLayers(catalog pdf.Value) pdfLayers {
	layers := catalog.Key("OCProperties").Key("D")
	l := pdfLayers{listed: map[string]bool{}, unsure: layers.Key("AS").Len() > 0, restOff: layers.Key("BaseState").Name() == "OFF"}
	list := layers.Key("OFF")
	if l.restOff {
		list = layers.Key("ON")
	}
	// Values do not tell which object they are; written out, the list does.
	for _, reference := range pdfReference.FindAllString(list.String(), -1) {
		l.listed[reference] = true
	}
	l.all = !l.unsure && !l.restOff && len(l.listed) == 0
	return l
}

var pdfNamedReference = regexp.MustCompile(`/([^\s/<>\[\]()]+) (\d+ \d+ R)`)

// layerOff reports whether what an optional layer has is not shown, or may not be. The
// layer is the one the owner names with the key.
func (r *pdfTextReader) layerOff(owner pdf.Value, key string) bool {
	if r.layers.all {
		return false
	}
	if r.layers.unsure || len(key) > 127 || owner.Key(key).Key("Type").Name() != "OCG" {
		return true
	}
	for _, m := range pdfNamedReference.FindAllStringSubmatch(owner.String(), -1) {
		if m[1] == key {
			return r.layers.listed[m[2]] != r.layers.restOff
		}
	}
	return true
}

// hiddenLayer is layerOff remembered, because a page may enter a layer many times.
func (d *pdfDrawing) hiddenLayer(owner pdf.Value, key, name string) bool {
	if d.reader.layers.all {
		return false
	}
	off, ok := d.layers[name]
	if !ok {
		if off = d.reader.layerOff(owner, key); d.layers == nil {
			d.layers = map[string]bool{}
		}
		d.layers[name] = off
	}
	return off
}

// doPaint follows the operators that make shapes, choose colors and open layers.
func (d *pdfDrawing) doPaint(op string, args []pdf.Value, number func(int) float64) bool {
	s := &d.state
	numbers := func(n int) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = number(n - i)
		}
		return out
	}
	// color reads the numbers there are; a pattern has a name after them.
	color := func(space pdfSpace) pdfColor {
		if len(args) == 0 || len(args) > 32 || args[len(args)-1].Kind() == pdf.Name {
			return pdfColor{}
		}
		return space.color(numbers(len(args)))
	}
	name := func() string {
		if len(args) == 0 {
			return ""
		}
		return args[len(args)-1].Name()
	}
	switch op {
	case "m":
		d.begin()
		d.extend(false, numbers(2)...)
	case "l":
		d.extend(false, numbers(2)...)
	case "c":
		d.extend(true, numbers(6)...)
	case "v", "y":
		d.extend(true, numbers(4)...)
	case "re":
		r := numbers(4)
		x0, y0, x1, y1 := r[0], r[1], r[0]+r[2], r[1]+r[3]
		d.begin()
		d.extend(false, x0, y0, x1, y0, x1, y1, x0, y1)
	case "W", "W*":
		d.clipping = true
	case "f", "F", "f*", "B", "B*", "b", "b*":
		d.finish(true)
	case "n", "S", "s":
		d.finish(false)
	case "sh":
		d.reader.paint(pdfPaint{box: s.clip.and(d.reader.box)})
	case "g":
		s.fill, s.fillSpace = pdfGray(number(1)), spaceByCount
	case "G":
		s.stroke, s.strokeSpace = pdfGray(number(1)), spaceByCount
	case "rg", "k":
		s.fillSpace = spaceByCount
		s.fill = spaceByCount.color(numbers(map[string]int{"rg": 3, "k": 4}[op]))
	case "RG", "K":
		s.strokeSpace = spaceByCount
		s.stroke = spaceByCount.color(numbers(map[string]int{"RG": 3, "K": 4}[op]))
	case "cs":
		s.fill, s.fillSpace = pdfGray(0), d.space(name())
	case "CS":
		s.stroke, s.strokeSpace = pdfGray(0), d.space(name())
	case "sc", "scn":
		s.fill = color(s.fillSpace)
	case "SC", "SCN":
		s.stroke = color(s.strokeSpace)
	case "gs":
		look := d.resources.Key("ExtGState").Key(name())
		if !look.Key("Font").IsNull() {
			refusePDF(ErrPDFInvalid)
		}
		if alpha := look.Key("ca"); !alpha.IsNull() {
			s.fillAlpha = alpha.Float64()
		}
		if alpha := look.Key("CA"); !alpha.IsNull() {
			s.strokeAlpha = alpha.Float64()
		}
	case "BMC", "BDC":
		off := len(args) == 2 && args[0].Name() == "OC" && d.hiddenLayer(d.resources.Key("Properties"), name(), "/"+name())
		if d.marked = append(d.marked, off); len(d.marked) > 1000 {
			refusePDF(ErrPDFInvalid)
		}
		if off {
			d.reader.layersOff++
		}
	case "EMC":
		d.closeMark()
	default:
		return false
	}
	return true
}

func (d *pdfDrawing) closeMark() {
	if n := len(d.marked); n > 0 {
		if d.marked[n-1] {
			d.reader.layersOff--
		}
		d.marked = d.marked[:n-1]
	}
}
