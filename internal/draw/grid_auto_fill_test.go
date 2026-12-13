package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// A grid of cards: as many 2px columns as fit in 8px with a 1px gap, and the
// rest of the cards wrap to the next row.
func TestGridAutoFillCardsPixels(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_BB_RR_GG_
		_BB_RR_GG_
		__________
		_YY_______
		_YY_______
		__________
		__________
		__________
		__________
		`, `
		<style>
		  @page { size: 10px; margin: 1px }
		  .grid { display: grid; gap: 1px; width: 8px;
		          grid-template-columns: repeat(auto-fill, 2px);
		          grid-auto-rows: 2px }
		</style>
		<body><div class="grid">
		  <i style="background: blue"></i><i style="background: red"></i>
		  <i style="background: lime"></i><i style="background: yellow"></i>
		</div>
		`)
}

// A flexible maximum shares the space that is left between the repetitions.
func TestGridAutoFillMinmaxStretchesPixels(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		_BBBBRRRR_
		_BBBBRRRR_
		__________
		__________
		__________
		__________
		__________
		__________
		__________
		`, `
		<style>
		  @page { size: 10px; margin: 1px }
		  .grid { display: grid; width: 8px;
		          grid-template-columns: repeat(auto-fill, minmax(3px, 1fr));
		          grid-auto-rows: 2px }
		</style>
		<body><div class="grid">
		  <i style="background: blue"></i><i style="background: red"></i>
		</div>
		`)
}
