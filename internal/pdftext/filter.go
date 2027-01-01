package pdftext

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/ascii85"
	"errors"
	"fmt"
	"io"
	"slices"
)

func sortStreams(list []*stream, file []byte) {
	// The bytes of a stream are a piece of the file, so what is left after them says where.
	slices.SortFunc(list, func(a, b *stream) int { return cap(b.raw) - cap(a.raw) })
}

// open decodes a stream, within what is left of the limit.
func (d *document) open(st *stream) ([]byte, error) {
	data := st.raw
	filters := d.list(st.dict["Filter"])
	if f, ok := d.resolve(st.dict["Filter"]).(name); ok {
		filters = []any{f}
	}
	params := d.list(st.dict["DecodeParms"])
	if p := d.dict(st.dict["DecodeParms"]); p != nil {
		params = []any{p}
	}
	if d.crypt != nil && st.dict["Type"] != name("XRef") {
		var err error
		if data, err = d.crypt.open(st.id, data); err != nil {
			return nil, err
		}
	}
	for i, f := range filters {
		var parm dict
		if i < len(params) {
			parm = d.dict(params[i])
		}
		var err error
		switch d.resolve(f) {
		case name("FlateDecode"), name("Fl"):
			data, err = d.inflate(data)
			if err == nil {
				data, err = d.unpredict(data, parm)
			}
		case name("LZWDecode"), name("LZW"):
			data, err = d.unLZW(data, d.number(parm["EarlyChange"], 1) != 0)
			if err == nil {
				data, err = d.unpredict(data, parm)
			}
		case name("ASCIIHexDecode"), name("AHx"):
			s := scanner{data: append([]byte("<"), data...)}
			data = []byte(s.hex())
		case name("ASCII85Decode"), name("A85"):
			data, err = io.ReadAll(ascii85.NewDecoder(bytes.NewReader(bytes.TrimSuffix(bytes.TrimSpace(data), []byte("~>")))))
		case name("Crypt"):
		default:
			return nil, ErrInvalid // A picture.
		}
		if err != nil {
			return nil, err
		}
	}
	return data, nil
}

func (d *document) spend(n int) error {
	if d.decoded += n; d.decoded > maxDecoded {
		return ErrTooLarge
	}
	return nil
}

// inflate takes what was packed whole or not at all: half a page is a page with movements
// missing.
func (d *document) inflate(data []byte) ([]byte, error) {
	read := func(r io.Reader) ([]byte, error) {
		return io.ReadAll(io.LimitReader(r, int64(maxDecoded-d.decoded)+1))
	}
	var out []byte
	z, err := zlib.NewReader(bytes.NewReader(data))
	if err == nil {
		if out, err = read(z); errors.Is(err, zlib.ErrChecksum) {
			err = nil // All of it came, and only the sum at the end is wrong.
		}
	}
	if err != nil && len(out) == 0 && len(data) > 2 {
		out, err = read(flate.NewReader(bytes.NewReader(data[2:]))) // The two bytes of the head are wrong.
	}
	if err != nil && len(data) > 0 {
		return nil, fmt.Errorf("pdftext: broken stream: %w", err)
	}
	return out, d.spend(len(out))
}

func (d *document) unLZW(data []byte, early bool) ([]byte, error) {
	type entry struct {
		prefix int
		last   byte
		size   int
	}
	table := make([]entry, 258, 4096)
	for i := range 256 {
		table[i] = entry{-1, byte(i), 1}
	}
	var out []byte
	room := maxDecoded - d.decoded
	width, bits, buffered, prev := 9, 0, 0, -1
	shift := 0
	if early {
		shift = 1
	}
	write := func(code int) byte {
		at := len(out) + table[code].size
		out = append(out, make([]byte, table[code].size)...)
		for c := code; c >= 0; c = table[c].prefix {
			at--
			out[at] = table[c].last
		}
		return out[at]
	}
	for _, b := range data {
		bits, buffered = bits<<8|int(b), buffered+8
		if buffered < width {
			continue
		}
		buffered -= width
		code := bits >> buffered
		bits &= 1<<buffered - 1
		switch {
		case code == 257:
			return out, d.spend(len(out))
		case code == 256:
			table, width, prev = table[:258], 9, -1
			continue
		case prev < 0:
			if code > 255 {
				return nil, ErrInvalid
			}
			write(code)
		case code < len(table):
			first := write(code)
			if len(table) < 4096 {
				table = append(table, entry{prev, first, table[prev].size + 1})
			}
		case code == len(table) && len(table) < 4096:
			c := prev
			for table[c].prefix >= 0 {
				c = table[c].prefix
			}
			table = append(table, entry{prev, table[c].last, table[prev].size + 1})
			write(code)
		default:
			return nil, ErrInvalid
		}
		if len(out) > room {
			return nil, ErrTooLarge
		}
		prev = code
		if n := len(table) + shift; n >= 1<<width && width < 12 {
			width++
		}
	}
	return out, d.spend(len(out))
}

// unpredict undoes the difference between lines that makes a stream pack better.
func (d *document) unpredict(data []byte, parm dict) ([]byte, error) {
	kind := int(d.number(parm["Predictor"], 1))
	if kind < 2 {
		return data, nil
	}
	colors, bits, columns := int(d.number(parm["Colors"], 1)), int(d.number(parm["BitsPerComponent"], 8)), int(d.number(parm["Columns"], 1))
	if colors < 1 || colors > 32 || bits < 1 || bits > 16 || columns < 1 || columns > 1<<16 {
		return nil, ErrInvalid
	}
	width, step := (colors*bits*columns+7)/8, max(1, colors*bits/8)
	if kind == 2 {
		if bits == 8 {
			for row := 0; row+width <= len(data); row += width {
				for i := row + step; i < row+width; i++ {
					data[i] += data[i-step]
				}
			}
		}
		return data, nil
	}
	out, above := make([]byte, 0, len(data)), make([]byte, width)
	for at := 0; at < len(data); at += width + 1 {
		row := make([]byte, width)
		copy(row, data[at+1:])
		for i := range row {
			var left, corner byte
			if i >= step {
				left, corner = row[i-step], above[i-step]
			}
			switch data[at] {
			case 1:
				row[i] += left
			case 2:
				row[i] += above[i]
			case 3:
				row[i] += byte((int(left) + int(above[i])) / 2)
			case 4:
				row[i] += paeth(left, above[i], corner)
			}
		}
		out, above = append(out, row...), row
	}
	return out, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(n int) int { return max(n, -n) }
