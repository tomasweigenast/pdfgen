//go:build cgo && pdfgen_hb_alloc

package harfbuzz

import (
	"strings"
	"testing"
)

func TestLiveAllocationBytesShaperLifecycle(t *testing.T) {
	face := openTestFace(t, readFixture(t, trueType), 0)
	font := openTestFont(t, face)
	text := strings.Repeat("A", 1024)
	runs := []Run{{Text: text, Length: len(text), Direction: LTR, Script: Tag("Latn")}}
	glyphs := make([]Glyph, len(text))
	counts := make([]int, len(runs))

	// Warm up any font caches before measuring the shaper's own buffers.
	shapeAndClose := func(check func()) {
		t.Helper()
		shaper, err := NewShaper()
		if err != nil {
			t.Fatal(err)
		}
		defer shaper.Close()
		if n, err := shaper.Shape(font, runs, glyphs, counts); err != nil || n != len(glyphs) {
			t.Fatalf("Shape = (%d, %v), want (%d, nil)", n, err, len(glyphs))
		}
		check()
	}
	shapeAndClose(func() {})
	baseline, tracked := LiveAllocationBytes()
	if !tracked {
		t.Fatal("native allocation tracking is disabled with pdfgen_hb_alloc")
	}
	for range 3 {
		shapeAndClose(func() {
			if live, _ := LiveAllocationBytes(); live <= baseline {
				t.Errorf("live bytes with shaper = %d, want more than %d", live, baseline)
			}
		})
		if live, _ := LiveAllocationBytes(); live != baseline {
			t.Fatalf("live bytes after closing shaper = %d, want %d", live, baseline)
		}
	}
}
