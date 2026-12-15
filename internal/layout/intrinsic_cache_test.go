package layout

import (
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// n33Document is 709 bytes that make every element a nested inline grid of
// rows of 1fr: the layout measures millions of copies of its boxes.
const n33Document = `<!DOCTYPE html><html><head><style>*{display:inline-grid;grid-template-rows:repeat(11, 1fr);}</style></head><h1 class="b" id="x" style="float:left;"><table class="b" id="x" style="column-span:none;border-collapse:separate;"><colgroup><td class="a" style="page-break-after:always;hyphens:auto;" colspan="1" rowspan="5">אב abc <table><caption><tr style="flex-direction:row;column-width:10px;background:currentcolor linear-gradient(red, blue);"><th class="a b" colspan="1" rowspan="20">	  spaced

text </table><img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg'%3E%3C/svg%3E" class="a"><table class="a b" style="outline:1e9px solid hsl(120 100% 50%);flex-wrap:wrap-reverse;column-span:none;">`

// The content widths that a pass of the layout remembers are keyed by box,
// and the layout measures copies of the boxes it lays out several times:
// each entry kept its copy, and nested grids kept gigabytes of them. The
// cache is bounded.
func TestIntrinsicWidthsOfCopiesAreBounded(t *testing.T) {
	defer func(n int) { flexGridWorkBase = n }(flexGridWorkBase)
	flexGridWorkBase = 50_000
	var ctx *Context
	peak := 0
	// The layout allocates gigabytes in all, a few hundred megabytes at a
	// time.
	paginateWithinLimits(t, 2*time.Minute, 1<<40, n33Document, csstest.Environment(), func(c *Context) {
		ctx = c
		ctx.watchIntrinsicWidths = func(n int) { peak = max(peak, n) }
	})
	// Unbounded, the cache holds 640 000 widths and their copies.
	if peak > maxIntrinsicWidths || peak > 1<<17 {
		t.Errorf("%d content widths remembered, want at most %d", peak, maxIntrinsicWidths)
	}
}
