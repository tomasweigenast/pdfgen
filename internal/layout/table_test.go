package layout_test

import (
	"strings"
	"testing"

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
	t.Skip("pending: T3 automatic table layout (the table width is auto)")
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
	t.Skip("pending: T3 automatic table layout (the table width is auto)")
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
	expectFloat(t, "row group x", rows[0].Base().PositionX, 5100)
	expectFloat(t, "first row width", firstRow.Base().Width.V, 9800)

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
	t.Skip("pending: T3 automatic table layout (a nested table has no fixed layout)")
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
	wantRowHeights := []float64{80, 30, 0, 10}
	wantRowY := []float64{103, 283, 413, 513}
	for i, row := range rows {
		expectFloat(t, "row height", row.Base().Height.V, wantRowHeights[i])
		expectFloat(t, "row y", row.Base().PositionY, wantRowY[i])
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
			testutil.AssertNoLogs(t)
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
