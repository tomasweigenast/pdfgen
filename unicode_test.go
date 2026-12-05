package pdfgen_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// fileURL returns the file URL of an absolute path.
func fileURL(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func pixelsOf(t *testing.T, h *pdfgen.HTML) (width, height int, pixels []testutil.Pixel) {
	t.Helper()
	pdf := render(t, h, pdfgen.Options{Zoom: testutil.PixelZoom})
	return testutil.ImagePixels(testutil.RasterizePDF(t, pdf, testutil.PixelZoom))
}

// A UTF-8 document read from a file, with a linked stylesheet and image,
// renders like the same document given as a string.
func TestUnicodeDocumentFromFileRendersLikeString(t *testing.T) {
	testutil.RequireGhostscript(t)
	testutil.AssertNoLogs(t)

	const text = "I løvë Unicode"
	const style = `
      @page { size: 200px 50px }
      p { color: blue }
    `
	expected := fromString(t, `
      <style>`+style+`</style>
      <p><img src="pattern.png"> `+text+`</p>
    `, pdfgen.WithBaseURL(testutil.ResourceURL(t, "index.html")))
	wantW, wantH, want := pixelsOf(t, expected)

	dir := t.TempDir()
	stylesheet := filepath.Join(dir, "style.css")
	image := filepath.Join(dir, "pattern.png")
	doc := filepath.Join(dir, "doc.html")
	pattern, err := os.ReadFile(testutil.ResourcePath(t, "pattern.png"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		stylesheet: []byte(style),
		image:      pattern,
		doc: []byte(`
      <link rel=stylesheet href="` + fileURL(stylesheet) + `">
      <p><img src="` + fileURL(image) + `"> ` + text + `</p>
    `),
	} {
		if err := os.WriteFile(name, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	h, err := pdfgen.HTMLFromFile(doc, pdfgen.WithEncoding("utf-8"))
	if err != nil {
		t.Fatalf("HTMLFromFile: %v", err)
	}
	gotW, gotH, got := pixelsOf(t, h)
	if gotW != wantW || gotH != wantH {
		t.Fatalf("size = %dx%d, want %dx%d", gotW, gotH, wantW, wantH)
	}
	testutil.AssertPixelsEqual(t, testutil.ResultName(t), gotW, gotH, got, want, 0)
}
