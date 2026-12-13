package layout

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// inlineGrid lays out a line with an inline grid between two words, and
// returns the line and the grid.
func inlineGrid(t *testing.T, style, content string) (line, grid boxes.Box) {
	t.Helper()
	page := onlyPage(t, paginate(t, `<style>@page{size:500px 2000px} body{margin:0;font:10px/1 testfont}
      span>i{height:10px}</style>
      <p>ab <span style="display:inline-grid;`+style+`">`+content+`</span> cd</p>`))
	_, body := pageBody(t, page)
	p := expectChildren(t, body, 1)[0]
	line = expectChildren(t, p, 1)[0]
	for _, child := range boxes.ChildrenOf(line) {
		if _, ok := child.(*boxes.InlineGridBox); ok {
			return line, child
		}
	}
	t.Fatalf("no inline grid in %v", boxes.ChildrenOf(line))
	return nil, nil
}

// An inline grid shrinks to the sum of its tracks and gaps (CSS Grid 1 §5.2).
func TestInlineGridShrinksToItsTracks(t *testing.T) {
	noLogs(t)
	_, grid := inlineGrid(t, "grid-template-columns:20px 30px;column-gap:5px", "<i></i><i></i>")
	wantFloat(t, "inline grid width", boxWidth(grid), 55)
	items := expectChildren(t, grid, 2)
	wantFloat(t, "second item x - first item x", posX(items[1])-posX(items[0]), 25)
}

// Auto tracks take the max-content width of their items.
func TestInlineGridAutoTracksTakeTheirContent(t *testing.T) {
	noLogs(t)
	_, grid := inlineGrid(t, "grid-template-columns:auto auto", "<b>abc</b><b>de</b>")
	wantFloat(t, "inline grid width", boxWidth(grid), 50)
}

// The inline grid sits on the line between the words around it.
func TestInlineGridStaysOnTheLine(t *testing.T) {
	noLogs(t)
	line, grid := inlineGrid(t, "grid-template-columns:20px 30px", "<i></i><i></i>")
	children := boxes.ChildrenOf(line)
	last := children[len(children)-1]
	// "ab " is 30px wide; the grid follows it, and " cd" follows the grid.
	wantFloat(t, "inline grid x", posX(grid), 30)
	wantFloat(t, "text after x", posX(last), 80)
}

// The baseline of an inline grid is the one of its first row.
func TestInlineGridBaselineIsItsFirstRow(t *testing.T) {
	noLogs(t)
	_, grid := inlineGrid(t, "grid-template-columns:20px;grid-template-rows:30px 30px", "<b>x</b><b>y</b>")
	if grid.Base().Baseline == nil {
		t.Fatal("inline grid has no baseline")
	}
	wantFloat(t, "inline grid height", boxHeight(grid), 60)
	if *grid.Base().Baseline >= 30 {
		t.Fatalf("baseline = %v, want inside the first row", *grid.Base().Baseline)
	}
}

// A flexible column of an inline grid takes the max-content width of its
// items: its flex fraction is its base size divided by its flex factor
// (CSS Grid 1 §12.7.1).
func TestInlineGridFlexibleColumnsTakeTheirContent(t *testing.T) {
	noLogs(t)
	_, grid := inlineGrid(t, "grid-template-columns:2fr", "<b>abc</b>")
	wantFloat(t, "2fr column width", boxWidth(grid), 30)
	_, grid = inlineGrid(t, "grid-template-columns:1fr", "<b>abc de</b>")
	wantFloat(t, "1fr column width", boxWidth(grid), 60)
	_, grid = inlineGrid(t, "grid-template-columns:1fr 2fr", "<b>ab</b><b>a</b>")
	// The first column asks for 20px per fr, so the second gets 40px.
	wantFloat(t, "1fr 2fr width", boxWidth(grid), 60)
}

// An item that spans flexible columns shares its width among them.
func TestInlineGridSpanningItemSizesFlexibleColumns(t *testing.T) {
	noLogs(t)
	_, grid := inlineGrid(t, "grid-template-columns:1fr 1fr;column-gap:4px", `<b style="grid-column:span 2">abc</b>`)
	wantFloat(t, "inline grid width", boxWidth(grid), 30)
}

// The baseline of an inline grid comes from the first row that has an item.
func TestInlineGridBaselineSkipsEmptyRows(t *testing.T) {
	noLogs(t)
	_, grid := inlineGrid(t, "grid-template-columns:20px;grid-template-rows:30px 30px", `<b style="grid-row:2">x</b>`)
	if grid.Base().Baseline == nil || *grid.Base().Baseline < 30 {
		t.Fatalf("baseline = %v, want inside the second row", grid.Base().Baseline)
	}
}

// Row auto repeats count the height, maximum and minimum height of an inline
// grid when its width is measured: with two rows, column-flow items share
// the first column and the empty second one takes no width.
func TestInlineGridWidthCountsRowAutoRepeats(t *testing.T) {
	noLogs(t)
	const base = "grid-auto-flow:column;grid-template-rows:repeat(auto-fill,20px);grid-template-columns:auto auto;"
	for style, want := range map[string]float64{
		"":                 50,
		"max-height:40px;": 30,
		"height:40px;":     30,
		"min-height:40px;": 30,
	} {
		_, grid := inlineGrid(t, base+style, "<b>abc</b><b>de</b>")
		wantFloat(t, "inline grid width with "+style, boxWidth(grid), want)
	}
}
