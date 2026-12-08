package layout

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// floatFragment describes the fragment of a float on a page.
type floatFragment struct {
	x, y, width, height float64
	children            int
}

// floatFragmentsOf returns the fragments of floated boxes on a page, in
// tree order.
func floatFragmentsOf(page *boxes.PageBox) []floatFragment {
	var found []floatFragment
	for box := range boxes.Descendants(page, true) {
		b := box.Base()
		if b.Style == nil || b.Style.Float() == "none" || box.Kind() == boxes.KindPage {
			continue
		}
		found = append(found, floatFragment{b.PositionX, b.PositionY, b.Width.V, b.Height.V, len(boxes.ChildrenOf(box))})
	}
	return found
}

// Floats that do not fit on a page are laid out again from their original
// box on the next one, where the rest of their content goes. The copies of
// each page must not move the fragments of the others.
func TestFloatsBrokenOverPages(t *testing.T) {
	for _, tt := range []struct {
		name, float string
		sections    int
		want        [][]floatFragment // fragments by page
	}{
		{
			"block", "width: 40%; margin-left: 7px; padding: 3px; border: 2px solid", 2,
			[][]floatFragment{{{0, 30, 40, 65, 1}}, {{0, 0, 40, 60, 1}}, nil},
		},
		{
			"grid", "display: grid; width: 40%; margin-left: 7px; padding: 3px; border: 2px solid", 2,
			[][]floatFragment{{{0, 30, 40, 65, 2}}, {{0, 0, 40, 60, 1}}, nil},
		},
		{
			// Flex containers are not fragmented: the float goes to the
			// next page, where it overflows.
			"flex", "display: flex; flex-direction: column; width: 40%; margin-left: 7px; padding: 3px; border: 2px solid", 2,
			[][]floatFragment{nil, {{0, 0, 40, 120, 2}}, nil},
		},
		{
			"block over four pages", "width: 50px", 4,
			[][]floatFragment{{{0, 30, 50, 70, 1}}, {{0, 0, 50, 100, 1}}, {{0, 0, 50, 100, 1}}, {{0, 0, 50, 60, 1}}},
		},
		{
			"grid to the right", "display: grid; float: right", 2,
			[][]floatFragment{{{65, 30, 35, 70, 2}}, {{65, 0, 35, 60, 1}}, nil},
		},
	} {
		for _, paragraph := range []string{"<p></p>", `<p class="counted"></p>`} {
			t.Run(tt.name+" "+paragraph, func(t *testing.T) {
				// With the number of pages in the paragraphs, the pages after
				// the first one are made again.
				pages := paginate(t, fmt.Sprintf(`
      <style>
        @page { size: 100px 100px; margin: 0 }
        body { margin: 0; font-family: testfont }
        section { height: 60px }
        p { margin: 0; height: 80px }
        p.counted::before { content: counter(pages) }
      </style>
      <div style="height: 30px"></div>
      <div style="float: left; %s">%s</div>
      %s`, tt.float, strings.Repeat(`<section style="width: 35px"></section>`, tt.sections),
					strings.Repeat(paragraph, len(tt.want)-1)))
				check := func(pages []*boxes.PageBox) {
					t.Helper()
					wantPages(t, pages, len(tt.want))
					for i, want := range tt.want {
						if got := floatFragmentsOf(pages[i]); fmt.Sprint(got) != fmt.Sprint(want) {
							t.Errorf("page %d floats = %v, want %v", i+1, got, want)
						}
					}
				}
				check(pages)
			})
		}
	}
}

// A float as wide as the page leaves no room to a block that establishes a
// formatting context: the pages where only the float progresses are made
// of the rest of the float and an empty continuation of the flow.
func TestFullWidthFloatPushesTheFlowToLaterPages(t *testing.T) {
	pages := paginate(t, `
      <style>
        @page { size: 100px 100px; margin: 0 }
        body { margin: 0; font-family: testfont }
        section { height: 60px }
      </style>
      <div style="float: left; width: 100px">`+strings.Repeat("<section></section>", 4)+`</div>
      <p style="overflow: hidden; margin: 0; height: 50px"></p>`)
	wantPages(t, pages, 5)
	for i, want := range [][]floatFragment{
		{{0, 0, 100, 100, 1}}, {{0, 0, 100, 100, 1}}, {{0, 0, 100, 100, 1}}, {{0, 0, 100, 60, 1}}, nil,
	} {
		if got := floatFragmentsOf(pages[i]); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("page %d floats = %v, want %v", i+1, got, want)
		}
	}
	_, body := pageBody(t, pages[4])
	if p := expectChildren(t, body, 1)[0]; p.Base().ElementTag != "p" || posY(p) != 0 {
		t.Fatalf("last page holds %v at y=%v, want the paragraph at the top", p, posY(p))
	}
}
