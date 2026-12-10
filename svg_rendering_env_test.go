package pdfgen_test

import (
	"bytes"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// An SVG image kept in a shared cache loads its own images when it is
// drawn: with the fetcher and the logger of the rendering drawing it, not
// those of the rendering that parsed it.
func TestCachedSVGImageUsesTheRenderingThatDrawsIt(t *testing.T) {
	src := `<img src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='10' height='10'>` +
		`<image href='file:///nonexistent/nested.png' width='4' height='4'/></svg>">`
	cache, fc := pdfgen.NewCache(), pdfgen.NewFontConfiguration()
	var a, b lockedBuffer
	ha, err := pdfgen.HTMLFromString(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ha.Render(pdfgen.Options{Cache: cache, FontConfig: fc, Logger: slog.New(slog.NewTextHandler(&a, nil))}); err != nil {
		t.Fatal(err)
	}
	hb, err := pdfgen.HTMLFromString(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := hb.WritePDF(io.Discard, pdfgen.Options{Cache: cache, FontConfig: fc, Logger: slog.New(slog.NewTextHandler(&b, nil))}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(a.String(), "nested") {
		t.Errorf("the second rendering logged to the logger of the first: %q", a.String())
	}
	if !strings.Contains(b.String(), "nested") {
		t.Errorf("the second rendering did not log the failed image: %q", b.String())
	}
}

// The text of an SVG image is laid out when the document is written, with
// the @font-face fonts registered when the document was laid out: a later
// rendering sharing the font configuration does not change it.
func TestSVGTextIgnoresTheFontsOfLaterRenderings(t *testing.T) {
	base := pdfgen.WithBaseURL(testutil.ResourceURL(t, "x.html"))
	write := func(between bool) []byte {
		fc := pdfgen.NewFontConfiguration()
		a, err := pdfgen.HTMLFromString(`<svg width="100" height="40"><text y="20" font-family="later">ABC</text></svg>`, base)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := a.Render(pdfgen.Options{FontConfig: fc})
		if err != nil {
			t.Fatal(err)
		}
		if between {
			b, err := pdfgen.HTMLFromString(`<style>@font-face{font-family:later;src:url(testfont.otf)} p{font-family:later}</style><p>x`, base)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := b.Render(pdfgen.Options{FontConfig: fc}); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		if err := doc.WritePDF(&out, pdfgen.Options{UncompressedPDF: true}); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	if !bytes.Equal(write(false), write(true)) {
		t.Error("the SVG text of a document depends on a later rendering")
	}
}
