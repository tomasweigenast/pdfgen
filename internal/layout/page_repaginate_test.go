package layout

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// The pseudo-elements show the number of pages, which makes the layout
// run again. The first page shows nothing that changes and is kept; the
// second one is made again, and must still receive what the first one did
// not have room for.

func TestRepaginationKeepsReportedFootnotes(t *testing.T) {
	pages := paginate(t, `
      <style>
        @page { size: 100px 100px; margin: 0 }
        body { margin: 0; font-family: testfont }
        .note { float: footnote; height: 30px; margin: 0 }
        p { margin: 0; height: 80px }
        p::before { content: counter(pages) }
      </style>
      <div style="height: 20px"><span class="note"></span><span class="note"></span><span
        class="note"></span><span class="note"></span></div>
      <p></p><p></p>`)
	wantPages(t, pages, 3)
	for i, want := range []int{2, 2, 0} {
		if got := footnotesOn(pages[i]); got != want {
			t.Errorf("page %d has %d footnotes, want %d", i+1, got, want)
		}
	}
}

func TestRepaginationKeepsBrokenFloats(t *testing.T) {
	pages := paginate(t, `
      <style>
        @page { size: 100px 100px; margin: 0 }
        body { margin: 0; font-family: testfont }
        section { height: 60px }
        p { margin: 0; height: 80px }
        p::before { content: counter(pages) }
      </style>
      <div style="height: 30px"></div>
      <div style="float: left; width: 40px"><section></section><section></section></div>
      <p></p><p></p>`)
	wantPages(t, pages, 3)
	html, _ := pageBody(t, pages[1])
	children := boxes.ChildrenOf(html)
	if len(children) != 2 || children[0].Base().ElementTag != "div" {
		t.Fatalf("page 2 children = %v, want the rest of the float and the body", children)
	}
	float := children[0]
	if posY(float) != 0 || len(boxes.ChildrenOf(float)) != 1 {
		t.Fatalf("rest of the float at y=%v with %d children, want y=0 with 1", posY(float), len(boxes.ChildrenOf(float)))
	}
}

func footnotesOn(page *boxes.PageBox) int {
	for _, child := range page.Children {
		if child.Kind() == boxes.KindFootnoteArea {
			return len(boxes.ChildrenOf(child))
		}
	}
	return 0
}
