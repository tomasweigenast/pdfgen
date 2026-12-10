package pdfgen_test

import (
	"bytes"
	"runtime/metrics"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
)

// renderBounded renders source and fails the test when the rendering holds
// more than maxHeap bytes of heap objects or runs longer than limit. On
// failure the rendering goroutine keeps running until the test binary exits.
func renderBounded(t *testing.T, source string, maxHeap uint64, limit time.Duration) []byte {
	t.Helper()
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	heap := func() uint64 {
		metrics.Read(sample)
		return sample[0].Value.Uint64()
	}
	base := heap()
	type result struct {
		pdf []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		var out bytes.Buffer
		h, err := pdfgen.HTMLFromString(source)
		if err == nil {
			err = h.WritePDF(&out, pdfgen.Options{
				FontConfig: pdfgen.NewFontConfiguration(pdfgen.WithoutSystemFonts()),
			})
		}
		done <- result{out.Bytes(), err}
	}()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case r := <-done:
			if r.err != nil {
				t.Fatal(r.err)
			}
			return r.pdf
		case <-ticker.C:
			if h := heap(); h > base && h-base > maxHeap {
				t.Fatalf("the rendering holds %d MiB", (h-base)>>20)
			}
		case <-timer.C:
			t.Fatalf("the rendering is still running after %v", limit)
		}
	}
}

// A forced break inside an inline-level grid in a table cell, where nothing
// breaks the page, made the cell lay out the same line forever and take all
// the memory: 200 bytes of HTML went past 4 GB.
func TestInlineGridSplitByForcedBreakInTableCellRenders(t *testing.T) {
	for name, source := range map[string]string{
		"grid": `<table><tr style="display: inline-grid">
		  <td><div>a<div style="break-before: page">b</div></div></td></tr></table>`,
		"flex": `<table><tr style="display: inline-flex; flex-direction: column">
		  <td><div>a<div style="break-before: page">b</div></div></td></tr></table>`,
	} {
		t.Run(name, func(t *testing.T) {
			renderBounded(t, source, 256<<20, time.Minute)
		})
	}
}
