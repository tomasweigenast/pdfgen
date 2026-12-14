package pdfgen_test

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// variedSource is a document with fonts, sizes, families and languages of its
// own, which a shared font configuration registers and remembers.
func variedSource(n int) string {
	var b strings.Builder
	b.WriteString(`<style>@page { size: 2000px }`)
	for i := range 40 {
		fmt.Fprintf(&b, `@font-face { font-family: f%d-%d; src: url(testfont.otf) }`, n, i)
	}
	b.WriteString(`</style><p>`)
	for i := range 300 {
		fmt.Fprintf(&b, `<span lang="x-%d" style="font: %.4fpx f%d-%d, x%d-%d, sans-serif">aé</span>`,
			n*300+i, 10+float64(n*300+i)/10000, n, i%40, n, i)
	}
	return b.String()
}

// A font configuration shared by the renderings of different documents
// keeps a bounded amount of what they add.
func TestSharedFontConfigurationStaysBounded(t *testing.T) {
	if testing.Short() {
		t.Skip("renders many documents")
	}
	fc := pdfgen.NewFontConfiguration()
	base := pdfgen.WithBaseURL(testutil.ResourceURL(t, "x.html"))
	render := func(n int) {
		h, err := pdfgen.HTMLFromString(variedSource(n), base)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.WritePDF(&bytes.Buffer{}, pdfgen.Options{FontConfig: fc}); err != nil {
			t.Fatal(err)
		}
	}
	// The first renderings warm caches that outlive the configuration, such
	// as the shaper's, so that the heap is measured from the third.
	render(0)
	render(1)
	start := liveHeap()
	render(2)
	// What one rendering adds; without limits, about 2.7 MB each time.
	grow := liveHeap() - start
	for n := 3; n < 40; n++ {
		render(n)
		// The configuration forgets once about seven renderings passed
		// its limits.
		if heap := liveHeap(); n >= 20 && heap > start+12*grow {
			t.Fatalf("live heap %d kB after %d renderings, %d kB after the first, %d kB more each time",
				heap>>10, n+1, start>>10, grow>>10)
		}
	}
	runtime.KeepAlive(fc)
}

// A document keeps drawing with the @font-face fonts of its rendering, even
// once later renderings made the shared configuration forget them.
func TestDocumentKeepsItsFontsOnceTheConfigurationForgets(t *testing.T) {
	base := pdfgen.WithBaseURL(testutil.ResourceURL(t, "x.html"))
	source := `<style>@font-face { font-family: own; src: url(testfont.otf) } @page { size: 200px }</style>
		<p style="font-family: own">text</p>
		<svg width="100" height="40"><text y="20" font-family="own">svg</text></svg>
		<img src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='60' height='20'><style>@font-face { font-family: inner; src: url(` +
		testutil.ResourceURL(t, "testfont.otf") + `) }</style><text y='15' font-family='inner'>img</text></svg>">`
	write := func(fc *pdfgen.FontConfiguration, cache *pdfgen.Cache, between func()) []byte {
		h, err := pdfgen.HTMLFromString(source, base)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := h.Render(pdfgen.Options{FontConfig: fc, Cache: cache})
		if err != nil {
			t.Fatal(err)
		}
		between()
		var out bytes.Buffer
		if err := doc.WritePDF(&out, pdfgen.Options{}); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	want := write(pdfgen.NewFontConfiguration(), nil, func() {})
	fc, cache := pdfgen.NewFontConfiguration(), pdfgen.NewCache()
	// others renders documents that pass the limits of the configuration;
	// with collect, each one is collected before the next rendering.
	others := func(collect bool) {
		for n := range 10 {
			h, err := pdfgen.HTMLFromString(variedSource(n), base)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := h.Render(pdfgen.Options{FontConfig: fc, Cache: cache}); err != nil {
				t.Fatal(err)
			}
			if collect {
				// The pages release the configuration once collected.
				runtime.GC()
				time.Sleep(10 * time.Millisecond)
			}
		}
	}
	if got := write(fc, cache, func() { others(false) }); !bytes.Equal(got, want) {
		t.Error("the document written after other renderings differs")
	}
	// Once no document holds them, the fonts are forgotten, and the SVG
	// image of the cache that registered its own is loaded again.
	others(true)
	if got := write(fc, cache, func() {}); !bytes.Equal(got, want) {
		t.Error("the document rendered after the configuration forgot its fonts differs")
	}
}
