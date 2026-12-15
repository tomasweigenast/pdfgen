package layout_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// onlyChild returns the single child of a box and fails the test otherwise.
func onlyChild(t testing.TB, box boxes.Box) boxes.Box {
	t.Helper()
	children := boxes.ChildrenOf(box)
	if len(children) != 1 {
		t.Fatalf("%v has %d children, want 1", box, len(children))
	}
	return children[0]
}

// expectFloat fails the test when got is not want.
func expectFloat(t testing.TB, name string, got, want float64) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %g, want %g", name, got, want)
	}
}

// tableWrapperOf returns the table wrapper of the only paragraph-like box
// of the body of a page, and the table it wraps.
func tableWrapperOf(t testing.TB, page *boxes.PageBox) (wrapper, table boxes.Box) {
	t.Helper()
	html := onlyChild(t, page)
	body := onlyChild(t, html)
	wrapper = onlyChild(t, body)
	table = onlyChild(t, wrapper)
	return wrapper, table
}

func TestLayoutTableFixed1(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="table-layout: fixed; border-spacing: 10px; margin: 5px">
        <colgroup>
          <col style="width: 20px" />
        </colgroup>
        <tr>
          <td></td>
          <td style="width: 40px">a</td>
        </tr>
      </table>
    `)
	wrapper, table := tableWrapperOf(t, pages[0])
	rowGroup := onlyChild(t, table)
	row := onlyChild(t, rowGroup)
	cells := boxes.ChildrenOf(row)
	td1, td2 := cells[0], cells[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first cell x", td1.Base().PositionX, 15)
	expectFloat(t, "first cell width", td1.Base().Width.V, 20)
	expectFloat(t, "second cell x", td2.Base().PositionX, 45)
	expectFloat(t, "second cell width", td2.Base().Width.V, 40)
	expectFloat(t, "table width", table.Base().Width.V, 90)
}

func TestLayoutTableFixed2(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="table-layout: fixed; border-spacing: 10px; width: 200px;
                    margin: 5px">
        <tr>
          <td style="width: 20px">a</td>
          <td style="width: 40px"></td>
        </tr>
      </table>
    `)
	wrapper, table := tableWrapperOf(t, pages[0])
	row := onlyChild(t, onlyChild(t, table))
	cells := boxes.ChildrenOf(row)
	td1, td2 := cells[0], cells[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first cell x", td1.Base().PositionX, 15)
	// 20 + ((200 - 20 - 40 - 3 * border-spacing) / 2)
	expectFloat(t, "first cell width", td1.Base().Width.V, 75)
	expectFloat(t, "second cell x", td2.Base().PositionX, 100)
	// 40 + ((200 - 20 - 40 - 3 * border-spacing) / 2)
	expectFloat(t, "second cell width", td2.Base().Width.V, 95)
	expectFloat(t, "table width", table.Base().Width.V, 200)
}

func TestLayoutTableFixed3(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="table-layout: fixed; border-spacing: 10px;
                    width: 110px; margin: 5px">
        <tr>
          <td style="width: 40px">a</td>
          <td>b</td>
        </tr>
        <tr>
          <td style="width: 50px">a</td>
          <td style="width: 30px">b</td>
        </tr>
      </table>
    `)
	wrapper, table := tableWrapperOf(t, pages[0])
	rows := boxes.ChildrenOf(onlyChild(t, table))
	row1, row2 := rows[0], rows[1]
	td1, td2 := boxes.ChildrenOf(row1)[0], boxes.ChildrenOf(row1)[1]
	td3, td4 := boxes.ChildrenOf(row2)[0], boxes.ChildrenOf(row2)[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first cell x", td1.Base().PositionX, 15)
	expectFloat(t, "third cell x", td3.Base().PositionX, 15)
	expectFloat(t, "first cell width", td1.Base().Width.V, 40)
	expectFloat(t, "second cell width", td2.Base().Width.V, 40)
	expectFloat(t, "second cell x", td2.Base().PositionX, 65)
	expectFloat(t, "fourth cell x", td4.Base().PositionX, 65)
	expectFloat(t, "third cell width", td3.Base().Width.V, 40)
	expectFloat(t, "fourth cell width", td4.Base().Width.V, 40)
	expectFloat(t, "table width", table.Base().Width.V, 110)
}

func TestLayoutTableFixed4(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="table-layout: fixed; border-spacing: 0;
                    width: 100px; margin: 10px">
        <colgroup>
          <col />
          <col style="width: 20px" />
        </colgroup>
        <tr>
          <td></td>
          <td style="width: 40px">a</td>
        </tr>
      </table>
    `)
	wrapper, table := tableWrapperOf(t, pages[0])
	row := onlyChild(t, onlyChild(t, table))
	cells := boxes.ChildrenOf(row)
	td1, td2 := cells[0], cells[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 10)
	expectFloat(t, "first cell x", td1.Base().PositionX, 10)
	expectFloat(t, "first cell width", td1.Base().Width.V, 80)
	expectFloat(t, "second cell x", td2.Base().PositionX, 90)
	expectFloat(t, "second cell width", td2.Base().Width.V, 20)
	expectFloat(t, "table width", table.Base().Width.V, 100)
}

func TestLayoutTableFixed5(t *testing.T) {
	// With border-collapse: the borders replace the spacing, and the
	// margins of the cells and columns do not apply.
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        /* Do not apply: */
        colgroup, col, tbody, tr, td { margin: 1000px }
      </style>
      <table style="table-layout: fixed;
                    border-collapse: collapse; border: 10px solid;
                    /* ignored with collapsed borders: */
                    border-spacing: 10000px; padding: 1000px">
        <colgroup>
          <col style="width: 30px" />
        </colgroup>
        <tbody>
          <tr>
            <td style="padding: 2px"></td>
            <td style="width: 34px; padding: 10px; border: 2px solid"></td>
          </tr>
        </tbody>
      </table>
    `)
	wrapper, table := tableWrapperOf(t, pages[0])
	row := onlyChild(t, onlyChild(t, table))
	cells := boxes.ChildrenOf(row)
	td1, td2 := cells[0], cells[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 0)
	expectFloat(t, "table left border", table.Base().BorderLeftWidth, 5)
	expectFloat(t, "first cell x", td1.Base().PositionX, 5)
	expectFloat(t, "first cell margin width", td1.Base().MarginWidth(), 30)
	expectFloat(t, "first cell width", td1.Base().Width.V, 20)
	expectFloat(t, "second cell x", td2.Base().PositionX, 35)
	expectFloat(t, "second cell width", td2.Base().Width.V, 34)
	expectFloat(t, "second cell margin width", td2.Base().MarginWidth(), 60)
	expectFloat(t, "table width", table.Base().Width.V, 90)
	expectFloat(t, "table margin width", table.Base().MarginWidth(), 100)
}

func TestExplicitWidthTablePercentRTL(t *testing.T) {
	tests := []struct {
		name                  string
		bodyWidth, tableWidth string
		checkWidth            float64
		positions, widths     []float64
	}{
		{"fixed width", "500px", "230px", 220, []float64{170, 5}, []float64{45, 155}},
		{"percent width", "530px", "100%", 520, []float64{395, 5}, []float64{120, 380}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			pages := boxtest.RenderPages(t, `
      <style>
        body { width: `+tc.bodyWidth+` }
        table { width: `+tc.tableWidth+`; table-layout: fixed; direction: rtl;
                border-collapse: collapse; font-size: 1px }
        td, th { border: 10px solid }
      </style>
      <table style="">
        <col style="width: 25%"></col>
        <col></col>
        <tr>
          <th>الاسم</th>
          <th>العائلة</th>
        </tr>
        <tr>
          <td>محمد يوسف</td>
          <td>29</td>
        </tr>
      </table>
    `)
			_, table := tableWrapperOf(t, pages[0])
			rows := boxes.ChildrenOf(onlyChild(t, table))
			row1, row2 := rows[0], rows[1]

			expectFloat(t, "table x", table.Base().PositionX, 0)
			expectFloat(t, "table width", table.Base().Width.V, tc.checkWidth)
			for _, row := range []boxes.Box{row1, row2} {
				cells := boxes.ChildrenOf(row)
				if len(cells) != len(tc.positions) {
					t.Fatalf("row has %d cells, want %d", len(cells), len(tc.positions))
				}
				for i, cell := range cells {
					expectFloat(t, "cell x", cell.Base().PositionX, tc.positions[i])
					expectFloat(t, "cell width", cell.Base().Width.V, tc.widths[i])
				}
			}
		})
	}
}

func TestTableColumnWidth1(t *testing.T) {
	testutil.AssertNoLogs(t)
	logs := testutil.CaptureLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        body { width: 20000px; margin: 0 }
        table {
          width: 10000px; margin: 0 auto; border-spacing: 100px 0;
          table-layout: fixed
        }
        td { border: 10px solid; padding: 1px }
      </style>
      <table>
        <col style="width: 10%">
        <tr>
          <td style="width: 30%" colspan=3>
          <td>
        </tr>
        <tr>
          <td>
          <td>
          <td>
          <td>
        </tr>
        <tr>
          <td>
          <td colspan=12>This cell will be truncated to grid width
          <td>This cell will be removed as it is beyond the grid width
        </tr>
      </table>
    `)
	if got := logs.Lines(); len(got) != 1 || !strings.HasPrefix(got[0], "WARNING: This row has more columns") {
		t.Fatalf("logs = %q, want one warning about the columns of a row", got)
	}
	html := onlyChild(t, pages[0])
	body := onlyChild(t, html)
	wrapper := onlyChild(t, body)
	table := onlyChild(t, wrapper)
	rows := boxes.ChildrenOf(onlyChild(t, table))
	firstRow, secondRow, thirdRow := rows[0], rows[1], rows[2]
	cells := [][]boxes.Box{boxes.ChildrenOf(firstRow), boxes.ChildrenOf(secondRow), boxes.ChildrenOf(thirdRow)}
	if len(cells[0]) != 2 || len(cells[1]) != 4 || len(cells[2]) != 2 {
		t.Fatalf("rows have %d, %d and %d cells, want 2, 4 and 2", len(cells[0]), len(cells[1]), len(cells[2]))
	}

	expectFloat(t, "body x", body.Base().PositionX, 0)
	expectFloat(t, "wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "wrapper margin left", wrapper.Base().MarginLeft.V, 5000)
	expectFloat(t, "wrapper content x", wrapper.Base().ContentBoxX(), 5000)
	expectFloat(t, "wrapper width", wrapper.Base().Width.V, 10000)
	expectFloat(t, "table x", table.Base().PositionX, 5000)
	expectFloat(t, "table width", table.Base().Width.V, 10000)
	rowGroup := onlyChild(t, table)
	expectFloat(t, "row group x", rowGroup.Base().PositionX, 5100)
	expectFloat(t, "row group width", rowGroup.Base().Width.V, 9800)
	expectFloat(t, "first row x", firstRow.Base().PositionX, rowGroup.Base().PositionX)
	expectFloat(t, "first row width", firstRow.Base().Width.V, rowGroup.Base().Width.V)

	// This cell has colspan=3.
	expectFloat(t, "cell 0,0 x", cells[0][0].Base().PositionX, 5100)
	expectFloat(t, "cell 0,0 width", cells[0][0].Base().Width.V, 3000)
	expectFloat(t, "cell 0,0 border width", cells[0][0].Base().BorderWidth(), 3022)

	expectFloat(t, "cell 0,1 x", cells[0][1].Base().PositionX, 8222)
	expectFloat(t, "cell 0,1 border width", cells[0][1].Base().BorderWidth(), 6678)
	expectFloat(t, "cell 0,1 width", cells[0][1].Base().Width.V, 6656)

	expectFloat(t, "cell 1,0 x", cells[1][0].Base().PositionX, 5100)
	expectFloat(t, "cell 1,0 border width", cells[1][0].Base().BorderWidth(), 1000)
	expectFloat(t, "cell 1,0 width", cells[1][0].Base().Width.V, 978)

	expectFloat(t, "cell 1,1 x", cells[1][1].Base().PositionX, 6200)
	expectFloat(t, "cell 1,1 border width", cells[1][1].Base().BorderWidth(), 911)
	expectFloat(t, "cell 1,1 width", cells[1][1].Base().Width.V, 889)

	expectFloat(t, "cell 1,2 x", cells[1][2].Base().PositionX, 7211)
	expectFloat(t, "cell 1,2 border width", cells[1][2].Base().BorderWidth(), 911)
	expectFloat(t, "cell 1,2 width", cells[1][2].Base().Width.V, 889)

	expectFloat(t, "cell 1,3 x", cells[1][3].Base().PositionX, 8222)
	expectFloat(t, "cell 1,3 border width", cells[1][3].Base().BorderWidth(), 6678)
	expectFloat(t, "cell 1,3 width", cells[1][3].Base().Width.V, 6656)

	expectFloat(t, "cell 2,0 x", cells[2][0].Base().PositionX, 5100)
	expectFloat(t, "cell 2,0 border width", cells[2][0].Base().BorderWidth(), 1000)
	expectFloat(t, "cell 2,0 width", cells[2][0].Base().Width.V, 978)

	expectFloat(t, "cell 2,1 x", cells[2][1].Base().PositionX, 6200)
	expectFloat(t, "cell 2,1 border width", cells[2][1].Base().BorderWidth(), 8700)
	expectFloat(t, "cell 2,1 width", cells[2][1].Base().Width.V, 8678)
	if colspan := cells[2][1].(*boxes.TableCellBox).ColSpan; colspan != 3 {
		t.Errorf("cell 2,1 colspan = %d, want 3 (truncated to the grid)", colspan)
	}
}

func TestTableColumnWidth2(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        table { width: 1000px; border-spacing: 100px; table-layout: fixed }
      </style>
      <table>
        <tr>
          <td style="width: 50%">
          <td style="width: 60%">
          <td>
        </tr>
      </table>
    `)
	_, table := tableWrapperOf(t, pages[0])
	row := onlyChild(t, onlyChild(t, table))
	cells := boxes.ChildrenOf(row)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 500)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 600)
	expectFloat(t, "third cell width", cells[2].Base().Width.V, 0)
	// 500 + 600 + 4 * border-spacing
	expectFloat(t, "table width", table.Base().Width.V, 1500)
}

func TestTableColumnWidth3(t *testing.T) {
	// The columns are wider than the table: the table grows to fit them.
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        table { width: 1000px; border-spacing: 100px; table-layout: fixed }
        td { width: 60% }
      </style>
      <table>
        <tr>
          <td>
          <td>
        </tr>
      </table>
    `)
	wrapper, table := tableWrapperOf(t, pages[0])
	row := onlyChild(t, onlyChild(t, table))
	cells := boxes.ChildrenOf(row)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 600)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 600)
	// 600 + 600 + 3 * border-spacing
	expectFloat(t, "table width", table.Base().Width.V, 1500)
	expectFloat(t, "wrapper width", wrapper.Base().Width.V, table.Base().Width.V)
}

func TestTableRowHeight1(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 1000px; border-spacing: 0 100px;
                    font: 20px/1em serif; margin: 3px; table-layout: fixed">
        <tr>
          <td rowspan=0 style="height: 420px; vertical-align: top"></td>
          <td>X<br>X<br>X</td>
          <td><table style="margin-top: 20px; border-spacing: 0">
            <tr><td>X</td></tr></table></td>
          <td style="vertical-align: top">X</td>
          <td style="vertical-align: middle">X</td>
          <td style="vertical-align: bottom">X</td>
        </tr>
        <tr>
          <!-- cells with no text (no line boxes) is a corner case
               in cell baselines -->
          <td style="padding: 15px"></td>
          <td><div style="height: 10px"></div></td>
        </tr>
        <tr></tr>
        <tr>
            <td style="vertical-align: bottom"></td>
        </tr>
      </table>
    `)
	wrapper, table := tableWrapperOf(t, pages[0])
	rowGroup := onlyChild(t, table)

	expectFloat(t, "wrapper y", wrapper.Base().PositionY, 0)
	expectFloat(t, "table y", table.Base().PositionY, 3)
	expectFloat(t, "table height", table.Base().Height.V, 620)
	expectFloat(t, "wrapper height", wrapper.Base().Height.V, table.Base().Height.V)
	expectFloat(t, "row group y", rowGroup.Base().PositionY, 103)
	expectFloat(t, "row group height", rowGroup.Base().Height.V, 420)
	rows := boxes.ChildrenOf(rowGroup)
	if len(rows) != 4 {
		t.Fatalf("row group has %d rows, want 4", len(rows))
	}
	expectFloat(t, "row group height", rowGroup.Base().Height.V, 420)
	wantRowHeights := []float64{80, 30, 0, 10}
	wantRowY := []float64{103, 283, 413, 513}
	for i, row := range rows {
		expectFloat(t, "row height", row.Base().Height.V, wantRowHeights[i])
		expectFloat(t, "row y", row.Base().PositionY, wantRowY[i])
	}

	wantCellHeight := [][]float64{{420, 60, 40, 20, 20, 20}, {0, 10}, {}, {0}}
	wantBorderHeight := [][]float64{{420, 80, 80, 80, 80, 80}, {30, 30}, {}, {10}}
	wantPaddingTop := [][]float64{{0, 20, 0, 0, 30, 60}, {15, 5}, {}, {10}}
	wantPaddingBottom := [][]float64{{0, 0, 40, 60, 30, 0}, {15, 15}, {}, {0}}
	wantCellY := [][]float64{{103, 103, 103, 103, 103, 103}, {283, 283}, {}, {513}}
	for i, row := range rows {
		cells := boxes.ChildrenOf(row)
		if len(cells) != len(wantCellHeight[i]) {
			t.Fatalf("row %d has %d cells, want %d", i, len(cells), len(wantCellHeight[i]))
		}
		for j, cell := range cells {
			b := cell.Base()
			expectFloat(t, "cell height", b.Height.V, wantCellHeight[i][j])
			expectFloat(t, "cell border height", b.BorderHeight(), wantBorderHeight[i][j])
			expectFloat(t, "cell padding top", b.PaddingTop, wantPaddingTop[i][j])
			expectFloat(t, "cell padding bottom", b.PaddingBottom, wantPaddingBottom[i][j])
			expectFloat(t, "cell y", b.PositionY, wantCellY[i][j])
		}
	}
}

func TestTableWrapper(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 1000px }
        table { width: 600px; height: 500px; table-layout: fixed;
                  padding: 1px; border: 10px solid; margin: 100px; }
      </style>
      <table></table>
    `)
	wrapper, table := tableWrapperOf(t, pages[0])
	body := onlyChild(t, onlyChild(t, pages[0]))
	expectFloat(t, "body width", body.Base().Width.V, 1000)
	expectFloat(t, "wrapper width", wrapper.Base().Width.V, 600)
	expectFloat(t, "wrapper margin left", wrapper.Base().MarginLeft.V, 100)
	expectFloat(t, "table margin width", table.Base().MarginWidth(), 600)
	expectFloat(t, "table width", table.Base().Width.V, 578)
	expectFloat(t, "table border height", table.Base().BorderHeight(), 500)
	expectFloat(t, "table height", table.Base().Height.V, 478)
	expectFloat(t, "table margin height", table.Base().MarginHeight(), 500)
	expectFloat(t, "wrapper height", wrapper.Base().Height.V, 500)
	expectFloat(t, "wrapper margin height", wrapper.Base().MarginHeight(), 700)
}

// rowsOfPages returns the number of table rows on each page after the
// first heading, and the vertical position of every row in order.
func rowsOfPages(t testing.TB, pages []*boxes.PageBox) (perPage []int, positionsY []float64) {
	t.Helper()
	for i, page := range pages {
		body := onlyChild(t, onlyChild(t, page))
		children := boxes.ChildrenOf(body)
		if i == 0 {
			// The first page starts with the heading.
			children = children[1:]
		}
		if len(children) == 0 {
			perPage = append(perPage, 0)
			continue
		}
		if len(children) != 1 {
			t.Fatalf("page %d body has %d table wrappers, want 1", i+1, len(children))
		}
		table := onlyChild(t, children[0])
		rows := 0
		for _, group := range boxes.ChildrenOf(table) {
			if len(boxes.ChildrenOf(group)) == 0 {
				t.Fatalf("page %d has an empty table group", i+1)
			}
			for _, row := range boxes.ChildrenOf(group) {
				rows++
				positionsY = append(positionsY, row.Base().PositionY)
				onlyChild(t, row)
			}
		}
		perPage = append(perPage, rows)
	}
	return perPage, positionsY
}

func TestTablePageBreaks(t *testing.T) {
	tests := []struct {
		name      string
		html      string
		rows      []int
		positions []float64
	}{
		{"fixed rows split across pages", `
      <style>
        @page { size: 120px }
        h1 { height: 30px}
        td { height: 40px }
        table { table-layout: fixed; width: 100% }
      </style>
      <h1>Dummy title</h1>
      <table>
        <tr><td>row 1</td></tr>
        <tr><td>row 2</td></tr>

        <tr><td>row 3</td></tr>
        <tr><td>row 4</td></tr>
        <tr><td>row 5</td></tr>

        <tr><td style="height: 300px"> <!-- overflow the page -->
          row 6</td></tr>
        <tr><td>row 7</td></tr>
        <tr><td>row 8</td></tr>
      </table>
     `, []int{2, 3, 1, 2}, []float64{30, 70, 0, 40, 80, 0, 0, 40}},
		{"page-break-inside avoid on the table", `
      <style>
        @page { size: 120px }
        h1 { height: 30px}
        td { height: 40px }
        table { table-layout: fixed; width: 100%;
                page-break-inside: avoid }
      </style>
      <h1>Dummy title</h1>
      <table>
        <tr><td>row 1</td></tr>
        <tr><td>row 2</td></tr>
        <tr><td>row 3</td></tr>
        <tr><td>row 4</td></tr>
     </table>
     `, []int{0, 3, 1}, []float64{0, 40, 80, 0}},
		{"page-break-inside avoid on the table with a tbody", `
      <style>
        @page { size: 120px }
        h1 { height: 30px}
        td { height: 40px }
        table { table-layout: fixed; width: 100%;
                page-break-inside: avoid }
      </style>
      <h1>Dummy title</h1>
      <table>
        <tbody>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>

        <tr><td>row 4</td></tr>
      </table>
     `, []int{0, 3, 1}, []float64{0, 40, 80, 0}},
		{"page-break-inside avoid on a tbody", `
      <style>
        @page { size: 120px }
        h1 { height: 30px}
        td { height: 40px }
        table { table-layout: fixed; width: 100% }
      </style>
      <h1>Dummy title</h1>
      <table>
        <tr><td>row 1</td></tr>

        <tbody style="page-break-inside: avoid">
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
      </table>
     `, []int{1, 2}, []float64{30, 0, 40}},
		{"break-inside avoid on a row", `
      <style>
        @page { size: 120px }
        h1 { height: 30px}
        td { line-height: 40px }
        table { table-layout: fixed; width: 100% }
      </style>
      <h1>Dummy title</h1>
      <table>
        <tr><td>r1l1</td></tr>
        <tr style="break-inside: avoid"><td>r2l1<br>r2l2</td></tr>
        <tr><td>r3l1</td></tr>
      </table>
     `, []int{1, 2}, []float64{30, 0, 80}},
		{"break-inside avoid on a row of a tbody", `
      <style>
        @page { size: 120px }
        h1 { height: 30px}
        td { line-height: 40px }
        table { table-layout: fixed; width: 100% }
      </style>
      <h1>Dummy title</h1>
      <table>
        <tbody>
          <tr><td>r1l1</td></tr>
          <tr style="break-inside: avoid"><td>r2l1<br>r2l2</td></tr>
        </tbody>
        <tr><td>r3l1</td></tr>
      </table>
     `, []int{1, 2}, []float64{30, 0, 80}},
		{"header that must stay with the first row", `
      <style>
        @page { size: 100px }
        h1 { height: 30px }
        td { line-height: 40px }
        table { table-layout: fixed; width: 100% }
        thead { display: table-row-group; break-after: avoid }
        thead tr { break-after: avoid }
      </style>
      <h1>Dummy title</h1>
      <table>
        <thead>
          <tr><td>r1l1</td></tr>
        </thead>
        <tbody>
          <tr><td>r2l1</td></tr>
        </tbody>
      </table>
     `, []int{0, 2}, []float64{0, 40}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pages := boxtest.RenderPages(t, tc.html)
			rows, positions := rowsOfPages(t, pages)
			if len(rows) != len(tc.rows) {
				t.Fatalf("got %d pages (rows %v), want rows %v", len(rows), rows, tc.rows)
			}
			for i := range rows {
				if rows[i] != tc.rows[i] {
					t.Errorf("rows per page = %v, want %v", rows, tc.rows)
					break
				}
			}
			if len(positions) != len(tc.positions) {
				t.Fatalf("row positions = %v, want %v", positions, tc.positions)
			}
			for i := range positions {
				expectFloat(t, "row position", positions[i], tc.positions[i])
			}
		})
	}
}

func TestTablePageBreaksInCell(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 120px }
        h1 { height: 30px}
        td { line-height: 40px }
        table { table-layout: fixed; width: 100% }
      </style>
      <h1>Dummy title</h1>
      <table>
        <tr><td>r1c1l1</td><td>r1c2l1</td></tr>
        <tr><td>r2c1l1</td><td style="break-inside: avoid">r2c2l1<br>r2c2l2</td></tr>
        <tr><td>r3c1l1</td><td>r3l1</td></tr>
      </table>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	// The first page holds the heading and the table wrapper.
	body := onlyChild(t, onlyChild(t, pages[0]))
	children := boxes.ChildrenOf(body)
	if len(children) != 2 {
		t.Fatalf("first page body has %d children, want heading and table wrapper", len(children))
	}
	group := onlyChild(t, onlyChild(t, children[1]))
	row := onlyChild(t, group)
	if got := len(boxes.ChildrenOf(row)); got != 2 {
		t.Errorf("first page row has %d cells, want 2", got)
	}

	_, table := tableWrapperOf(t, pages[1])
	rows := boxes.ChildrenOf(onlyChild(t, table))
	if len(rows) != 2 {
		t.Fatalf("second page has %d rows, want 2", len(rows))
	}
	if n1, n2 := len(boxes.ChildrenOf(rows[0])), len(boxes.ChildrenOf(rows[1])); n1 != 2 || n2 != 2 {
		t.Errorf("second page rows have %d and %d cells, want 2 and 2", n1, n2)
	}
}

// bodyOf returns the body box of a page.
func bodyOf(t testing.TB, page *boxes.PageBox) boxes.Box {
	t.Helper()
	return onlyChild(t, onlyChild(t, page))
}

// tableIn returns the table wrapper that is the only child of box, and the
// table it wraps.
func tableIn(t testing.TB, box boxes.Box) (wrapper, table boxes.Box) {
	t.Helper()
	wrapper = onlyChild(t, box)
	return wrapper, onlyChild(t, wrapper)
}

// cellsOfRow returns the cells of the only row of a table.
func cellsOfRow(t testing.TB, table boxes.Box) []boxes.Box {
	t.Helper()
	return boxes.ChildrenOf(onlyChild(t, onlyChild(t, table)))
}

// rowsOf returns the rows of the only row group of a table.
func rowsOf(t testing.TB, table boxes.Box) []boxes.Box {
	t.Helper()
	return boxes.ChildrenOf(onlyChild(t, table))
}

func TestLayoutTableAuto1(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <body style="width: 100px">
      <table style="border-spacing: 10px; margin: auto">
        <tr>
          <td><img src=pattern.png></td>
          <td><img src=pattern.png></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table wrapper width", wrapper.Base().Width.V, 38)
	expectFloat(t, "table wrapper margin left", wrapper.Base().MarginLeft.V, 31)
	expectFloat(t, "table wrapper margin right", wrapper.Base().MarginRight.V, 31)
	expectFloat(t, "table x", table.Base().PositionX, 31)
	expectFloat(t, "first cell x", cells[0].Base().PositionX, 41)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 4)
	expectFloat(t, "second cell x", cells[1].Base().PositionX, 55)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 4)
	expectFloat(t, "table width", table.Base().Width.V, 38)
}

func TestLayoutTableAutoSpacingAcrossSpannedColumns(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 10px">
        <tr><td colspan="3" style="padding: 0"><div style="width: 40px"></div></td></tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	cell := onlyChild(t, onlyChild(t, onlyChild(t, table)))
	expectFloat(t, "table wrapper width", wrapper.Base().Width.V, 60)
	expectFloat(t, "table width", table.Base().Width.V, 60)
	expectFloat(t, "cell width", cell.Base().Width.V, 40)
	expectFloat(t, "left spacing", cell.Base().PositionX-table.Base().PositionX, 10)
	expectFloat(t, "right spacing", table.Base().PositionX+table.Base().Width.V-cell.Base().PositionX-cell.Base().Width.V, 10)
}

func TestLayoutTableAuto2(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <body style="width: 50px">
      <table style="border-spacing: 1px; margin: 10%">
        <tr>
          <td style="border: 3px solid black"><img src=pattern.png></td>
          <td style="border: 3px solid black">
            <img src=pattern.png><img src=pattern.png>
          </td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first cell x", cells[0].Base().PositionX, 6)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 4)
	expectFloat(t, "second cell x", cells[1].Base().PositionX, 17)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 8)
	expectFloat(t, "table width", table.Base().Width.V, 27)
}

func TestLayoutTableAuto3(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 1px; margin: 5px; font-size: 0">
        <tr>
          <td></td>
          <td><img src=pattern.png><img src=pattern.png></td>
        </tr>
        <tr>
          <td>
            <img src=pattern.png>
            <img src=pattern.png>
            <img src=pattern.png>
          </td>
          <td><img src=pattern.png></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)
	td11, td12 := boxes.ChildrenOf(rows[0])[0], boxes.ChildrenOf(rows[0])[1]
	td21, td22 := boxes.ChildrenOf(rows[1])[0], boxes.ChildrenOf(rows[1])[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first column x", td11.Base().PositionX, 6)
	expectFloat(t, "first column x in second row", td21.Base().PositionX, 6)
	expectFloat(t, "first column width", td11.Base().Width.V, 12)
	expectFloat(t, "first column width in second row", td21.Base().Width.V, 12)
	expectFloat(t, "second column x", td12.Base().PositionX, 19)
	expectFloat(t, "second column x in second row", td22.Base().PositionX, 19)
	expectFloat(t, "second column width", td12.Base().Width.V, 8)
	expectFloat(t, "second column width in second row", td22.Base().Width.V, 8)
	expectFloat(t, "table width", table.Base().Width.V, 23)
}

func TestLayoutTableAuto4(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 1px; margin: 5px">
        <tr>
          <td style="border: 1px solid black"><img src=pattern.png></td>
          <td style="border: 2px solid black; padding: 1px">
            <img src=pattern.png>
          </td>
        </tr>
        <tr>
          <td style="border: 5px solid black"><img src=pattern.png></td>
          <td><img src=pattern.png></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)
	td11, td12 := boxes.ChildrenOf(rows[0])[0], boxes.ChildrenOf(rows[0])[1]
	td21, td22 := boxes.ChildrenOf(rows[1])[0], boxes.ChildrenOf(rows[1])[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first column x", td11.Base().PositionX, 6)
	expectFloat(t, "first column x in second row", td21.Base().PositionX, 6)
	expectFloat(t, "first column width", td11.Base().Width.V, 12)
	expectFloat(t, "first column width in second row", td21.Base().Width.V, 4)
	expectFloat(t, "second column x", td12.Base().PositionX, 21)
	expectFloat(t, "second column x in second row", td22.Base().PositionX, 21)
	expectFloat(t, "second column width", td12.Base().Width.V, 4)
	expectFloat(t, "second column width in second row", td22.Base().Width.V, 10)
	expectFloat(t, "table width", table.Base().Width.V, 27)
}

func TestLayoutTableAuto5(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 1000px; font-family: testfont">
        <tr>
          <td style="width: 40px">aa aa aa aa</td>
          <td style="width: 40px">aaaaaaaaaaa</td>
          <td>This will take the rest of the width</td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "table width", table.Base().Width.V, 1000)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 40)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 11*16)
	expectFloat(t, "third cell width", cells[2].Base().Width.V, 1000-40-11*16)
}

func TestLayoutTableAuto6(t *testing.T) {
	testutil.AssertNoLogs(t)
	// The preferred minimum width is 2 * 4 + 3 * 1 = 11.
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 100px 1000px; }
      </style>
      <table style="border-spacing: 1px; margin-right: 79px; font-size: 0">
        <tr>
          <td><img src=pattern.png></td>
          <td>
            <img src=pattern.png> <img src=pattern.png>
            <img src=pattern.png> <img src=pattern.png>
            <img src=pattern.png> <img src=pattern.png>
            <img src=pattern.png> <img src=pattern.png>
            <img src=pattern.png>
          </td>
        </tr>
        <tr>
          <td></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)
	td11, td12 := boxes.ChildrenOf(rows[0])[0], boxes.ChildrenOf(rows[0])[1]
	td21 := boxes.ChildrenOf(rows[1])[0]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 0)
	expectFloat(t, "first column x", td11.Base().PositionX, 1)
	expectFloat(t, "first column x in second row", td21.Base().PositionX, 1)
	expectFloat(t, "first column width", td11.Base().Width.V, 4)
	expectFloat(t, "first column width in second row", td21.Base().Width.V, 4)
	expectFloat(t, "second column x", td12.Base().PositionX, 6)
	expectFloat(t, "second column width", td12.Base().Width.V, 14)
	expectFloat(t, "table width", table.Base().Width.V, 21)
}

func TestLayoutTableAuto7(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 10px; margin: 5px">
        <colgroup>
          <col style="width: 20px" />
        </colgroup>
        <tr>
          <td></td>
          <td style="width: 40px">a</td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first cell x", cells[0].Base().PositionX, 15)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 20)
	expectFloat(t, "second cell x", cells[1].Base().PositionX, 45)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 40)
	expectFloat(t, "table width", table.Base().Width.V, 90)
}

func TestLayoutTableAuto8(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 10px; width: 120px; margin: 5px;
                    font-size: 0">
        <tr>
          <td style="width: 20px"><img src=pattern.png></td>
          <td><img src=pattern.png style="width: 40px"></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first cell x", cells[0].Base().PositionX, 15)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 20)
	expectFloat(t, "second cell x", cells[1].Base().PositionX, 45)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 70)
	expectFloat(t, "table width", table.Base().Width.V, 120)
}

func TestLayoutTableAuto9(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 10px; width: 120px; margin: 5px">
        <tr>
          <td style="width: 60px"></td>
          <td></td>
        </tr>
        <tr>
          <td style="width: 50px"></td>
          <td style="width: 30px"></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)
	td1, td2 := boxes.ChildrenOf(rows[0])[0], boxes.ChildrenOf(rows[0])[1]
	td3, td4 := boxes.ChildrenOf(rows[1])[0], boxes.ChildrenOf(rows[1])[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first cell x", td1.Base().PositionX, 15)
	expectFloat(t, "third cell x", td3.Base().PositionX, 15)
	expectFloat(t, "first cell width", td1.Base().Width.V, 60)
	expectFloat(t, "second cell width", td2.Base().Width.V, 30)
	expectFloat(t, "second cell x", td2.Base().PositionX, 85)
	expectFloat(t, "fourth cell x", td4.Base().PositionX, 85)
	expectFloat(t, "third cell width", td3.Base().Width.V, 60)
	expectFloat(t, "fourth cell width", td4.Base().Width.V, 30)
	expectFloat(t, "table width", table.Base().Width.V, 120)
}

func TestLayoutTableAuto10(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 0; width: 14px; margin: 10px">
        <colgroup>
          <col />
          <col style="width: 6px" />
        </colgroup>
        <tr>
          <td><img src=pattern.png><img src=pattern.png></td>
          <td style="width: 8px"></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 10)
	expectFloat(t, "first cell x", cells[0].Base().PositionX, 10)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 6)
	expectFloat(t, "second cell x", cells[1].Base().PositionX, 16)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 8)
	expectFloat(t, "table width", table.Base().Width.V, 14)
}

func TestLayoutTableAuto11(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 0">
        <tr>
          <td style="width: 10px"></td>
          <td colspan="3"></td>
        </tr>
        <tr>
          <td colspan="2" style="width: 22px"></td>
          <td style="width: 8px"></td>
          <td style="width: 8px"></td>
        </tr>
        <tr>
          <td></td>
          <td></td>
          <td colspan="2"></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)
	r1, r2, r3 := boxes.ChildrenOf(rows[0]), boxes.ChildrenOf(rows[1]), boxes.ChildrenOf(rows[2])
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 0)
	expectFloat(t, "cell 1.1 width", r1[0].Base().Width.V, 10)
	expectFloat(t, "cell 1.2 width", r1[1].Base().Width.V, 28)
	expectFloat(t, "cell 2.1 width", r2[0].Base().Width.V, 22)
	expectFloat(t, "cell 2.2 width", r2[1].Base().Width.V, 8)
	expectFloat(t, "cell 2.3 width", r2[2].Base().Width.V, 8)
	expectFloat(t, "cell 3.1 width", r3[0].Base().Width.V, 10)
	expectFloat(t, "cell 3.2 width", r3[1].Base().Width.V, 12)
	expectFloat(t, "cell 3.3 width", r3[2].Base().Width.V, 16)
	expectFloat(t, "table width", table.Base().Width.V, 38)
}

func TestLayoutTableAuto12(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 10px">
        <tr>
          <td style="width: 10px"></td>
          <td colspan="3"></td>
        </tr>
        <tr>
          <td colspan="2" style="width: 32px"></td>
          <td style="width: 8px"></td>
          <td style="width: 8px"></td>
        </tr>
        <tr>
          <td></td>
          <td></td>
          <td colspan="2"></td>
        </tr>
      </table>
    `)
	wrapper, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)
	r1, r2, r3 := boxes.ChildrenOf(rows[0]), boxes.ChildrenOf(rows[1]), boxes.ChildrenOf(rows[2])
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 0)
	expectFloat(t, "cell 1.1 width", r1[0].Base().Width.V, 10)
	expectFloat(t, "cell 1.2 width", r1[1].Base().Width.V, 48)
	expectFloat(t, "cell 2.1 width", r2[0].Base().Width.V, 32)
	expectFloat(t, "cell 2.2 width", r2[1].Base().Width.V, 8)
	expectFloat(t, "cell 2.3 width", r2[2].Base().Width.V, 8)
	expectFloat(t, "cell 3.1 width", r3[0].Base().Width.V, 10)
	expectFloat(t, "cell 3.2 width", r3[1].Base().Width.V, 12)
	expectFloat(t, "cell 3.3 width", r3[2].Base().Width.V, 26)
	expectFloat(t, "table width", table.Base().Width.V, 88)
}

func TestLayoutTableAuto13(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 30px">
        <tr>
          <td colspan=2></td>
          <td></td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 20)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 10)
	expectFloat(t, "table width", table.Base().Width.V, 30)
}

func TestLayoutTableAuto14(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 20px">
        <col />
        <col />
        <tr>
          <td></td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "cell width", cells[0].Base().Width.V, 20)
	expectFloat(t, "table width", table.Base().Width.V, 20)
}

func TestLayoutTableAuto15(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 20px">
        <col />
        <col />
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	groups := table.(*boxes.TableBox).ColumnGroups
	if len(groups) != 1 || len(groups[0].Children) != 2 {
		t.Fatalf("column groups = %d, want one group with two columns", len(groups))
	}
	first := groups[0].Children[0].(*boxes.TableColumnBox)
	second := groups[0].Children[1].(*boxes.TableColumnBox)
	expectFloat(t, "first column width", first.Width.V, 0)
	expectFloat(t, "second column width", second.Width.V, 0)
}

// findBox returns the first box, in document order, that match accepts.
func findBox(root boxes.Box, match func(boxes.Box) bool) boxes.Box {
	if placeholder, ok := root.(*boxes.AbsolutePlaceholder); ok {
		return findBox(placeholder.Box, match)
	}
	if match(root) {
		return root
	}
	for _, child := range boxes.ChildrenOf(root) {
		if found := findBox(child, match); found != nil {
			return found
		}
	}
	return nil
}

// wrapperAndTable returns the first table wrapper of a page and the table it
// wraps, failing the test when there is none.
func wrapperAndTable(t testing.TB, page *boxes.PageBox) (wrapper, table boxes.Box) {
	t.Helper()
	wrapper = findBox(page, func(b boxes.Box) bool { return b.Base().IsTableWrapper })
	if wrapper == nil {
		t.Fatal("no table wrapper in page")
	}
	wrapped := boxes.GetWrappedTable(wrapper)
	if wrapped == nil {
		t.Fatal("table wrapper without a table")
	}
	return wrapper, wrapped
}

// tagged returns the first box generated by the element with the tag.
func tagged(t testing.TB, page *boxes.PageBox, tag string) boxes.Box {
	t.Helper()
	box := findBox(page, func(b boxes.Box) bool { return b.Base().ElementTag == tag })
	if box == nil {
		t.Fatalf("no %s box in page", tag)
	}
	return box
}

func TestLayoutTableAuto16(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 30px; position: absolute">
        <tr>
          <td colspan=2></td>
          <td></td>
        </tr>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 20)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 10)
	expectFloat(t, "table width", table.Base().Width.V, 30)
}

func TestLayoutTableAuto17(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        /* Do not apply: */
        colgroup, col, tbody, tr, td { margin: 1000px }
      </style>
      <table style="border-collapse: collapse; border: 10px solid;
                    /* ignored with collapsed borders: */
                    border-spacing: 10000px; padding: 1000px">
        <colgroup>
          <col style="width: 30px" />
        </colgroup>
        <tbody>
          <tr>
            <td style="padding: 2px"></td>
            <td style="width: 34px; padding: 10px; border: 2px solid"></td>
          </tr>
        </tbody>
      </table>
    `)
	wrapper, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	td1, td2 := cells[0], cells[1]
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 0)
	// Half of the collapsed 10px border.
	expectFloat(t, "table left border", table.Base().BorderLeftWidth, 5)
	expectFloat(t, "first cell x", td1.Base().PositionX, 5)
	expectFloat(t, "first cell margin width", td1.Base().MarginWidth(), 30)
	expectFloat(t, "first cell width", td1.Base().Width.V, 20)
	expectFloat(t, "second cell x", td2.Base().PositionX, 35)
	expectFloat(t, "second cell width", td2.Base().Width.V, 34)
	expectFloat(t, "second cell margin width", td2.Base().MarginWidth(), 60)
	expectFloat(t, "table width", table.Base().Width.V, 90)
	expectFloat(t, "table margin width", table.Base().MarginWidth(), 100)
}

func TestLayoutTableAuto18(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 200px">
        <colgroup>
          <col style="width: 70%" />
          <col style="width: 30%" />
        </colgroup>
        <tbody>
          <tr>
            <td>a</td>
            <td>abc</td>
          </tr>
        </tbody>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 140)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 60)
	expectFloat(t, "table width", table.Base().Width.V, 200)
}

func TestLayoutTableAuto19(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 200px">
        <colgroup style="width: 100px">
          <col />
          <col />
        </colgroup>
        <col style="width: 100px" />
        <tbody>
          <tr>
            <td>a</td>
            <td>a</td>
            <td>abc</td>
          </tr>
        </tbody>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 100)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 100)
	expectFloat(t, "third cell width", cells[2].Base().Width.V, 100)
	expectFloat(t, "table width", table.Base().Width.V, 300)
}

func TestLayoutTableAuto20(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 200px">
        <colgroup>
          <col style="width: 50px" />
          <col style="width: 30px" />
          <col />
        </colgroup>
        <tbody>
          <tr>
            <td>a</td>
            <td>a</td>
            <td>abc</td>
          </tr>
        </tbody>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 50)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 30)
	expectFloat(t, "third cell width", cells[2].Base().Width.V, 120)
	expectFloat(t, "table width", table.Base().Width.V, 200)
}

func TestLayoutTableAuto21(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 500px">
        <colgroup style="width: 100px">
          <col />
          <col />
        </colgroup>
        <colgroup style="width: 30%">
          <col />
          <col />
        </colgroup>
        <tbody>
          <tr>
            <td>a</td>
            <td>a</td>
            <td>abc</td>
            <td>abc</td>
          </tr>
        </tbody>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 100)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 100)
	expectFloat(t, "third cell width", cells[2].Base().Width.V, 150)
	expectFloat(t, "fourth cell width", cells[3].Base().Width.V, 150)
	expectFloat(t, "table width", table.Base().Width.V, 500)
}

func TestLayoutTableAuto22(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table>
        <colgroup style="width: 10%">
          <col />
          <col />
        </colgroup>
        <colgroup style="width: 200px">
          <col />
          <col />
        </colgroup>
        <tbody>
          <tr>
            <td>a a</td>
            <td>a b</td>
            <td>a c</td>
            <td>a d</td>
          </tr>
        </tbody>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 50)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 50)
	expectFloat(t, "third cell width", cells[2].Base().Width.V, 200)
	expectFloat(t, "fourth cell width", cells[3].Base().Width.V, 200)
	expectFloat(t, "table width", table.Base().Width.V, 500)
}

func TestLayoutTableAuto23(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 200px">
        <colgroup style="width: 20%">
          <col />
          <col />
        </colgroup>
        <tbody>
          <tr>
            <td>a</td>
            <td>a</td>
          </tr>
        </tbody>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 100)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 100)
	expectFloat(t, "table width", table.Base().Width.V, 200)
}

func TestLayoutTableAuto24(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 200px">
        <colgroup>
          <col style="width: 70%" />
          <col />
        </colgroup>
        <tbody>
          <tr>
            <td>a</td>
            <td style="width: 60px">abc</td>
          </tr>
        </tbody>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 140)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 60)
	expectFloat(t, "table width", table.Base().Width.V, 200)
}

func TestLayoutTableAuto25(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="width: 400px">
        <table style="width: 50%">
          <colgroup>
            <col style="width: 70%" />
            <col />
          </colgroup>
          <tbody>
            <tr>
              <td>a</td>
              <td style="width: 30%">abc</td>
            </tr>
          </tbody>
        </table>
      </div>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 140)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 60)
	expectFloat(t, "table width", table.Base().Width.V, 200)
}

func TestLayoutTableAutoCellWiderThanMaxWidthRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="max-width: 300px">
        <td style="width: 400px"></td>
      </table>
    `)
}

func TestLayoutTableAutoCellWiderThanWidthRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="width: 300px">
        <td style="width: 400px"></td>
      </table>
    `)
}

func TestLayoutTableAutoCellWiderThanWidthAndMaxWidthRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="width: 300px; max-width: 350px">
        <td style="width: 400px"></td>
      </table>
    `)
}

func TestLayoutTableAutoPaddedCellWiderThanWidthAndMaxWidthRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="width: 300px; max-width: 350px">
        <td style="padding: 50px">
          <div style="width: 300px"></div>
        </td>
      </table>
    `)
}

func TestLayoutTableAutoCellWiderThanMaxWidthWithMarginRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="max-width: 300px; margin: 100px">
        <td style="width: 400px"></td>
      </table>
    `)
}

func TestLayoutTableAutoSpacingNarrowerThanColumnRenders(t *testing.T) {
	// Column widths are smaller than the table width, which is smaller than
	// the column widths plus the spacing.
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="width: 300px; border-spacing: 2px">
        <td style="width: 299px"></td>
      </table>
    `)
}

func TestLayoutTableAutoWideCellInWideTableMargin(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 400px; margin: 100px">
        <td style="width: 500px"></td>
      </table>
    `)
	wrapper, _ := wrapperAndTable(t, pages[0])
	expectFloat(t, "table wrapper margin width", wrapper.Base().MarginWidth(), 600)
}

func TestLayoutTableAutoFloatedMinWidthTable(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="float: left">
        <table style="min-width: 400px; margin: 100px">
          <td></td>
        </table>
      </div>
    `)
	div := tagged(t, pages[0], "div")
	wrapper, _ := wrapperAndTable(t, pages[0])
	expectFloat(t, "div margin width", div.Base().MarginWidth(), 600)
	expectFloat(t, "table wrapper margin width", wrapper.Base().MarginWidth(), 600)
}

func TestLayoutTableAutoFloatedEmptyMinWidthTable(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="float: left">
        <table style="min-width: 400px; margin: 100px"></table>
      </div>
    `)
	div := tagged(t, pages[0], "div")
	wrapper, _ := wrapperAndTable(t, pages[0])
	expectFloat(t, "div margin width", div.Base().MarginWidth(), 600)
	expectFloat(t, "table wrapper margin width", wrapper.Base().MarginWidth(), 600)
}

func TestLayoutTableAutoFloatedEmptyFixedWidthTableCountsMargins(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="float: left">
        <table style="width: 100px; margin: 10px"></table>
      </div>
    `)
	div := tagged(t, pages[0], "div")
	wrapper, table := wrapperAndTable(t, pages[0])
	expectFloat(t, "div width", div.Base().Width.V, 120)
	expectFloat(t, "table wrapper margin width", wrapper.Base().MarginWidth(), 120)
	expectFloat(t, "table width", table.Base().Width.V, 100)
}

func TestLayoutTableAutoEmptyTableKeepsBorderSpacingHeight(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 10px"><tr></tr></table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	expectFloat(t, "table width", table.Base().Width.V, 0)
	expectFloat(t, "table height", table.Base().Height.V, 10)
}

func TestLayoutTableAutoEmptyTableIgnoresRowHeights(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 10px"><tr style="height: 30px"></tr></table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	expectFloat(t, "table height", table.Base().Height.V, 10)
}

func TestLayoutTableAutoFloatedMaxWidthTableWithWideCell(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="float: left">
        <table style="max-width: 300px; margin: 100px">
          <td style="width: 400px"></td>
        </table>
      </div>
    `)
	div := tagged(t, pages[0], "div")
	wrapper, _ := wrapperAndTable(t, pages[0])
	expectFloat(t, "div margin width", div.Base().MarginWidth(), 600)
	expectFloat(t, "table wrapper margin width", wrapper.Base().MarginWidth(), 600)
}

func TestLayoutTableAutoCellWithoutRowRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table>
        <td style="width: 50%">
      </table>
    `)
}

func TestLayoutTableAutoNestedTableWithMinWidthRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table>
        <tr>
          <td>
            <table>
              <tr>
                <th>Test</th>
              </tr>
              <tr>
                <td style="min-width: 100%;"></td>
                <td style="width: 48px;"></td>
              </tr>
            </table>
          </td>
        </tr>
      </table>
    `)
}

func TestLayoutTableAutoNestedTableWithPercentageCellRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table>
        <tr>
          <td>
            <table>
              <tr>
                <td style="width: 100%;"></td>
                <td style="width: 48px;">
                  <img src="icon.png">
                </td>
              </tr>
            </table>
          </td>
        </tr>
      </table>
    `)
}

func TestLayoutTableAutoNestedInlineTableWithPercentageCellRenders(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table>
        <tr>
          <td>
            <table style="display: inline-table">
              <tr>
                <td style="width: 100%;"></td>
                <td></td>
              </tr>
            </table>
          </td>
        </tr>
      </table>
    `)
}

func TestLayoutTableAutoWhiteSpaceNowrapShrinkToFit(t *testing.T) {
	// white-space is used for the shrink-to-fit algorithm.
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="width: 0">
        <td style="font-family: testfont; white-space: nowrap">a a</td>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	expectFloat(t, "table width", table.Base().Width.V, 16*3)
}

func TestLayoutTableAutoPercentageCellInAutoWidthTable(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="width: 100px">
        <table>
          <tbody>
            <tr>
              <td>a a a a a a a a</td>
              <td style="width: 30%">a a a a a a a a</td>
            </tr>
          </tbody>
        </table>
      </div>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 70)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 30)
	expectFloat(t, "table width", table.Base().Width.V, 100)
}

func TestLayoutTableAutoPixelCellWinsOverPercentageCell(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="font-family: testfont">
        <tbody>
            <tr>
              <td style="width: 70px">aaa</td>
              <td style="width: 25%">aaa</td>
            </tr>
        </tbody>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	// The percentage column is set to its max-content width, and the pixel
	// constraint of the other column is ignored.
	expectFloat(t, "pixel cell width", cells[0].Base().Width.V, 16*3*3)
	expectFloat(t, "percentage cell width", cells[1].Base().Width.V, 16*3)
	expectFloat(t, "table width", table.Base().Width.V, 16*3*4)
}

func TestLayoutTableAutoColspanPercentageCell(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="width: 100px">
        <table>
          <tbody>
            <tr>
              <td>a a a a a a a a</td>
              <td style="width: 30%" colspan=2>a a a a a a a a</td>
              <td>a a a a a a a a</td>
            </tr>
          </tbody>
        </table>
      </div>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 35)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 30)
	expectFloat(t, "third cell width", cells[2].Base().Width.V, 35)
	expectFloat(t, "table width", table.Base().Width.V, 100)
}

func TestLayoutTableAutoPercentagesOnNormalAndColspanCells(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="width: 100px">
        <table>
          <tbody>
            <tr>
              <td>a a a a a a a a</td>
              <td style="width: 30%" colspan=2>a a a a a a a a</td>
              <td>a a a a a a a a</td>
              <td style="width: 40%">a a a a a a a a</td>
              <td>a a a a a a a a</td>
            </tr>
          </tbody>
        </table>
      </div>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 10)
	expectFloat(t, "colspan cell width", cells[1].Base().Width.V, 30)
	expectFloat(t, "third cell width", cells[2].Base().Width.V, 10)
	expectFloat(t, "fourth cell width", cells[3].Base().Width.V, 40)
	expectFloat(t, "fifth cell width", cells[4].Base().Width.V, 10)
	expectFloat(t, "table width", table.Base().Width.V, 100)
}

func TestLayoutTableAutoPercentagesOnMultipleRows(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="width: 1000px">
        <table>
          <tbody>
            <tr>
              <td>a a a a a a a a</td>
              <td style="width: 30%">a a a a a a a a</td>
              <td>a a a a a a a a</td>
              <td style="width: 40%">a a a a a a a a</td>
              <td>a a a a a a a a</td>
            </tr>
            <tr>
              <td style="width: 31%" colspan=2>a a a a a a a a</td>
              <td>a a a a a a a a</td>
              <td style="width: 42%" colspan=2>a a a a a a a a</td>
            </tr>
          </tbody>
        </table>
      </div>
    `)
	_, table := wrapperAndTable(t, pages[0])
	rows := rowsOf(t, table)
	r1, r2 := boxes.ChildrenOf(rows[0]), boxes.ChildrenOf(rows[1])
	expectFloat(t, "row 1 cell 1 width", r1[0].Base().Width.V, 10)
	expectFloat(t, "row 1 cell 2 width", r1[1].Base().Width.V, 300)
	expectFloat(t, "row 1 cell 3 width", r1[2].Base().Width.V, 270)
	expectFloat(t, "row 1 cell 4 width", r1[3].Base().Width.V, 400)
	expectFloat(t, "row 1 cell 5 width", r1[4].Base().Width.V, 20)
	expectFloat(t, "row 2 cell 1 width", r2[0].Base().Width.V, 310)
	expectFloat(t, "row 2 cell 2 width", r2[1].Base().Width.V, 270)
	expectFloat(t, "row 2 cell 3 width", r2[2].Base().Width.V, 420)
	expectFloat(t, "table width", table.Base().Width.V, 1000)
}

func TestLayoutTableAutoPercentageColspanUsesColumnMaxContent(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="width: 200px; font-family: testfont">
        <table>
          <tr>
            <td colspan=2 style="width: 50%">a</td>
          </tr>
          <tr>
            <td>a a a a a a a a</td>
            <td>a</td>
          </tr>
        </table>
      </div>
    `)
	_, table := wrapperAndTable(t, pages[0])
	rows := rowsOf(t, table)
	r2 := boxes.ChildrenOf(rows[1])
	expectFloat(t, "first column cell width", r2[0].Base().Width.V, 178.359375)
	expectFloat(t, "second column cell width", r2[1].Base().Width.V, 21.640625)
}

func TestLayoutTableAutoAbsoluteDivWithTable(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="position: absolute">
        <table style="margin: 50px; border: 20px solid black">
          <tr>
            <td style="width: 200px; height: 200px"></td>
          </tr>
        </table>
      </div>
    `)
	div := tagged(t, pages[0], "div")
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "cell width", cells[0].Base().Width.V, 200)
	expectFloat(t, "table width", table.Base().Width.V, 200)
	expectFloat(t, "div width", div.Base().Width.V, 340)
}

func TestLayoutTableAutoColspanCellWithFontWidth(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="font-family: testfont">
        <tr>
          <td colspan=5>aaa</td>
        </tr>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "cell width", cells[0].Base().Width.V, 48)
}

func TestLayoutTableAutoCollapsedColspanCellWithSpacing(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="font-family: testfont; border-spacing: 100px;
                    border-collapse: collapse">
        <tr>
          <td colspan=5>aaa</td>
        </tr>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	expectFloat(t, "cell width", cells[0].Base().Width.V, 48)
}

func TestLayoutTableAutoSeparatedColspanCellWithSpacing(t *testing.T) {
	t.Skip("not supported: the width of a spanning cell with separated borders and spacing is not distributed across its columns")
}

func TestLayoutTableAutoRowsOfSpanningCellsWithSpacing(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="font-family: testfont; border-spacing: 5px">
       <tr><td>a</td><td>a</td><td>a</td><td>a</td><td>a</td></tr>
       <tr>
         <td colspan='5'>aaa aaa aaa aaa</td>
       </tr>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	rows := rowsOf(t, table)
	for _, td := range boxes.ChildrenOf(rows[0]) {
		// (15 * font-size - 4 * spacing) / 5
		expectFloat(t, "column cell width", td.Base().Width.V, 44)
	}
	expectFloat(t, "spanning cell width", boxes.ChildrenOf(rows[1])[0].Base().Width.V, 240)
}

func TestLayoutTableAutoPercentagesNearRoundingLimit(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="font-family: testfont; width: 100px">
        <tr>
          <td style="width: 29.9999%">a</td>
          <td style="width: 70%">a</td>
        </tr>
      </table>
    `)
	_, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	if d := cells[0].Base().Width.V - 30; d >= 0.1 || d <= -0.1 {
		t.Errorf("first cell width = %g, want about 30", cells[0].Base().Width.V)
	}
	if d := cells[1].Base().Width.V - 70; d >= 0.1 || d <= -0.1 {
		t.Errorf("second cell width = %g, want about 70", cells[1].Base().Width.V)
	}
}

// nestedTablesSource returns a document with tables nested depth times, each
// one in the only cell of the table around it.
func nestedTablesSource(depth int) string {
	var b strings.Builder
	for range depth {
		b.WriteString("<table><tr><td>")
	}
	b.WriteString("a")
	for range depth {
		b.WriteString("</td></tr></table>")
	}
	return b.String()
}

func TestLayoutNestedTablesStayFast(t *testing.T) {
	testutil.AssertNoLogs(t)
	start := time.Now()
	boxtest.RenderPages(t, nestedTablesSource(18))
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("laying out 18 nested tables took %v, want under 1s", elapsed)
	}
}

func BenchmarkLayoutNestedTablesDepth12(b *testing.B) {
	source := nestedTablesSource(12)
	for range b.N {
		boxtest.RenderPages(b, source)
	}
}

func TestLayoutTableAutoImageAndInlineContentInSmallPage(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 20px }
      </style>
      <table style="font-family: testfont; border-spacing: 1px;
                    font-size: 2px; line-height: 1">
        <tr>
          <td><img src=pattern.png></td>
          <td>
            <span>foo</span>,
            <span>foo</span>,
            <span>foo</span>
          </td>
        </tr>
      </table>
    `)
	wrapper, table := wrapperAndTable(t, pages[0])
	cells := cellsOfRow(t, table)
	td1, td2 := cells[0], cells[1]
	expectFloat(t, "table width", table.Base().Width.V, 20)
	expectFloat(t, "table wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 0)
	expectFloat(t, "first cell x", td1.Base().PositionX, 1)
	expectFloat(t, "first cell width", td1.Base().Width.V, 4)
	expectFloat(t, "second cell x", td2.Base().PositionX, td1.Base().Width.V+2)
	expectFloat(t, "second cell width", td2.Base().Width.V, table.Base().Width.V-td1.Base().Width.V-3)
	expectFloat(t, "second cell height", td2.Base().Height.V, 3*2)
}

func TestTableVerticalAlignFloat(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 100px 400px }
        td { width: 50px; height: 100px; line-height: 0 }
      </style>
      <table>
        <tr>
          <td style="vertical-align: middle">
            <div style="float: left; height: 20px; width: 20px"></div>
            <div style="display: inline-block; height: 30px; width: 30px"></div>
          </td>
          <td style="vertical-align: bottom">
            <div style="display: inline-block; height: 30px; width: 30px"></div>
            <div style="float: right; height: 20px; width: 20px"></div>
          </td>
        </tr>
        <tr>
          <td style="vertical-align: middle">
            <div style="float: left; height: 20px; width: 20px"></div>
            <div style="display: inline-block; height: 10px; width: 10px"></div>
          </td>
          <td style="vertical-align: bottom">
            <div style="display: inline-block; height: 10px; width: 10px"></div>
            <div style="float: right; height: 20px; width: 20px"></div>
          </td>
        </tr>
        <tr>
          <td style="vertical-align: middle">
            <div style="display: inline-block; height: 10px; width: 10px"></div>
          </td>
          <td style="vertical-align: bottom">
            <div style="display: inline-block; height: 10px; width: 10px"></div>
          </td>
        </tr>
        <tr>
          <td style="vertical-align: middle">
            <div style="float: left; height: 20px; width: 20px"></div>
          </td>
          <td style="vertical-align: bottom">
            <div style="float: right; height: 20px; width: 20px"></div>
          </td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)

	// Row 1: the float and the inline-block of the first cell are vertically
	// centred, and those of the second cell sit at the bottom.
	td := boxes.ChildrenOf(rows[0])
	cell := boxes.ChildrenOf(td[0])
	expectFloat(t, "row 1 float x", cell[0].Base().PositionX, 0)
	expectFloat(t, "row 1 float y", cell[0].Base().PositionY, (100-30)/2)
	inlineBlock := boxes.ChildrenOf(boxes.ChildrenOf(cell[1])[0])[0]
	expectFloat(t, "row 1 inline block x", inlineBlock.Base().PositionX, 20)
	expectFloat(t, "row 1 inline block y", inlineBlock.Base().PositionY, (100-30)/2)
	line := boxes.ChildrenOf(td[1])
	if len(line) != 1 {
		t.Fatalf("bottom cell has %d children, want one line box", len(line))
	}
	parts := boxes.ChildrenOf(line[0])
	expectFloat(t, "row 1 bottom inline block x", parts[0].Base().PositionX, 50)
	expectFloat(t, "row 1 bottom inline block y", parts[0].Base().PositionY, 100-30)
	expectFloat(t, "row 1 bottom float x", parts[2].Base().PositionX, 80)
	expectFloat(t, "row 1 bottom float y", parts[2].Base().PositionY, 100-30)

	// Row 2.
	td = boxes.ChildrenOf(rows[1])
	cell = boxes.ChildrenOf(td[0])
	expectFloat(t, "row 2 float x", cell[0].Base().PositionX, 0)
	expectFloat(t, "row 2 float y", cell[0].Base().PositionY, 100+(100-20)/2)
	inlineBlock = boxes.ChildrenOf(boxes.ChildrenOf(cell[1])[0])[0]
	expectFloat(t, "row 2 inline block x", inlineBlock.Base().PositionX, 20)
	expectFloat(t, "row 2 inline block y", inlineBlock.Base().PositionY, 100+(100-20)/2)
	line = boxes.ChildrenOf(td[1])
	parts = boxes.ChildrenOf(line[0])
	expectFloat(t, "row 2 bottom inline block x", parts[0].Base().PositionX, 50)
	expectFloat(t, "row 2 bottom inline block y", parts[0].Base().PositionY, 100+(100-20))
	expectFloat(t, "row 2 bottom float x", parts[2].Base().PositionX, 80)
	expectFloat(t, "row 2 bottom float y", parts[2].Base().PositionY, 100+(100-20))

	// Row 3: a lone inline-block in each cell.
	td = boxes.ChildrenOf(rows[2])
	parts = boxes.ChildrenOf(boxes.ChildrenOf(td[0])[0])
	expectFloat(t, "row 3 inline block x", parts[0].Base().PositionX, 0)
	expectFloat(t, "row 3 inline block y", parts[0].Base().PositionY, 200+(100-10)/2)
	bottom := boxes.ChildrenOf(td[1])[0]
	expectFloat(t, "row 3 bottom block x", bottom.Base().PositionX, 50)
	expectFloat(t, "row 3 bottom block y", bottom.Base().PositionY, 200+(100-10))

	// Row 4: a lone float in each cell.
	td = boxes.ChildrenOf(rows[3])
	expectFloat(t, "row 4 float x", boxes.ChildrenOf(td[0])[0].Base().PositionX, 0)
	expectFloat(t, "row 4 float y", boxes.ChildrenOf(td[0])[0].Base().PositionY, 300+(100-20)/2)
	expectFloat(t, "row 4 bottom float x", boxes.ChildrenOf(td[1])[0].Base().PositionX, 80)
	expectFloat(t, "row 4 bottom float y", boxes.ChildrenOf(td[1])[0].Base().PositionY, 300+(100-20))
}

func TestTableRowHeight2(t *testing.T) {
	// A cell box cannot extend beyond the last row box of a table.
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="border-spacing: 0">
        <tr style="height: 10px">
          <td rowspan=5></td>
          <td></td>
        </tr>
        <tr style="height: 10px">
          <td></td>
        </tr>
      </table>
    `)
}

func TestTableRowHeight3(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 0; font-family: testfont;
                    line-height: 20px">
        <tr><td>Table</td><td rowspan="2"></td></tr>
        <tr></tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	expectFloat(t, "table height", table.Base().Height.V, 20)
	rowGroup := onlyChild(t, table)
	expectFloat(t, "row group height", rowGroup.Base().Height.V, 20)
	rows := boxes.ChildrenOf(rowGroup)
	expectFloat(t, "first row height", rows[0].Base().Height.V, 20)
	expectFloat(t, "second row height", rows[1].Base().Height.V, 0)
}

func TestTableRowHeight4(t *testing.T) {
	// A row cannot be shorter than the border-height of its tallest cell.
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="border-spacing: 0;">
        <tr style="height: 4px;">
          <td style="border: 1px solid; padding: 5px;"></td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	expectFloat(t, "row group height", onlyChild(t, table).Base().Height.V, 12)
}

func TestTableCaptionMarginTop(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        table { margin: 20px; }
        caption, h1, h2 { margin: 20px; height: 10px }
        td { height: 10px }
      </style>
      <h1></h1>
      <table>
        <caption></caption>
        <tr>
          <td></td>
        </tr>
      </table>
      <h2></h2>
    `)
	body := bodyOf(t, pages[0])
	kids := boxes.ChildrenOf(body)
	if len(kids) != 3 {
		t.Fatalf("body has %d children, want 3", len(kids))
	}
	h1, wrapper, h2 := kids[0], kids[1], kids[2]
	captionAndTable := boxes.ChildrenOf(wrapper)
	caption, table := captionAndTable[0], captionAndTable[1]
	tbody := onlyChild(t, table)
	expectPoint(t, "h1 content box", h1, 20, 20)
	expectPoint(t, "wrapper content box", wrapper, 20, 50)
	expectPoint(t, "caption content box", caption, 40, 70)
	expectPoint(t, "tbody content box", tbody, 20, 100)
	expectPoint(t, "h2 content box", h2, 20, 130)
}

func TestTableCaptionMarginBottom(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        table { margin: 20px; }
        caption, h1, h2 { margin: 20px; height: 10px; caption-side: bottom }
        td { height: 10px }
      </style>
      <h1></h1>
      <table>
        <caption></caption>
        <tr>
          <td></td>
        </tr>
      </table>
      <h2></h2>
    `)
	body := bodyOf(t, pages[0])
	kids := boxes.ChildrenOf(body)
	if len(kids) != 3 {
		t.Fatalf("body has %d children, want 3", len(kids))
	}
	h1, wrapper, h2 := kids[0], kids[1], kids[2]
	tableAndCaption := boxes.ChildrenOf(wrapper)
	table, caption := tableAndCaption[0], tableAndCaption[1]
	tbody := onlyChild(t, table)
	expectPoint(t, "h1 content box", h1, 20, 20)
	expectPoint(t, "wrapper content box", wrapper, 20, 50)
	expectPoint(t, "tbody content box", tbody, 20, 50)
	expectPoint(t, "caption content box", caption, 40, 80)
	expectPoint(t, "h2 content box", h2, 20, 130)
}

// expectPoint fails the test when the content box of a box is not at (x, y).
func expectPoint(t testing.TB, name string, box boxes.Box, x, y float64) {
	t.Helper()
	expectFloat(t, name+" x", box.Base().ContentBoxX(), x)
	expectFloat(t, name+" y", box.Base().ContentBoxY(), y)
}

func TestTableBadIntTdThSpan(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table>
        <tr>
          <td colspan="bad"></td>
          <td rowspan="23.4"></td>
        </tr>
        <tr>
          <th colspan="x" rowspan="-2"></th>
          <th></th>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)
	row1, row2 := boxes.ChildrenOf(rows[0]), boxes.ChildrenOf(rows[1])
	td1, td2 := row1[0].(*boxes.TableCellBox), row1[1].(*boxes.TableCellBox)
	// colspan="bad" falls back to 1.
	if td1.ColSpan != 1 {
		t.Errorf("colspan = %d, want 1", td1.ColSpan)
	}
	expectFloat(t, "first cell width", td1.Width.V, td2.Width.V)
	// rowspan="23.4" is read as 23, then clamped to the rows of the group.
	if td2.RowSpan != 2 {
		t.Errorf("rowspan = %d, want 2", td2.RowSpan)
	}
	th1 := row2[0].(*boxes.TableCellBox)
	if th1.ColSpan != 1 {
		t.Errorf("colspan of th = %d, want 1", th1.ColSpan)
	}
	expectFloat(t, "second row first cell width", th1.Width.V, row2[1].Base().Width.V)
}

func TestTableBadIntColSpan(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table>
        <colgroup>
          <col span="bad" style="width:25px" />
        </colgroup>
        <tr>
          <td>a</td>
          <td>a</td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 25)
}

func TestTableBadIntColgroupSpan(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table>
        <colgroup span="bad" style="width:25px">
          <col />
        </colgroup>
        <tr>
          <td>a</td>
          <td>a</td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 25)
}

func TestTableIntWithTrailingTextTdThSpan(t *testing.T) {
	// Browsers ignore text after digits in HTML integer attributes.
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table>
        <tr>
          <td colspan="100%">a</td>
        </tr>
        <tr>
          <td rowspan="2px">a</td>
          <td>a</td>
        </tr>
        <tr>
          <td>a</td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	rows := rowsOf(t, table)
	td1 := boxes.ChildrenOf(rows[0])[0].(*boxes.TableCellBox)
	if td1.ColSpan != 100 {
		t.Errorf("colspan = %d, want 100", td1.ColSpan)
	}
	td2 := boxes.ChildrenOf(rows[1])[0].(*boxes.TableCellBox)
	if td2.RowSpan != 2 {
		t.Errorf("rowspan = %d, want 2", td2.RowSpan)
	}
}

func TestTableIntWithTrailingTextColSpan(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table>
        <colgroup>
          <col span="2px" style="width:25px" />
        </colgroup>
        <tr>
          <td>a</td>
          <td>a</td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	// The span applies the width to both columns.
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 25)
	expectFloat(t, "second cell width", cells[1].Base().Width.V, 25)
}

func TestTableColspanRoundingError(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="width:136.66666666666487px">
        <tr>
          <th style="width:40%"></th>
          <th colspan="2"><div style="width:82px"></span></th>
        </tr>
        <tr>
          <th style="width:40%"></th>
          <th><div style="width:12px"></div></th>
          <th><span style="display:inline-block;width:8px"></span><span
                    style="display:inline-block;width:8px"></span></th>
        </tr>
      </table>
    `)
}

func TestTableDifferentDisplay(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="font-size: 1px">
        <colgroup style="display: block"><div>a</div></colgroup>
        <col style="display: block"><div>a</div></col>
        <tr style="display: block"><div>a</div></tr>
        <td style="display: block"><div>a</div></td>
        <th style="display: block"><div>a</div></th>
        <thead>
          <colgroup style="display: block"><div>a</div></colgroup>
          <col style="display: block"><div>a</div></col>
          <tr style="display: block"><div>a</div></tr>
          <td style="display: block"><div>a</div></td>
          <th style="display: block"><div>a</div></th>
        </thead>
        <tbody>
          <colgroup style="display: block"><div>a</div></colgroup>
          <col style="display: block"><div>a</div></col>
          <tr style="display: block"><div>a</div></tr>
          <td style="display: block"><div>a</div></td>
          <th style="display: block"><div>a</div></th>
        </tbody>
        <tr>
          <colgroup style="display: block"><div>a</div></colgroup>
          <col style="display: block"><div>a</div></col>
          <tr style="display: block"><div>a</div></tr>
          <td style="display: block"><div>a</div></td>
          <th style="display: block"><div>a</div></th>
        </tr>
        <td>
          <colgroup style="display: block"><div>a</div></colgroup>
          <col style="display: block"><div>a</div></col>
          <tr style="display: block"><div>a</div></tr>
          <td style="display: block"><div>a</div></td>
          <th style="display: block"><div>a</div></th>
        </td>
      </table>
    `)
}

func TestInlineTable(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <table style="display: inline-table; border-spacing: 10px; margin: 5px">
        <tr>
          <td><img src=pattern.png style="width: 20px"></td>
          <td><img src=pattern.png style="width: 30px"></td>
        </tr>
      </table>
      foo
    `)
	line := onlyChild(t, bodyOf(t, pages[0]))
	parts := boxes.ChildrenOf(line)
	if len(parts) != 2 {
		t.Fatalf("line has %d children, want the table wrapper and the text", len(parts))
	}
	wrapper, text := parts[0], parts[1]
	table := onlyChild(t, wrapper)
	cells := cellsOfRow(t, table)
	td1, td2 := cells[0], cells[1]
	expectFloat(t, "wrapper x", wrapper.Base().PositionX, 0)
	expectFloat(t, "table x", table.Base().PositionX, 5)
	expectFloat(t, "first cell x", td1.Base().PositionX, 15)
	expectFloat(t, "first cell width", td1.Base().Width.V, 20)
	expectFloat(t, "second cell x", td2.Base().PositionX, 45)
	expectFloat(t, "second cell width", td2.Base().Width.V, 30)
	expectFloat(t, "table width", table.Base().Width.V, 80)
	expectFloat(t, "wrapper margin width", wrapper.Base().MarginWidth(), 90)
	expectFloat(t, "text x", text.Base().PositionX, 90)
}

func TestInlineTableWidth(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="font: 2px testfont; width: 20px">
        <table style="display: inline-table; width: 20%"><tr><td>A</tr></td></table>
        <table style="display: inline-table; width: 20%"><tr><td>B</tr></td></table>
      </div>`)
	div := onlyChild(t, bodyOf(t, pages[0]))
	line := onlyChild(t, div)
	parts := boxes.ChildrenOf(line)
	if len(parts) != 4 {
		t.Fatalf("line has %d children, want 4", len(parts))
	}
	wrapper1, wrapper2 := parts[0], parts[2]
	expectFloat(t, "first wrapper width", wrapper1.Base().Width.V, 4)
	expectFloat(t, "second wrapper width", wrapper2.Base().Width.V, 4)
	expectFloat(t, "first wrapper x", wrapper1.Base().PositionX, 0)
	expectFloat(t, "second wrapper x", wrapper2.Base().PositionX, 6)
}

func TestImplicitWidthTableColPercent(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table>
        <col style="width:25%"></col>
        <col></col>
        <tr>
          <td></td>
          <td></td>
        </tr>
      </table>
    `)
}

func TestImplicitWidthTableTdPercent(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table>
        <tr>
          <td style="width:25%"></td>
          <td></td>
        </tr>
      </table>
    `)
}

func TestMinWidthWithOverflow(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        table td { border: 1px solid black }
        table.key-val tr td:nth-child(1) { min-width: 13em }
      </style>
      <table class="key-val">
        <tbody>
          <tr>
            <td>Normal Key 1</td>
            <td>Normal Value 1</td>
          </tr>
          <tr>
            <td>Normal Key 2</td>
            <td>Normal Value 2</td>
          </tr>
        </tbody>
      </table>
      <table class="key-val">
        <tbody>
          <tr>
            <td>Short value</td>
            <td>Works as expected</td>
          </tr>
          <tr>
            <td>Long Value</td>
            <td>Annoyingly breaks my table layout: Sed ut perspiciatis
                unde omnis iste natus error sit voluptatem
                accusantium doloremque laudantium, totam rem aperiam,
                eaque ipsa quae ab illo inventore veritatis et quasi
                architecto beatae vitae dicta sunt explicabo.
            </td>
          </tr>
        </tbody>
      </table>
    `)
	kids := boxes.ChildrenOf(bodyOf(t, pages[0]))
	if len(kids) != 2 {
		t.Fatalf("body has %d children, want 2 table wrappers", len(kids))
	}
	firstRows := rowsOf(t, tableOfWrapper(t, kids[0]))
	secondRows := rowsOf(t, tableOfWrapper(t, kids[1]))
	firstCell := boxes.ChildrenOf(firstRows[0])[0]
	secondCell := boxes.ChildrenOf(secondRows[0])[0]
	expectFloat(t, "min width", firstCell.Base().MinWidth.V, secondCell.Base().MinWidth.V)
	expectFloat(t, "width", firstCell.Base().Width.V, secondCell.Base().Width.V)
}

// tableOfWrapper returns the table that a table wrapper wraps.
func tableOfWrapper(t testing.TB, wrapper boxes.Box) boxes.Box {
	t.Helper()
	return onlyChild(t, wrapper)
}

func TestTableCellMaxWidth(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        td {
          text-overflow: ellipsis;
          white-space: nowrap;
          overflow: hidden;
          max-width: 45px;
        }
      </style>
      <table>
        <tr>
          <td>abcdefghijkl</td>
        </tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	td := cellsOfRow(t, table)[0]
	expectFloat(t, "max width", td.Base().MaxWidth.V, 45)
	expectFloat(t, "width", td.Base().Width.V, 45)
}

func TestTableZeroWidth(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `
      <table style="font-family: testfont">
        <thead>
          <tr>
            <th colspan="2">aaaaaaaaaaaaaaaaaa</th>
          </tr>
          <tr>
            <th style="width:80px"></th>
            <th style="width:80px">rrrrr</th>
          </tr>
        </thead>
      </table>
    `)
}

func TestTableInlineAtomicNowrap(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <div style="width: 0; font: 2px testfont; white-space: nowrap">
        <table>
          <tr>
            <td>a<img src=pattern.png></td>
          </tr>
        </table>
      </div>
    `)
	div := onlyChild(t, bodyOf(t, pages[0]))
	wrapper := onlyChild(t, div)
	expectFloat(t, "div width", div.Base().Width.V, 0)
	expectFloat(t, "table wrapper width", wrapper.Base().Width.V, 6)
}

func TestLayoutTableAutoBorderBoxColumnWidth(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>@page { size: 1000px }</style>
      <table style="border-spacing: 0">
        <col style="width: 100px; box-sizing: border-box; padding: 0 10px"><col>
        <tr><td style="padding: 0"></td><td style="padding: 0"></td></tr>
      </table>
    `)
	_, table := tableIn(t, bodyOf(t, pages[0]))
	cells := cellsOfRow(t, table)
	expectFloat(t, "first cell width", cells[0].Base().Width.V, 100)
}

func TestTableAsRootElement(t *testing.T) {
	testutil.AssertNoLogs(t)
	boxtest.RenderPages(t, `<html style="display: table">`)
}

func TestInlineTableBaselineIsItsFirstRowBaseline(t *testing.T) {
	for _, tc := range []struct {
		verticalAlign string
		tableY        float64
	}{{"top", 8}, {"bottom", 8}, {"baseline", 10}} {
		t.Run(tc.verticalAlign, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			pages := boxtest.RenderPages(t, `
      <div style="font-family: testfont; font-size: 10px; line-height: 30px">
        abc
        <table style="display: inline-table; border-collapse: collapse;
                      line-height: 10px">
          <tr><td style="vertical-align: `+tc.verticalAlign+`">a</td></tr>
          <tr><td>a</td></tr>
        </table>
        abc
      </div>
    `)
			div := onlyChild(t, bodyOf(t, pages[0]))
			line := onlyChild(t, div)
			parts := boxes.ChildrenOf(line)
			if len(parts) != 3 {
				t.Fatalf("line has %d children, want text, table wrapper and text", len(parts))
			}
			text1, wrapper, text2 := parts[0], parts[1], parts[2]
			table := onlyChild(t, wrapper)
			expectFloat(t, "first text y", text1.Base().PositionY, 0)
			expectFloat(t, "second text y", text2.Base().PositionY, 0)
			expectFloat(t, "table height", table.Base().Height.V, 20)
			if got := table.Base().PositionY; math.Abs(got-tc.tableY) >= 0.1 {
				t.Errorf("table y = %v, want %v", got, tc.tableY)
			}
		})
	}
}
