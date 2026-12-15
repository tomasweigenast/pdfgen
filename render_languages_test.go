package pdfgen_test

import (
	"bytes"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/harfbuzz"
)

// HarfBuzz keeps every language it is given for the life of the process.
// Documents with ever new lang attributes must not make that grow once the
// language budget is spent. Build with -tags=pdfgen_hb_alloc to run it.
func TestRenderDistinctLanguagesKeepNativeMemoryBounded(t *testing.T) {
	if _, tracked := harfbuzz.LiveAllocationBytes(); !tracked {
		t.Skip("HarfBuzz allocations are tracked with cgo and -tags=pdfgen_hb_alloc")
	}
	if testing.Short() {
		t.Skip("renders 24000 language runs")
	}
	options := pdfgen.Options{FontConfig: pdfgen.NewFontConfiguration(), Cache: pdfgen.NewCache()}
	const perDocument, documents = 4000, 3
	next := 0
	render := func() {
		var src strings.Builder
		src.WriteString("<p style='font-family: sans-serif'>")
		for range perDocument {
			// Distinct three-letter languages, each with a distinct
			// OpenType language system override.
			fmt.Fprintf(&src, "<span lang='%c%c%c-x-hbot%05x'>fi</span> ", 'a'+next%26, 'a'+next/26%26, 'a'+next/676%26, next)
			next++
		}
		h, err := pdfgen.HTMLFromString(src.String())
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := h.WritePDF(&out, options); err != nil {
			t.Fatal(err)
		}
	}
	live := func() uint64 {
		runtime.GC()
		waitForLoadCleanups(t)
		debug.FreeOSMemory()
		waitForLoadCleanups(t)
		n, _ := harfbuzz.LiveAllocationBytes()
		return n
	}
	// More distinct languages than every tier of the budget admits.
	for range documents {
		render()
	}
	before := live()
	for range documents {
		render()
	}
	after := live()
	runtime.KeepAlive(options)
	t.Logf("HarfBuzz live bytes after %d languages: %d, after %d more: %d", documents*perDocument, before, documents*perDocument, after)
	// Unbounded, each language adds at least 32 bytes and a shaping plan.
	if after > before+16<<10 {
		t.Errorf("HarfBuzz live bytes grew from %d to %d over %d new languages", before, after, documents*perDocument)
	}
}
