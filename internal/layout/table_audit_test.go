package layout_test

import (
	"fmt"
	"runtime"
	"slices"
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

// Rows of cells that span 1000 columns must cost about as much as rows of
// plain cells: the grid holds the cells, not a slot for every row of every
// column.
func TestTableWideSpansCostAsMuchAsPlainCells(t *testing.T) {
	const rows = 8000
	render := func(span string) uint64 {
		source := "<table>" + strings.Repeat("<tr><td"+span+">x</td></tr>", rows) + "</table>"
		return allocatedBy(func() { boxtest.RenderPages(t, source) })
	}
	plain, wide := render(""), render(" colspan=1000")
	// A slot per row and column would add 16 kB per row, 128 MiB in all, and
	// the widths of the columns that each cell spans are 8 kB of garbage.
	if wide > plain+96<<20 {
		t.Errorf("rows of colspan=1000 allocated %d MiB, %d MiB for plain rows", wide>>20, plain>>20)
	}
}

// hostileTables are tables whose widths and spacings are out of the ordinary.
// Whatever the layout makes of them, the geometry has to stay finite and the
// cells inside the table.
var hostileTables = map[string]string{
	"percentages above 100": `<table style="width:200px"><tr>` +
		`<td style="width:60%">a</td><td style="width:60%">b</td><td style="width:60%">c</td></tr></table>`,
	"percentage of an auto table": `<table><tr><td style="width:300%">a</td><td style="width:-50%">b</td></tr></table>`,
	"fixed layout without width":  `<table style="table-layout:fixed;width:0"><tr><td>aaaa</td><td>b</td></tr></table>`,
	"fixed layout with columns": `<table style="table-layout:fixed;width:0"><col style="width:50%"><col style="width:90%">` +
		`<tr><td>a</td><td>b</td></tr></table>`,
	"minimum above maximum": `<table style="width:100px"><tr><td style="min-width:500px;max-width:10px">a</td></tr></table>`,
	"huge spacing":          `<table style="border-spacing:1e30px"><tr><td>aaaa</td><td>b</td></tr></table>`,
	"negative spacing": `<table style="border-spacing:-50px -1e9px"><tr><td>aaaa</td><td>b</td></tr>` +
		`<tr><td>c</td></tr></table>`,
	"huge widths":     `<table><tr><td style="width:1e30px">a</td><td style="width:calc(1e30px * 1e30)">b</td></tr></table>`,
	"huge percentage": `<table><tr><td style="width:1e300%">a</td><td style="width:1e300%">b</td></tr></table>`,
	"collapsed huge spacing": `<table style="border-collapse:collapse;border-spacing:1e30px">` +
		`<tr><td style="border:1e9px solid">a</td><td>b</td></tr></table>`,
	"spans that overlap": `<table><tr><td colspan=3>a</td><td rowspan=0>b</td></tr><tr><td colspan=0>c</td></tr></table>`,
	"empty tables": `<table></table><table><caption>only</caption></table>` +
		`<table style="border-collapse:collapse"><thead></thead></table>`,
}

func TestHostileTableWidthsKeepGeometryFinite(t *testing.T) {
	for name, source := range hostileTables {
		t.Run(name, func(t *testing.T) {
			for i, page := range boxtest.RenderPages(t, source) {
				if msg := finiteGeometry(page); msg != "" {
					t.Errorf("page %d: %s", i+1, msg)
				}
				if msg := cellsInsideTables(page); msg != "" {
					t.Errorf("page %d: %s", i+1, msg)
				}
			}
		})
	}
}

// bodyRowTexts returns the text of the cells of the rows of every page, in
// order, leaving out the repeated header and footer.
func bodyRowTexts(pages []*boxes.PageBox) []string {
	var out []string
	var walk func(box boxes.Box)
	walk = func(box boxes.Box) {
		if ph, ok := box.(*boxes.AbsolutePlaceholder); ok && ph.Box != nil {
			box = ph.Box
		}
		if group, ok := box.(*boxes.TableRowGroupBox); ok && !group.IsHeader && !group.IsFooter {
			for _, row := range group.Children {
				var text strings.Builder
				for _, cell := range boxes.ChildrenOf(row) {
					text.WriteString(textContent(cell))
				}
				out = append(out, text.String())
			}
			return
		}
		for _, child := range boxes.AllChildren(box) {
			walk(child)
		}
	}
	for _, page := range pages {
		walk(page)
	}
	return out
}

// textContent returns the text of the text boxes below a box.
func textContent(box boxes.Box) string {
	if text, ok := box.(*boxes.TextBox); ok {
		return text.Text
	}
	var s strings.Builder
	for _, child := range boxes.ChildrenOf(box) {
		s.WriteString(textContent(child))
	}
	return s.String()
}

// A header or a footer taller than the page cannot be repeated: the rows
// still have to show up once each, and the table has to end.
func TestTableHeaderTallerThanPageEnds(t *testing.T) {
	const rows = 30
	var b strings.Builder
	b.WriteString(`<style>@page{size:50px 20px;margin:0}td{padding:0;font-size:10px}</style>` +
		`<table style="border-spacing:0"><thead><tr><td style="height:100px">H</td></tr></thead>` +
		`<tfoot><tr><td style="height:100px">F</td></tr></tfoot><tbody>`)
	var want []string
	for i := range rows {
		fmt.Fprintf(&b, "<tr><td>r%d</td></tr>", i)
		want = append(want, fmt.Sprintf("r%d", i))
	}
	b.WriteString("</tbody></table>")
	pages := boxtest.RenderPages(t, b.String())
	if got := bodyRowTexts(pages); !slices.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
	if len(pages) > rows+2 {
		t.Errorf("%d pages for %d rows", len(pages), rows)
	}
}

// A cell that spans rows across a page break resumes on the next page with
// the rows it spans, and no row is lost or repeated.
func TestTableRowspanAcrossPageBreak(t *testing.T) {
	pages := boxtest.RenderPages(t, `<style>@page{size:60px 25px;margin:0}td{padding:0;font-size:10px}</style>
<table style="border-spacing:0"><tr><td rowspan=4 style="height:200px">S</td><td>a</td></tr>
<tr><td>b</td></tr><tr><td>c</td></tr><tr><td>d</td></tr></table>`)
	if got, want := bodyRowTexts(pages), []string{"Sa", "b", "c", "d"}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if len(pages) < 2 {
		t.Errorf("got %d pages, want the table to break", len(pages))
	}
}

// Columns find the cells that start in them once the table is laid out.
func TestTableColumnCells(t *testing.T) {
	pages := boxtest.RenderPages(t, `<table><col><col><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>`)
	_, table := tableWrapperOf(t, pages[0])
	groups := table.(*boxes.TableBox).ColumnGroups
	if len(groups) != 1 || len(groups[0].Children) != 2 {
		t.Fatalf("got %d column groups, want one with two columns", len(groups))
	}
	for x, child := range groups[0].Children {
		cells := child.(*boxes.TableColumnBox).GetCells()
		if len(cells) != 2 {
			t.Fatalf("column %d has %d cells, want 2", x, len(cells))
		}
		for _, cell := range cells {
			if cell.GridX != x {
				t.Errorf("column %d has a cell of column %d", x, cell.GridX)
			}
		}
	}
}

// A table that continues on another page is laid out again from the same
// column widths: they must not change when the columns are placed from the
// right, as in a right-to-left table.
func TestRTLTableKeepsColumnsOnEveryPage(t *testing.T) {
	for _, layoutKind := range []string{"fixed", "auto"} {
		t.Run(layoutKind, func(t *testing.T) {
			var rows strings.Builder
			for range 6 {
				rows.WriteString(`<tr><td style="width:50px">a</td><td style="width:120px">b</td><td style="width:30px">c</td></tr>`)
			}
			pages := boxtest.RenderPages(t, `<style>@page{size:300px 30px;margin:0}td{padding:0;font-size:10px}</style>`+
				`<table dir=rtl style="direction:rtl;border-spacing:0;width:200px;table-layout:`+layoutKind+`">`+
				rows.String()+`</table>`)
			if len(pages) < 3 {
				t.Fatalf("got %d pages, want the table to break twice", len(pages))
			}
			var first []float64
			for i, page := range pages {
				_, table := tableWrapperOf(t, page)
				var xs []float64
				for _, cell := range cellsOfRowN(table, 0) {
					xs = append(xs, cell.Base().PositionX)
				}
				if i == 0 {
					first = xs
				} else if !slices.Equal(xs, first) {
					t.Errorf("page %d: cells at %v, want %v as on the first page", i+1, xs, first)
				}
			}
		})
	}
}

// cellsOfRowN returns the cells of the nth row of the first row group.
func cellsOfRowN(table boxes.Box, n int) []boxes.Box {
	groups := boxes.ChildrenOf(table)
	if len(groups) == 0 {
		return nil
	}
	rows := boxes.ChildrenOf(groups[0])
	if n >= len(rows) {
		return nil
	}
	return boxes.ChildrenOf(rows[n])
}
