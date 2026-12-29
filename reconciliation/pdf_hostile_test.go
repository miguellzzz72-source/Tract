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
