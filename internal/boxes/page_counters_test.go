package boxes_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

func TestPageCountersInPageContent(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        div { break-after: page }
        div::before { content: counter(pages) }
      </style>
      <div></div>
      <div></div>
      <div></div>
    `)
	if len(pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(pages))
	}
	for i, page := range pages {
		box := boxes.Box(page)
		// html, body, div, line, ::before and its text, each the only child.
		for range 6 {
			children := boxes.ChildrenOf(box)
			if len(children) != 1 {
				t.Fatalf("page %d: %v has %d children, want 1", i+1, box, len(children))
			}
			box = children[0]
		}
		text, ok := box.(*boxes.TextBox)
		if !ok {
			t.Fatalf("page %d: %v is not a text box", i+1, box)
		}
		if text.Text != "3" {
			t.Errorf("page %d shows %q, want %q", i+1, text.Text, "3")
		}
	}
}
