package layout

import (
	"strings"
	"testing"
	"time"
)

// Rows are sized for an item that spans several of them in five steps (CSS
// Grid 1 §12.5.1, step 3), each of which needs the height of the item. When
// each step laid the item out again, a grid nested in a spanning item was
// laid out six times for each layout of its parent: eight levels made
// 1.7 million layouts of the innermost grid.
func TestNestedGridsInSpanningItemsAreLaidOutInLinearTime(t *testing.T) {
	noLogs(t)
	const depth = 8
	before := allocatedBytes()
	pages, err := paginateWithin(t, time.Minute, `<style>body{font:8px testfont}`+
		`div{display:grid;grid-row:3/1}</style>`+strings.Repeat("<div>", depth)+"x")
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
	if allocated := allocatedBytes() - before; allocated > 64<<20 {
		t.Errorf("the layout allocated %d MiB", allocated>>20)
	}
}
