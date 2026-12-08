package layout

import (
	"fmt"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// sectionOf returns the first section element on page, out-of-flow boxes
// included.
func sectionOf(t *testing.T, page boxes.Box) boxes.Box {
	t.Helper()
	for box := range boxes.Descendants(page, true) {
		if placeholder, ok := box.(*boxes.AbsolutePlaceholder); ok {
			box = placeholder.Box
		}
		if box.Base().ElementTag == "section" {
			return box
		}
	}
	t.Fatal("no section on the page")
	return nil
}

// The position and size of an absolutely positioned box for each choice of
// the auto values among its insets and size (CSS 2.1 §10.3.7 and §10.6.4).
// Auto margins take the space left, which leaves the margin box in place.
func TestAbsoluteInsetsAndSizes(t *testing.T) {
	type axis struct{ start, end, size string }
	const containing = `
      <style>
        @page { size: 200px 100px; margin: 0 }
        body { margin: 0; font-family: testfont }
      </style>
      <div style="position: relative; margin: 3px; padding: 2px; width: 150px; height: 80px">
        <div style="height: 7px"></div>
        <section style="position: absolute; padding: 1px; border: 1px solid; margin: %s; %s">
          <div style="width: 12px; height: 4px"></div>
        </section>
      </div>`
	for _, test := range []struct {
		horizontal       bool
		axis             axis
		position, length float64
	}{
		{true, axis{"auto", "auto", "auto"}, 5, 12},
		{true, axis{"auto", "auto", "30px"}, 5, 30},
		{true, axis{"auto", "20px", "auto"}, 121, 12},
		{true, axis{"auto", "20px", "30px"}, 103, 30},
		{true, axis{"10px", "auto", "auto"}, 13, 12},
		{true, axis{"10px", "auto", "30px"}, 13, 30},
		{true, axis{"10px", "20px", "auto"}, 13, 120},
		{true, axis{"10px", "20px", "30px"}, 13, 30},
		{false, axis{"auto", "auto", "auto"}, 12, 4},
		{false, axis{"auto", "auto", "25px"}, 12, 25},
		{false, axis{"auto", "15px", "auto"}, 64, 4},
		{false, axis{"auto", "15px", "25px"}, 43, 25},
		{false, axis{"5px", "auto", "auto"}, 8, 4},
		{false, axis{"5px", "auto", "25px"}, 8, 25},
		{false, axis{"5px", "15px", "auto"}, 8, 60},
		{false, axis{"5px", "15px", "25px"}, 8, 25},
	} {
		style := fmt.Sprintf("top: %s; bottom: %s; height: %s", test.axis.start, test.axis.end, test.axis.size)
		if test.horizontal {
			style = fmt.Sprintf("left: %s; right: %s; width: %s", test.axis.start, test.axis.end, test.axis.size)
		}
		for _, margin := range []string{"0", "auto"} {
			t.Run(style+"; margin: "+margin, func(t *testing.T) {
				section := sectionOf(t, paginate(t, fmt.Sprintf(containing, margin, style))[0])
				position, size := posY(section), section.Base().Height.V
				if test.horizontal {
					position, size = posX(section), boxWidth(section)
				}
				if position != test.position || size != test.length {
					t.Fatalf("position %v and size %v, want %v and %v", position, size, test.position, test.length)
				}
			})
		}
	}
}
