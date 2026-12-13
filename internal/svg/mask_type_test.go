package svg_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// The mask-type of a mask element chooses the alpha or the luminance of its
// content (CSS Masking 1 §8.1).
func TestMaskType(t *testing.T) {
	for _, tt := range []struct{ name, mask, pixels string }{
		{"luminance", `<mask id="m"><rect width="2" height="4" fill="black"/><rect x="2" width="2" height="4" fill="white"/></mask>`, "__BB"},
		{"alpha attribute", `<mask id="m" mask-type="alpha"><rect width="2" height="4" fill="black"/></mask>`, "BB__"},
		{"alpha property", `<mask id="m" style="mask-type: alpha"><rect width="2" height="4" fill="black"/></mask>`, "BB__"},
		{"in a group that is not displayed", `<g display="none"><mask id="m"><rect width="2" height="4" fill="white"/></mask><rect width="4" height="4" fill="red"/></g>`, "BB__"},
		{"not inherited", `<g mask-type="alpha"><mask id="m"><rect width="2" height="4" fill="black"/></mask></g>`, "____"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			row := tt.pixels + "\n"
			testutil.AssertPixels(t, row+row+row+row, `
			  <style>
			    @page { size: 4px }
			    svg { display: block }
			  </style>
			  <svg width="4px" height="4px" xmlns="http://www.w3.org/2000/svg">`+tt.mask+`
			    <rect width="4" height="4" fill="blue" mask="url(#m)"/>
			  </svg>`)
		})
	}
}
