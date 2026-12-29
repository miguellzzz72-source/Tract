package reconciliation

// From the codes a PDF draws to characters and widths. A code whose meaning the file
// does not give becomes U+FFFD, never a guess: a digit read as another is the one thing
// that must not happen.

import (
	"encoding/hex"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/ledongthuc/pdf"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"
)

const (
	pdfUnreadable = "\uFFFD"
	// pdfMaxFontEntries bounds the characters and widths all the fonts of a file may
	// describe, and pdfMaxFonts how many there are.
	pdfMaxFontEntries = 1 << 19
	pdfMaxFonts       = 1000
	// pdfMaxGlyphText is the longest text of one glyph, in bytes. A ligature has three.
	pdfMaxGlyphText = 16
)

type pdfFont struct {
	// wide marks codes of two bytes.
	wide bool
	// text is what each code says; one that is missing is unreadable.
	text map[uint32]string
	// widths are in ems.
	widths       map[uint32]float64
	defaultWidth float64
	// height turns the size of the font into the size of its letters.
	height float64
	// spend counts entries towards the limit of the file, and looks at the clock.
	spend func(entries int)
}

func newPDFFont(dict pdf.Value, spend func(int)) *pdfFont {
	f := &pdfFont{text: map[uint32]string{}, widths: map[uint32]float64{}, height: 1, spend: spend}
	if dict.Key("Subtype").Name() == "Type0" {
		f.wide = true
		f.compositeWidths(dict.Key("DescendantFonts").Index(0))
		// Any other encoding gives the codes a length and a meaning of its own.
		if dict.Key("Encoding").Name() == "Identity-H" {
			f.readToUnicode(dict.Key("ToUnicode"))
		}
		return f
	}
	f.spend(512)
	f.simpleEncoding(dict)
	f.readToUnicode(dict.Key("ToUnicode"))
	f.simpleWidths(dict)
	return f
}

func (f *pdfFont) show(code uint32) (string, float64) {
	text, ok := f.text[code]
	if !ok {
		text = pdfUnreadable
	}
	width, ok := f.widths[code]
	if !ok {
		width = f.defaultWidth
	}
	return text, width
}

func (f *pdfFont) compositeWidths(font pdf.Value) {
	f.defaultWidth = 1
	if dw := font.Key("DW"); !dw.IsNull() {
		f.defaultWidth = dw.Float64() / 1000
	}
	// Either "first [w w w]" or "first last w".
	w := font.Key("W")
	for i := 0; i+1 < w.Len(); {
		first := w.Index(i).Int64()
		if list := w.Index(i + 1); list.Kind() == pdf.Array {
			f.spend(list.Len() + 1)
			for j := 0; j < list.Len(); j++ {
				f.widths[uint32(first)+uint32(j)] = list.Index(j).Float64() / 1000
			}
			i += 2
			continue
		}
		last, width := w.Index(i+1).Int64(), w.Index(i+2).Float64()/1000
		if first < 0 || last > 0xFFFF {
			refusePDF(ErrPDFInvalid)
		}
		f.spend(int(max(last-first, 0)) + 1)
		for code := first; code <= last; code++ {
			f.widths[uint32(code)] = width
		}
		i += 3
	}
}

func (f *pdfFont) simpleWidths(dict pdf.Value) {
	unit := 0.001
	if dict.Key("Subtype").Name() == "Type3" {
		matrix := dict.Key("FontMatrix")
		unit = matrix.Index(0).Float64()
		if f.height = matrix.Index(3).Float64() * 1000; f.height < 0 {
			f.height = -f.height
		}
	}
	list := dict.Key("Widths")
	if list.Len() == 0 {
		// One of the fonts every reader has. Only the digits have to be exact.
		f.defaultWidth = 0.5
		courier := strings.HasPrefix(dict.Key("BaseFont").Name(), "Courier")
		for code, text := range f.text {
			if courier {
				f.widths[code] = 0.6
			} else if i := strings.Index(helveticaLetters, string(norm.NFD.String(text + " ")[0])); i >= 0 {
				f.widths[code] = float64(helveticaWidths[i]) / 1000
			}
		}
		return
	}
	f.defaultWidth = dict.Key("FontDescriptor").Key("MissingWidth").Float64() * unit
	first := dict.Key("FirstChar").Int64()
	for i := 0; i < min(list.Len(), 256); i++ {
		f.widths[uint32(first)+uint32(i)] = list.Index(i).Float64() * unit
	}
}

func (f *pdfFont) simpleEncoding(dict pdf.Value) {
	encoding := dict.Key("Encoding")
	base := encoding.Name()
	if encoding.Kind() == pdf.Dict {
		base = encoding.Key("BaseEncoding").Name()
	}
	table := map[string]*charmap.Charmap{"WinAnsiEncoding": charmap.Windows1252, "MacRomanEncoding": charmap.Macintosh}[base]
	// A font of its own with no encoding numbers its glyphs as it likes.
	descriptor := dict.Key("FontDescriptor")
	private := dict.Key("Subtype").Name() == "Type3" || descriptor.Key("Flags").Int64()&4 != 0
	for code := 32; code < 256; code++ {
		switch {
		case table != nil:
			if r := table.DecodeByte(byte(code)); r != '\uFFFD' {
				f.text[uint32(code)] = string(r)
			}
		case !private && code < 127:
			f.text[uint32(code)] = string(rune(code))
		}
	}
	code := uint32(0)
	differences := encoding.Key("Differences")
	for i := 0; i < min(differences.Len(), 1024); i++ {
		x := differences.Index(i)
		if x.Kind() != pdf.Name {
			code = uint32(x.Int64())
			continue
		}
		if text := glyphText(x.Name()); text != "" {
			f.text[code] = text
		} else {
			delete(f.text, code)
		}
		code++
	}
}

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
	for at := cmapTokens.FindIndex(data); at != nil; at = cmapTokens.FindIndex(data) {
		token := data[at[0]:at[1]]
		data = data[at[1]:]
		f.spend(0)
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
			if token[0] != '<' || len(token) == 2 && token[1] == '<' || !inCodes {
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

// cmapTokens splits a ToUnicode map. Comments and strings in parentheses are matched to
// be passed over.
var cmapTokens = regexp.MustCompile(`%[^\r\n]*|\([^)]*\)|<<|>>|<[^<>]*>|\[|\]|[a-z]+`)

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

// glyphText is the character a glyph name stands for, or "".
func glyphText(name string) string {
	if len(name) == 1 {
		return name
	}
	if text, ok := glyphNames[name]; ok {
		return text
	}
	if hex, ok := strings.CutPrefix(name, "uni"); ok && len(hex) == 4 {
		if code, err := strconv.ParseUint(hex, 16, 16); err == nil {
			return string(rune(code))
		}
	}
	return ""
}

var glyphNames = func() map[string]string {
	names := map[string]string{
		"minus": "\u2212", "endash": "–", "emdash": "—", "bullet": "•", "quoteleft": "‘", "quoteright": "’",
		"quotedblleft": "“", "quotedblright": "”", "nbspace": " ", "nonbreakingspace": " ", "fi": "fi", "fl": "fl", "Euro": "€",
	}
	for first, list := range map[rune]string{
		' ': "space exclam quotedbl numbersign dollar percent ampersand quotesingle parenleft parenright asterisk plus comma " +
			"hyphen period slash zero one two three four five six seven eight nine colon semicolon less equal greater question at",
		'[': "bracketleft backslash bracketright asciicircum underscore grave",
		'{': "braceleft bar braceright asciitilde",
		'¡': "exclamdown cent sterling currency yen brokenbar section dieresis copyright ordfeminine guillemotleft logicalnot " +
			"sfthyphen registered macron degree plusminus twosuperior threesuperior acute mu paragraph periodcentered cedilla " +
			"onesuperior ordmasculine guillemotright onequarter onehalf threequarters questiondown Agrave Aacute Acircumflex " +
			"Atilde Adieresis Aring AE Ccedilla Egrave Eacute Ecircumflex Edieresis Igrave Iacute Icircumflex Idieresis Eth " +
			"Ntilde Ograve Oacute Ocircumflex Otilde Odieresis multiply Oslash Ugrave Uacute Ucircumflex Udieresis Yacute Thorn " +
			"germandbls agrave aacute acircumflex atilde adieresis aring ae ccedilla egrave eacute ecircumflex edieresis igrave " +
			"iacute icircumflex idieresis eth ntilde ograve oacute ocircumflex otilde odieresis divide oslash ugrave uacute " +
			"ucircumflex udieresis yacute thorn ydieresis",
	} {
		for i, name := range strings.Fields(list) {
			names[name] = string(first + rune(i))
		}
	}
	return names
}()

const helveticaLetters = ` !"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\]^_` + "`abcdefghijklmnopqrstuvwxyz{|}~"

var helveticaWidths = [...]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, 1015,
	667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611,
	278, 278, 278, 469, 556, 333,
	556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500,
	334, 260, 334, 584,
}
