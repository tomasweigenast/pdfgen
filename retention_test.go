package pdfgen_test

import (
	"bytes"
	"runtime"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// retentionSource uses images, fonts and SVG, which renderings cache.
const retentionSource = `<style>@font-face { font-family: test; src: url(testfont.otf) }
	@page { size: 200px } p { font-family: test } .s { font-family: sans-serif }</style>
<p>Text <span class=s>sans</span> <img src="pattern.png"><img src="blue.jpg"><img src="pattern.svg"></p>
<img src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' xmlns:xlink='http://www.w3.org/1999/xlink' width='40' height='20'><image width='4' height='4' xlink:href='pattern.png'/><text y='15'>SVG</text></svg>">
<svg width="60" height="30"><rect width="30" height="30" fill="red"/><text y="20" font-family="test">svg</text></svg>`

// liveHeap returns the bytes of the heap still reachable after a collection.
// Cleanups of the pages of a document release the fonts it holds on their own
// goroutine after the collection that finds the pages unreachable, and what
// they release has cleanups of its own, so each link of that chain needs
// another collection. Collections repeat until the heap stops shrinking: a
// slow machine runs the cleanups later than a fixed wait would allow.
func liveHeap() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	live, stable := m.HeapAlloc, 0
	for range 50 {
		time.Sleep(20 * time.Millisecond)
		runtime.GC()
		runtime.ReadMemStats(&m)
		if m.HeapAlloc < live {
			live, stable = m.HeapAlloc, 0
		} else if stable++; stable == 3 {
			break
		}
	}
	return live
}

// Repeated renderings of a document keep no more memory once caches are
// filled, whether the font configuration and the cache are shared or not.
func TestRepeatedRenderingsKeepNoMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("renders the document many times")
	}
	base := testutil.ResourceURL(t, "pattern.png")
	cases := map[string]func() pdfgen.Options{}
	shared := pdfgen.Options{Cache: pdfgen.NewCache(), FontConfig: pdfgen.NewFontConfiguration()}
	sharedCache, sharedFonts := pdfgen.NewCache(), pdfgen.NewFontConfiguration()
	cases["nothing shared"] = func() pdfgen.Options { return pdfgen.Options{} }
	cases["shared cache"] = func() pdfgen.Options { return pdfgen.Options{Cache: sharedCache} }
	cases["shared fonts"] = func() pdfgen.Options { return pdfgen.Options{FontConfig: sharedFonts} }
	cases["both shared"] = func() pdfgen.Options { return shared }
	for name, options := range cases {
		t.Run(name, func(t *testing.T) {
			render := func() {
				h, err := pdfgen.HTMLFromString(retentionSource, pdfgen.WithBaseURL(base))
				if err != nil {
					t.Fatal(err)
				}
				if err := h.WritePDF(&bytes.Buffer{}, options()); err != nil {
					t.Fatal(err)
				}
			}
			for range 3 {
				render()
			}
			before := liveHeap()
			const n = 30
			for range n {
				render()
			}
			after := liveHeap()
			t.Logf("live heap %d kB before, %d kB after %d renderings", before>>10, after>>10, n)
			// A few kilobytes per rendering would be a leak; noise from
			// the runtime stays well below.
			if after > before+n*8<<10 {
				t.Errorf("the live heap grew by %d kB over %d renderings", (after-before)>>10, n)
			}
		})
	}
}

// Writing a document again and again keeps no more memory than writing it
// once: what writing prepares belongs to the file being written.
func TestRepeatedWritesKeepNoMemory(t *testing.T) {
	h, err := pdfgen.HTMLFromString(retentionSource, pdfgen.WithBaseURL(testutil.ResourceURL(t, "pattern.png")))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	rendered := liveHeap()
	write := func(opts pdfgen.Options) {
		if err := doc.WritePDF(&bytes.Buffer{}, opts); err != nil {
			t.Fatal(err)
		}
	}
	all := []pdfgen.Options{{}, {Zoom: 2}, {FullFonts: true}, {PDFVariant: "pdf/a-3b"}, {DPI: 72, OptimizeImages: true}}
	for _, o := range all {
		write(o)
	}
	before := liveHeap()
	const n = 20
	for i := range n {
		write(all[i%len(all)])
	}
	after := liveHeap()
	t.Logf("live heap %d kB rendered, %d kB written once, %d kB after %d more writes", rendered>>10, before>>10, after>>10, n)
	if after > before+n*8<<10 {
		t.Errorf("the live heap grew by %d kB over %d writes", (after-before)>>10, n)
	}
	runtime.KeepAlive(doc)
}
