package layout_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/testutil/fuzzdoc"
)

// maxFuzzPages is far above what the generated documents need. A layout that
// reaches it is adding pages without progress.
const maxFuzzPages = 5000

// FuzzFlexGridLayout lays out generated documents made of flex and grid
// containers, whose lengths, spans, line numbers and flex factors are hostile
// on purpose. It checks that the layout finishes, that every position and size
// is finite, and that the number of pages is bounded, which also bounds the
// tracks of a grid: a track count that follows an item span instead of the
// cap would not finish in time.
func FuzzFlexGridLayout(f *testing.F) {
	seeds := [][]byte{
		nil,
		[]byte("grid grid grid"),
		bytes.Repeat([]byte{4, 4, 4, 9}, 30),
		bytes.Repeat([]byte{5, 200, 255, 3, 0, 17}, 40),
		bytes.Repeat([]byte{4, 5, 4, 5, 255, 255, 1}, 30),
		[]byte("\x04\x05\x04\x05flex\x05grid\x04\xff\xff\xff\xff\x00\x00\x80"),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	cfg := fuzzdoc.Config{Features: fuzzdoc.Flex | fuzzdoc.Grid | fuzzdoc.FlowBlocks, MaxNodes: 48, MaxSpan: 40}
	f.Fuzz(func(t *testing.T, data []byte) {
		doc := fuzzdoc.Generate(data, cfg)
		var pages []*boxes.PageBox
		done := make(chan struct{})
		go func() {
			defer close(done) // also when RenderPages fails the test
			pages = boxtest.RenderPages(t, doc)
		}()
		select {
		case <-done:
		case <-time.After(60 * time.Second):
			t.Fatalf("layout did not finish in 60s\n%s", doc)
		}
		if len(pages) > maxFuzzPages {
			t.Fatalf("%d pages\n%s", len(pages), doc)
		}
		for _, p := range pages {
			assertFiniteGeometry(t, p)
		}
	})
}
