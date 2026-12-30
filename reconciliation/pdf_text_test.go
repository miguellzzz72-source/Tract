package reconciliation

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"
)

// pdfLines renders what was read as one string per line, with words split by a space.
func pdfLines(t *testing.T, data []byte) [][]string {
	t.Helper()
	pages, err := readPDFText(testClock(), data)
	if err != nil {
		t.Fatalf("readPDFText: %v", err)
	}
	out := make([][]string, len(pages))
	for i, page := range pages {
		for _, line := range page.lines {
			words := make([]string, len(line.words))
			for j, w := range line.words {
				words[j] = w.text
			}
			out[i] = append(out[i], strings.Join(words, " "))
		}
	}
	return out
}

func TestPDFTextHasPositions(t *testing.T) {
	pages, err := readPDFText(testClock(), fixturePDF(
		[]pdfItem{at(50, 700, "Histórico"), endingAt(500, 700, "1.234,56"), at(50, 680, "SAÍDA Nº 9")},
		[]pdfItem{at(60, 100, "fim")},
	))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 || len(pages[0].lines) != 2 || len(pages[0].lines[0].words) != 2 {
		t.Fatalf("pages = %+v", pages)
	}
	word, amount := pages[0].lines[0].words[0], pages[0].lines[0].words[1]
	if word.text != "Histórico" || word.x0 != 50 || math.Abs(word.x1-95) > 0.01 || word.y != 700 || word.size != 10 {
		t.Errorf("word = %+v", word)
	}
	if amount.text != "1.234,56" || math.Abs(amount.x1-500) > 0.01 {
		t.Errorf("amount = %+v", amount)
	}
	if got := pdfLines(t, fixturePDF([]pdfItem{at(50, 680, "SAÍDA Nº 9")})); got[0][0] != "SAÍDA Nº 9" {
		t.Errorf("text = %q", got)
	}
}

// The ways a producer places text: every one of these draws the same two words.
func TestPDFTextOperators(t *testing.T) {
	a, b := fixtureHex("AB"), fixtureHex("CD")
	for name, content := range map[string]string{
		"Td":           "BT /F1 10 Tf 50 700 Td " + a + " Tj 60 0 Td " + b + " Tj ET",
		"TD and T*":    "BT /F1 10 Tf 50 712 TD 60 -12 TD -60 0 Td " + a + " Tj 60 0 Td " + b + " Tj ET",
		"TJ":           "BT /F1 10 Tf 50 700 Td [" + a + " -5000 " + b + "] TJ ET",
		"quote":        "BT /F1 10 Tf 12 TL 50 712 Td " + a + " ' ET BT /F1 10 Tf 110 700 Td " + b + " Tj ET",
		"double quote": "BT /F1 10 Tf 12 TL 50 712 Td 0 0 " + a + " \" 60 0 Td " + b + " Tj ET",
		"cm and flip":  "q 1 0 0 -1 0 842 cm BT /F1 10 Tf 1 0 0 -1 50 142 Tm " + a + " Tj 60 0 Td " + b + " Tj ET Q",
		"scaled":       "q .5 0 0 .5 0 0 cm BT /F1 20 Tf 100 1400 Td " + a + " Tj 120 0 Td " + b + " Tj ET Q",
		"one by one":   "BT /F1 10 Tf 50 700 Td " + fixtureHex("A") + " Tj " + fixtureHex("B") + " Tj 60 0 Td " + b + " Tj ET",
		"q and Q":      "BT /F1 10 Tf ET q 1 0 0 1 500 0 cm Q BT 50 700 Td " + a + " Tj 60 0 Td " + b + " Tj ET",
	} {
		pages, err := readPDFText(testClock(), pdfWithContents(content))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(pages[0].lines) != 1 || len(pages[0].lines[0].words) != 2 {
			t.Errorf("%s: %+v", name, pages[0])
			continue
		}
		w := pages[0].lines[0].words
		if w[0].text != "AB" || w[1].text != "CD" || math.Abs(w[0].x0-50) > 0.01 || math.Abs(w[1].x0-110) > 0.01 || math.Abs(w[0].y-700) > 0.01 {
			t.Errorf("%s: %+v", name, w)
		}
	}
}

func TestPDFTextSimpleFonts(t *testing.T) {
	font := func(dict string) string { return "<</Font <</F1 <</Type /Font /Subtype /Type1 " + dict + ">>>>>>" }
	show := flateStream("", "BT /F1 10 Tf 50 700 Td (A\\347\\343o 1,5) Tj ET")
	for name, tc := range map[string]struct{ resources, stream, want string }{
		"WinAnsi":       {font("/BaseFont /Helvetica /Encoding /WinAnsiEncoding"), show, "Ação 1,5"},
		"differences":   {font("/BaseFont /X /Encoding <</Differences [1 /one /comma /five /uni0052]>>"), flateStream("", "BT /F1 10 Tf 50 700 Td (\\001\\002\\003\\004) Tj ET"), "1,5R"},
		"unknown names": {font("/BaseFont /X /Encoding <</Differences [49 /g17 /g18]>>"), flateStream("", "BT /F1 10 Tf 50 700 Td (AAA12) Tj ET"), "AAA\uFFFD\uFFFD"},
		// The map wins over the encoding: the encoding says what the glyph is called.
		"ToUnicode first": {font("/BaseFont /X /Encoding /WinAnsiEncoding /ToUnicode 6 0 R"), flateStream("", "BT /F1 10 Tf 50 700 Td (AB) Tj ET"), "7B"},
	} {
		data := pdfWithStreams(tc.resources, tc.stream)
		if name == "ToUnicode first" {
			objects := []string{"<</Type /Catalog /Pages 2 0 R>>", "<</Type /Pages /Kids [3 0 R] /Count 1>>",
				"<</Type /Page /Parent 2 0 R /Resources " + tc.resources + " /Contents 4 0 R>>", tc.stream, "null",
				flateStream("", "1 beginbfchar <41> <0037> endbfchar")}
			data = writePDF(objects, "")
		}
		if got := pdfLines(t, data); len(got[0]) != 1 || got[0][0] != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// What a viewer shows must not depend on how the producer packed the page.
func TestPDFTextStructure(t *testing.T) {
	text := func(x float64, s string) string {
		return fmt.Sprintf("BT /F1 10 Tf %g 700 Td %s Tj ET", x, fixtureHex(s))
	}
	page := func(extra string) string {
		return "<</Type /Page /Parent 2 0 R /Resources <</Font <</F1 3 0 R>> /XObject <</X 8 0 R>>>> " + extra + ">>"
	}
	build := func(pageDict, first, second string) []byte {
		objects := append([]string{"<</Type /Catalog /Pages 2 0 R>>", "<</Type /Pages /Kids [6 0 R] /Count 1>>"}, fontObjects(3)...)
		return writePDF(append(objects, pageDict, first, second), "")
	}
	form := flateStream("/Type /XObject /Subtype /Form /Matrix [1 0 0 1 100 0]", text(10, "two"))
	for name, data := range map[string][]byte{
		// No white space between the parts: "ET" and "BT" are still two operators.
		"contents array": build(page("/Contents [7 0 R 8 0 R]"), flateStream("", text(50, "one")), flateStream("", text(110, "two"))),
		"form":           build(page("/Contents 7 0 R"), flateStream("", text(50, "one")+" /X Do"), form),
		"rotated page": build(page("/Rotate 90 /Contents 7 0 R"), flateStream("",
			"BT /F1 10 Tf 0 1 -1 0 300 50 Tm "+fixtureHex("one")+" Tj 60 0 Td "+fixtureHex("two")+" Tj ET"), "null"),
	} {
		if got := pdfLines(t, data); len(got[0]) != 1 || got[0][0] != "one two" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestPDFTextRefusals(t *testing.T) {
	image := pdfStream("/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "x")
	withImage := func(contents ...string) []byte {
		objects := append([]string{"<</Type /Catalog /Pages 2 0 R>>", ""}, fontObjects(3)...)
		objects = append(objects, image)
		var kids string
		for _, content := range contents {
			n := len(objects) + 1
			kids += fmt.Sprintf("%d 0 R ", n)
			objects = append(objects, fmt.Sprintf("<</Type /Page /Parent 2 0 R /Resources <</Font <</F1 3 0 R>> /XObject <</Im 6 0 R>>>> /Contents %d 0 R>>", n+1), flateStream("", content))
		}
		objects[1] = fmt.Sprintf("<</Type /Pages /Kids [%s] /Count %d>>", kids, len(contents))
		return writePDF(objects, "")
	}
	many := make([][]pdfItem, pdfMaxPages+1)
	for i := range many {
		many[i] = []pdfItem{at(50, 700, "x")}
	}
	ok := fixturePDF([]pdfItem{at(50, 700, "x")})
	word := contentOf([]pdfItem{at(50, 700, "x")})

	for name, tc := range map[string]struct {
		data []byte
		want error
	}{
		"password":         {writePDF([]string{"<</Type /Catalog>>"}, "/Encrypt <</Filter /Standard /V 2 /R 3>> /ID [(a) (b)]"), ErrPDFEncrypted},
		"scan":             {withImage("/Im Do"), ErrPDFNoText},
		"one page scanned": {withImage(word, "/Im Do"), ErrPDFNoText},
		// A layer of recognised text over a scan is a machine's guess about the image.
		"scan with hidden text": {withImage("/Im Do BT 3 Tr /F1 10 Tf 50 700 Td " + fixtureHex("1.234,56") + " Tj ET"), ErrPDFNoText},
		"empty page":            {pdfWithContents(""), ErrPDFNoText},
		"font with no map": {pdfWithStreams("<</Font <</F1 <</Type /Font /Subtype /Type0 /Encoding /Identity-H>>>>>>",
			flateStream("", word)), ErrPDFNoText},
		"last page in a font with no map": {pdfWithStreams("<</Font <</F1 3 0 R /F2 <</Type /Font /Subtype /Type0 /Encoding /Identity-H>>>>>>",
			flateStream("", strings.Repeat(word, 9)), flateStream("", strings.ReplaceAll(word, "/F1", "/F2"))), ErrPDFNoText},
		"too many pages": {fixturePDF(many...), ErrPDFTooLarge},
		"not a pdf":      {[]byte("%PDF-1.7\nnothing else here, really\n%%EOF"), ErrPDFInvalid},
		"empty":          {nil, ErrPDFInvalid},
		"cut in half":    {ok[:len(ok)/2], ErrPDFInvalid},
		"missing font":   {pdfWithStreams("<<>>", flateStream("", word)), ErrPDFInvalid},
		"missing page":   {bytes.Replace(ok, []byte("/Kids [6 0 R]"), []byte("/Kids [9 0 R]"), 1), ErrPDFInvalid},
		"wrong count":    {bytes.Replace(ok, []byte("/Count 1"), []byte("/Count 2"), 1), ErrPDFInvalid},
		"broken operand": {pdfWithContents("BT /F1 10 Tf 50 700 Td Tj ET"), ErrPDFInvalid},
		"unknown operator, which may be two glued together": {pdfWithContents(word + " BT /F1 10 Tf 50 600 Td " + fixtureHex("y") + " TjET"), ErrPDFInvalid},
		"inline image":     {pdfWithContents(word + " BI /W 1 /H 1 ID ( EI " + word), ErrPDFInvalid},
		"sideways amounts": {pdfWithContents(word + " BT /F1 10 Tf 0 1 -1 0 300 50 Tm " + fixtureHex("10/11/2026 1.234,56") + " Tj ET"), ErrPDFInvalid},
	} {
		pages, err := readPDFText(testClock(), tc.data)
		if !errors.Is(err, tc.want) || pages != nil {
			t.Errorf("%s: %d page(s), err = %v, want %v", name, len(pages), err, tc.want)
		}
	}
	// Padding after the end is what some mail gateways add.
	if _, err := readPDFText(testClock(), append(bytes.Clone(ok), make([]byte, 300)...)); err != nil {
		t.Errorf("padding after the end: %v", err)
	}
}

// hostilePDFs are small files that ask for far more than their size.
func hostilePDFs() map[string][]byte {
	bomb := deflate(strings.Repeat("0 ", 40<<20))
	word := contentOf([]pdfItem{at(50, 700, "x")})
	nest := deflate(deflate(strings.Repeat("0 ", 40<<20)))
	catalog, pages := "<</Type /Catalog /Pages 2 0 R>>", "<</Type /Pages /Kids [3 0 R] /Count 1>>"

	objStm := func(filter, data string) []byte {
		// Object 2, the page tree, lives in object stream 4 of a file whose
		// cross-reference is itself a stream.
		body := "%PDF-1.7\n1 0 obj\n" + catalog + "\nendobj\n"
		stm := len(body)
		body += "4 0 obj\n" + pdfStream("/Type /ObjStm /N 1 /First 4 "+filter, data) + "\nendobj\n"
		xref := len(body)
		entry := func(kind, a, b int) string {
			return string([]byte{byte(kind), byte(a >> 16), byte(a >> 8), byte(a), byte(b)})
		}
		table := entry(0, 0, 0) + entry(1, 9, 0) + entry(2, 4, 0) + entry(0, 0, 0) + entry(1, stm, 0) + entry(1, xref, 0)
		body += "5 0 obj\n" + pdfStream("/Type /XRef /Size 6 /W [1 3 1] /Root 1 0 R", table) + "\nendobj\n"
		return []byte(body + fmt.Sprintf("startxref\n%d\n%%%%EOF\n", xref))
	}
	xrefBomb := func() []byte {
		body := "%PDF-1.7\n"
		return []byte(body + "5 0 obj\n" + pdfStream("/Type /XRef /Size 8000000 /W [0 1 0] /Root 1 0 R /Filter /FlateDecode",
			deflate(strings.Repeat("\x01", 8<<20))) + fmt.Sprintf("\nendobj\nstartxref\n%d\n%%%%EOF\n", len(body)))
	}
	selfForm := append([]string{catalog, "<</Type /Pages /Kids [6 0 R] /Count 1>>"}, fontObjects(3)...)
	selfForm = append(selfForm, "<</Type /Page /Parent 2 0 R /Resources <</XObject <</X 8 0 R>>>> /Contents 7 0 R>>",
		flateStream("", "/X Do"), flateStream("/Subtype /Form /Resources <</XObject <</X 8 0 R>>>>", strings.Repeat("/X Do ", 1000)))

	return map[string][]byte{
		"bomb in a page":             pdfWithStreams("<<>>", pdfStream("/Filter /FlateDecode", bomb)),
		"bomb in a string":           pdfWithStreams("<<>>", pdfStream("/Filter /FlateDecode", deflate("("+strings.Repeat("a", 80<<20)))),
		"bomb twice deflated":        pdfWithStreams("<<>>", pdfStream("/Filter [/FlateDecode /FlateDecode]", nest)),
		"filters in another object":  pdfWithStreams("<<>>", pdfStream("/Filter 9 0 R", nest)),
		"escaped filter name":        pdfWithStreams("<<>>", pdfStream("/F#69lter [/FlateDecode /Fl#61teDecode]", nest)),
		"bomb in an object stream":   objStm("/Filter /FlateDecode", deflate("2 0 "+strings.Repeat("[]", 40<<20))),
		"nested object stream":       objStm("/Filter /FlateDecode", deflate("2 0 <</Filter [/FlateDecode /FlateDecode]>>\nstream\n")),
		"bomb in the xref":           xrefBomb(),
		"bomb in a font map":         writePDF([]string{catalog, pages, "<</Type /Page /Resources <</Font <</F1 <</Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 5 0 R>>>>>> /Contents 4 0 R>>", flateStream("", word), pdfStream("/Filter /FlateDecode", bomb)}, ""),
		"endless font map range":     writePDF([]string{catalog, pages, "<</Type /Page /Resources <</Font <</F1 <</Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 5 0 R>>>>>> /Contents 4 0 R>>", flateStream("", word), flateStream("", "1 beginbfrange "+strings.Repeat("<00000000> <FFFFFFFF> <0020> ", 50000)+"endbfrange")}, ""),
		"endless width range":        writePDF([]string{catalog, pages, "<</Type /Page /Resources <</Font <</F1 <</Type /Font /Subtype /Type0 /Encoding /Identity-H /DescendantFonts [<</W [" + strings.Repeat("0 4000000000 500 ", 50000) + "]>>]>>>>>> /Contents 4 0 R>>", flateStream("", word)}, ""),
		"page tree in a loop":        writePDF([]string{catalog, "<</Type /Pages /Kids [2 0 R 2 0 R] /Count 1>>"}, ""),
		"form that draws itself":     writePDF(selfForm, ""),
		"deep nesting":               writePDF([]string{catalog, strings.Repeat("[", 2<<20)}, ""),
		"object bigger than a table": writePDF([]string{catalog, "[" + strings.Repeat("<</A 1>>", 4<<20) + "]"}, ""),
		"object under the limit":     writePDF([]string{catalog, "[" + strings.Repeat("<</A 1>>", 500000) + "]"}, ""),
		"endless operands":           pdfWithStreams("<<>>", flateStream("", strings.Repeat("<</A 1>>", 500000)+"[")),
		"many streams":               writePDF([]string{catalog, strings.Repeat("stream\n"+bomb[:4096]+"\n", 1<<14)}, ""),
	}
}

func TestPDFTextHostileFiles(t *testing.T) {
	for name, data := range hostilePDFs() {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		before, peak, done, watched := stats.HeapAlloc, uint64(0), make(chan struct{}), make(chan struct{})
		go func() {
			defer close(watched)
			for {
				var now runtime.MemStats
				runtime.ReadMemStats(&now)
				peak = max(peak, now.HeapAlloc)
				select {
				case <-done:
					return
				case <-time.After(time.Millisecond):
				}
			}
		}()
		start := time.Now()
		pages, err := readPDFText(testClock(), data)
		took := time.Since(start)
		close(done)
		<-watched

		if err == nil {
			t.Errorf("%s: read as %d page(s)", name, len(pages))
		}
		if took > pdfTimeLimit {
			t.Errorf("%s: took %v", name, took)
		}
		grown := (int64(peak) - int64(before)) >> 20
		t.Logf("%-28s %8d bytes, %8v, +%d MB: %v", name, len(data), took.Round(time.Millisecond), grown, err)
		if grown > 400 {
			t.Errorf("%s: %d bytes of input took %d MB", name, len(data), grown)
		}
	}
}

// A page may be full of amounts and still be answered soon.
func TestPDFTableOnFullPages(t *testing.T) {
	var lines []pdfLine
	add := func(y float64, items ...pdfItem) {
		line := pdfLine{y: y}
		for _, it := range items {
			line.words = append(line.words, pdfWord{text: it.text, x0: it.x, x1: it.x + 5*float64(len(it.text)), y: y, size: 10})
		}
		lines = append(lines, line)
	}
	add(9e4, at(40, 0, "Data"), at(110, 0, "Historico"), at(400, 0, "Valor"))
	for i := 1; i < pdfMaxLines; i++ {
		switch i % 3 {
		case 0:
			add(9e4-20*float64(i), at(40, 0, "02/11/2026"), at(110, 0, "PIX"), at(400, 0, "1,00"))
		case 1:
			add(9e4-20*float64(i), at(110, 0, "texto"))
		case 2:
			add(9e4-20*float64(i), at(110, 0, "saldo"), at(400, 0, "9,00"))
		}
	}
	pages := make([]pdfPage, 150)
	for i := range pages {
		pages[i] = pdfPage{lines: lines}
	}
	start := time.Now()
	_, err := readPDFTable(testClock(), pages, nil)
	if took := time.Since(start); took > pdfTimeLimit {
		t.Errorf("took %v (%v)", took, err)
	} else {
		t.Logf("took %v (%v)", took, err)
	}
}

// Whatever is damaged, the answer is an error or the same number of pages, never a panic.
func FuzzReadPDFText(f *testing.F) {
	f.Add(fixturePDF([]pdfItem{at(50, 700, "x"), endingAt(500, 700, "1,00")}))
	f.Add(pdfWithStreams("<</Font <</F1 3 0 R>>>>", pdfStream("", contentOf([]pdfItem{at(50, 700, "x")}))))
	f.Fuzz(func(t *testing.T, data []byte) {
		pages, err := readPDFText(testClock(), data)
		if (pages == nil) == (err == nil) {
			t.Fatalf("%d page(s) and err %v", len(pages), err)
		}
	})
}

// The same from the content of the pages on, which a damaged file seldom reaches.
func FuzzPDFStatement(f *testing.F) {
	for _, pages := range proofPages() {
		f.Add(contentOf(pages[0]), contentOf(pages[len(pages)-1]))
	}
	f.Fuzz(func(t *testing.T, first, second string) {
		pages, err := readPDFText(testClock(), pdfWithStreams("<</Font <</F1 3 0 R>>>>", pdfStream("", first), pdfStream("", second)))
		if err != nil {
			return
		}
		statement, err := readPDFTable(testClock(), pages, nil)
		if err == nil {
			_ = statement.check()
		}
	})
}

// A word like the one that opens a stream must not hide the stream after it.
func TestPDFStreamInsideAnother(t *testing.T) {
	for text, want := range map[string]bool{
		"<</A (a stream of)>> <</Length 9>>\nstream\nx": true, "<</Length 9>>stream\r\nx": true, "xstream\nstream of": false, "": false,
	} {
		if got := hasPDFStream([]byte(text)); got != want {
			t.Errorf("%q: %v", text, got)
		}
		file := pdfWithStreams("<<>>", flateStream("", text+strings.Repeat(" ", 20)))
		if _, err := newPDFMeter(file, testClock()); (err != nil) != want {
			t.Errorf("%q: %v", text, err)
		}
	}
}
