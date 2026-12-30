package reconciliation

// What stands between a PDF nobody vouches for and the library that reads it.
//
// github.com/ledongthuc/pdf bounds the structure of a file, but not how much a stream
// may unpack to: a few kilobytes can become gigabytes inside one string. Every byte the
// library reads goes through pdfMeter, which knows beforehand the size of each stream
// and stops the reading when a limit is passed. The library turns the failed read into a
// panic or an error, and the caller looks at pdfMeter.err for the reason.

import (
	"bytes"
	"compress/zlib"
	"encoding/ascii85"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/ledongthuc/pdf"
)

const (
	// pdfMaxStream bounds one unpacked stream. The text of a page has some kilobytes.
	pdfMaxStream = 4 << 20
	// pdfMaxRun bounds one uninterrupted read, which is what a single object can cost:
	// in memory, an object may take forty times its text.
	pdfMaxRun = 4 << 20
	// pdfMaxXref bounds the unpacked cross-reference, all of it held in memory.
	pdfMaxXref = 2 << 20
	// pdfMaxUnpacked bounds everything unpacked for one file, repeats included.
	pdfMaxUnpacked = 1 << 30
)

// pdfMeter is the file as the library sees it.
type pdfMeter struct {
	data  []byte
	clock pdfClock
	// streams is the unpacked size of the stream at each offset; -1 is over the limit.
	streams map[int64]int64
	budget  int64
	next    int64
	run     int64
	// err is the first limit passed. Nothing is read after it.
	err error
}

// newPDFMeter measures every stream of the file.
func newPDFMeter(data []byte, clock pdfClock) (*pdfMeter, error) {
	m := &pdfMeter{data: data, clock: clock, streams: map[int64]int64{}, budget: pdfMaxXref}
	if !pdfFiltersKnown(data) {
		return nil, ErrPDFInvalid
	}
	var unpacked bytes.Buffer
	total := 0
	for pos := 0; ; {
		start, end := nextPDFStream(data, pos)
		if end < 0 {
			return m, nil
		}
		pos = end
		if start < 0 {
			continue
		}
		if err := m.check(); err != nil {
			return nil, err
		}
		unpacked.Reset()
		known := unpackPDFStream(&unpacked, data[start:])
		size := int64(unpacked.Len())
		if total += unpacked.Len(); total > pdfMaxUnpacked {
			return nil, ErrPDFTooLarge
		}
		if size > pdfMaxStream || !known {
			// An image may well be like this, and is never read.
			size = -1
		} else if hasPDFStream(unpacked.Bytes()) || !pdfFiltersKnown(unpacked.Bytes()) {
			// A stream declared inside another would be read without being measured.
			return nil, ErrPDFInvalid
		}
		m.streams[int64(start)] = size
	}
}

// check reports whether there is still time.
func (m *pdfMeter) check() error {
	if m.err == nil {
		m.err = m.clock.check()
	}
	return m.err
}

func (m *pdfMeter) ReadAt(p []byte, off int64) (int, error) {
	if err := m.check(); err != nil {
		return 0, err
	}
	if off < 0 || off >= int64(len(m.data)) {
		return 0, io.EOF
	}
	if size, ok := m.streams[off]; ok {
		m.budget -= size
		if size < 0 || m.budget < 0 {
			m.err = ErrPDFTooLarge
			return 0, m.err
		}
	}
	n := copy(p, m.data[off:])
	if off != m.next {
		m.run = 0
	}
	m.next = off + int64(n)
	if m.run += int64(n); m.run > pdfMaxRun {
		m.err = ErrPDFTooLarge
		return 0, m.err
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// mustEnd refuses a stream whose length is not the one it has: what is after the length
// would be left out in silence.
func (m *pdfMeter) mustEnd(stream pdf.Value) {
	written := stream.String()
	offset, err := strconv.Atoi(written[strings.LastIndexByte(written, '@')+1:])
	end := int64(offset) + stream.Key("Length").Int64()
	if err != nil || end < int64(offset) || end > int64(len(m.data)) {
		refusePDF(ErrPDFInvalid)
	}
	if rest := m.data[end:]; !bytes.HasPrefix(rest[min(skipPDFSpace(rest, 0), len(rest)):], []byte("endstream")) {
		refusePDF(ErrPDFInvalid)
	}
}

// nextPDFStream finds the next "stream" keyword from pos. start is where its data
// begins, or -1 when the word does not open a stream; end is where to look from next, or
// -1 at the end of the file.
func nextPDFStream(data []byte, pos int) (start, end int) {
	const keyword = "stream"
	i := bytes.Index(data[pos:], []byte(keyword))
	if i < 0 {
		return -1, -1
	}
	i += pos
	end = i + len(keyword)
	if i > 0 && !isPDFSpace(data[i-1]) && !isPDFDelimiter(data[i-1]) || end >= len(data) {
		return -1, end
	}
	switch {
	case data[end] == '\n':
		return end + 1, end
	case data[end] == '\r' && end+1 < len(data) && data[end+1] == '\n':
		return end + 2, end
	case data[end] == '\r':
		return end + 1, end
	}
	return -1, end
}

func hasPDFStream(data []byte) bool {
	for pos := 0; ; {
		start, end := nextPDFStream(data, pos)
		if start >= 0 || end < 0 {
			return start >= 0
		}
		pos = end
	}
}

// unpackPDFStream unpacks what the library would, one byte past the limit at most. Data
// in another format unpacks to nothing: the library does not read it either. It is not
// known when the first bytes do not tell the format.
func unpackPDFStream(dst *bytes.Buffer, data []byte) (known bool) {
	flate, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		// The start is enough to tell ASCII85 with something packed in it, and the rest
		// of a file may be long.
		var start [5]byte
		if n, _ := io.ReadFull(&ascii85Text{r: bytes.NewReader(data[:min(len(data), 4096)])}, start[:]); n < len(start) {
			return len(data) <= 4096 || bytes.IndexByte(data[:4096], '~') >= 0
		}
		flate, err = zlib.NewReader(ascii85.NewDecoder(&ascii85Text{r: bytes.NewReader(data)}))
	}
	if err != nil {
		return true
	}
	// Damaged data still unpacks up to the damage, for the library as for us.
	_, _ = io.Copy(dst, io.LimitReader(flate, pdfMaxStream+1))
	return true
}

// ascii85Text drops what is not ASCII85 and stops at its end mark.
type ascii85Text struct {
	r    io.Reader
	done bool
}

func (a *ascii85Text) Read(p []byte) (int, error) {
	if a.done {
		return 0, io.EOF
	}
	n, err := a.r.Read(p)
	out := 0
	for _, c := range p[:n] {
		if c == '~' {
			a.done = true
			return out, io.EOF
		}
		if c >= '!' && c <= 'u' || c == 'z' {
			p[out] = c
			out++
		}
	}
	return out, err
}

// pdfFiltersKnown reports whether every stream says plainly how it is packed, in a way
// unpackPDFStream follows. Without it a stream packed twice, or whose filter is named in
// another object, would be measured by its outer layer only.
func pdfFiltersKnown(data []byte) bool {
	for pos := 0; ; {
		i := bytes.IndexByte(data[pos:], '/')
		if i < 0 {
			return true
		}
		pos += i + 1
		if pos < len(data) && data[pos] != 'F' && data[pos] != '#' {
			continue
		}
		name, after := pdfName(data, pos)
		if name != "Filter" {
			continue
		}
		after = skipPDFSpace(data, after)
		switch {
		case after < len(data) && data[after] == '/':
		case after < len(data) && data[after] == '[':
			if !pdfFilterListKnown(data, after+1) {
				return false
			}
		default:
			return false
		}
	}
}

func pdfFilterListKnown(data []byte, pos int) bool {
	var names []string
	for len(names) <= 4 {
		pos = skipPDFSpace(data, pos)
		if pos >= len(data) {
			return false
		}
		if data[pos] == ']' {
			break
		}
		if data[pos] != '/' {
			return false
		}
		var name string
		name, pos = pdfName(data, pos+1)
		if name != "FlateDecode" && name != "ASCII85Decode" {
			// The library refuses to open such a stream, whatever else is in the list.
			return true
		}
		names = append(names, name)
	}
	return len(names) < 2 || len(names) == 2 && names[0] == "ASCII85Decode" && names[1] == "FlateDecode"
}

// pdfName reads a name from after its slash, with its #xx escapes undone. No name of
// interest is long, so it stops early.
func pdfName(data []byte, pos int) (string, int) {
	var name []byte
	for pos < len(data) && len(name) < 32 && !isPDFSpace(data[pos]) && !isPDFDelimiter(data[pos]) {
		c := data[pos]
		pos++
		if c == '#' && pos+1 < len(data) {
			hi, lo := pdfHexDigit(data[pos]), pdfHexDigit(data[pos+1])
			if hi >= 0 && lo >= 0 {
				c = byte(hi<<4 | lo)
				pos += 2
			}
		}
		name = append(name, c)
	}
	return string(name), pos
}

func pdfHexDigit(c byte) int { return bytes.IndexByte([]byte("0123456789abcdef"), lowerASCII(c)) }

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// skipPDFSpace passes a little white space. A comment, or much space, where a filter
// should be is what no producer writes, and following it would let a file make this
// search as long as it likes.
func skipPDFSpace(data []byte, pos int) int {
	for end := min(len(data), pos+64); pos < end && isPDFSpace(data[pos]); {
		pos++
	}
	return pos
}

func isPDFSpace(c byte) bool     { return bytes.IndexByte([]byte("\x00\t\n\f\r "), c) >= 0 }
func isPDFDelimiter(c byte) bool { return bytes.IndexByte([]byte("<>()[]{}/%"), c) >= 0 }

// errPDFAbort carries a refusal out of the callbacks of the library.
type errPDFAbort struct{ err error }

func (e errPDFAbort) Error() string { return e.err.Error() }

// pdfRefusal turns whatever stopped the reading into one of the errors of this package.
// What the library says is dropped: it quotes the file.
func pdfRefusal(m *pdfMeter, cause any) error {
	if m != nil && m.err != nil {
		return m.err
	}
	var abort errPDFAbort
	if err, ok := cause.(error); ok && errors.As(err, &abort) {
		return abort.err
	}
	return ErrPDFInvalid
}
