package layout

import (
	"testing"
	"time"
)

func TestWideInlineFlexIsCutInFewLayouts(t *testing.T) {
	// The line is cut inside the inline flex container, which can break
	// after the zero-width space. The search for its last break
	// opportunity tried each pixel of its width, laying it out again each
	// time: two billion layouts for this padding.
	before := allocatedBytes()
	pages, err := paginateWithin(t, time.Minute, `<style>body { font: 8px testfont }</style>`+
		`<span style="display: inline-flex; padding: 1e9px">`+"\u200b"+`y</span> `)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("no pages")
	}
	if allocated := allocatedBytes() - before; allocated > 64<<20 {
		t.Errorf("the layout allocated %d MiB", allocated>>20)
	}
}
