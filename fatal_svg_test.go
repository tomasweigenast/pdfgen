package pdfgen_test

import (
	"errors"
	"io"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// With FailOnErrors, a file that an SVG image links to and cannot be
// fetched stops the rendering, as the same failure does for an image of the
// HTML document.
func TestFailOnErrorsReachesNestedSVGImages(t *testing.T) {
	const svg = `<svg xmlns='http://www.w3.org/2000/svg' width='10' height='10'>` +
		`<image href='file:///nonexistent/nested.png' width='4' height='4'/></svg>`
	const image = `<img src="data:image/svg+xml,` + svg + `">`
	for name, src := range map[string]string{
		"img element":   image,
		"inline svg":    svg,
		"svg in svg":    `<img src="data:image/svg+xml,` + `<svg xmlns='http://www.w3.org/2000/svg' width='10' height='10'><svg width='5' height='5'><image href='file:///nonexistent/nested.png' width='4' height='4'/></svg></svg>">`,
		"second visit":  image + image,
		"inside a link": `<a href="#x">` + image + `</a>`,
	} {
		t.Run(name, func(t *testing.T) {
			fetcher := pdfgen.NewDefaultFetcher()
			fetcher.FailOnErrors = true
			h, err := pdfgen.HTMLFromString(src, pdfgen.WithFetcher(fetcher))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := h.Render(pdfgen.Options{})
			if err == nil {
				err = doc.WritePDF(io.Discard, pdfgen.Options{})
			}
			var fatal *pdfgen.FatalError
			if !errors.As(err, &fatal) {
				t.Fatalf("got %v, want a FatalError", err)
			}
		})
	}
}

// Without FailOnErrors the same image is left out and the document is made.
func TestMissingNestedSVGImageIsOnlyReported(t *testing.T) {
	src := `<img src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='10' height='10'>` +
		`<image href='file:///nonexistent/nested.png' width='4' height='4'/></svg>">`
	h, err := pdfgen.HTMLFromString(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.WritePDF(io.Discard, pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
}
