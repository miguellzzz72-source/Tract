package reconciliation

// Files made to exhaust the server. Each runs in a goroutine of its own, so that one
// that never ends fails the test instead of hanging it.

import (
	"bytes"
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

type pdfOutcome struct {
	records []*Record
	err     error
	took    time.Duration
	grown   int64 // MB
	stuck   bool
}

func parseWithin(limit time.Duration, data []byte) pdfOutcome {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	before, peak := stats.HeapAlloc, uint64(0)
	done := make(chan pdfOutcome, 1)
	start := time.Now()
	go func() {
		records, errs := ParsePDF(context.Background(), bytes.NewReader(data), pdfOpts)
		out := pdfOutcome{records: records, took: time.Since(start)}
		if len(errs) > 0 {
			out.err = errs[0]
		}
		done <- out
	}()
	for {
		runtime.ReadMemStats(&stats)
		peak = max(peak, stats.HeapAlloc)
		grown := (int64(peak) - int64(before)) >> 20
		select {
		case out := <-done:
			out.grown = grown
			return out
		case <-time.After(2 * time.Millisecond):
		}
		if time.Since(start) > limit || grown > 1200 {
			return pdfOutcome{took: time.Since(start), grown: grown, stuck: true}
		}
	}
}

// fontMapPDF has the ToUnicode map given in place of that of F1.
func fontMapPDF(cmap, content string) []byte {
	return buildPDF("", []string{flateStream("", cmap), "<</Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 6 0 R /DescendantFonts [<</DW 1>>]>>"},
		pdfSpec{content: content, resources: "/Font <</F1 7 0 R>>"})
}

func hostileStatements() map[string][]byte {
	word := contentOf([]pdfItem{at(50, 700, "x")})
	fonts, use := strings.Builder{}, strings.Builder{}
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&fonts, "/G%d <</Type /Font /Subtype /Type0 /Encoding /Identity-H /ToUnicode 6 0 R /N %d>> ", i, i)
		fmt.Fprintf(&use, "/G%d 9 Tf ", i)
	}
	digits := strings.Repeat("0031", 64)
	wide := make([]string, 0, 7)
	for i := 0; i < 6; i++ {
		var line strings.Builder
		for j := 0; j < 199; j++ {
			fmt.Fprintf(&line, "BT /F1 1.2 Tf %g %d Td %s Tj ET ", 5+2.9*float64(j), 600-10*i, fixtureHex("1,00"))
		}
		wide = append(wide, line.String())
	}
	manyPages := func() []byte {
		objects := append([]string{"<</Type /Catalog /Pages 2 0 R>>", ""}, fontObjects(3)...)
		objects = append(objects, flateStream("", contentOf(head(720))+strings.Join(wide, "")))
		var kids strings.Builder
		for i := 0; i < pdfMaxPages; i++ {
			fmt.Fprintf(&kids, "%d 0 R ", len(objects)+1)
			objects = append(objects, "<</Type /Page /Parent 2 0 R /Resources <</Font <</F1 3 0 R>>>> /Contents 6 0 R>>")
		}
		objects[1] = fmt.Sprintf("<</Type /Pages /Kids [%s] /Count %d>>", kids.String(), pdfMaxPages)
		return writePDF(objects, "")
	}
	comments := strings.Repeat("/Filter%", 1<<18) + "\n/X"
	return map[string][]byte{
		"1 bad codes with no operator":      pdfWithContents(strings.Repeat("<z", 2<<20-100)),
		"1 bad lists with no operator":      pdfWithContents(strings.Repeat("[}", 2<<20-100)),
		"1 bad dictionaries, no operator":   pdfWithContents(strings.Repeat("<<1", 1<<20)),
		"1 bad numbers with no operator":    pdfWithContents(strings.Repeat("/#zz ", 800000)),
		"1 deep lists with no operator":     pdfWithContents(strings.Repeat("[", 4<<20-100)),
		"1 strings never closed":            fontMapPDF("1 beginbfchar "+strings.Repeat("(a", 2<<20-100), word),
		"1 codes never closed":              fontMapPDF("1 beginbfchar "+strings.Repeat("<a ", 1<<20), word),
		"1 comments and brackets":           fontMapPDF(strings.Repeat("[%(<", 1<<20-100), word),
		"1 a layer with an endless name":    buildPDF("/OCProperties <</D <</OFF [6 0 R]>>>>", []string{"<</Type /OCG>>"}, pdfSpec{content: "/OC /" + strings.Repeat("a", 3<<20) + " BDC " + word + " EMC"}),
		"1 many layers in a long list":      buildPDF("/OCProperties <</D <</OFF ["+strings.Repeat("6 0 R ", 100000)+"]>>>>", []string{"<</Type /OCG>>"}, pdfSpec{content: strings.Repeat("/OC /MC0 BDC EMC ", 200000) + word, resources: "/Properties <</MC0 6 0 R>>"}),
		"C1 endless list in a font map":     fontMapPDF("1 beginbfrange <0000> <FFFF> ["+strings.Repeat("<>", 2<<20-100)+"] endbfrange", word),
		"C1 long text for a range of codes": fontMapPDF("1 beginbfrange <0000> <FFFF> <"+strings.Repeat("0041", 1<<20-100)+"> endbfrange", word),
		"C1 fonts that share a map": buildPDF("", []string{flateStream("", "1 beginbfrange <0000> <FFFF> <0020> endbfrange")},
			pdfSpec{content: use.String() + word, resources: "/Font <<" + fonts.String() + ">>"}),
		"C2 filters in a comment":          writePDF([]string{"<</Type /Catalog /Pages 2 0 R>>", comments}, ""),
		"C2 filters in a packed comment":   pdfWithStreams("<<>>", flateStream("", comments+strings.Repeat(" ", 100))),
		"C4 characters that are 64 digits": fontMapPDF("1 beginbfrange <0000> <0001> <"+digits+"> endbfrange", "BT /F1 1 Tf 50 700 Td <"+strings.Repeat("0000", 1<<20-100)+"> Tj ET"),
		"boxes over every letter":          pdfWithContents(strings.Repeat("0 0 500 800 re f ", 49000) + "1 0 0 rg BT /F1 2 Tf 50 700 Td " + strings.Repeat("<0048> Tj ", 90000) + "ET"),
		"shapes with many parts":           pdfWithContents(strings.Repeat("0 0 50 80 re ", 90000) + "f " + word),
		"one path over and over":           pdfWithContents(strings.Repeat(strings.Repeat("0 0 50 80 re ", 199)+"f ", 1500) + word),
		"layers in layers":                 buildPDF("/OCProperties <</D <</OFF [6 0 R]>>>>", []string{"<</Type /OCG>>"}, pdfSpec{content: strings.Repeat("/OC /MC0 BDC EMC ", 200000) + word, resources: "/Properties <</MC0 6 0 R " + strings.Repeat("/A 1 ", 5000) + ">>"}),
		"many notes":                       buildPDF("", nil, pdfSpec{content: word, dict: "/Annots [" + strings.Repeat("<</Subtype /Link>> ", 180000) + "]"}),
		"C4 lines full of amounts":         manyPages(),
	}
}

func TestPDFHostileStatements(t *testing.T) {
	for name, data := range hostileStatements() {
		out := parseWithin(8*time.Second, data)
		t.Logf("%-36s %8d bytes %6d ms +%d MB: %v", name, len(data), out.took.Milliseconds(), out.grown, out.err)
		switch {
		case out.stuck:
			t.Errorf("%s: %d bytes still running after %v, +%d MB", name, len(data), out.took.Round(time.Millisecond), out.grown)
		case out.records != nil:
			t.Errorf("%s: accepted", name)
		case out.grown > 300:
			t.Errorf("%s: took %d MB", name, out.grown)
		}
	}
}

// Every pattern looked for in the text is given a fifth of the text the limits let through,
// made of what it half matches.
func TestPDFTableOnRepetitiveText(t *testing.T) {
	word := func(text string, x, y float64) pdfWord {
		return pdfWord{text: text, x0: x, x1: x + 4, y: y, size: 10}
	}
	for _, piece := range []string{"01/01/2026a", "()", "(", "conta1/2/", "conta:", "c/c-", "página1de2", "pag.", "1,00", "1.111", "R$", "-", "saldo", "de31/12/2026", "jan/", "D", "p\u00e1g 1/", "ª"} {
		text := strings.Repeat(piece, pdfMaxWordText/len(piece))
		// Alone on its pages, as the description of a movement, and after the end.
		for _, place := range []string{"alone", "description", "end"} {
			var pages []pdfPage
			for size := 0; size < pdfMaxAllText/5; {
				var page pdfPage
				add := func(y float64, words ...pdfWord) {
					page.lines = append(page.lines, pdfLine{y: y, words: words})
				}
				if place != "alone" && len(pages) == 0 {
					add(20000, word("Data", 40, 20000), word("Histórico", 110, 20000), word("Valor", 700, 20000), word("Saldo", 800, 20000))
					add(19980, word("SALDO", 110, 19980), word("ANTERIOR", 116, 19980), word("1,00", 800, 19980))
					add(19960, word("02/11/2026", 40, 19960), word("PIX", 110, 19960), word("1,00", 700, 19960), word("2,00", 800, 19960))
				}
				if place == "end" && len(pages) == 0 {
					add(19950, word("Saldo", 110, 19950), word("final", 116, 19950), word("2,00", 800, 19950))
				}
				for i := 0; i < 900 && size < pdfMaxAllText/5; i++ {
					y, line := 19948-12*float64(i), []pdfWord(nil)
					for j := 0; j < 100; j++ {
						line = append(line, word(text, float64(110+5*j), y))
						size += len(text)
					}
					add(y, line...)
				}
				pages = append(pages, page)
			}
			start := time.Now()
			done := make(chan error, 1)
			go func() {
				_, err := readPDFTable(testClock(), pages, nil)
				done <- err
			}()
			select {
			case err := <-done:
				if took := time.Since(start); took > 2*time.Second {
					t.Errorf("%q %s: %v (%v)", piece, place, took, err)
				}
			case <-time.After(pdfTimeLimit + 5*time.Second):
				t.Errorf("%q %s: still running after %v", piece, place, time.Since(start))
			}
		}
	}
}
