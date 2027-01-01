package pdftext

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// font turns the bytes of a string into letters and says how far each one goes.
type font struct {
	// wide is set when each letter is two bytes, as in fonts with many letters.
	wide  bool
	text  map[int]string
	width map[int]float64
	// usual is the width of the letters that have none of their own.
	usual float64
	// codes are the sizes in bytes the file's own table uses, when it says.
	codes map[int]bool
	// matrix is the scale of a font drawn in the file itself.
	scale float64
}

// letter is one code of a string.
type letter struct {
	text  string
	width float64
	space bool // A single byte 32, which word spacing applies to.
}

const maxCodes = 70_000

func (d *document) font(v any) *font {
	r, isRef := v.(ref)
	if f := d.fonts[r]; isRef && f != nil {
		return f
	}
	f := d.readFont(d.dict(v))
	if isRef {
		d.fonts[r] = f
	}
	return f
}

func (d *document) readFont(dic dict) *font {
	f := &font{text: map[int]string{}, width: map[int]float64{}, usual: 500, scale: 0.001}
	if d.resolve(dic["Subtype"]) == name("Type0") {
		f.wide = true
		if kids := d.list(dic["DescendantFonts"]); len(kids) > 0 {
			d.wideWidths(f, d.dict(kids[0]))
		}
	} else {
		d.simpleText(f, dic)
		d.simpleWidths(f, dic)
	}
	if st, ok := d.resolve(dic["ToUnicode"]).(*stream); ok {
		if data, err := d.open(st); err == nil {
			d.readCMap(f, data)
		}
	}
	return f
}

func (d *document) simpleText(f *font, dic dict) {
	base, encoding := d.resolve(dic["BaseFont"]), d.resolve(dic["Encoding"])
	differences := []any(nil)
	if e, ok := encoding.(dict); ok {
		encoding, differences = d.resolve(e["BaseEncoding"]), d.list(e["Differences"])
	}
	above := windows
	if encoding == name("MacRomanEncoding") {
		above = mac
	}
	for c := 32; c < 127; c++ {
		f.text[c] = string(rune(c))
	}
	i := 128
	for _, r := range above {
		f.text[i] = string(r)
		i++
	}
	if encoding == nil {
		if b, _ := base.(name); strings.Contains(string(b), "Symbol") || strings.Contains(string(b), "Dingbats") {
			clear(f.text)
		} else if d.dict(dic["FontDescriptor"])["FontFile"] != nil {
			for c, text := range standard {
				f.text[int(c)] = text
			}
		}
	}
	code := 0
	for _, v := range differences {
		switch v := d.resolve(v).(type) {
		case float64:
			code = int(v)
		case name:
			if code >= 0 && code < 256 {
				f.text[code] = glyph(string(v))
			}
			code++
		}
	}
}

// glyph is the letter a name stands for, or nothing when it is a number the font made up.
func glyph(n string) string {
	n, _, _ = strings.Cut(n, ".")
	if text, ok := glyphs[n]; ok {
		return text
	}
	if len(n) == 1 {
		return n
	}
	for _, prefix := range []string{"uni", "u"} {
		if rest, ok := strings.CutPrefix(n, prefix); ok && len(rest) >= 4 && len(rest) <= 6 {
			if r, err := strconv.ParseUint(rest, 16, 32); err == nil && utf8.ValidRune(rune(r)) { // #nosec G115
				return string(rune(r)) // #nosec G115
			}
		}
	}
	return ""
}

func (d *document) simpleWidths(f *font, dic dict) {
	if m := d.list(dic["FontMatrix"]); d.resolve(dic["Subtype"]) == name("Type3") && len(m) == 6 {
		f.scale = d.number(m[0], 0.001)
	}
	if list := d.list(dic["Widths"]); list != nil {
		first := d.integer(dic["FirstChar"])
		f.usual = d.number(d.dict(dic["FontDescriptor"])["MissingWidth"], 0)
		for i, w := range list[:min(len(list), 256)] {
			f.width[first+i] = d.number(w, 0)
		}
		return
	}
	base, _ := d.resolve(dic["BaseFont"]).(name)
	low := strings.ToLower(string(base))
	if strings.Contains(low, "courier") {
		f.usual = 600
		return
	}
	family := "helvetica"
	if strings.Contains(low, "times") {
		family = "times"
	}
	if strings.Contains(low, "bold") {
		family += "-bold"
	}
	table := widths[family]
	for code, text := range f.text {
		if r, _ := utf8.DecodeRuneInString(plain(text)); r >= 32 && r < 127 {
			f.width[code] = table[r-32]
		}
	}
}

// plain takes the accent off a letter, which is as wide with it as without.
func plain(text string) string {
	const from, to = "ÁÀÂÃÄÅÇÉÈÊËÍÌÎÏÑÓÒÔÕÖÚÙÛÜÝáàâãäåçéèêëíìîïñóòôõöúùûüýÿºª", "AAAAAACEEEEIIIINOOOOOUUUUYaaaaaaceeeeiiiinooooouuuuyyoa"
	if i := strings.Index(from, text); i >= 0 && text != "" {
		return string(to[utf8.RuneCountInString(from[:i])])
	}
	return text
}

func (d *document) wideWidths(f *font, dic dict) {
	f.usual = d.number(dic["DW"], 1000)
	list := d.list(dic["W"])
	for i := 0; i+1 < len(list) && len(f.width) < maxCodes; {
		first := d.integer(list[i])
		if each := d.list(list[i+1]); each != nil {
			for j, w := range each {
				f.width[first+j] = d.number(w, f.usual)
			}
			i += 2
			continue
		}
		if i+2 >= len(list) {
			return
		}
		last, w := d.integer(list[i+1]), d.number(list[i+2], f.usual)
		for c := first; c <= last && len(f.width) < maxCodes; c++ {
			f.width[c] = w
		}
		i += 3
	}
}

// readCMap reads the table that says which letters each code is, which the file brings for
// whoever copies text from it.
func (d *document) readCMap(f *font, data []byte) {
	s, args := scanner{data: data}, []any{}
	f.codes = map[int]bool{}
	for {
		v, ok := s.next(0)
		if !ok || len(f.text) > maxCodes {
			return
		}
		op, isOperator := v.(operator)
		if !isOperator {
			if args = append(args, v); len(args) > 3*maxCodes {
				return
			}
			continue
		}
		switch op {
		case "begincodespacerange", "beginbfchar", "beginbfrange":
			args = args[:0]
		case "endcodespacerange":
			for _, a := range args {
				if code, ok := a.(string); ok {
					f.codes[len(code)] = true
				}
			}
		case "endbfchar":
			for i := 0; i+1 < len(args); i += 2 {
				code, ok1 := args[i].(string)
				text, ok2 := args[i+1].(string)
				if ok1 && ok2 {
					f.text[codeOf(code)] = fromUTF16(text)
				}
			}
		case "endbfrange":
			for i := 0; i+2 < len(args); i += 3 {
				low, ok1 := args[i].(string)
				high, ok2 := args[i+1].(string)
				if !ok1 || !ok2 {
					continue
				}
				first, last := codeOf(low), min(codeOf(high), codeOf(low)+0xFFFF)
				switch to := args[i+2].(type) {
				case string:
					units := []rune(fromUTF16(to))
					for c := first; c <= last && len(units) > 0 && len(f.text) <= maxCodes; c++ {
						f.text[c] = string(units)
						units[len(units)-1]++
					}
				case []any:
					for j, v := range to {
						if text, ok := v.(string); ok && first+j <= last {
							f.text[first+j] = fromUTF16(text)
						}
					}
				}
			}
		}
		args = args[:0]
	}
}

func codeOf(s string) (n int) {
	for i := range min(len(s), 4) {
		n = n<<8 | int(s[i])
	}
	return n
}

func fromUTF16(s string) string {
	units := make([]uint16, 0, len(s)/2)
	for i := 0; i+1 < len(s); i += 2 {
		units = append(units, uint16(s[i])<<8|uint16(s[i+1]))
	}
	if len(s) == 1 {
		return s
	}
	return string(utf16.Decode(units))
}

// letters splits a string into its codes.
func (f *font) letters(s string) []letter {
	size := 1
	if f.wide && !(f.codes[1] && !f.codes[2]) {
		size = 2
	}
	out := make([]letter, 0, len(s)/size)
	for i := 0; i+size <= len(s); i += size {
		code := codeOf(s[i : i+size])
		width, ok := f.width[code]
		if !ok {
			width = f.usual
		}
		out = append(out, letter{text: f.text[code], width: width * f.scale, space: size == 1 && code == ' '})
	}
	return out
}
