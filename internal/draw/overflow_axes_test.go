package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// The overflowing child is red and starts one pixel inside the green box,
// which is 3x3 pixels in a page of 6x6. It is moved without margins, which
// would collapse through the box when it does not clip.
const overflowChild = `<div style="background: red; position: relative; left: 1px; top: 1px; width: 5px; height: 5px"></div>`

func TestOverflowAxesClipPixels(t *testing.T) {
	tests := []struct {
		name, overflow, pixels string
	}{
		{
			"hidden on both axes",
			"overflow: hidden",
			`
			GGG___
			GRR___
			GRR___
			______
			______
			______
			`,
		},
		{
			// visible becomes auto, which clips in paged media.
			"hidden x, visible y",
			"overflow-x: hidden; overflow-y: visible",
			`
			GGG___
			GRR___
			GRR___
			______
			______
			______
			`,
		},
		{
			"visible x, hidden y",
			"overflow-x: visible; overflow-y: hidden",
			`
			GGG___
			GRR___
			GRR___
			______
			______
			______
			`,
		},
		{
			"auto and scroll clip like hidden",
			"overflow: auto scroll",
			`
			GGG___
			GRR___
			GRR___
			______
			______
			______
			`,
		},
		{
			// clip next to visible only clips its own axis.
			"clip x, visible y",
			"overflow-x: clip; overflow-y: visible",
			`
			GGG___
			GRR___
			GRR___
			_RR___
			_RR___
			_RR___
			`,
		},
		{
			"visible x, clip y",
			"overflow-x: visible; overflow-y: clip",
			`
			GGG___
			GRRRRR
			GRRRRR
			______
			______
			______
			`,
		},
		{
			"clip on both axes",
			"overflow: clip",
			`
			GGG___
			GRR___
			GRR___
			______
			______
			______
			`,
		},
		{
			"visible",
			"overflow: visible",
			`
			GGG___
			GRRRRR
			GRRRRR
			_RRRRR
			_RRRRR
			_RRRRR
			`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			testutil.AssertPixels(t, tt.pixels, `
				<style>@page { size: 6px }</style>
				<div style="`+tt.overflow+`; background: lime; width: 3px; height: 3px">`+overflowChild+`</div>`)
		})
	}
}
