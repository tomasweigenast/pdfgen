package boxes_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// allocatedBy returns the bytes that f allocates.
func allocatedBy(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// A cell spanning many columns and rows must not cost memory for each slot
// it covers: 100 kB of empty rows under a rowspan=0 colspan=1000 cell used
// to take gigabytes.
func TestRowSpanningCellsCostPerColumn(t *testing.T) {
	src := `<table><tr><td rowspan=0 colspan=1000>a` + strings.Repeat(`<tr>`, 25000) + `</table>`
	doc := boxtest.NewDocument(t, src, boxtest.Options{})
	var root boxes.Box
	const limit = 256 << 20
	if n := allocatedBy(func() { root = doc.Build(t) }); n > limit {
		t.Errorf("building allocated %d MB, want at most %d MB", n>>20, limit>>20)
	}
	if cell := firstCell(t, root); cell.RowSpan != 25001 {
		t.Errorf("rowspan = %d, want 25001", cell.RowSpan)
	}
}

// Cells skip the slots taken by cells spanning from the rows above, in
// their row group only (CSS 2.1 §17.5).
func TestGridPositionsWithRowSpans(t *testing.T) {
	root := boxtest.ParseAll(t, `<table>
	  <tbody><tr><td rowspan=3>a<td>b<td rowspan=2 colspan=2>c<td>d
	  <tr><td>e<td>f<td>g
	  <tr><td>h<td>i
	  <tbody><tr><td>j<td>k</table>`)
	var got []int
	for d := range boxes.Descendants(root, true) {
		if c, ok := d.(*boxes.TableCellBox); ok {
			got = append(got, c.GridX)
		}
	}
	want := []int{0, 1, 2, 4, 1, 4, 5, 1, 2, 0, 1}
	checkGridX(t, got, want)

	// Overlapping spans: the cell spanning two columns from the second
	// row overlaps the long rowspan of the first, which still holds on the
	// rows below.
	got = got[:0]
	root = boxtest.ParseAll(t, `<table><tr><td>a<td rowspan=4>b
	  <tr><td rowspan=2 colspan=2>c
	  <tr><td>d
	  <tr><td>e<td>f</table>`)
	for d := range boxes.Descendants(root, true) {
		if c, ok := d.(*boxes.TableCellBox); ok {
			got = append(got, c.GridX)
		}
	}
	checkGridX(t, got, []int{0, 1, 0, 2, 0, 2})
}

func checkGridX(t *testing.T, got, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("grid x = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("grid x = %v, want %v", got, want)
			return
		}
	}
}

// The collapsed border grid has entries for every row and column of the
// table. Wide spans over many empty rows must not make it much larger than
// the table: such a table falls back to separated borders.
func TestCollapsedBorderGridIsBounded(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	table := `<table style="border-collapse: collapse"><tr><td colspan=1000>a` + strings.Repeat(`<tr>`, 1000) + `</table>`
	doc := boxtest.NewDocument(t, strings.Repeat(table, 10), boxtest.Options{})
	var root boxes.Box
	const limit = 256 << 20
	if n := allocatedBy(func() { root = doc.Build(t) }); n > limit {
		t.Errorf("building allocated %d MB, want at most %d MB", n>>20, limit>>20)
	}
	for d := range boxes.Descendants(root, true) {
		if tb, ok := d.(*boxes.TableBox); ok {
			if tb.CollapsedBorderGrid != nil || tb.Style.BorderCollapse() != "separate" {
				t.Fatalf("collapsed borders kept: %v", tb.Style.BorderCollapse())
			}
		}
	}
	if !hasMessage(logs.Messages(), "border-collapse") {
		t.Errorf("no warning about border-collapse: %v", logs.Messages())
	}

	// Ordinary tables, spans included, keep their collapsed borders.
	for _, src := range []string{
		`<table style="border-collapse: collapse"><tr><td colspan=100>a</table>`,
		`<table style="border-collapse: collapse">` + strings.Repeat(`<tr><td colspan=50>x</td></tr>`, 100) + `</table>`,
		`<table style="border-collapse: collapse"><tr><td colspan=1000>a</table>`,
		`<table style="border-collapse: collapse"><tr><th colspan=40>h` +
			strings.Repeat(`<tr>`+strings.Repeat(`<td>x`, 40), 3) + `</table>`,
	} {
		for d := range boxes.Descendants(boxtest.ParseAll(t, src), true) {
			if tb, ok := d.(*boxes.TableBox); ok && tb.CollapsedBorderGrid == nil {
				t.Errorf("%.60s: no collapsed border grid", src)
			}
		}
	}
}
