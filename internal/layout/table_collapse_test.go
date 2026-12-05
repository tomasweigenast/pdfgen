package layout_test

import (
	"reflect"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

func TestTableVerticalAlign(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
        rrrrrrrrrrrrrrrrrrrrrrrrrrrr
        rBBBBBBBBBBBBBBBBBBBBBBBBBBr
        rBrBB_BB_BB_BB_BBrrBBrrBB_Br
        rBrBB_BB_BBrBBrBBrrBBrrBBrBr
        rB_BBrBB_BBrBBrBBrrBBrrBBrBr
        rB_BBrBB_BB_BB_BBrrBBrrBB_Br
        rB_BB_BBrBB_BB_BB__BB__BB_Br
        rB_BB_BBrBB_BB_BB__BB__BB_Br
        rBBBBBBBBBBBBBBBBBBBBBBBBBBr
        rrrrrrrrrrrrrrrrrrrrrrrrrrrr
    `, `
      <style>
        @page { size: 28px 10px }
        html { font-size: 1px; color: red }
        body { margin: 0; width: 28px; height: 10px }
        td {
          width: 1em;
          padding: 0 !important;
          border: 1px solid blue;
          line-height: 1em;
          font-family: testfont;
        }
      </style>
      <table style="border: 1px solid red; border-spacing: 0">
        <tr>
          <!-- Test vertical-align: top, auto height -->
          <td style="vertical-align: top">o o</td>

          <!-- Test vertical-align: middle, auto height -->
          <td style="vertical-align: middle">o o</td>

          <!-- Test vertical-align: bottom, fixed useless height -->
          <td style="vertical-align: bottom; height: 2em">o o</td>

          <!-- Test default vertical-align value (baseline),
               fixed useless height -->
          <td style="height: 5em">o o</td>

          <!-- Test vertical-align: baseline with baseline set by next cell,
               auto height -->
          <td style="vertical-align: baseline">o o</td>

          <!-- Set baseline height to 2px, auto height -->
          <td style="vertical-align: baseline; font-size: 2em">o o</td>

          <!-- Test padding-bottom, fixed useless height,
               set the height of the cells to 2 lines * 2em + 2px = 6px -->
          <td style="vertical-align: baseline; height: 1em;
                     font-size: 2em; padding-bottom: 2px !important">
            o o
          </td>

          <!-- Test padding-top, auto height -->
          <td style="vertical-align: top; padding-top: 1em !important">
            o o
          </td>
        </tr>
      </table>
    `)
}

// gridBorder is a border of the collapsed grid of a table, or the zero value
// when it has no width.
type gridBorder struct {
	style string
	width float64
	color [3]float64
}

// parsedTable returns the table of the only table wrapper in the body of
// the parsed document, which has not been laid out.
func parsedTable(t *testing.T, source string) *boxes.TableBox {
	t.Helper()
	body := onlyChild(t, boxtest.ParseAll(t, source))
	table, ok := onlyChild(t, onlyChild(t, body)).(*boxes.TableBox)
	if !ok {
		t.Fatalf("the wrapper does not hold a table")
	}
	return table
}

// collapsedGrid returns the borders that CollapseTableBorders resolves for
// the table in source, with the borders that have no width as the zero value.
func collapsedGrid(t *testing.T, source string, gridWidth, gridHeight int) (vertical, horizontal [][]gridBorder) {
	t.Helper()
	grid := boxes.CollapseTableBorders(parsedTable(t, source), gridWidth, gridHeight)
	convert := func(list [][]boxes.CollapsedBorder) [][]gridBorder {
		out := make([][]gridBorder, len(list))
		for i, row := range list {
			out[i] = make([]gridBorder, len(row))
			for j, b := range row {
				if b.Width != 0 {
					c := b.Color.Coordinates
					out[i][j] = gridBorder{string(b.Style), b.Width, [3]float64{c[0], c[1], c[2]}}
				}
			}
		}
		return out
	}
	return convert(grid.Vertical), convert(grid.Horizontal)
}

var (
	gridNone        = gridBorder{}
	gridBlack3      = gridBorder{"solid", 3, [3]float64{0, 0, 0}}
	gridRed1        = gridBorder{"solid", 1, [3]float64{1, 0, 0}}
	gridYellow5     = gridBorder{"solid", 5, [3]float64{1, 1, 0}}
	gridGreen5      = gridBorder{"solid", 5, [3]float64{0, 1, 0}}
	gridDashedBlue5 = gridBorder{"dashed", 5, [3]float64{0, 0, 1}}
)

func expectGrid(t *testing.T, name string, got, want [][]gridBorder) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestCollapsedBorderGridOfEmptyTable(t *testing.T) {
	testutil.AssertNoLogs(t)
	if parsedTable(t, `<table></table>`).CollapsedBorderGrid != nil {
		t.Error("a table with separated borders has a collapsed border grid")
	}

	vertical, horizontal := collapsedGrid(t, `<table style="border-collapse: collapse"></table>`, 0, 0)
	if len(vertical) != 0 || len(horizontal) != 0 {
		t.Errorf("grid of an empty table = %v, %v, want empty lists", vertical, horizontal)
	}
}

func TestCollapsedBorderGridTableAndCellBorders(t *testing.T) {
	testutil.AssertNoLogs(t)
	vertical, horizontal := collapsedGrid(t, `
      <style>td { border: 1px solid red }</style>
      <table style="border-collapse: collapse; border: 3px solid black">
        <tr> <td>A</td> <td>B</td> </tr>
        <tr> <td>C</td> <td>D</td> </tr>
      </table>
    `, 2, 2)
	expectGrid(t, "vertical", vertical, [][]gridBorder{
		{gridBlack3, gridRed1, gridBlack3},
		{gridBlack3, gridRed1, gridBlack3},
	})
	expectGrid(t, "horizontal", horizontal, [][]gridBorder{
		{gridBlack3, gridBlack3},
		{gridRed1, gridRed1},
		{gridBlack3, gridBlack3},
	})
}

func TestCollapsedBorderGridHiddenAndNone(t *testing.T) {
	testutil.AssertNoLogs(t)
	vertical, horizontal := collapsedGrid(t, `
      <style>table, td { border: 3px solid }</style>
      <table style="border-collapse: collapse">
        <tr> <td>A</td> <td style="border-style: hidden">B</td> </tr>
        <tr> <td>C</td> <td style="border-style: none">D</td> </tr>
      </table>
    `, 2, 2)
	expectGrid(t, "vertical", vertical, [][]gridBorder{
		{gridBlack3, gridNone, gridNone},
		{gridBlack3, gridBlack3, gridBlack3},
	})
	expectGrid(t, "horizontal", horizontal, [][]gridBorder{
		{gridBlack3, gridNone},
		{gridBlack3, gridNone},
		{gridBlack3, gridBlack3},
	})
}

func TestCollapsedBorderGridColumnsAndStyles(t *testing.T) {
	testutil.AssertNoLogs(t)
	vertical, horizontal := collapsedGrid(t, `
      <style>td { border: 1px solid red }</style>
      <table style="border-collapse: collapse; border: 5px solid yellow">
        <col style="border: 3px solid black" />
        <tr> <td></td> <td></td> <td></td> </tr>
        <tr> <td></td> <td style="border: 5px dashed blue"></td>
          <td style="border: 5px solid lime"></td> </tr>
        <tr> <td></td> <td></td> <td></td> </tr>
        <tr> <td></td> <td></td> <td></td> </tr>
      </table>
    `, 3, 4)
	expectGrid(t, "vertical", vertical, [][]gridBorder{
		{gridYellow5, gridBlack3, gridRed1, gridYellow5},
		{gridYellow5, gridDashedBlue5, gridGreen5, gridGreen5},
		{gridYellow5, gridBlack3, gridRed1, gridYellow5},
		{gridYellow5, gridBlack3, gridRed1, gridYellow5},
	})
	expectGrid(t, "horizontal", horizontal, [][]gridBorder{
		{gridYellow5, gridYellow5, gridYellow5},
		{gridRed1, gridDashedBlue5, gridGreen5},
		{gridRed1, gridDashedBlue5, gridGreen5},
		{gridRed1, gridRed1, gridRed1},
		{gridYellow5, gridYellow5, gridYellow5},
	})
}

func TestCollapsedBorderGridSpans(t *testing.T) {
	testutil.AssertNoLogs(t)
	vertical, horizontal := collapsedGrid(t, `
        <style>col, tr { border: 3px solid }</style>
        <table style="border-collapse: collapse">
            <col /><col /><col />
            <tr> <td rowspan=2></td> <td></td> <td></td> </tr>
            <tr>                     <td colspan=2></td> </tr>
        </table>
    `, 3, 2)
	expectGrid(t, "vertical", vertical, [][]gridBorder{
		{gridBlack3, gridBlack3, gridBlack3, gridBlack3},
		{gridBlack3, gridBlack3, gridNone, gridBlack3},
	})
	expectGrid(t, "horizontal", horizontal, [][]gridBorder{
		{gridBlack3, gridBlack3, gridBlack3},
		{gridNone, gridBlack3, gridBlack3},
		{gridBlack3, gridBlack3, gridBlack3},
	})
}
