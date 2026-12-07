package pdfgen_test

import (
	"io"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// The benchmark documents of testdata/bench render with the installed fonts,
// through a font configuration shared by the iterations, as a program
// rendering several documents would.
var benchFonts = pdfgen.NewFontConfiguration()

func benchOpen(b *testing.B, name string) *pdfgen.HTML {
	b.Helper()
	h, err := pdfgen.HTMLFromFile(testutil.ModuleRoot(b) + "/testdata/bench/" + name + ".html")
	if err != nil {
		b.Fatal(err)
	}
	return h
}

// benchRender parses and lays out a benchmark document.
func benchRender(b *testing.B, name string) {
	path := testutil.ModuleRoot(b) + "/testdata/bench/" + name + ".html"
	b.ReportAllocs()
	for b.Loop() {
		h, err := pdfgen.HTMLFromFile(path)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := h.Render(pdfgen.Options{FontConfig: benchFonts}); err != nil {
			b.Fatal(err)
		}
	}
}

// benchWritePDF writes a laid-out benchmark document.
func benchWritePDF(b *testing.B, name string) {
	doc, err := benchOpen(b, name).Render(pdfgen.Options{FontConfig: benchFonts})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := doc.WritePDF(io.Discard, pdfgen.Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderText(b *testing.B)   { benchRender(b, "text") }
func BenchmarkRenderTable(b *testing.B)  { benchRender(b, "table") }
func BenchmarkRenderLayout(b *testing.B) { benchRender(b, "layout") }
func BenchmarkRenderImages(b *testing.B) { benchRender(b, "images") }
func BenchmarkRenderSVG(b *testing.B)    { benchRender(b, "svg") }
func BenchmarkRenderPages(b *testing.B)  { benchRender(b, "pages") }

func BenchmarkWritePDFText(b *testing.B)   { benchWritePDF(b, "text") }
func BenchmarkWritePDFTable(b *testing.B)  { benchWritePDF(b, "table") }
func BenchmarkWritePDFLayout(b *testing.B) { benchWritePDF(b, "layout") }
func BenchmarkWritePDFImages(b *testing.B) { benchWritePDF(b, "images") }
func BenchmarkWritePDFSVG(b *testing.B)    { benchWritePDF(b, "svg") }
func BenchmarkWritePDFPages(b *testing.B)  { benchWritePDF(b, "pages") }

// BenchmarkWritePDFConcurrently writes the same document from all the
// processors at once.
func BenchmarkWritePDFConcurrently(b *testing.B) {
	doc, err := benchOpen(b, "text").Render(pdfgen.Options{FontConfig: benchFonts})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if err := doc.WritePDF(io.Discard, pdfgen.Options{}); err != nil {
				b.Error(err)
				return
			}
		}
	})
}
