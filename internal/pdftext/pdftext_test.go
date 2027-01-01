package pdftext

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sample(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The same statement, with invented data, written by different programs: a browser, two
// libraries, with the objects packed, with the page on its side, and with each of the locks
// that a reader opens without a password.
func TestTheSameTextWhoeverWroteTheFile(t *testing.T) {
	for _, name := range []string{"browser.pdf", "packed.pdf", "turned.pdf", "own-font.pdf", "locked-rc4-40.pdf", "locked-rc4-128.pdf", "locked-aes-128.pdf", "locked-aes-256.pdf"} {
		t.Run(name, func(t *testing.T) {
			lines, _, err := Read(sample(t, name))
			if err != nil {
				t.Fatal(err)
			}
			var all []string
			for _, l := range lines {
				all = append(all, strings.ReplaceAll(l.Text(), "R$ ", ""))
			}
			text := strings.Join(all, "\n")
			for _, want := range []string{"01/12/2026 TED 237 Loja São Jorge 100200 800,78 2.050,78", "PIX RECEBIDO João Conceição", "PAGTO BOLETO Fornecedor Açaí Ltda"} {
				if !strings.Contains(text, want) {
					t.Errorf("%q is not in the text, which begins with %q", want, text[:300])
				}
			}
			if got := strings.Count(text, "/12/2026"); got < 95 {
				t.Errorf("%d lines with a date, want 95", got)
			}
		})
	}
}

func TestWhatIsRefused(t *testing.T) {
	for name, want := range map[string]error{"picture.pdf": ErrNoText, "password.pdf": ErrPassword} {
		if _, _, err := Read(sample(t, name)); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}
	for _, text := range []string{"", "%PDF-", "%PDF-1.7\n1 0 obj", "PK\x03\x04", "%PDF-1.4\ntrailer <</Root 1 0 R>>", "%PDF-1.4\n1 0 obj <</Type/Catalog/Pages 1 0 R/Kids[1 0 R]>> endobj trailer <</Root 1 0 R>>"} {
		if _, _, err := Read([]byte(text)); err == nil {
			t.Errorf("%q was read", text)
		}
	}
}

// build writes a file with one page and these instructions.
func build(page string, extra ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n1 0 obj <</Type/Catalog/Pages 2 0 R>> endobj\n2 0 obj <</Kids[3 0 R]/MediaBox[0 0 600 800]>> endobj\n")
	b.WriteString("3 0 obj <</Type/Page/Contents 4 0 R/Resources<</Font<</F 5 0 R>>/XObject<</X 6 0 R/Y 7 0 R>>>>>> endobj\n")
	fmt.Fprintf(&b, "4 0 obj <</Length %d>> stream\n%s\nendstream endobj\n5 0 obj <</Subtype/Type1/BaseFont/Helvetica>> endobj\n", len(page), page)
	for _, e := range extra {
		b.WriteString(e + "\n")
	}
	b.WriteString("trailer <</Root 1 0 R>>\n")
	return b.Bytes()
}

func TestWhereTheWordsAre(t *testing.T) {
	lines, _, err := Read(build(`BT /F 10 Tf 1 0 0 1 50 700 Tm (Saldo) Tj 100 0 Td (1.234,56) Tj ET
		q .5 0 0 .5 0 0 cm BT /F 10 Tf 100 1200 Td [(Me)-10(tade) -2000 (longe)] TJ ET Q
		BT /F 10 Tf 14 TL 50 500 Td (um \(dois\) \101) Tj T* (tr\352s) Tj ET`))
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, l := range lines {
		got += fmt.Sprintf("%.0f", l.Top)
		for _, w := range l.Words {
			got += fmt.Sprintf(" %s@%.0f", w.Text, w.Left)
		}
		got += "; "
	}
	if want := "100 Saldo@50 1.234,56@150; 200 Metade@50 longe@77; 300 um@50 (dois)@67 A@94; 314 três@50; "; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func packed(size int) string {
	var b bytes.Buffer
	z, _ := zlib.NewWriterLevel(&b, 9)
	_, _ = z.Write(bytes.Repeat([]byte(" "), size))
	_ = z.Close()
	return fmt.Sprintf("<</Length %d/Filter/FlateDecode>> stream\n%s\nendstream endobj", b.Len(), b.Bytes())
}

// Each of these is small, and made to take the time or the memory of whoever opens it.
func TestHostileFilesAreRefusedFast(t *testing.T) {
	big := packed(60 << 20)
	kids := strings.Repeat("3 0 R ", 50_000)
	files := map[string][]byte{
		"a form that draws itself":       build("/X Do", "6 0 obj <</Subtype/Form/Resources<</XObject<</X 6 0 R>>>>/Length 200>> stream\n"+strings.Repeat("/X Do ", 33)+"\nendstream endobj"),
		"two forms that draw each other": build(strings.Repeat("/X Do ", 50), "6 0 obj <</Subtype/Form/Length 300>> stream\n"+strings.Repeat("/Y Do ", 50)+"\nendstream endobj", "7 0 obj <</Subtype/Form/Length 300>> stream\n"+strings.Repeat("/X Do ", 50)+"\nendstream endobj"),
		"a bomb":                         append(build("/X Do"), []byte("\n4 0 obj <</Filter[/FlateDecode]>> stream\nendstream endobj\n4 0 obj "+big)...),
		"many bombs":                     append(build(""), []byte("\n3 0 obj <</Type/Page/Contents[8 0 R 9 0 R 10 0 R]>> endobj\n8 0 obj "+big+"\n9 0 obj "+big+"\n10 0 obj "+big)...),
		"deep brackets":                  append([]byte("%PDF-1.4\n1 0 obj "), bytes.Repeat([]byte("["), 5<<20)...),
		"deep names":                     append([]byte("%PDF-1.4\n1 0 obj "), bytes.Repeat([]byte("<</A"), 2<<20)...),
		"a page many times":              append(build(""), []byte("\n2 0 obj <</Kids["+kids+"]>> endobj")...),
		"objects with no end":            append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("1 0 obj ("), 1<<19)...),
		"streams with no end":            append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("1 0 obj <<>> stream "), 1<<18)...),
		"only the word obj":              append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("obj "), 2<<20)...),
		"a ring of references":           append(build(""), []byte("\n4 0 obj 5 0 R endobj 5 0 obj 4 0 R endobj")...),
		"a font with every letter":       build("BT /F 10 Tf (a) Tj ET", "5 0 obj <</Subtype/Type0/DescendantFonts[<</W[0 2000000000 5]>>]>> endobj"),
		"letters without end":            build("BT /F 10 Tf " + strings.Repeat("("+strings.Repeat("a", 2000)+") Tj ", 4000) + " ET"),
	}
	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			began := time.Now()
			lines, _, err := Read(data)
			if took := time.Since(began); took > 5*time.Second {
				t.Errorf("took %v", took)
			}
			if err == nil && len(lines) > 1 {
				t.Errorf("read %d lines", len(lines))
			}
		})
	}
}

// Files with a few bytes changed must neither stop the program nor hold it.
func TestBrokenFiles(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- a test that repeats itself
	for _, name := range []string{"packed.pdf", "locked-aes-256.pdf", "own-font.pdf"} {
		good := sample(t, name)
		for range 60 {
			data := bytes.Clone(good)
			for range 1 + random.IntN(30) {
				data[random.IntN(len(data))] = byte(random.IntN(256))
			}
			if random.IntN(3) == 0 {
				data = data[:random.IntN(len(data))]
			}
			began := time.Now()
			_, _, _ = Read(data)
			if took := time.Since(began); took > 5*time.Second {
				t.Fatalf("%s took %v", name, took)
			}
		}
	}
}

func FuzzRead(f *testing.F) {
	for _, name := range []string{"packed.pdf", "locked-rc4-40.pdf"} {
		f.Add(sample(f, name))
	}
	f.Add(build("BT /F 10 Tf 50 700 Td (Saldo) Tj ET"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := open(data)
		if err != nil {
			return
		}
		pages, err := d.pages()
		if err != nil {
			return
		}
		for i, p := range pages {
			drawn, err := d.draw(p)
			if err != nil {
				return
			}
			group(drawn.marks, i+1)
		}
	})
}
