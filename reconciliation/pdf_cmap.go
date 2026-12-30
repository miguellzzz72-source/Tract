package reconciliation

// The map a font carries from its codes to characters.

import (
	"bytes"
	"encoding/hex"
	"io"
	"strings"
	"unicode/utf16"

	"github.com/ledongthuc/pdf"
)

// readToUnicode reads the map the producer left for whoever copies the text. It wins
// over the encoding, which only names glyphs.
func (f *pdfFont) readToUnicode(stream pdf.Value) {
	if stream.Kind() != pdf.Stream {
		return
	}
	data, err := io.ReadAll(io.LimitReader(stream.Reader(), pdfMaxStream))
	if err != nil {
		refusePDF(ErrPDFInvalid)
	}
	set := func(code uint32, text string) {
		switch text = strings.Trim(text, "\x00"); {
		case len(text) > pdfMaxGlyphText, strings.Contains(text, pdfUnreadable):
			delete(f.text, code)
		case text != "":
			f.text[code] = text
		}
	}
	// The map is a program, of which only the lists of codes matter. An item is a text,
	// or a list of them.
	type item struct {
		text []byte
		list [][]byte
	}
	var items []item
	inList, inCodes := false, false
	tokens := cmapTokens{data: data, goOn: func() { f.spend(0) }}
	for token := tokens.next(); token != nil; token = tokens.next() {
		switch string(token[:min(len(token), 16)]) {
		case "beginbfchar", "beginbfrange":
			items, inList, inCodes = nil, false, true
		case "endbfchar":
			f.spend(len(items) / 2)
			for i := 0; i+1 < len(items); i += 2 {
				set(cmapCode(items[i].text), utf16Text(items[i+1].text))
			}
			items, inCodes = nil, false
		case "endbfrange":
			for i := 0; i+2 < len(items); i += 3 {
				first, last, to := cmapCode(items[i].text), cmapCode(items[i+1].text), items[i+2]
				if last > 0xFFFF {
					refusePDF(ErrPDFInvalid)
				}
				if to.list != nil {
					f.spend(len(to.list))
					for j, text := range to.list {
						if code := first + uint32(j); code <= last {
							set(code, utf16Text(text))
						}
					}
					continue
				}
				if first > last {
					continue
				}
				f.spend(int(last-first) + 1)
				start := []rune(utf16Text(to.text))
				for code := first; code <= last; code++ {
					set(code, string(start))
					if len(start) > 0 {
						start[len(start)-1]++
					}
				}
			}
			items, inCodes = nil, false
		case "[":
			items, inList = append(items, item{list: [][]byte{}}), true
		case "]":
			inList = false
		default:
			if token[0] != '<' || !inCodes {
				continue
			}
			if last := len(items) - 1; inList {
				if items[last].list = append(items[last].list, token); len(items[last].list) > 0x10000 {
					refusePDF(ErrPDFInvalid)
				}
			} else {
				items = append(items, item{text: token})
			}
		}
		if len(items) > pdfMaxFontEntries {
			refusePDF(ErrPDFTooLarge)
		}
	}
}

// cmapTokens splits a ToUnicode map in brackets, codes and words, in one pass: each byte
// is looked at once, however the file is made.
type cmapTokens struct {
	data []byte
	pos  int
	// goOn is called every so many bytes, to stop when the time is over.
	goOn    func()
	checked int
}

// next returns the next token, or nil at the end. Comments, names and texts in
// parentheses are passed over. One left open refuses the file.
func (c *cmapTokens) next() []byte {
	for c.pos < len(c.data) {
		if c.pos-c.checked > 1<<14 {
			c.checked = c.pos
			c.goOn()
		}
		start := c.pos
		switch b := c.data[c.pos]; {
		case b == '[' || b == ']':
			c.pos++
			return c.data[start:c.pos]
		case b == '%':
			c.skip(func(b byte) bool { return b != '\n' && b != '\r' })
		case b == '(':
			c.text()
		case b == '<' && c.pos+1 < len(c.data) && c.data[c.pos+1] == '<':
			c.pos += 2
		case b == '<':
			end := bytes.IndexByte(c.data[c.pos:], '>')
			if end < 0 {
				refusePDF(ErrPDFInvalid)
			}
			c.pos += end + 1
			return c.data[start:c.pos]
		case isPDFSpace(b) || isPDFDelimiter(b) && b != '/':
			c.pos++
		default:
			c.pos++
			c.skip(func(b byte) bool { return !isPDFSpace(b) && !isPDFDelimiter(b) })
			if b != '/' {
				return c.data[start:c.pos]
			}
		}
	}
	return nil
}

func (c *cmapTokens) skip(while func(byte) bool) {
	for c.pos < len(c.data) && while(c.data[c.pos]) {
		c.pos++
	}
}

// text passes over a text in parentheses, which may have others inside.
func (c *cmapTokens) text() {
	for depth := 0; c.pos < len(c.data); c.pos++ {
		switch c.data[c.pos] {
		case '\\':
			c.pos++
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				c.pos++
				return
			}
		}
	}
	refusePDF(ErrPDFInvalid)
}

// cmapBytes reads a code or a text of a map. One longer than any of them can be says
// nothing that can be read.
func cmapBytes(token []byte) []byte {
	if len(token) > 6*pdfMaxGlyphText {
		return []byte{0xFF, 0xFD}
	}
	raw, err := hex.DecodeString(strings.Join(strings.Fields(strings.Trim(string(token), "<>")), ""))
	if err != nil {
		refusePDF(ErrPDFInvalid)
	}
	return raw
}

func cmapCode(token []byte) uint32 {
	raw := cmapBytes(token)
	if len(raw) == 0 || len(raw) > 4 {
		refusePDF(ErrPDFInvalid)
	}
	code := uint32(0)
	for _, b := range raw {
		code = code<<8 | uint32(b)
	}
	return code
}

func utf16Text(token []byte) string {
	raw := cmapBytes(token)
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i])<<8 | uint16(raw[2*i+1])
	}
	return string(utf16.Decode(units))
}
