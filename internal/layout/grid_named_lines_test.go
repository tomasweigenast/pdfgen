package layout

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// namedLinesGrid lays out items 10px high in a grid with 4 columns of 10px,
// 20px, 30px and 40px, whose lines are named a, a, b, a and c.
func namedLinesGrid(t *testing.T, columns ...string) []boxes.Box {
	t.Helper()
	src := `<style>@page{size:500px 2000px} body{margin:0;font:10px/1 testfont}
      article>div{height:10px}</style>
      <article style="display:grid;width:400px;grid-auto-columns:5px;
        grid-template-columns:[a] 10px [a] 20px [b] 30px [a] 40px [c]">`
	for _, column := range columns {
		src += `<div style="grid-row:1;grid-column:` + column + `"></div>`
	}
	_, article := gridPage(t, src+`</article>`)
	return expectChildren(t, article, len(columns))
}

// "a 2" is the second line named a, not the first (CSS Grid 1 §8.3).
func TestGridNamedLineOccurrence(t *testing.T) {
	noLogs(t)
	items := namedLinesGrid(t, "a 2 / c")
	wantFloat(t, "item x", posX(items[0]), 10)
	wantFloat(t, "item width", boxWidth(items[0]), 90)
	items = namedLinesGrid(t, "a 3 / c")
	wantFloat(t, "item x", posX(items[0]), 60)
	wantFloat(t, "item width", boxWidth(items[0]), 40)
}

func TestGridNamedLineOccurrenceAsEnd(t *testing.T) {
	noLogs(t)
	items := namedLinesGrid(t, "1 / a 2")
	wantFloat(t, "item width", boxWidth(items[0]), 10)
}

// A negative count counts the lines named a from the end.
func TestGridNamedLineNegativeOccurrence(t *testing.T) {
	noLogs(t)
	items := namedLinesGrid(t, "a -2 / c")
	wantFloat(t, "item x", posX(items[0]), 10)
	items = namedLinesGrid(t, "a -1 / c")
	wantFloat(t, "item x", posX(items[0]), 60)
}

// Without enough lines of a name, every implicit line after the grid has the
// name: "a 4" is the first implicit line after the last explicit one.
func TestGridNamedLineOccurrencePastTheExplicitGrid(t *testing.T) {
	noLogs(t)
	items := namedLinesGrid(t, "c / a 4")
	wantFloat(t, "item x", posX(items[0]), 100)
	wantFloat(t, "item width", boxWidth(items[0]), 5)
}

// A negative line number counts the lines from the end of the explicit grid.
func TestGridNegativeLineNumbers(t *testing.T) {
	noLogs(t)
	items := namedLinesGrid(t, "1 / -1", "-2")
	wantFloat(t, "spanning item x", posX(items[0]), 0)
	wantFloat(t, "spanning item width", boxWidth(items[0]), 100)
	wantFloat(t, "last column item x", posX(items[1]), 60)
	wantFloat(t, "last column item width", boxWidth(items[1]), 40)
}

// Lines before the first explicit one are implicit: line -6 starts an
// implicit column before the explicit grid.
func TestGridNegativeLineBeforeTheExplicitGrid(t *testing.T) {
	noLogs(t)
	items := namedLinesGrid(t, "-6 / -5", "1")
	wantFloat(t, "implicit item x", posX(items[0]), 0)
	wantFloat(t, "implicit item width", boxWidth(items[0]), 5)
	wantFloat(t, "first explicit item x", posX(items[1]), 5)
	wantFloat(t, "first explicit item width", boxWidth(items[1]), 10)
}

// A span to a named line counts the lines with the name, and the implicit
// lines past the explicit grid when there are not enough of them.
func TestGridSpanToNamedLines(t *testing.T) {
	noLogs(t)
	items := namedLinesGrid(t, "1 / span a 2", "b / span a 2", "span a 2 / c")
	wantFloat(t, "forward span width", boxWidth(items[0]), 60)
	wantFloat(t, "forward span past the grid x", posX(items[1]), 30)
	wantFloat(t, "forward span past the grid width", boxWidth(items[1]), 75)
	wantFloat(t, "backward span x", posX(items[2]), 10)
	wantFloat(t, "backward span width", boxWidth(items[2]), 90)
}
