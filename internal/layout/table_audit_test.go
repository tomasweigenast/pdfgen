package layout_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// allocatedBy returns how many bytes f allocated, counting memory that the
// collector has already freed.
func allocatedBy(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// hugeGridTable returns a table whose first row has wide cells that span 1000
// columns each, followed by rows of one cell.
func hugeGridTable(style string, wide, rows int) string {
	var b strings.Builder
	b.WriteString(`<table style="` + style + `"><tr>`)
	for range wide {
		b.WriteString(`<td colspan=1000>x</td>`)
	}
	b.WriteString("</tr>")
	for range rows {
		b.WriteString("<tr><td>y</td></tr>")
	}
	b.WriteString("</table>")
	return b.String()
}

// A row of cells that span 1000 columns each makes a table tens of thousands
// of columns wide, and every other row then costs memory for all of them: this
// 5 kB document used to allocate 2 GiB.
func TestTableWithHugeGridKeepsMemoryBounded(t *testing.T) {
	for _, style := range []string{"", "table-layout:fixed;width:500px"} {
		t.Run(style, func(t *testing.T) {
			var pages []*boxes.PageBox
			allocated := allocatedBy(func() {
				pages = boxtest.RenderPages(t, hugeGridTable(style, 60, 250))
			})
			const limit = 128 << 20
			if allocated > limit {
				t.Errorf("layout allocated %d MiB, limit %d MiB", allocated>>20, limit>>20)
			}
			if len(pages) == 0 {
				t.Fatal("no pages")
			}
			_, table := tableWrapperOf(t, pages[0])
			if columns := len(table.(*boxes.TableBox).ColumnWidths); columns > 1000 {
				t.Errorf("the table has %d columns, want at most 1000", columns)
			}
		})
	}
}
