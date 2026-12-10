package layout

import (
	"math"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// With a constrained height, the columns of a multi-column container are
// created until the content ends (CSS Multi-column 1 §8.1). A float taller
// than the columns ends each column where it starts, so they were created
// without end, each one keeping a copy of the content.
func TestColumnsThatDoNotProgressContinueOnTheNextPage(t *testing.T) {
	noLogs(t)
	before := allocatedBytes()
	pages, err := paginateWithin(t, time.Minute, `<style>
	  body { font: 8px testfont; columns: 1; height: 50em }
	  div { column-span: all }
	</style><div></div><span style="font-size: 1000px; float: right">ab</span>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 2 {
		t.Fatalf("got %d pages, want the float on a next page", len(pages))
	}
	found := false
	for _, page := range pages {
		for box := range boxes.Descendants(page, false) {
			if text, ok := box.(*boxes.TextBox); ok && text.Text == "ab" {
				found = true
			}
		}
	}
	if !found {
		t.Error("the text of the float is not laid out")
	}
	if allocated := allocatedBytes() - before; allocated > 64<<20 {
		t.Errorf("the layout allocated %d MiB", allocated>>20)
	}
}

// Negative page margins put the bottom of a column above the top of the
// page. The rounding allowance of the overflow test moved such a bottom
// further up, so no content ended exactly at it, and balancing grew the
// columns 1px per pass until their bottom passed y=0: on a page made
// 130000px tall, nested containers, each laying out the inner one again
// at each pass, took more than 1 GB.
func TestColumnsAboveThePageTopFitAtTheirHeight(t *testing.T) {
	before := allocatedBytes()
	pages, err := paginateWithin(t, time.Minute, `<style>
	  @page { margin: -65536px }
	  * { columns: 4 }
	</style><div>a <div style="break-before: column"></div></div>`)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, page := range pages {
		for box := range boxes.Descendants(page, false) {
			if text, ok := box.(*boxes.TextBox); ok && text.Text == "a" {
				found = true
			}
		}
	}
	if !found {
		t.Error("the text is not laid out")
	}
	if allocated := allocatedBytes() - before; allocated > 128<<20 {
		t.Errorf("the layout allocated %d MiB", allocated>>20)
	}
}

func TestOverflowsAllowsRoundingOnBothSidesOfThePageTop(t *testing.T) {
	if overflows(math.Inf(1), math.MaxFloat64) || !overflows(math.Inf(-1), -math.MaxFloat64) {
		t.Error("an infinite bottom does not compare as infinite")
	}
	for _, bottom := range []float64{-32487.37, -1, 0, 1, 32487.37} {
		if overflows(bottom, bottom) {
			t.Errorf("a position at the bottom %v overflows", bottom)
		}
		if overflows(bottom, bottom+bottom*1e-10) {
			t.Errorf("a rounding error at the bottom %v overflows", bottom)
		}
		if !overflows(bottom, bottom+1e-3) {
			t.Errorf("a position 0.001px below the bottom %v does not overflow", bottom)
		}
	}
}
