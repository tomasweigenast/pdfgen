package layout_test

import (
	"bytes"
	"fmt"
	"math"
	"runtime"
	"runtime/metrics"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/testutil/fuzzdoc"
)

// flowFuzzRules are rules that the document generator does not write and
// that drive the line layout into its rarer paths. The first byte of the
// input selects them, one bit each.
var flowFuzzRules = [...]string{
	`p::first-line{font-size:2em;letter-spacing:3px}`,
	`div{max-lines:1;continue:discard}section{max-lines:2;block-ellipsis:"…"}`,
	`span,b{display:inline-block}`,
	`p,div{white-space:pre-wrap;tab-size:4}`,
	`li::before,h1::after{content:leader(dotted)}`,
	`p::first-letter{font-size:3em;float:left}`,
	`span{vertical-align:calc(1e30px * 1e9)}em{vertical-align:-1e308px}`,
	`div,p{text-align:justify;text-align-last:right;text-indent:-50%}`,
}

// flowFuzzTimeout bounds the layout of one generated document, which takes
// milliseconds: a layout that stops making progress is a failure.
const flowFuzzTimeout = 60 * time.Second

// flowFuzzMaxHeap bounds how much the heap of a fuzz worker grows while it
// lays out a document of at most 16 KiB: going over it is an amplification,
// reported with the document instead of the process being killed from
// outside.
const flowFuzzMaxHeap = 768 << 20

// FuzzFlowLayout lays out generated documents of blocks, inline content,
// leaders and replaced elements, and checks that the layout ends, that the
// box tree follows the rules of what boxes contain and that every box has a
// finite geometry.
func FuzzFlowLayout(f *testing.F) {
	seeds := [][]byte{
		nil,
		[]byte("\x00flow seed with plain blocks"),
		append([]byte{0xff}, bytes.Repeat([]byte{3, 7, 255, 0, 12}, 30)...),
		append([]byte{0x14}, bytes.Repeat([]byte{1}, 64)...),
		append([]byte{0x41}, "\x05\x02\x09\x03inline\x01leader\x04img\x08"...),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var extra strings.Builder
		if len(data) > 0 {
			for i, rule := range flowFuzzRules {
				if data[0]&(1<<i) != 0 {
					extra.WriteString(rule)
				}
			}
			data = data[1:]
		}
		doc := fuzzdoc.Generate(data, fuzzdoc.Config{
			Features: fuzzdoc.FlowBlocks | fuzzdoc.Counters | fuzzdoc.Images,
		})
		doc = strings.Replace(doc, "</style>", extra.String()+"</style>", 1)

		// The first line of a block with a ::first-line style is wrapped in
		// a line box of its own, which the check of what boxes contain
		// does not expect.
		sanity := !strings.Contains(extra.String(), "::first-line")
		// What earlier documents left is collected first, so that the
		// growth of the heap is that of this document.
		runtime.GC()
		base := liveHeap()
		done := make(chan []*boxes.PageBox, 1)
		go func() { done <- renderFlow(t, doc, sanity) }()
		var pages []*boxes.PageBox
		timeout := time.After(flowFuzzTimeout)
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
	wait:
		for {
			select {
			case pages = <-done:
				break wait
			case <-timeout:
				t.Fatalf("layout takes more than %v:\n%s", flowFuzzTimeout, doc)
			case <-tick.C:
				if heap := liveHeap(); heap > base+flowFuzzMaxHeap {
					t.Fatalf("layout grows the heap by %d MiB:\n%s", (heap-base)>>20, doc)
				}
			}
		}
		for _, page := range pages {
			if err := checkFiniteGeometry(page); err != nil {
				t.Fatalf("%v\n%s", err, doc)
			}
		}
	})
}

// liveHeap returns the bytes of heap held by live and not yet swept objects.
func liveHeap() uint64 {
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}

// renderFlow lays out a document with the test user agent stylesheet and,
// with sanity, checks what the boxes of its pages contain.
func renderFlow(t *testing.T, source string, sanity bool) []*boxes.PageBox {
	if sanity {
		return boxtest.RenderPages(t, source)
	}
	d := boxtest.FakeHTML(t, source)
	pages, err := layout.LayoutDocument(d.HTML, d.Build(t), layout.NewContext(d.Builder), 0)
	if err != nil {
		t.Fatalf("lay out pages: %v", err)
	}
	return pages
}

// checkFiniteGeometry returns an error for the first box under root whose
// position, size, margins, paddings or borders are not finite numbers.
func checkFiniteGeometry(root boxes.Box) error {
	for box := range boxes.Descendants(root, true) {
		b := box.Base()
		values := []float64{
			b.PositionX, b.PositionY,
			b.PaddingTop, b.PaddingRight, b.PaddingBottom, b.PaddingLeft,
			b.BorderTopWidth, b.BorderRightWidth, b.BorderBottomWidth, b.BorderLeftWidth,
		}
		for _, v := range []struct {
			auto bool
			v    float64
		}{
			{b.Width.Auto, b.Width.V}, {b.Height.Auto, b.Height.V},
			{b.MarginTop.Auto, b.MarginTop.V}, {b.MarginRight.Auto, b.MarginRight.V},
			{b.MarginBottom.Auto, b.MarginBottom.V}, {b.MarginLeft.Auto, b.MarginLeft.V},
		} {
			if !v.auto {
				values = append(values, v.v)
			}
		}
		for i, v := range values {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("%s box %q has a non-finite value %g (field %d)", box.Kind(), b.ElementTag, v, i)
			}
		}
	}
	return nil
}
