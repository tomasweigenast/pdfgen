package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// Rows repeat to fill the height as well: three 2px rows and their 1px gaps
// fit in 8px, so the fourth card wraps to a second column. Items flow by
// column because grid-auto-flow is column.
func TestGridAutoFillRowsPixels(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_BB_YY____
		_BB_YY____
		__________
		_RR_______
		_RR_______
		__________
		_GG_______
		_GG_______
		__________
		`, `
		<style>
		  @page { size: 10px; margin: 1px }
		  .grid { display: grid; height: 8px; gap: 1px;
		          grid-auto-flow: column; grid-auto-columns: 2px;
		          grid-template-rows: repeat(auto-fill, 2px) }
		</style>
		<body><div class="grid">
		  <i style="background: blue"></i><i style="background: red"></i>
		  <i style="background: lime"></i><i style="background: yellow"></i>
		</div>
		`)
}
