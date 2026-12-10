package layout

import (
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
