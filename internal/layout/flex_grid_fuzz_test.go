package layout_test

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/testutil/fuzzdoc"
	"github.com/tomasweigenast/pdfgen/internal/testutil/heapbudget"
)

// maxFuzzPages is far above what the generated documents need. A layout that
// reaches it is adding pages without progress.
const maxFuzzPages = 5000

// layoutError is a testing.TB that records the fatal error of a layout instead
// of failing the test, so that the fuzzer can tell the stop of a layout that
// makes no progress from a real failure.
type layoutError struct {
	testing.TB
	message string
}

func (l *layoutError) Fatalf(format string, args ...any) {
	l.message = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// stalled reports whether the layout stopped because pages did not progress.
// That is how a document with negative paddings, whose containers grow at each
// level, ends; it is an error for the document, not a failure to terminate.
func (l *layoutError) stalled() bool {
	return strings.Contains(l.message, "the layout does not progress")
}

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
		skipSavedInputUnderRace(t)
		defer heapbudget.Watch(t, heapbudget.FuzzLimit)()
		doc := fuzzdoc.Generate(data, cfg)
		var pages []*boxes.PageBox
		failure := &layoutError{TB: t}
		done := make(chan struct{})
		go func() {
			defer close(done)
			// Without system fonts: the fallback for generated text,
			// emoji above all, would load fonts of hundreds of megabytes
			// on every execution, which is not what this target measures.
			pages = boxtest.FakeHTML(failure, doc, boxtest.WithoutSystemFonts()).RenderPages(failure)
		}()
		select {
		case <-done:
		case <-time.After(60 * time.Second * layout.RaceSlowdown):
			t.Fatalf("layout did not finish in 60s\n%s", doc)
		}
		if failure.message != "" {
			if failure.stalled() {
				return
			}
			t.Fatalf("%s\n%s", failure.message, doc)
		}
		if len(pages) > maxFuzzPages {
			t.Fatalf("%d pages\n%s", len(pages), doc)
		}
		for _, p := range pages {
			assertFiniteGeometry(t, p)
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
