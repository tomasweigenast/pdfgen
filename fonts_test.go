package pdfgen_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// fontPDF writes h as an uncompressed PDF file with the default user agent
// stylesheet, as the command line does.
func fontPDF(t testing.TB, source string, opts pdfgen.Options, o ...pdfgen.SourceOption) []byte {
	t.Helper()
	h, err := pdfgen.HTMLFromString(source, o...)
	if err != nil {
		t.Fatalf("open HTML: %v", err)
	}
	opts.UncompressedPDF = true
	var out bytes.Buffer
	if err := h.WritePDF(&out, opts); err != nil {
		t.Fatalf("WritePDF: %v", err)
	}
	return out.Bytes()
}

var fontBFCharBlock = regexp.MustCompile(`(\d+) beginbfchar`)

func TestFullFontsToUnicodeBlocks(t *testing.T) {
	testutil.AssertNoLogs(t)
	pdf := fontPDF(t, `test`, pdfgen.Options{FullFonts: true})
	matches := fontBFCharBlock.FindAllSubmatch(pdf, -1)
	if len(matches) == 0 {
		t.Fatal("no beginbfchar block in the PDF")
	}
	for _, m := range matches {
		n, _ := strconv.Atoi(string(m[1]))
		if n > 100 {
			t.Errorf("beginbfchar block of %d entries, want at most 100", n)
		}
	}
}

func TestEmbeddedFontNameKeepsTheFamily(t *testing.T) {
	h := fakeHTML(t, `<div style="font-family:testfont">test`)
	pdf := writeFakePDF(t, h, pdfgen.Options{})
	if !bytes.Contains(pdf, []byte("+testfont/")) {
		t.Error("the PDF does not contain +testfont/")
	}
}

var (
	fontBFChar = regexp.MustCompile(`<([0-9a-f]{4})> <([0-9a-f]{4,})>`)
	fontTJ     = regexp.MustCompile(`\[<([0-9a-f]+)>\]\s*TJ`)
)

func TestRightToLeftToUnicode(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := withTestUA(t, func() (*pdfgen.HTML, error) {
		return pdfgen.HTMLFromReader(
			bytes.NewReader([]byte(`<div style="font-family: testfont">اب`)),
			pdfgen.WithEncoding("utf-8"))
	})
	pdf := writeFakePDF(t, h, pdfgen.Options{})

	// Glyph identifiers are assigned in order of use, so the test checks
	// that the glyph of each letter maps back to it.
	cids := map[string]string{}
	for _, m := range fontBFChar.FindAllSubmatch(pdf, -1) {
		cids[string(m[2])] = string(m[1])
	}
	alef, beh := cids["0627"], cids["0628"]
	if alef == "" || beh == "" {
		t.Fatalf("ToUnicode maps no glyph to U+0627 (%q) or U+0628 (%q)", alef, beh)
	}
	tj := fontTJ.FindSubmatch(pdf)
	if tj == nil {
		t.Fatal("no TJ operator in the PDF")
	}
	// The text is drawn in visual order: beh on the left of alef.
	if got, want := string(tj[1]), beh+alef; got != want {
		t.Errorf("TJ shows %s, want %s", got, want)
	}
}

func TestFontOptionsGrowTheFile(t *testing.T) {
	// The document of the command line test, with a font that has hints so
	// that the sizes do not depend on the default font of the system.
	dir := t.TempDir()
	for _, f := range []struct{ from, to string }{
		{testutil.ResourcePath(t, "not-optimized.jpg"), "not-optimized.jpg"},
		{filepath.Join("internal", "pdf", "fonts", "subset", "testdata", "hinted.otf"), "hinted.otf"},
	} {
		data, err := os.ReadFile(f.from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f.to), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	size := func(opts pdfgen.Options) int {
		t.Helper()
		h, err := pdfgen.HTMLFromString(`<style>@font-face { font-family: hinted; src: url(hinted.otf) }
			body { font-family: hinted }</style><body>a<img src="not-optimized.jpg">`,
			pdfgen.WithBaseURL(filepath.Join(dir, "not_optimized.html")))
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := h.WritePDF(&out, opts); err != nil {
			t.Fatalf("WritePDF: %v", err)
		}
		return out.Len()
	}
	sizes := []int{
		size(pdfgen.Options{}),
		size(pdfgen.Options{Hinting: true}),
		size(pdfgen.Options{FullFonts: true}),
		size(pdfgen.Options{FullFonts: true, UncompressedPDF: true}),
	}
	for i := 1; i < len(sizes); i++ {
		if sizes[i-1] >= sizes[i] {
			t.Errorf("sizes %v do not grow", sizes)
			break
		}
	}
}

func TestDesubroutinizedCharstringsDrawTheSameGlyphs(t *testing.T) {
	testutil.AssertNoLogs(t)
	// The glyphs of this font declare hints and draw through subroutines.
	base, err := filepath.Abs(filepath.Join("internal", "pdf", "fonts", "subset", "testdata", "page.html"))
	if err != nil {
		t.Fatal(err)
	}
	source := `<style>
		@page { size: 60px 20px; margin: 0 }
		@font-face { font-family: hinted; src: url(hinted.otf) }
		body { font-family: hinted; font-size: 15px; line-height: 20px }
	</style>abcd`
	render := func(opts pdfgen.Options) []byte {
		return writePNG(t, fakeHTML(t, source, pdfgen.WithBaseURL(base)), opts, 96)
	}
	whole := render(pdfgen.Options{FullFonts: true})
	for name, opts := range map[string]pdfgen.Options{
		"subset":         {},
		"subset hinting": {Hinting: true},
	} {
		if !bytes.Equal(render(opts), whole) {
			t.Errorf("%s: the rendering differs from the one of the whole font", name)
		}
	}
	blank := writePNG(t, fakeHTML(t, `<style>@page { size: 60px 20px; margin: 0 }</style>`), pdfgen.Options{}, 96)
	if bytes.Equal(whole, blank) {
		t.Error("the glyphs draw nothing")
	}
}
