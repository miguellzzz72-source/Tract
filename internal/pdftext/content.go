package pdftext

import (
	"errors"
	"math"
)

// matrix is how the page is moved, turned and scaled.
type matrix [6]float64

var still = matrix{1, 0, 0, 1, 0, 0}

func (m matrix) times(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

func (m matrix) apply(x, y float64) (float64, float64) {
	return x*m[0] + y*m[2] + m[4], x*m[1] + y*m[3] + m[5]
}

// state is what the instructions of a page change and restore.
type state struct {
	place          matrix
	face           *font
	size, leading  float64
	spacing, words float64
	stretch, rise  float64
	hidden         bool
}

// mark is a letter on the page. Top and left are zero.
type mark struct {
	text        string
	left, right float64
	line        float64 // Where its baseline is.
	size        float64
}

// painter goes through the instructions of a page and keeps the letters.
type painter struct {
	*document
	state
	saved      []state
	text, line matrix
	marks      []mark
	// unknown counts the letters the file does not say what are.
	unknown int
	// seen is the part of the page that shows.
	seen [4]float64
	// pictures is how much of the page its pictures take, from 0 to 1 or more.
	pictures float64
}

const maxForms = 8

func (d *document) draw(p page) (*painter, error) {
	if d.covered(p) {
		return nil, ErrCovered
	}
	pt, err := d.drawTurned(p)
	if err == nil && len(pt.marks) == 0 && p.rotate != 0 {
		p.rotate = 0 // Its text lies on its side. Read it as it was written.
		return d.drawTurned(p)
	}
	return pt, err
}

// covered says whether a page has something written over it: a note, a stamp, or a field
// that was filled in. A link and a signature say nothing about the movements.
func (d *document) covered(p page) bool {
	for _, v := range d.list(p.dict["Annots"]) {
		note := d.dict(v)
		switch d.resolve(note["Subtype"]) {
		case name("FreeText"), name("Stamp"):
			return true
		case name("Widget"):
			kind, value := d.resolve(note["FT"]), d.resolve(note["V"])
			if above := d.dict(note["Parent"]); above != nil {
				if kind == nil {
					kind = d.resolve(above["FT"])
				}
				if value == nil {
					value = d.resolve(above["V"])
				}
			}
			if text, ok := value.(string); ok && kind != name("Sig") && text != "" {
				return true
			}
		}
	}
	return false
}

func (d *document) drawTurned(p page) (*painter, error) {
	pt := &painter{document: d, state: state{place: upright(p), stretch: 1}, text: still, line: still}
	shown := p.box
	if p.crop != nil {
		shown = *p.crop
	}
	x0, y0 := pt.place.apply(shown[0], shown[1])
	x1, y1 := pt.place.apply(shown[2], shown[3])
	pt.seen = [4]float64{min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)}
	var data []byte
	parts := d.list(p.dict["Contents"])
	if parts == nil {
		parts = []any{p.dict["Contents"]}
	}
	for _, v := range parts {
		st, ok := d.resolve(v).(*stream)
		if !ok {
			if v == nil {
				continue // An empty page.
			}
			return nil, ErrInvalid
		}
		part, err := d.open(st)
		if errors.Is(err, ErrTooLarge) {
			return nil, err
		}
		if err != nil {
			return nil, ErrInvalid
		}
		data = append(append(data, part...), '\n')
	}
	return pt, pt.run(data, p.resources, 0)
}

// upright puts the top left corner at zero, with the page the way a person sees it.
func upright(p page) matrix {
	left, bottom, right, top := min(p.box[0], p.box[2]), min(p.box[1], p.box[3]), max(p.box[0], p.box[2]), max(p.box[1], p.box[3])
	switch ((p.rotate % 360) + 360) % 360 {
	case 90:
		return matrix{0, 1, 1, 0, -bottom, -left}
	case 180:
		return matrix{-1, 0, 0, 1, right, -bottom}
	case 270:
		return matrix{0, -1, -1, 0, top, right}
	}
	return matrix{1, 0, 0, -1, -left, top}
}

func (p *painter) run(data []byte, resources dict, depth int) error {
	s, args := scanner{data: data}, []any{}
	open := len(p.saved)
	number := func(i int) float64 {
		if i < len(args) {
			n, _ := args[i].(float64)
			return n
		}
		return 0
	}
	six := func() matrix {
		return matrix{number(0), number(1), number(2), number(3), number(4), number(5)}
	}
	for {
		v, ok := s.next(0)
		if !ok {
			return nil
		}
		op, isOperator := v.(operator)
		if !isOperator {
			if args = append(args, v); len(args) > 100 {
				args = args[50:]
			}
			continue
		}
		if p.steps++; p.steps > maxSteps {
			return ErrTooLarge
		}
		switch op {
		case "q":
			if len(p.saved) < 1000 {
				p.saved = append(p.saved, p.state)
			}
		case "Q":
			if len(p.saved) > open {
				p.state = p.saved[len(p.saved)-1]
				p.saved = p.saved[:len(p.saved)-1]
			}
		case "cm":
			p.place = six().times(p.place)
		case "BT":
			p.text, p.line = still, still
		case "Tf":
			if len(args) == 2 {
				if n, ok := args[0].(name); ok {
					p.face = nil
					if f := p.dict(resources["Font"])[n]; f != nil {
						p.face = p.document.font(f)
					}
				}
				p.size = number(1)
			}
		case "Tc":
			p.spacing = number(0)
		case "Tw":
			p.words = number(0)
		case "Tz":
			p.stretch = number(0) / 100
		case "TL":
			p.leading = number(0)
		case "Tr":
			p.hidden = number(0) == 3 || number(0) == 7
		case "Ts":
			p.rise = number(0)
		case "Td", "TD":
			if op == "TD" {
				p.leading = -number(1)
			}
			p.newLine(number(0), number(1))
		case "Tm":
			p.text, p.line = six(), six()
		case "T*":
			p.newLine(0, -p.leading)
		case "Tj", "'", "\"":
			if op != "Tj" {
				if op == "\"" {
					p.words, p.spacing = number(0), number(1)
				}
				p.newLine(0, -p.leading)
			}
			if len(args) > 0 {
				text, _ := args[len(args)-1].(string)
				p.show(text)
			}
		case "TJ":
			if len(args) > 0 {
				list, _ := args[len(args)-1].([]any)
				for _, v := range list {
					switch v := v.(type) {
					case string:
						p.show(v)
					case float64:
						p.advance(-v / 1000 * p.size * p.stretch)
					}
				}
			}
		case "Do":
			if len(args) > 0 {
				if err := p.form(args[0], resources, depth); err != nil {
					return err
				}
			}
		case "BI":
			s.skipPicture()
		}
		args = args[:0]
	}
}

// skipPicture jumps over the bytes of a picture that is among the instructions.
func (s *scanner) skipPicture() {
	for {
		v, ok := s.next(0)
		if !ok {
			return
		}
		if v == operator("ID") {
			break
		}
	}
	for ; s.at+2 < len(s.data); s.at++ {
		if isSpace(s.data[s.at]) && s.data[s.at+1] == 'E' && s.data[s.at+2] == 'I' && (s.at+3 == len(s.data) || isSpace(s.data[s.at+3])) {
			s.at += 3
			return
		}
	}
	s.at = len(s.data)
}

func (p *painter) form(v any, resources dict, depth int) error {
	n, _ := v.(name)
	st, ok := p.resolve(p.dict(resources["XObject"])[n]).(*stream)
	if !ok || st.dict["Subtype"] != name("Form") || depth >= maxForms {
		if ok && st.dict["Subtype"] == name("Image") {
			if page := (p.seen[2] - p.seen[0]) * (p.seen[3] - p.seen[1]); page > 0 {
				p.pictures += math.Abs(p.place[0]*p.place[3]-p.place[1]*p.place[2]) / page
			}
		}
		return nil
	}
	data, err := p.open(st)
	if errors.Is(err, ErrTooLarge) {
		return err
	}
	if err != nil {
		return ErrInvalid
	}
	before, text, line := p.state, p.text, p.line
	if m := p.list(st.dict["Matrix"]); len(m) == 6 {
		var move matrix
		for i := range m {
			move[i] = p.number(m[i], 0)
		}
		p.place = move.times(p.place)
	}
	own := p.dict(st.dict["Resources"])
	if own == nil {
		own = resources
	}
	err = p.run(data, own, depth+1)
	p.state, p.text, p.line = before, text, line
	return err
}

func (p *painter) newLine(x, y float64) {
	p.line = matrix{1, 0, 0, 1, x, y}.times(p.line)
	p.text = p.line
}

// shows says whether a letter is on the page, and not past its edge.
func (p *painter) shows(left, right, bottom, top float64) bool {
	x, y := (left+right)/2, (bottom+top)/2
	return x >= p.seen[0] && x <= p.seen[2] && y >= p.seen[1] && y <= p.seen[3]
}

func (p *painter) advance(x float64) { p.text = matrix{1, 0, 0, 1, x, 0}.times(p.text) }

func (p *painter) show(s string) {
	if p.face == nil {
		return
	}
	for _, l := range p.face.letters(s) {
		p.steps++
		width := l.width * p.size
		to := p.text.times(p.place)
		x0, y0 := to.apply(0, p.rise)
		x1, y1 := to.apply(width*p.stretch, p.rise)
		_, high := to.apply(0, p.rise+p.size)
		// Only text that goes from left to right is read. What is written along the side
		// of a page is not in its table.
		if size := y0 - high; !p.hidden && p.shows(x0, x1, y0, high) && size > 0.5 && x1 >= x0 && y1-y0 < size/10 && y0-y1 < size/10 {
			if l.text == "" {
				p.unknown++
			} else {
				p.marks = append(p.marks, mark{text: l.text, left: x0, right: x1, line: y0, size: size})
			}
		}
		move := width + p.spacing
		if l.space {
			move += p.words
		}
		p.advance(move * p.stretch)
	}
}
