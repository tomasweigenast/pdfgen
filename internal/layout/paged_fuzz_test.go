package layout

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
	"github.com/tomasweigenast/pdfgen/internal/testutil/fuzzdoc"
	"github.com/tomasweigenast/pdfgen/internal/testutil/heapbudget"
)

// pagedFuzzFeatures are the grammar groups that exercise pagination and
// out-of-flow boxes: page rules and margin boxes, floats, positioned boxes,
// columns, forced breaks, and the counters, footnotes and named strings
// that make the layout run again.
const pagedFuzzFeatures = fuzzdoc.FlowBlocks | fuzzdoc.Floats | fuzzdoc.Positioned |
	fuzzdoc.Columns | fuzzdoc.PageRules | fuzzdoc.Counters

// pagedFuzzStyle uses the test font, so that iterations are cheap and do not
// depend on the fonts of the machine.
const pagedFuzzStyle = `<style>html{font-family:testfont;font-size:8px}</style>`

// pagedFuzzAllocation is the memory that the layout of a generated document
// may allocate, counting what was freed since. Generated documents reach 8 kB
// of nested columns, floats and footnotes, whose layout allocates more than a
// gigabyte in a couple of seconds while keeping a few megabytes alive. What
// a layout holds is bounded by the heap budget of the execution, and how
// long it runs by its time limit; this bound only stops a layout that
// allocates without end before it takes the machine.
const pagedFuzzAllocation = 8 << 30

// FuzzPagedLayout lays out generated documents and checks the invariants
// that hold for any input: the layout ends, without a panic, in a bounded
// number of pages, and every box has finite geometry.
func FuzzPagedLayout(f *testing.F) {
	seeds := [][]byte{
		nil,
		[]byte("a plain seed for pages"),
		bytes.Repeat([]byte{1}, 64),
		bytes.Repeat([]byte{7, 128, 3, 255, 9}, 40),
		[]byte("\x80\x07\x81page\x82float\x83abs\x84columns\x85break\x86note"),
		bytes.Repeat([]byte{0x80, 0x10, 0xff, 0x22}, 64),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		skipSavedInputUnderRace(t)
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		doc := fuzzdoc.Generate(data, fuzzdoc.Config{Features: pagedFuzzFeatures, MaxBytes: 8 << 10})
		doc = strings.Replace(doc, "<head>", "<head>"+pagedFuzzStyle, 1)
		if strings.Contains(doc, "leader(") {
			// Leaders as wide as the generated lengths allow make strings
			// of matching size, whatever the pagination; they are left to
			// the tests of leaders.
			t.Skip("leader() in generated content")
		}
		// Without system fonts: the fallback for generated text, emoji
		// above all, would load fonts of hundreds of megabytes on every
		// execution, which is not what this target measures.
		pages, err := paginateWithinLimits(t, time.Minute, pagedFuzzAllocation, doc, csstest.EnvironmentWithoutSystemFonts())
		if err != nil {
			// Layout errors are the documented limits, such as the
			// maximum number of pages; they are not failures.
			t.Logf("layout: %v", err)
			return
		}
		// A page holds at least a byte of the document, a blank page for a
		// forced break or a remainder of out-of-flow content, which stops
		// after a few stalled pages.
		if limit := 2*len(doc) + maxStalledPages + 2; len(pages) > limit {
			t.Fatalf("%d pages for a document of %d bytes", len(pages), len(doc))
		}
		for i, page := range pages {
			for box := range boxes.Descendants(page, true) {
				if field, value := nonFiniteGeometry(box); field != "" {
					t.Fatalf("page %d: %v has %s = %v", i+1, box, field, value)
				}
			}
		}
	})
}

// skipSavedInputUnderRace skips the inputs saved by the fuzzer when the race
// detector is on. They are the costliest documents found, and the detector
// multiplies the memory of each by several times without giving it back
// between them; they run without it, and the seeds in the code with it.
func skipSavedInputUnderRace(t *testing.T) {
	t.Helper()
	if raceEnabled && !strings.Contains(t.Name(), "/seed#") {
		t.Skip("saved inputs are not run under the race detector")
	}
}

// nonFiniteGeometry returns the name and value of a position, size or
// spacing of a box that is NaN or infinite, or "".
func nonFiniteGeometry(box boxes.Box) (string, float64) {
	b := box.Base()
	for _, field := range []struct {
		name  string
		value float64
	}{
		{"x", b.PositionX}, {"y", b.PositionY},
		{"width", b.Width.V}, {"height", b.Height.V},
		{"margin-top", b.MarginTop.V}, {"margin-right", b.MarginRight.V},
		{"margin-bottom", b.MarginBottom.V}, {"margin-left", b.MarginLeft.V},
		{"padding-top", b.PaddingTop}, {"padding-right", b.PaddingRight},
		{"padding-bottom", b.PaddingBottom}, {"padding-left", b.PaddingLeft},
		{"border-top-width", b.BorderTopWidth}, {"border-right-width", b.BorderRightWidth},
		{"border-bottom-width", b.BorderBottomWidth}, {"border-left-width", b.BorderLeftWidth},
	} {
		if math.IsNaN(field.value) || math.IsInf(field.value, 0) {
			return field.name, field.value
		}
	}
	return "", 0
}
