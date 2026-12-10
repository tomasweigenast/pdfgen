package layout_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// groupTexts returns the text of the only cell of each row, grouped by row
// group, for a table whose rows have one single-line cell each.
func groupTexts(t testing.TB, table boxes.Box) [][]string {
	t.Helper()
	var groups [][]string
	for _, group := range boxes.ChildrenOf(table) {
		if len(boxes.ChildrenOf(group)) == 0 {
			t.Fatalf("found an empty table group")
		}
		rows := []string{}
		for _, row := range boxes.ChildrenOf(group) {
			cell := onlyChild(t, row)
			line := onlyChild(t, cell)
			rows = append(rows, textOf(onlyChild(t, line)))
		}
		groups = append(groups, rows)
	}
	return groups
}

// rowCounts returns the number of rows of each row group of a table.
func rowCounts(table boxes.Box) []int {
	var counts []int
	for _, group := range boxes.ChildrenOf(table) {
		counts = append(counts, len(boxes.ChildrenOf(group)))
	}
	return counts
}

func expectGroups(t testing.TB, got, want any) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTablePageBreaksComplex1(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 100px }
      </style>
      <h1 style="margin: 0; height: 30px">Lipsum</h1>
      <!-- Leave 70px on the first page: enough for the header or row1
           but not both.  -->
      <table style="border-spacing: 0; font-size: 5px">
        <thead>
          <tr><td style="height: 20px">Header</td></tr>
        </thead>
        <tbody>
          <tr><td style="height: 60px">Row 1</td></tr>
          <tr><td style="height: 10px">Row 2</td></tr>
          <tr><td style="height: 50px">Row 3</td></tr>
          <tr><td style="height: 61px">Row 4</td></tr>
          <tr><td style="height: 90px">Row 5</td></tr>
        </tbody>
        <tfoot>
          <tr><td style="height: 20px">Footer</td></tr>
        </tfoot>
      </table>
    `)
	var perPage [][][]string
	for i, page := range pages {
		wrapper := onlyChild(t, bodyOf(t, page))
		if i == 0 {
			if tag := wrapper.Base().ElementTag; tag != "h1" {
				t.Fatalf("first page holds %q, want h1", tag)
			}
			perPage = append(perPage, nil)
			continue
		}
		perPage = append(perPage, groupTexts(t, onlyChild(t, wrapper)))
	}
	expectGroups(t, perPage, [][][]string{
		{},
		{{"Header"}, {"Row 1"}, {"Footer"}},
		{{"Header"}, {"Row 2", "Row 3"}, {"Footer"}},
		{{"Header"}, {"Row 4"}},
		{{"Row 5"}},
	})
}

func TestTablePageBreaksComplex2(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 250px }
        td { height: 40px }
        table { table-layout: fixed; width: 100%; break-before: avoid }
      </style>
      <table>
        <thead>
          <tr><td>head 1</td></tr>
        </thead>
        <tbody>
          <tr><td>row 1 1</td></tr>
          <tr><td>row 1 2</td></tr>
          <tr><td>row 1 3</td></tr>
        </tbody>
        <tfoot>
          <tr><td>foot 1</td></tr>
        </tfoot>
      </table>
      <table>
        <thead>
          <tr><td>head 2</td></tr>
        </thead>
        <tbody>
          <tr><td>row 2 1</td></tr>
          <tr><td>row 2 2</td></tr>
          <tr><td>row 2 3</td></tr>
        </tbody>
        <tfoot>
          <tr><td>foot 2</td></tr>
        </tfoot>
      </table>
     `)
	var perPage [][][]string
	for _, page := range pages {
		var groups [][]string
		for _, wrapper := range boxes.ChildrenOf(bodyOf(t, page)) {
			groups = append(groups, groupTexts(t, onlyChild(t, wrapper))...)
		}
		perPage = append(perPage, groups)
	}
	expectGroups(t, perPage, [][][]string{
		{{"head 1"}, {"row 1 1", "row 1 2"}, {"foot 1"}},
		{{"head 1"}, {"row 1 3"}, {"foot 1"}, {"head 2"}, {"row 2 1"}, {"foot 2"}},
		{{"head 2"}, {"row 2 2", "row 2 3"}, {"foot 2"}},
	})
}

// pageChildren returns the children of the body of a page, failing the test
// when there are not n of them.
func pageChildren(t testing.TB, page *boxes.PageBox, n int) []boxes.Box {
	t.Helper()
	children := boxes.ChildrenOf(bodyOf(t, page))
	if len(children) != n {
		t.Fatalf("body has %d children, want %d", len(children), n)
	}
	return children
}

func TestTablePageBreakAfter(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 1000px }
        h1 { height: 30px}
        td { height: 40px }
        table { table-layout: fixed; width: 100% }
      </style>
      <h1>Dummy title</h1>
      <table>

        <tbody>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
        <tbody>
          <tr style="break-after: page"><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
        <tbody>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr style="break-after: page"><td>row 3</td></tr>
        </tbody>
        <tbody style="break-after: right">
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
        <tbody style="break-after: page">
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>

      </table>
      <p>bla bla</p>
     `)
	if len(pages) != 6 {
		t.Fatalf("got %d pages, want 6", len(pages))
	}
	children := pageChildren(t, pages[0], 2)
	expectGroups(t, rowCounts(onlyChild(t, children[1])), []int{3, 1})
	expectGroups(t, rowCounts(onlyChild(t, pageChildren(t, pages[1], 1)[0])), []int{2, 3})
	expectGroups(t, rowCounts(onlyChild(t, pageChildren(t, pages[2], 1)[0])), []int{3})
	if n := len(boxes.ChildrenOf(onlyChild(t, pages[3]))); n != 0 {
		t.Errorf("fourth page html has %d children, want 0", n)
	}
	expectGroups(t, rowCounts(onlyChild(t, pageChildren(t, pages[4], 1)[0])), []int{3})
	if tag := pageChildren(t, pages[5], 1)[0].Base().ElementTag; tag != "p" {
		t.Errorf("last page holds %q, want p", tag)
	}
}

func TestTablePageBreakBefore(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 1000px }
        h1 { height: 30px}
        td { height: 40px }
        table { table-layout: fixed; width: 100% }
      </style>
      <h1>Dummy title</h1>
      <table>

        <tbody>
          <tr style="break-before: page"><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
        <tbody>
          <tr><td>row 1</td></tr>
          <tr style="break-before: page"><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
        <tbody>
          <tr style="break-before: page"><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
        <tbody>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
        <tbody style="break-before: left">
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>

      </table>
      <p>bla bla</p>
     `)
	if len(pages) != 6 {
		t.Fatalf("got %d pages, want 6", len(pages))
	}
	if tag := pageChildren(t, pages[0], 1)[0].Base().ElementTag; tag != "h1" {
		t.Errorf("first page holds %q, want h1", tag)
	}
	expectGroups(t, rowCounts(onlyChild(t, pageChildren(t, pages[1], 1)[0])), []int{3, 1})
	expectGroups(t, rowCounts(onlyChild(t, pageChildren(t, pages[2], 1)[0])), []int{2})
	expectGroups(t, rowCounts(onlyChild(t, pageChildren(t, pages[3], 1)[0])), []int{3, 3})
	if n := len(boxes.ChildrenOf(onlyChild(t, pages[4]))); n != 0 {
		t.Errorf("fifth page html has %d children, want 0", n)
	}
	children := pageChildren(t, pages[5], 2)
	expectGroups(t, rowCounts(onlyChild(t, children[0])), []int{3})
	if tag := children[1].Base().ElementTag; tag != "p" {
		t.Errorf("last page ends with %q, want p", tag)
	}
}

func TestTablePageBreakAvoid(t *testing.T) {
	tests := []struct {
		name string
		html string
		rows []int
	}{
		{"break-before avoid on two rows", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 26px }
      </style>
      <table>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr style="break-before: avoid"><td>row 2</td></tr>
          <tr style="break-before: avoid"><td>row 3</td></tr>
        </tbody>
      </table>
    `, []int{1, 3}},
		{"break-after and break-before avoid", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 26px }
      </style>
      <table>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr style="break-after: avoid"><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
          <tr style="break-before: avoid"><td>row 3</td></tr>
        </tbody>
      </table>
     `, []int{1, 3}},
		{"break-after avoid on the third row", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 26px }
      </style>
      <table>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr style="break-after: avoid"><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
      </table>
     `, []int{2, 2}},
		{"break-before avoid on every row", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 26px }
      </style>
      <table>
        <tbody>
          <tr style="break-before: avoid"><td>row 0</td></tr>
          <tr style="break-before: avoid"><td>row 1</td></tr>
          <tr style="break-before: avoid"><td>row 2</td></tr>
          <tr style="break-before: avoid"><td>row 3</td></tr>
        </tbody>
      </table>
     `, []int{3, 1}},
		{"break-after avoid on every row", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 26px }
      </style>
      <table>
        <tbody>
          <tr style="break-after: avoid"><td>row 0</td></tr>
          <tr style="break-after: avoid"><td>row 1</td></tr>
          <tr style="break-after: avoid"><td>row 2</td></tr>
          <tr style="break-after: avoid"><td>row 3</td></tr>
        </tbody>
      </table>
     `, []int{3, 1}},
		{"break-after avoid on every row after a paragraph", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 26px }
        p { height: 26px }
      </style>
      <p>wow p</p>
      <table>
        <tbody>
          <tr style="break-after: avoid"><td>row 0</td></tr>
          <tr style="break-after: avoid"><td>row 1</td></tr>
          <tr style="break-after: avoid"><td>row 2</td></tr>
          <tr style="break-after: avoid"><td>row 3</td></tr>
        </tbody>
      </table>
     `, []int{1, 3, 1}},
		{"break-after avoid on a tbody", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 30px }
      </style>
      <table>
        <tbody style="break-after: avoid">
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
        </tbody>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
        </tbody>
      </table>
     `, []int{2, 3, 1}},
		{"break-before avoid on a tbody", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 30px }
      </style>
      <table>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
        </tbody>
        <tbody style="break-before: avoid">
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
        </tbody>
      </table>
     `, []int{2, 3, 1}},
		{"break-before avoid on the first row of a tbody", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 30px }
      </style>
      <table>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
        </tbody>
        <tbody>
          <tr style="break-before: avoid"><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
        </tbody>
      </table>
     `, []int{2, 3, 1}},
		{"break-after avoid on the last row of a tbody", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 30px }
      </style>
      <table>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr style="break-after: avoid"><td>row 2</td></tr>
        </tbody>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
        </tbody>
      </table>
     `, []int{2, 3, 1}},
		{"forced break-after inside a tbody that avoids breaks after", `
      <style>
        @page { size: 100px }
        table { table-layout: fixed; width: 100% }
        tr { height: 30px }
      </style>
      <table>
        <tbody style="break-after: avoid">
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr style="break-after: page"><td>row 2</td></tr>
        </tbody>
        <tbody>
          <tr><td>row 0</td></tr>
          <tr><td>row 1</td></tr>
          <tr><td>row 2</td></tr>
        </tbody>
      </table>
     `, []int{3, 3}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			pages := boxtest.RenderPages(t, tc.html)
			if len(pages) != len(tc.rows) {
				t.Fatalf("got %d pages, want %d", len(pages), len(tc.rows))
			}
			var perPage []int
			for _, page := range pages {
				children := boxes.ChildrenOf(bodyOf(t, page))
				if children[0].Base().ElementTag == "p" {
					perPage = append(perPage, len(children))
					continue
				}
				if len(children) != 1 {
					t.Fatalf("body has %d children, want the table wrapper", len(children))
				}
				rows := 0
				for _, n := range rowCounts(onlyChild(t, children[0])) {
					rows += n
				}
				perPage = append(perPage, rows)
			}
			if !slices.Equal(perPage, tc.rows) {
				t.Errorf("rows per page = %v, want %v", perPage, tc.rows)
			}
		})
	}
}

func TestTablePageBreakAvoidBeforeTable(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 100px }
        h1 { height: 30px }
        td, p { font: 20px / 1 testfont }
        tr { break-after: avoid }
        table { table-layout: fixed; width: 100%; break-before: avoid }
      </style>
      <h1>Dummy title</h1>
      <p>paragraph</p>
      <table>
        <tbody>
          <tr><td>row 1</td></tr>
        </tbody>
        <tbody>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
      </table>
     `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if tag := pageChildren(t, pages[0], 1)[0].Base().ElementTag; tag != "h1" {
		t.Errorf("first page holds %q, want h1", tag)
	}
	children := pageChildren(t, pages[1], 2)
	if p, w := children[0].Base().ElementTag, children[1].Base().ElementTag; p != "p" || w != "table" {
		t.Errorf("second page holds %q and %q, want p and table", p, w)
	}
}

func TestTablePageBreakAvoidBeforeTbody(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 100px }
        h1 { height: 30px }
        td, p { height: 20px }
        tr { break-after: avoid }
        tbody { break-before: avoid }
      </style>
      <h1>Dummy title</h1>
      <p>paragraph</p>
      <table>
        <tbody>
          <tr><td>row 1</td></tr>
        </tbody>
        <tbody>
          <tr><td>row 2</td></tr>
          <tr><td>row 3</td></tr>
        </tbody>
      </table>
     `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if tag := pageChildren(t, pages[0], 1)[0].Base().ElementTag; tag != "h1" {
		t.Errorf("first page holds %q, want h1", tag)
	}
	children := pageChildren(t, pages[1], 2)
	if p, w := children[0].Base().ElementTag, children[1].Base().ElementTag; p != "p" || w != "table" {
		t.Errorf("second page holds %q and %q, want p and table", p, w)
	}
}

func TestTablePageBreakAvoidAfter(t *testing.T) {
	testutil.AssertNoLogs(t)
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 7px }
        table { font: 2px/1 testfont; border-collapse: collapse }
        tr { break-inside: avoid }
      </style>
      <table>
        <tbody>
          <tr><td>1</td></tr>
          <tr><td>2</td></tr>
          <tr style="break-after: avoid"><td>3</td></tr>
          <tr><td>4</td></tr>
          <tr><td>5</td></tr>
        </tbody>
      </table>
     `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	expectGroups(t, rowCounts(onlyChild(t, pageChildren(t, pages[0], 1)[0])), []int{2})
	expectGroups(t, rowCounts(onlyChild(t, pageChildren(t, pages[1], 1)[0])), []int{3})
}

func TestTableEmptyBody(t *testing.T) {
	tests := []struct {
		rows    [][]string
		thead   int
		tfoot   int
		content string
	}{
		{[][]string{{}, {"Header", "Footer"}}, 45, 45, "<p>content</p>"},
		{[][]string{{}, {"Header", "Footer"}}, 85, 5, "<p>content</p>"},
		{[][]string{{"Header", "Footer"}}, 30, 30, "<p>content</p>"},
		{[][]string{{}, {"Header"}}, 30, 110, "<p>content</p>"},
		{[][]string{{}, {"Header", "Footer"}}, 30, 60, "<p>content</p>"},
		{[][]string{{}, {"Footer"}}, 110, 30, "<p>content</p>"},

		// The header and the footer do not fit on the first page, then
		// neither the header nor the footer fits on the next one.
		{[][]string{{}, {}}, 110, 110, "<p>content</p>"},

		{[][]string{{"Header", "Footer"}}, 30, 30, ""},
		{[][]string{{"Header"}}, 30, 110, ""},
		{[][]string{{"Header", "Footer"}}, 30, 60, ""},
		{[][]string{{"Footer"}}, 110, 30, ""},
		{[][]string{{}}, 110, 110, ""},
	}
	for _, tc := range tests {
		name := fmt.Sprintf("thead %d tfoot %d content %t", tc.thead, tc.tfoot, tc.content != "")
		t.Run(name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			pages := boxtest.RenderPages(t, fmt.Sprintf(`
      <style>
        @page { size: 100px }
        p { height: 20px }
        thead th { height: %dpx }
        tfoot th { height: %dpx }
      </style>
      %s
      <table>
        <thead><tr><th>Header</th></tr></thead>
        <tfoot><tr><th>Footer</th></tr></tfoot>
      </table>
    `, tc.thead, tc.tfoot, tc.content))
			if len(pages) != len(tc.rows) {
				t.Fatalf("got %d pages, want %d", len(pages), len(tc.rows))
			}
			for i, page := range pages {
				rows := []string{}
				children := boxes.ChildrenOf(bodyOf(t, page))
				wrapper := children[len(children)-1]
				if wrapper.Base().IsTableWrapper {
					for _, group := range groupTexts(t, onlyChild(t, wrapper)) {
						rows = append(rows, group...)
					}
				}
				if !slices.Equal(rows, tc.rows[i]) {
					t.Errorf("page %d rows = %v, want %v", i+1, rows, tc.rows[i])
				}
			}
		})
	}
}

func TestTableGroupBreakInsideAvoidAbsolute(t *testing.T) {
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 5cm }
        tbody { break-inside: avoid; line-height: 2cm }
        div { position: absolute }
      </style>
      <table>
        <tbody><tr><td>a</td></tr></tbody>
        <tbody><tr>
          <td><div>a<br>b</div></td>
          <td>a<br>b</td>
        </tr></tbody>
      </table>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, table := tableIn(t, bodyOf(t, pages[0]))
	onlyChild(t, table)
	_, table = tableIn(t, bodyOf(t, pages[1]))
	onlyChild(t, table)
}

func TestTableRowBreakInsideAvoidAbsolute(t *testing.T) {
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 5cm }
        tr { break-inside: avoid; line-height: 2cm }
        div { position: absolute }
      </style>
      <table>
        <tr><td>a</td></tr>
        <tr>
          <td><div>a<br>b</div></td>
          <td>a<br>b</td>
        </tr>
      </table>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	_, table := tableIn(t, bodyOf(t, pages[0]))
	onlyChild(t, onlyChild(t, table))
	_, table = tableIn(t, bodyOf(t, pages[1]))
	onlyChild(t, onlyChild(t, table))
}

func TestTableBreakInsideAvoidAbsolute(t *testing.T) {
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 5cm }
        body { line-height: 2cm }
        table { break-inside: avoid }
        div { position: absolute }
      </style>
      <p>text</p>
      <table>
        <tr>
          <td><div>a<br>b</div></td>
          <td>a<br>b</td>
        </tr>
      </table>
    `)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	p := onlyChild(t, bodyOf(t, pages[0]))
	if text := textOf(onlyChild(t, onlyChild(t, p))); text != "text" {
		t.Errorf("first page text = %q, want %q", text, "text")
	}
	bodyOf(t, pages[1])
}

func TestTableBreakChildrenMargin(t *testing.T) {
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 100px }
        p { height: 20px; margin-top: 50px }
      </style>
      <table>
        <tr><td><p>Page1</p></td></tr>
        <tr><td><p>Page2</p></td></tr>
        <tr><td><p>Page3</p></td></tr>
      </table>
    `)
	if len(pages) != 3 {
		t.Errorf("got %d pages, want 3", len(pages))
	}
}

func TestTableBreakInPaddedBlock(t *testing.T) {
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 100px; margin: 0 }
        body { margin: 0; font: 2px/1 testfont }
        div.previous { height: 20px }
        div.wrapper { padding-bottom: 6px }
        table {
          border-collapse: collapse;
          border-spacing: 0;
          margin: 20px 0;
          table-layout: fixed;
          width: 100%;
        }
        td { height: 10px; padding: 0 }
        tr { break-inside: avoid }
      </style>
      <div class="previous">Before</div>
      <div class="wrapper">
        <table>
          <thead><tr><td>Header</td></tr></thead>
          <tbody><tr><td>Row</td></tr></tbody>
          <tfoot><tr><td>Footer</td></tr></tfoot>
        </table>
      </div>
    `)
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
	children := pageChildren(t, pages[0], 2)
	if tag := children[0].Base().ElementTag; tag != "div" {
		t.Errorf("first child is %q, want div", tag)
	}
	_, table := tableIn(t, children[1])
	expectGroups(t, rowCounts(table), []int{1, 1, 1})
}

func TestTableTdBreakInsideAvoid(t *testing.T) {
	pages := boxtest.RenderPages(t, `
      <style>
        @page { size: 4cm }
        td { break-inside: avoid; line-height: 3cm }
      </style>
      <table>
        <tr>
          <td>
            a<br>a
          </td>
        </tr>
      </table>
    `)
	if len(pages) != 2 {
		t.Errorf("got %d pages, want 2", len(pages))
	}
}

// A forced break to a side of the page between the rows of a root element
// laid out as a table leaves a blank page, whose root box is the table
// wrapper with an empty table. Like a block root on a blank page, the table
// continues there: it keeps its side borders and loses the top one.
func TestBlankPageOfTableRootKeepsAnEmptyTable(t *testing.T) {
	for _, extra := range []string{
		"border-collapse: separate",
		"border-collapse: collapse",
		"table-layout: fixed; width: 50px; caption-side: bottom",
	} {
		t.Run(extra, func(t *testing.T) {
			pages := boxtest.RenderPages(t, fmt.Sprintf(`
      <style>
        html { display: table; border: 2px solid; %s }
        head { display: table-row }
        body { display: table-row; break-before: right }
        col { width: 10px }
      </style>
      <colgroup><col></colgroup>
      <caption>caption</caption>
      <body>a</body>
    `, extra))
			if len(pages) != 3 {
				t.Fatalf("got %d pages, want 3", len(pages))
			}
			wrapper := child(t, pages[1])
			if !wrapper.Base().IsTableWrapper {
				t.Fatalf("blank page shows %v, want a table wrapper", wrapper)
			}
			if n := len(boxes.ChildrenOf(wrapper)); n != 1 {
				t.Fatalf("blank page wrapper has %d children, want only the table", n)
			}
			table, ok := child(t, wrapper).(*boxes.TableBox)
			if !ok {
				t.Fatalf("blank page wraps %v, want a table", child(t, wrapper))
			}
			if n := len(table.Children); n != 0 {
				t.Errorf("blank page table has %d row groups, want none", n)
			}
			if len(table.ColumnGroups) != 0 {
				t.Errorf("blank page table has %d column groups, want none", len(table.ColumnGroups))
			}
			if table.BorderLeftWidth == 0 || table.BorderTopWidth != 0 {
				t.Errorf("blank page table borders: left %g, top %g; want 2 and 0",
					table.BorderLeftWidth, table.BorderTopWidth)
			}
		})
	}
}
