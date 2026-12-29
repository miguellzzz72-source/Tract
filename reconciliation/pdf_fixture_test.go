package reconciliation

// A small PDF writer for the tests. Every file is made here, with invented names and
// amounts, so no real statement is ever needed in the repository.

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"strings"
)

func testClock() pdfClock { return startPDFClock(context.Background()) }

// pdfItem is a text on a page. Every character is half its size wide.
type pdfItem struct {
	x, y float64
	text string
	size float64 // 10 when zero
}

func at(x, y float64, text string) pdfItem { return pdfItem{x: x, y: y, text: text} }

// endingAt aligns a text to the right.
func endingAt(x, y float64, text string) pdfItem {
	return pdfItem{x: x - 5*float64(len([]rune(text))), y: y, text: text}
}

func deflate(data string) string {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	_, _ = w.Write([]byte(data))
	_ = w.Close()
	return buf.String()
}

func pdfStream(dict, data string) string {
	return fmt.Sprintf("<<%s /Length %d>>\nstream\n%s\nendstream", dict, len(data), data)
}

func flateStream(dict, data string) string {
	return pdfStream(dict+" /Filter /FlateDecode", deflate(data))
}

// writePDF numbers the objects from 1 and adds the cross-reference table. The first is
// the catalog.
func writePDF(objects []string, trailer string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects))
	for i, body := range objects {
		offsets[i] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	start := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&buf, "trailer\n<</Size %d /Root 1 0 R %s>>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, trailer, start)
	return buf.Bytes()
}

// The font of the fixtures is what a browser or WeasyPrint embeds: two-byte codes that
// mean nothing without the ToUnicode map.
const fixtureCodeShift = 7

func fixtureHex(text string) string {
	var b strings.Builder
	for _, r := range text {
		fmt.Fprintf(&b, "%04X", int(r)+fixtureCodeShift)
	}
	return "<" + b.String() + ">"
}

const fixtureToUnicode = `/CIDInit /ProcSet findresource begin 12 dict begin begincmap
/CMapName /Fixture def /CMapType 2 def
1 begincodespacerange <0000> <FFFF> endcodespacerange
2 beginbfrange <0027> <0085> <0020> <00A8> <0106> <00A1> endbfrange
1 beginbfchar <2219> <2212> endbfchar
endcmap CMapName currentdict /CMap defineresource pop end end`

// fontObjects are the objects of the fixture font; the first is numbered n.
func fontObjects(n int) []string {
	return []string{
		fmt.Sprintf("<</Type /Font /Subtype /Type0 /BaseFont /AAAAAA+Fixture /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R>>", n+1, n+2),
		"<</Type /Font /Subtype /CIDFontType2 /BaseFont /AAAAAA+Fixture /CIDSystemInfo <</Registry (Adobe) /Ordering (Identity) /Supplement 0>> /DW 1000 /W [0 9000 500]>>",
		flateStream("", fixtureToUnicode),
	}
}

func contentOf(items []pdfItem) string {
	var b strings.Builder
	for _, it := range items {
		size := it.size
		if size == 0 {
			size = 10
		}
		fmt.Fprintf(&b, "BT /F1 %g Tf 1 0 0 1 %g %g Tm %s Tj ET\n", size, it.x, it.y, fixtureHex(it.text))
	}
	return b.String()
}

// pdfWithContents writes one page per content stream, with the fixture font as F1.
func pdfWithContents(contents ...string) []byte {
	streams := make([]string, len(contents))
	for i, content := range contents {
		streams[i] = flateStream("", content)
	}
	return pdfWithStreams("<</Font <</F1 3 0 R>>>>", streams...)
}

// pdfWithStreams does the same with the stream objects and the resources given.
func pdfWithStreams(resources string, streams ...string) []byte {
	objects := []string{"<</Type /Catalog /Pages 2 0 R>>", ""}
	objects = append(objects, fontObjects(3)...)
	var kids []string
	for _, stream := range streams {
		page := len(objects) + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
		objects = append(objects,
			fmt.Sprintf("<</Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources %s /Contents %d 0 R>>", resources, page+1),
			stream)
	}
	objects[1] = fmt.Sprintf("<</Type /Pages /Kids [%s] /Count %d>>", strings.Join(kids, " "), len(kids))
	return writePDF(objects, "")
}

func fixturePDF(pages ...[]pdfItem) []byte {
	contents := make([]string, len(pages))
	for i, items := range pages {
		contents[i] = contentOf(items)
	}
	return pdfWithContents(contents...)
}

// pdfSpec is a page with something of its own beside the text.
type pdfSpec struct {
	content string
	// dict goes into the page and resources into its resources.
	dict, resources string
	// stream replaces the whole content object, and noContent points it to nothing.
	stream    string
	noContent bool
}

// buildPDF writes pages that may use extra objects, numbered from 6. The font is F1.
func buildPDF(catalog string, extra []string, pages ...pdfSpec) []byte {
	objects := append([]string{"<</Type /Catalog /Pages 2 0 R " + catalog + ">>", ""}, fontObjects(3)...)
	objects = append(objects, extra...)
	var kids []string
	for _, page := range pages {
		n := len(objects) + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", n))
		contents := n + 1
		if page.noContent {
			contents = 9999
		}
		box := "/MediaBox [0 0 595 842]"
		if strings.Contains(page.dict, "/MediaBox") {
			box = ""
		}
		stream := page.stream
		if stream == "" {
			stream = flateStream("", page.content)
		}
		objects = append(objects, fmt.Sprintf("<</Type /Page /Parent 2 0 R %s %s /Resources <</Font <</F1 3 0 R>> %s>> /Contents %d 0 R>>", box, page.dict, page.resources, contents), stream)
	}
	objects[1] = fmt.Sprintf("<</Type /Pages /Kids [%s] /Count %d>>", strings.Join(kids, " "), len(kids))
	return writePDF(objects, "")
}
