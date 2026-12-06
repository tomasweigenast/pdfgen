package cascade_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/html"
)

// styleMemory returns the bytes allocated while computing the styles of a
// document, and the bytes the styles keep, per element.
func styleMemory(t *testing.T, doc *html.Document) (allocated, retained float64) {
	t.Helper()
	opts := cascade.Options{Targets: targets.NewCollector()}
	// The first computation loads the user agent stylesheets and fonts.
	if _, err := cascade.ComputeAll(doc, opts); err != nil {
		t.Fatal(err)
	}
	var before, after, kept runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	sf, err := cascade.ComputeAll(doc, cascade.Options{Targets: targets.NewCollector()})
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	runtime.GC()
	runtime.ReadMemStats(&kept)
	runtime.KeepAlive(sf)
	n := float64(len(doc.Elements()))
	return float64(after.TotalAlloc-before.TotalAlloc) / n, (float64(kept.HeapAlloc) - float64(before.HeapAlloc)) / n
}

// The user agent stylesheet gives every element several pseudo-elements,
// such as ::marker, whose styles are almost never read, and the elements of
// an inline svg are only drawn from their attributes. Computing the styles
// of a large document must not cost much more than the document itself.
//
// On 64-bit platforms, about 4.7 KB are allocated and 1.3 KB retained per
// element. Storing every property of every style took 35 KB and 31 KB, and
// cascading one copy of the declarations per pseudo-element 9 KB and 5.4 KB.
func TestStyleMemoryPerElement(t *testing.T) {
	const maxAllocated, maxRetained = 7000, 2500
	if testing.Short() {
		t.Skip("measures memory")
	}
	const n = 5000
	var svg, spans strings.Builder
	svg.WriteString(`<svg width="600" height="800">`)
	for i := range n {
		fmt.Fprintf(&svg, `<rect x="%d" y="%d" width="5" height="5" fill="#%03x"/>`, i%600, i%800, i%4096)
		fmt.Fprintf(&spans, `<span class="c%d">x</span>`, i%10)
	}
	svg.WriteString(`</svg>`)
	for _, tc := range []struct{ name, body string }{
		{"inline SVG", svg.String()},
		{"HTML", spans.String()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := html.ParseString(`<style>.c1 { color: red }</style>`+tc.body, "")
			if err != nil {
				t.Fatal(err)
			}
			allocated, retained := styleMemory(t, doc)
			t.Logf("%.0f bytes allocated, %.0f bytes retained per element", allocated, retained)
			if allocated > maxAllocated {
				t.Errorf("computing the styles allocates %.0f bytes per element, want at most %d", allocated, maxAllocated)
			}
			if retained > maxRetained {
				t.Errorf("the styles retain %.0f bytes per element, want at most %d", retained, maxRetained)
			}
		})
	}
}
