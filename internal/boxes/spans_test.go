package boxes_test

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// countColumns counts the column boxes of the tables in root, which keep
// their column groups apart from their children.
func countColumns(root boxes.Box) int {
	n := 0
	for d := range boxes.Descendants(root, true) {
		if t, ok := d.(boxes.TableLike); ok {
			for _, g := range t.TableBase().ColumnGroups {
				n += len(g.Children)
			}
		}
	}
	return n
}

func firstCell(t *testing.T, root boxes.Box) *boxes.TableCellBox {
	t.Helper()
	for d := range boxes.Descendants(root, true) {
		if c, ok := d.(*boxes.TableCellBox); ok {
			return c
		}
	}
	t.Fatal("no table cell")
	return nil
}

// The span attributes are clamped as HTML parses them (HTML Living Standard
// §4.9.3, §4.9.11): a huge value must not make a column box, or reserve a
// grid slot, for each spanned column.
func TestSpanAttributesAreClamped(t *testing.T) {
	for _, src := range []string{
		`<table><col span=999999999><tr><td>a</table>`,
		`<table><colgroup span=999999999></colgroup><tr><td>a</table>`,
		`<table><colgroup span=999999999><col style="display: none"></colgroup><tr><td>a</table>`,
		`<table><tr><td>a</table><div style="display: table-column-group" span=999999999></div>`,
	} {
		root := boxtest.ParseAll(t, src)
		if n := countColumns(root); n != boxes.MaxSpan {
			t.Errorf("%s: %d columns, want %d", src, n, boxes.MaxSpan)
		}
	}

	cell := firstCell(t, boxtest.Parse(t, `<table><tr><td colspan=999999999 rowspan=999999999>a</table>`))
	if cell.ColSpan != boxes.MaxSpan || cell.RowSpan != boxes.MaxRowSpan {
		t.Errorf("colspan, rowspan = %d, %d, want %d, %d", cell.ColSpan, cell.RowSpan, boxes.MaxSpan, boxes.MaxRowSpan)
	}
	cell = firstCell(t, boxtest.ParseAll(t, `<table><tr><td colspan=999999999 rowspan=2>a<tr><td>b</table>`))
	if cell.ColSpan != boxes.MaxSpan || cell.RowSpan != 2 {
		t.Errorf("colspan, rowspan = %d, %d, want %d, 2", cell.ColSpan, cell.RowSpan, boxes.MaxSpan)
	}
}

// Each span attribute stays below the HTML maximum, but many of them must
// not make millions of column boxes: past a budget per document, a span
// counts as 1.
func TestSpannedColumnsAreBounded(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	src := `<table>` + strings.Repeat(`<col span=1000>`, 200) +
		strings.Repeat(`<colgroup span=1000></colgroup>`, 200) + `<tr><td>a</table>`
	root := boxtest.ParseAll(t, src)
	if n := countColumns(root); n > 2*boxes.MaxSpannedColumns+400 {
		t.Errorf("%d columns, want at most %d", n, 2*boxes.MaxSpannedColumns+400)
	}
	if !hasMessage(logs.Messages(), "span") {
		t.Errorf("no warning about span attributes: %v", logs.Messages())
	}

	// Spans within the budget are kept.
	root = boxtest.ParseAll(t, `<table><col span=3><colgroup span=2></colgroup><tr><td>a</table>`)
	if n := countColumns(root); n != 5 {
		t.Errorf("%d columns, want 5", n)
	}
}

func hasMessage(messages []string, part string) bool {
	for _, m := range messages {
		if strings.Contains(m, part) {
			return true
		}
	}
	return false
}

// The copies of a column repeated by span share nothing: columns have no
// children (CSS 2.1 §17.2.1 rule 1.1), even before the table model runs,
// as in running elements.
func TestRepeatedColumnsShareNoChildren(t *testing.T) {
	root := boxtest.Parse(t, `<style>col::before { content: "x" }</style><table><col span=3><tr><td>a</table>`)
	n := 0
	for d := range boxes.Descendants(root, true) {
		if d.Kind() == boxes.KindTableColumn {
			n++
			if len(boxes.ChildrenOf(d)) != 0 {
				t.Errorf("column %v has children %v", d, boxes.ChildrenOf(d))
			}
		}
	}
	if n != 3 {
		t.Errorf("%d columns, want 3", n)
	}
}
