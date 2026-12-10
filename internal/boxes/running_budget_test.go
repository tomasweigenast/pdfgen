package boxes_test

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// runningBox builds source and returns its builder and its running element.
func runningBox(t *testing.T, source string) (*boxes.Builder, boxes.Box) {
	t.Helper()
	d := boxtest.NewDocument(t, source, boxtest.Options{})
	root := d.Build(t)
	for b := range boxes.Descendants(root, true) {
		if b.IsRunning() {
			return d.Builder, b
		}
	}
	t.Fatal("no running element")
	return nil, nil
}

// pageCopy is the copy of a running element that a page shows, with the
// anonymous boxes that layout adds to its margin box.
func pageCopy(b *boxes.Builder, running boxes.Box) boxes.Box {
	c := b.RunningElementCopy(running)
	return boxes.CreateAnonymousBoxes(boxes.AnonymousFrom(boxes.KindBlock, c, []boxes.Box{c}))
}

func TestRunningTablesShareTheCollapsedGridBudget(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	b, running := runningBox(t, `<style>.h{position:running(hdr)}</style>
		<div class=h><table style="border-collapse:collapse"><tr><td colspan=1000>a</td></tr>`+
		strings.Repeat(`<tr></tr>`, 500)+`</table></div><p>x`)
	grids := 0
	alloc := allocatedBy(func() {
		for range 20 {
			for d := range boxes.Descendants(pageCopy(b, running), true) {
				if tb, ok := d.(*boxes.TableBox); ok && tb.CollapsedBorderGrid != nil {
					grids++
				}
			}
		}
	})
	if grids != 1 {
		t.Errorf("%d pages kept the collapsed border grid, want 1", grids)
	}
	if alloc > 1<<29 {
		t.Errorf("20 pages allocated %d MB", alloc>>20)
	}
	if !hasMessage(logs.Messages(), "border-collapse") {
		t.Errorf("no warning about border-collapse: %v", logs.Messages())
	}
}

func TestSeveralTablesShareTheCollapsedGridBudget(t *testing.T) {
	testutil.CaptureLogs(t)
	table := `<table style="border-collapse:collapse"><tr><td colspan=1000>a</td></tr>` +
		strings.Repeat(`<tr></tr>`, 500) + `</table>`
	root := boxtest.ParseAll(t, strings.Repeat(table, 3))
	grids := 0
	for d := range boxes.Descendants(root, true) {
		if tb, ok := d.(*boxes.TableBox); ok && tb.CollapsedBorderGrid != nil {
			grids++
		}
	}
	if grids != 1 {
		t.Errorf("%d tables kept the collapsed border grid, want 1", grids)
	}
}
func TestRunningCopiesShareTheSpanBudget(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	b, running := runningBox(t, `<style>.h{position:running(hdr)}</style>
		<div class=h><table>`+strings.Repeat(`<col span=1000>`, 40)+`<tr><td>a</table></div><p>x`)
	for page := range 20 {
		columns := 0
		for d := range boxes.Descendants(b.RunningElementCopy(running), true) {
			if d.Kind() == boxes.KindTableColumn {
				columns++
			}
		}
		if columns > 40 {
			t.Fatalf("page %d: %d columns, want at most 40", page, columns)
		}
	}
	if !hasMessage(logs.Messages(), "Too many table columns") {
		t.Errorf("no warning about columns: %v", logs.Messages())
	}
}

func TestReprocessedTablesAreChargedOnce(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	d := boxtest.NewDocument(t, `<style>.f{float:footnote}</style><p>x<span class=f>`+
		`<table style="border-collapse:collapse"><tr><td colspan=600>a</td></tr>`+
		strings.Repeat(`<tr></tr>`, 500)+`</table></span>`, boxtest.Options{})
	d.Build(t)
	if len(d.Builder.Footnotes) != 1 {
		t.Fatalf("%d footnotes, want 1", len(d.Builder.Footnotes))
	}
	footnote := d.Builder.Footnotes[0]
	for pass := range 3 {
		// Layout lays a new copy of the footnote area out on each pass.
		area := boxes.AnonymousFrom(boxes.KindBlock, footnote, []boxes.Box{footnote})
		laid := boxes.CreateAnonymousBoxes(area.DeepCopy())
		for b := range boxes.Descendants(laid, true) {
			if tb, ok := b.(*boxes.TableBox); ok && tb.CollapsedBorderGrid == nil {
				t.Fatalf("pass %d: border-collapse lost", pass)
			}
		}
	}
	if hasMessage(logs.Messages(), "border-collapse") {
		t.Errorf("unexpected warning: %v", logs.Messages())
	}
}

func countGrids(root boxes.Box) int {
	n := 0
	for b := range boxes.Descendants(root, true) {
		if tb, ok := b.(*boxes.TableBox); ok && tb.CollapsedBorderGrid != nil {
			n++
		}
	}
	return n
}

func TestTablesOfOneElementAreChargedApart(t *testing.T) {
	huge := `<tr><td colspan=1000>a</td></tr>` + strings.Repeat(`<tr></tr>`, 1000)
	for _, pseudo := range []string{"before", "after"} {
		logs := testutil.CaptureLogs(t)
		root := boxtest.ParseAll(t, `<style>.t::`+pseudo+`{display:table;content:"x";border-collapse:collapse}</style>`+
			`<table class=t style="border-collapse:collapse">`+huge+`</table>`)
		if got := countGrids(root); got != 1 {
			t.Errorf("::%s: %d grids, want only the pseudo-element's", pseudo, got)
		}
		if !hasMessage(logs.Messages(), "border-collapse ignored") {
			t.Errorf("::%s: no warning about border-collapse", pseudo)
		}
	}

}
