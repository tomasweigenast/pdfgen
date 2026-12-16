package pdfgen_test

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// fakeHTML parses an HTML string that renders with the test user agent
// stylesheet and its test font.
func fakeHTML(t testing.TB, source string, o ...pdfgen.SourceOption) *pdfgen.HTML {
	t.Helper()
	return withTestUA(t, func() (*pdfgen.HTML, error) { return pdfgen.HTMLFromString(source, o...) })
}

// withTestUA opens an HTML document with open and makes it render with the
// test user agent stylesheet and its test font.
func withTestUA(t testing.TB, open func() (*pdfgen.HTML, error)) *pdfgen.HTML {
	t.Helper()
	h, err := open()
	if err != nil {
		t.Fatalf("open HTML: %v", err)
	}
	pdfgen.UseTestUA(t, h)
	return h
}

// writeFakePDF writes h as an uncompressed PDF file, as the test documents
// are written unless a test says otherwise.
func writeFakePDF(t testing.TB, h *pdfgen.HTML, opts pdfgen.Options) []byte {
	t.Helper()
	opts.UncompressedPDF = true
	var out bytes.Buffer
	if err := h.WritePDF(&out, opts); err != nil {
		t.Fatalf("WritePDF: %v", err)
	}
	return out.Bytes()
}

// writePNG renders h and rasterizes it as a PNG file at resolution dots per
// inch, where 96 gives one image pixel per CSS pixel.
func writePNG(t testing.TB, h *pdfgen.HTML, opts pdfgen.Options, resolution float64) []byte {
	t.Helper()
	testutil.RequireGhostscript(t)
	opts.Zoom = testutil.PixelZoom
	pdf := writeFakePDF(t, h, opts)
	return testutil.WritePNG(t, pdf, testutil.PixelZoom*96/resolution)
}

// pngPatterns are the renderings of an 8px page with a 2px margin around
// pattern.png: a 4×4 blue square with a red top-left pixel.
var pngPatterns = map[string]string{
	"normal": `
		________
		________
		__rBBB__
		__BBBB__
		__BBBB__
		__BBBB__
		________
		________
	`,
	"x2": `
		________________
		________________
		________________
		________________
		____rrBBBBBB____
		____rrBBBBBB____
		____BBBBBBBB____
		____BBBBBBBB____
		____BBBBBBBB____
		____BBBBBBBB____
		____BBBBBBBB____
		____BBBBBBBB____
		________________
		________________
		________________
		________________
	`,
	"blank": `
		________
		________
		________
		________
		________
		________
		________
		________
	`,
	"rotated": `
		________
		________
		__BBBB__
		__BBBB__
		__BBBB__
		__rBBB__
		________
		________
	`,
}

// checkPNGPattern checks that a PNG file shows one of pngPatterns: "normal",
// "x2" (at twice the resolution), "blank" or "rotated".
func checkPNGPattern(t testing.TB, data []byte, variant string) {
	t.Helper()
	art, ok := pngPatterns[variant]
	if !ok {
		t.Fatalf("unknown pattern %q", variant)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	nrgba := image.NewNRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			nrgba.Set(x, y, img.At(x, y))
		}
	}
	width, height, want, err := testutil.ParsePixels(art)
	if err != nil {
		t.Fatalf("parse pattern: %v", err)
	}
	gotWidth, gotHeight, got := testutil.ImagePixels(nrgba)
	if gotWidth != width || gotHeight != height {
		t.Fatalf("PNG is %dx%d, want %dx%d", gotWidth, gotHeight, width, height)
	}
	testutil.AssertPixelsEqual(t, testutil.ResultName(t), width, height, got, want, 0)
}

// localFetcher returns a default fetcher that may reach the servers of the
// tests, which listen on the loopback interface.
func localFetcher() *pdfgen.DefaultFetcher {
	f := pdfgen.NewDefaultFetcher()
	f.AllowPrivateNetworks = true
	return f
}

// withLocal is the source option of a document served by a test server.
func withLocal() pdfgen.SourceOption { return pdfgen.WithFetcher(localFetcher()) }
