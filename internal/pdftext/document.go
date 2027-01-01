package pdftext

import (
	"bytes"
	"errors"
)

var (
	// ErrInvalid is a file that is not a PDF, or is broken beyond reading.
	ErrInvalid = errors.New("pdftext: not a readable PDF")
	// ErrPassword is a file that asks for a password to be opened. One that is only locked
	// against printing or copying, and that any reader opens, is read.
	ErrPassword = errors.New("pdftext: the PDF asks for a password")
	// ErrNoText is a file with pictures of text, like a scan, or whose letters have no
	// meaning a program could know.
	ErrNoText = errors.New("pdftext: the PDF has no text, only pictures")
	// ErrCovered is a file with notes, stamps or filled fields over its pages, which a person
	// sees and its text does not say.
	ErrCovered = errors.New("pdftext: the PDF has notes or form fields over its pages")
	// ErrTooLarge is a file that goes over one of the limits.
	ErrTooLarge = errors.New("pdftext: the PDF is too large or too complex")
)

const (
	maxPages   = 200
	maxObjects = 200_000
	// maxDecoded is how much all the streams that are opened may unpack to.
	maxDecoded = 64 << 20
	// maxSteps counts the instructions of all pages, and the letters they draw.
	maxSteps = 4_000_000
)

// document finds the objects by looking for them in the file and not by its index. The index
// of files that went through several programs is often wrong, and every object says its own
// number. When a number comes twice the last one is the one that counts, as in a file changed
// after it was made.
type document struct {
	data    []byte
	objects map[int]any
	trailer dict
	crypt   *crypt
	decoded int
	steps   int
	fonts   map[ref]*font
}

func open(data []byte) (*document, error) {
	if at := bytes.Index(data[:min(len(data), 1024)], []byte("%PDF-")); at < 0 {
		return nil, ErrInvalid
	}
	d := &document{data: data, objects: map[int]any{}, trailer: dict{}, fonts: map[ref]*font{}}
	if err := d.findObjects(); err != nil {
		return nil, err
	}
	if enc, ok := d.resolve(d.trailer["Encrypt"]).(dict); ok {
		var err error
		if d.crypt, err = newCrypt(d, enc); err != nil {
			return nil, err
		}
	}
	return d, d.unpackObjects()
}

// findObjects goes through the file once, jumping over the contents of the streams.
func (d *document) findObjects() error {
	s := scanner{data: d.data}
	find := func(what string) int {
		if i := bytes.Index(d.data[s.at:], []byte(what)); i >= 0 {
			return s.at + i
		}
		return len(d.data)
	}
	// Looked for again only after it was passed, or a file without one would be read whole
	// for each object.
	trailer := find("trailer")
	for {
		if trailer < s.at {
			trailer = find("trailer")
		}
		at := find("obj")
		if trailer < at {
			s.at = trailer + len("trailer")
			if t, ok := s.next(0); ok {
				d.readTrailer(t)
			}
			continue
		}
		if at == len(d.data) {
			return nil
		}
		s.at = at + len("obj")
		id, ok := idBefore(d.data[:at])
		if !ok {
			continue
		}
		if len(d.objects) >= maxObjects {
			return ErrTooLarge
		}
		value, ok := s.next(0)
		if !ok {
			return nil
		}
		if dic, isDict := value.(dict); isDict {
			if raw, after, isStream := d.streamAfter(dic, s.at); isStream {
				s.at = after
				if dic["Type"] == name("XRef") {
					d.readTrailer(dic)
				}
				value = &stream{dict: dic, raw: raw, id: id}
			}
		}
		d.objects[id.num] = value
	}
}

// idBefore reads the "12 0 " before the word obj.
func idBefore(data []byte) (ref, bool) {
	number := func(at int) (n, before int, ok bool) {
		for at > 0 && isSpace(data[at-1]) {
			at--
		}
		last := at
		for at > 0 && last-at < 9 && data[at-1] >= '0' && data[at-1] <= '9' {
			at--
		}
		for _, c := range data[at:last] {
			n = n*10 + int(c-'0')
		}
		return n, at, at < last
	}
	gen, at, ok := number(len(data))
	if !ok || at == 0 || !isSpace(data[at-1]) {
		return ref{}, false
	}
	num, _, ok := number(at)
	return ref{num, gen}, ok && num > 0
}

func (d *document) readTrailer(value any) {
	if t, ok := value.(dict); ok {
		for _, key := range []name{"Root", "Encrypt", "ID"} {
			if v := t[key]; v != nil {
				d.trailer[key] = v
			}
		}
	}
}

func (d *document) streamAfter(dic dict, at int) (raw []byte, after int, ok bool) {
	s := scanner{data: d.data, at: at}
	s.skip()
	if !bytes.HasPrefix(d.data[s.at:], []byte("stream")) {
		return nil, 0, false
	}
	from := s.at + len("stream")
	if from < len(d.data) && d.data[from] == '\r' {
		from++
	}
	if from < len(d.data) && d.data[from] == '\n' {
		from++
	}
	// The length is right in most files, and it is the only way past a stream that has the
	// word endstream in it.
	if n, isNumber := dic["Length"].(float64); isNumber && n >= 0 && from+int(n) <= len(d.data) {
		to := from + int(n)
		rest := scanner{data: d.data, at: to}
		rest.skip()
		if bytes.HasPrefix(d.data[rest.at:], []byte("endstream")) {
			return d.data[from:to], rest.at, true
		}
	}
	to := bytes.Index(d.data[from:], []byte("endstream"))
	if to < 0 {
		return d.data[from:], len(d.data), true
	}
	return bytes.TrimRight(d.data[from:from+to], "\r\n"), from + to, true
}

// unpackObjects opens the streams that hold other objects.
func (d *document) unpackObjects() error {
	var packs []*stream
	for _, v := range d.objects {
		if st, ok := v.(*stream); ok && st.dict["Type"] == name("ObjStm") {
			packs = append(packs, st)
		}
	}
	// By place in the file, so that the last one counts here too.
	sortStreams(packs, d.data)
	direct := map[int]bool{}
	for num := range d.objects {
		direct[num] = true
	}
	for _, st := range packs {
		data, err := d.open(st)
		if errors.Is(err, ErrTooLarge) {
			return err
		}
		n, first := d.integer(st.dict["N"]), d.integer(st.dict["First"])
		if err != nil || n < 0 || first < 0 || first > len(data) {
			continue
		}
		head := scanner{data: data[:first]}
		for range n {
			num, ok1 := head.next(0)
			at, ok2 := head.next(0)
			number, ok3 := num.(float64)
			offset, ok4 := at.(float64)
			if !ok1 || !ok2 || !ok3 || !ok4 || offset < 0 || first+int(offset) >= len(data) {
				break
			}
			if len(d.objects) >= maxObjects {
				return ErrTooLarge
			}
			if direct[int(number)] {
				continue
			}
			body := scanner{data: data, at: first + int(offset)}
			if v, ok := body.next(0); ok {
				d.objects[int(number)] = v
			}
		}
	}
	return nil
}

// resolve follows a reference to what it names.
func (d *document) resolve(v any) any {
	for range 20 {
		r, ok := v.(ref)
		if !ok {
			return v
		}
		v = d.objects[r.num]
	}
	return nil
}

func (d *document) integer(v any) int {
	n, _ := d.resolve(v).(float64)
	return int(n)
}

func (d *document) number(v any, otherwise float64) float64 {
	if n, ok := d.resolve(v).(float64); ok {
		return n
	}
	return otherwise
}

func (d *document) dict(v any) dict {
	switch v := d.resolve(v).(type) {
	case dict:
		return v
	case *stream:
		return v.dict
	}
	return nil
}

func (d *document) list(v any) []any {
	l, _ := d.resolve(v).([]any)
	return l
}

// page is a page with what it takes from the nodes above it.
type page struct {
	dict
	resources dict
	box       [4]float64
	crop      *[4]float64 // What is shown of the box, when it is not all of it.
	rotate    int
}

func (d *document) pages() ([]page, error) {
	var out []page
	seen := map[int]bool{}
	var walk func(v any, above page, depth int) error
	walk = func(v any, above page, depth int) error {
		if r, ok := v.(ref); ok {
			if seen[r.num] {
				return nil
			}
			seen[r.num] = true
		}
		node := d.dict(v)
		if node == nil || depth > maxNesting {
			return nil
		}
		here := page{dict: node, resources: above.resources, box: above.box, crop: above.crop, rotate: above.rotate}
		if r := d.dict(node["Resources"]); r != nil {
			here.resources = r
		}
		if b := d.list(node["MediaBox"]); len(b) == 4 {
			for i := range b {
				here.box[i] = d.number(b[i], 0)
			}
		}
		if b := d.list(node["CropBox"]); len(b) == 4 {
			here.crop = &[4]float64{}
			for i := range b {
				here.crop[i] = d.number(b[i], 0)
			}
		}
		if node["Rotate"] != nil {
			here.rotate = d.integer(node["Rotate"])
		}
		if kids := d.list(node["Kids"]); kids != nil {
			for _, kid := range kids {
				if err := walk(kid, here, depth+1); err != nil {
					return err
				}
			}
			return nil
		}
		if len(out) >= maxPages {
			return ErrTooLarge
		}
		out = append(out, here)
		return nil
	}
	root := d.dict(d.trailer["Root"])
	if root == nil {
		for _, v := range d.objects { // The trailer is gone. There is one catalog.
			if c, ok := v.(dict); ok && c["Type"] == name("Catalog") {
				root = c
			}
		}
	}
	err := walk(root["Pages"], page{box: [4]float64{0, 0, 595, 842}}, 0)
	if err == nil && len(out) == 0 {
		err = ErrInvalid
	}
	return out, err
}
