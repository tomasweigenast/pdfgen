package layout

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// columnsOf returns the children of the only child of the body of a page,
// which is the multi-column element in these tests.
func columnsOf(t testing.TB, page *boxes.PageBox) (div boxes.Box, columns []boxes.Box) {
	t.Helper()
	_, body := pageBody(t, page)
	div = expectChildren(t, body, 1)[0]
	return div, boxes.ChildrenOf(div)
}

func wantPages(t testing.TB, pages []*boxes.PageBox, n int) {
	t.Helper()
	if len(pages) != n {
		t.Fatalf("got %d pages, want %d", len(pages), n)
	}
}

func wantValues(t testing.TB, name string, columns []boxes.Box, value func(boxes.Box) float64, want ...float64) {
	t.Helper()
	got := make([]float64, len(columns))
	for i, column := range columns {
		got[i] = value(column)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func wantPosition(t testing.TB, name string, box boxes.Box, x, y float64) {
	t.Helper()
	if posX(box) != x || posY(box) != y {
		t.Fatalf("%s position = (%v, %v), want (%v, %v)", name, posX(box), posY(box), x, y)
	}
}

func wantText(t testing.TB, box boxes.Box, want string, path ...int) {
	t.Helper()
	if got := textAt(t, box, path...); got != want {
		t.Fatalf("text at %v = %q, want %q", path, got, want)
	}
}

func TestColumns(t *testing.T) {
	for _, css := range []string{
		"columns: 4",
		"columns: 100px",
		"columns: 4 100px",
		"columns: 100px 4",
		"column-width: 100px",
		"column-count: 4",
	} {
		t.Run(css, func(t *testing.T) {
			noLogs(t)
			pages := paginate(t, fmt.Sprintf(`
      <style>
        div { %s; column-gap: 0 }
        body { margin: 0; font-family: testfont }
        @page { margin: 0; size: 400px 1000px }
      </style>
      <div>
        Ipsum dolor sit amet,
        consectetur adipiscing elit.
        Sed sollicitudin nibh
        et turpis molestie tristique.
      </div>
    `, css))
			wantPages(t, pages, 1)
			_, columns := columnsOf(t, pages[0])
			if len(columns) != 4 {
				t.Fatalf("got %d columns, want 4", len(columns))
			}
			wantValues(t, "widths", columns, boxWidth, 100, 100, 100, 100)
			wantValues(t, "x", columns, posX, 0, 100, 200, 300)
			wantValues(t, "y", columns, posY, 0, 0, 0, 0)
		})
	}
}

func TestColumnGap(t *testing.T) {
	for _, tt := range []struct {
		value string
		width float64
	}{
		{"normal", 16},  // 1em
		{"unknown", 16}, // the initial value is normal
		{"15px", 15},
		{"5%", 15},
		{"-1em", 16}, // negative values are invalid
	} {
		t.Run(tt.value, func(t *testing.T) {
			pages := paginate(t, fmt.Sprintf(`
      <style>
        div { columns: 3; column-gap: %s }
        body { margin: 0; font-family: testfont }
        @page { margin: 0; size: 300px 1000px }
      </style>
      <div>
        Ipsum dolor sit amet,
        consectetur adipiscing elit.
        Sed sollicitudin nibh
        et turpis molestie tristique.
      </div>
    `, tt.value))
			wantPages(t, pages, 1)
			_, columns := columnsOf(t, pages[0])
			if len(columns) != 3 {
				t.Fatalf("got %d columns, want 3", len(columns))
			}
			w := 100 - 2*tt.width/3
			wantValues(t, "widths", columns, boxWidth, w, w, w)
			wantValues(t, "x", columns, posX, 0, 100+tt.width/3, 200+2*tt.width/3)
			wantValues(t, "y", columns, posY, 0, 0, 0)
		})
	}
}

func TestColumnSpanBetweenColumns(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        body { margin: 0; font-family: testfont; line-height: 1 }
        div { columns: 2; width: 10em; column-gap: 0 }
        section { column-span: all; margin: 1em 0 }
      </style>

      <div>
        abc def
        <section>test</section>
        <section>test</section>
        ghi jkl
      </div>
    `)
	wantPages(t, pages, 1)
	_, body := pageBody(t, pages[0])
	div := expectChildren(t, body, 1)[0]
	children := expectChildren(t, div, 6)
	column1, column2, section1, section2, column3, column4 := children[0], children[1], children[2], children[3], children[4], children[5]
	wantPosition(t, "column1", column1, 0, 0)
	wantPosition(t, "column2", column2, 5*16, 0)
	wantFloat(t, "section1 content x", section1.Base().ContentBoxX(), 0)
	wantFloat(t, "section1 content y", section1.Base().ContentBoxY(), 32)
	wantFloat(t, "section2 content x", section2.Base().ContentBoxX(), 0)
	wantFloat(t, "section2 content y", section2.Base().ContentBoxY(), 64)
	wantPosition(t, "column3", column3, 0, 96)
	wantPosition(t, "column4", column4, 5*16, 96)
	wantFloat(t, "column1 height", boxHeight(column1), 16)
}

func TestColumnSpanFirst(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        body { margin: 0; font-family: testfont; line-height: 1 }
        div { columns: 2; width: 10em; column-gap: 0 }
        section { column-span: all; margin: 1em 0 }
      </style>

      <div>
        <section>test</section>
        abc def
        ghi jkl
        mno pqr
        stu vwx
      </div>
    `)
	wantPages(t, pages, 1)
	_, body := pageBody(t, pages[0])
	div := expectChildren(t, body, 1)[0]
	children := expectChildren(t, div, 3)
	section1, column1, column2 := children[0], children[1], children[2]
	wantFloat(t, "section content x", section1.Base().ContentBoxX(), 0)
	wantFloat(t, "section content y", section1.Base().ContentBoxY(), 16)
	wantPosition(t, "column1", column1, 0, 3*16)
	wantPosition(t, "column2", column2, 5*16, 3*16)
	wantFloat(t, "column1 height", boxHeight(column1), 16*4)
	wantFloat(t, "column2 height", boxHeight(column2), 16*4)
}

const columnSpanStyle = `
      <style>
        @page { margin: 0; size: 8px 3px }
        body { font-family: testfont; font-size: 1px }
        div { columns: 2; column-gap: 0; line-height: 1 }
        section { column-span: all }
      </style>`

func TestColumnSpanSplitOnTwoPages(t *testing.T) {
	noLogs(t)
	pages := paginate(t, columnSpanStyle+`
      <div>
        abc def
        ghi jkl
        <section>line1 line2</section>
        mno pqr
      </div>
    `)
	wantPages(t, pages, 2)
	_, children := columnsOf(t, pages[0])
	if len(children) != 3 {
		t.Fatalf("page 1: got %d children, want 3", len(children))
	}
	column1, column2, section := children[0], children[1], children[2]
	wantPosition(t, "column1", column1, 0, 0)
	wantPosition(t, "column2", column2, 4, 0)
	wantPosition(t, "section", section, 0, 2)
	wantText(t, column1, "abc", 0, 0, 0)
	wantText(t, column1, "def", 0, 1, 0)
	wantText(t, column2, "ghi", 0, 0, 0)
	wantText(t, column2, "jkl", 0, 1, 0)
	wantText(t, section, "line1", 0, 0)

	_, children = columnsOf(t, pages[1])
	if len(children) != 3 {
		t.Fatalf("page 2: got %d children, want 3", len(children))
	}
	section, column1, column2 = children[0], children[1], children[2]
	wantPosition(t, "section", section, 0, 0)
	wantPosition(t, "column1", column1, 0, 1)
	wantPosition(t, "column2", column2, 4, 1)
	wantText(t, section, "line2", 0, 0)
	wantText(t, column1, "mno", 0, 0, 0)
	wantText(t, column2, "pqr", 0, 0, 0)
}

func TestColumnSpanColumnsSplitOnTwoPages(t *testing.T) {
	noLogs(t)
	pages := paginate(t, columnSpanStyle+`
      <div>
        abc def
        <section>line1</section>
        ghi jkl
        mno pqr
      </div>
    `)
	wantPages(t, pages, 2)
	_, children := columnsOf(t, pages[0])
	if len(children) != 5 {
		t.Fatalf("page 1: got %d children, want 5", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantPosition(t, "section", children[2], 0, 1)
	wantPosition(t, "column3", children[3], 0, 2)
	wantPosition(t, "column4", children[4], 4, 2)
	wantText(t, children[0], "abc", 0, 0, 0)
	wantText(t, children[1], "def", 0, 0, 0)
	wantText(t, children[2], "line1", 0, 0)
	wantText(t, children[3], "ghi", 0, 0, 0)
	wantText(t, children[4], "jkl", 0, 0, 0)

	_, children = columnsOf(t, pages[1])
	if len(children) != 2 {
		t.Fatalf("page 2: got %d children, want 2", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantText(t, children[0], "mno", 0, 0, 0)
	wantText(t, children[1], "pqr", 0, 0, 0)
}

func TestColumnSpanAtTheBottomOfThePage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, columnSpanStyle+`
      <div>
        abc def
        ghi jkl
        <section>line1</section>
        mno pqr
      </div>
    `)
	wantPages(t, pages, 2)
	_, children := columnsOf(t, pages[0])
	if len(children) != 3 {
		t.Fatalf("page 1: got %d children, want 3", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantPosition(t, "section", children[2], 0, 2)
	wantText(t, children[0], "abc", 0, 0, 0)
	wantText(t, children[0], "def", 0, 1, 0)
	wantText(t, children[1], "ghi", 0, 0, 0)
	wantText(t, children[1], "jkl", 0, 1, 0)
	wantText(t, children[2], "line1", 0, 0)

	_, children = columnsOf(t, pages[1])
	if len(children) != 2 {
		t.Fatalf("page 2: got %d children, want 2", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantText(t, children[0], "mno", 0, 0, 0)
	wantText(t, children[1], "pqr", 0, 0, 0)
}

func TestColumnSpanOnTheNextPage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, columnSpanStyle+`
      <div>
        abc def
        ghi jkl
        mno pqr
        <section>line1</section>
      </div>
    `)
	wantPages(t, pages, 2)
	_, children := columnsOf(t, pages[0])
	if len(children) != 2 {
		t.Fatalf("page 1: got %d children, want 2", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantText(t, children[0], "abc", 0, 0, 0)
	wantText(t, children[0], "def", 0, 1, 0)
	wantText(t, children[0], "ghi", 0, 2, 0)
	wantText(t, children[1], "jkl", 0, 0, 0)
	wantText(t, children[1], "mno", 0, 1, 0)
	wantText(t, children[1], "pqr", 0, 2, 0)

	_, children = columnsOf(t, pages[1])
	if len(children) != 1 {
		t.Fatalf("page 2: got %d children, want 1", len(children))
	}
	wantText(t, children[0], "line1", 0, 0)
	wantPosition(t, "section", children[0], 0, 0)
}

func TestColumnSpanTooHighForThePage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { margin: 0; size: 8px 3px }
        body { font-family: testfont; font-size: 1px }
        div { columns: 2; column-gap: 0; line-height: 1 }
        section { column-span: all; font-size: 2px }
      </style>
      <div>
        abc def
        ghi jkl
        <section>l1</section>
        mno pqr
      </div>
    `)
	wantPages(t, pages, 2)
	_, children := columnsOf(t, pages[0])
	if len(children) != 2 {
		t.Fatalf("page 1: got %d children, want 2", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantText(t, children[0], "abc", 0, 0, 0)
	wantText(t, children[0], "def", 0, 1, 0)
	wantText(t, children[1], "ghi", 0, 0, 0)
	wantText(t, children[1], "jkl", 0, 1, 0)

	_, children = columnsOf(t, pages[1])
	if len(children) != 3 {
		t.Fatalf("page 2: got %d children, want 3", len(children))
	}
	wantPosition(t, "section", children[0], 0, 0)
	wantPosition(t, "column1", children[1], 0, 2)
	wantPosition(t, "column2", children[2], 4, 2)
	wantText(t, children[0], "l1", 0, 0)
	wantText(t, children[1], "mno", 0, 0, 0)
	wantText(t, children[2], "pqr", 0, 0, 0)
}

func TestColumnSpanAfterColumnsOnTheNextPage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { margin: 0; size: 8px 2px }
        body { font-family: testfont; font-size: 1px }
        div { columns: 2; column-gap: 0; line-height: 1 }
        section { column-span: all }
      </style>
      <div>
        abc def
        ghi jkl
        mno pqr
        <section>line1</section>
      </div>
    `)
	wantPages(t, pages, 2)
	_, children := columnsOf(t, pages[0])
	if len(children) != 2 {
		t.Fatalf("page 1: got %d children, want 2", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantText(t, children[0], "abc", 0, 0, 0)
	wantText(t, children[0], "def", 0, 1, 0)
	wantText(t, children[1], "ghi", 0, 0, 0)
	wantText(t, children[1], "jkl", 0, 1, 0)

	_, children = columnsOf(t, pages[1])
	if len(children) != 3 {
		t.Fatalf("page 2: got %d children, want 3", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantPosition(t, "section", children[2], 0, 1)
	wantText(t, children[0], "mno", 0, 0, 0)
	wantText(t, children[1], "pqr", 0, 0, 0)
	wantText(t, children[2], "line1", 0, 0)
}

func TestColumnSpanSingleColumnBefore(t *testing.T) {
	noLogs(t)
	pages := paginate(t, columnSpanStyle+`
      <div>
        abc
        <section>line1</section>
        def ghi
      </div>
    `)
	wantPages(t, pages, 1)
	_, children := columnsOf(t, pages[0])
	if len(children) != 4 {
		t.Fatalf("got %d children, want 4", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "section", children[1], 0, 1)
	wantPosition(t, "column2", children[2], 0, 2)
	wantPosition(t, "column3", children[3], 4, 2)
	wantText(t, children[0], "abc", 0, 0, 0)
	wantText(t, children[1], "line1", 0, 0)
	wantText(t, children[2], "def", 0, 0, 0)
	wantText(t, children[3], "ghi", 0, 0, 0)
}

func TestColumnSpanBalance(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { margin: 0; size: 8px 5px }
        body { font-family: testfont; font-size: 1px }
        div { columns: 2; column-gap: 0; line-height: 1; column-fill: auto }
        section { column-span: all }
      </style>
      <div>
        abc def
        <section>line1</section>
        ghi jkl
      </div>
    `)
	wantPages(t, pages, 1)
	_, children := columnsOf(t, pages[0])
	if len(children) != 4 {
		t.Fatalf("got %d children, want 4", len(children))
	}
	wantPosition(t, "column1", children[0], 0, 0)
	wantPosition(t, "column2", children[1], 4, 0)
	wantPosition(t, "section", children[2], 0, 1)
	wantPosition(t, "column3", children[3], 0, 2)
	wantText(t, children[0], "abc", 0, 0, 0)
	wantText(t, children[1], "def", 0, 0, 0)
	wantText(t, children[2], "line1", 0, 0)
	wantText(t, children[3], "ghi", 0, 0, 0)
	wantText(t, children[3], "jkl", 0, 1, 0)
}

func TestColumnsMultipage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 2; column-gap: 1px }
        body { margin: 0; font-family: testfont;
               font-size: 1px; line-height: 1px }
        @page { margin: 0; size: 3px 2px }
      </style>
      <div>a b c d e f g</div>
    `)
	wantPages(t, pages, 2)
	_, columns := columnsOf(t, pages[0])
	if len(columns) != 2 {
		t.Fatalf("page 1: got %d columns, want 2", len(columns))
	}
	expectChildren(t, columns[0], 2)
	expectChildren(t, columns[1], 2)
	wantText(t, columns[0], "a", 0, 0)
	wantText(t, columns[0], "b", 1, 0)
	wantText(t, columns[1], "c", 0, 0)
	wantText(t, columns[1], "d", 1, 0)

	_, columns = columnsOf(t, pages[1])
	if len(columns) != 2 {
		t.Fatalf("page 2: got %d columns, want 2", len(columns))
	}
	expectChildren(t, columns[0], 2)
	expectChildren(t, columns[1], 1)
	wantText(t, columns[0], "e", 0, 0)
	wantText(t, columns[0], "f", 1, 0)
	wantText(t, columns[1], "g", 0, 0)
}

func TestColumnsMultipageSpan(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 2; column-gap: 1px }
        body { margin: 0; font-family: testfont;
               font-size: 1px; line-height: 1px }
        section { column-span: all }
        @page { margin: 0; size: 3px 2px }
      </style>
      <div>
        a b
        <section>cc dd</section>
        e
      </div>
    `)
	wantPages(t, pages, 2)
	_, body := pageBody(t, pages[0])
	div := expectChildren(t, body, 1)[0]
	kids := expectChildren(t, div, 3)
	column1, column2, section := kids[0], kids[1], kids[2]
	expectChildren(t, column1, 1)
	expectChildren(t, column2, 1)
	wantText(t, column1, "a", 0, 0, 0)
	wantText(t, column2, "b", 0, 0, 0)
	wantText(t, section, "cc", 0, 0)

	_, body = pageBody(t, pages[1])
	div = expectChildren(t, body, 1)[0]
	kids = expectChildren(t, div, 2)
	section, column1 = kids[0], kids[1]
	wantText(t, section, "dd", 0, 0)
	expectChildren(t, column1, 1)
	wantText(t, column1, "e", 0, 0, 0)
}

func TestColumnsMultipageSpanNested(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 2; column-gap: 1px }
        body { margin: 0; font-family: testfont;
               font-size: 1px; line-height: 1px }
        section { column-span: all }
        @page { margin: 0; size: 3px 2px }
      </style>
      <div>
        <section>
          <p>aa</p>
          <p>bb cc</p>
        </section>
        d e
      </div>
    `)
	wantPages(t, pages, 2)
	_, body := pageBody(t, pages[0])
	div := expectChildren(t, body, 1)[0]
	section := expectChildren(t, div, 1)[0]
	wantText(t, section, "aa", 0, 0, 0)
	wantText(t, section, "bb", 1, 0, 0)

	_, body = pageBody(t, pages[1])
	div = expectChildren(t, body, 1)[0]
	kids := expectChildren(t, div, 3)
	section, column1, column2 := kids[0], kids[1], kids[2]
	wantText(t, section, "cc", 0, 0, 0)
	expectChildren(t, column1, 1)
	expectChildren(t, column2, 1)
	wantText(t, column1, "d", 0, 0, 0)
	wantText(t, column2, "e", 0, 0, 0)
}

func TestColumnsBreaks(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 2; column-gap: 1px }
        body { margin: 0; font-family: testfont;
               font-size: 1px; line-height: 1px }
        @page { margin: 0; size: 3px 2px }
        section { break-before: always; }
      </style>
      <div>a<section>b</section><section>c</section></div>
    `)
	wantPages(t, pages, 2)
	_, columns := columnsOf(t, pages[0])
	if len(columns) != 2 {
		t.Fatalf("page 1: got %d columns, want 2", len(columns))
	}
	expectChildren(t, columns[0], 1)
	expectChildren(t, columns[1], 1)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[1], "b", 0, 0, 0)

	_, columns = columnsOf(t, pages[1])
	if len(columns) != 1 {
		t.Fatalf("page 2: got %d columns, want 1", len(columns))
	}
	expectChildren(t, columns[0], 1)
	wantText(t, columns[0], "c", 0, 0, 0)
}

// columnBreakPage lays out a 3px wide page with two columns and returns
// them.
func columnBreakPage(t *testing.T, sectionStyle, markup string) []boxes.Box {
	t.Helper()
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 2; column-gap: 1px }
        body { margin: 0; font-family: testfont;
               font-size: 1px; line-height: 1px }
        @page { margin: 0; size: 3px 10px }
        section { `+sectionStyle+` }
      </style>
      `+markup)
	wantPages(t, pages, 1)
	_, columns := columnsOf(t, pages[0])
	if len(columns) != 2 {
		t.Fatalf("got %d columns, want 2", len(columns))
	}
	return columns
}

func TestColumnsBreakAfterColumnInTheMiddle(t *testing.T) {
	columns := columnBreakPage(t, "break-after: column", `<div>a b <section>c</section> d</div>`)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[0], "b", 0, 1, 0)
	wantText(t, columns[0], "c", 1, 0, 0)
	wantText(t, columns[1], "d", 0, 0, 0)
}

func TestColumnsBreakAfterColumnFirst(t *testing.T) {
	columns := columnBreakPage(t, "break-after: column", `<div><section>a</section> b c d</div>`)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[1], "b", 0, 0, 0)
	wantText(t, columns[1], "c", 0, 1, 0)
	wantText(t, columns[1], "d", 0, 2, 0)
}

func TestColumnsBreakAfterAvoidColumn(t *testing.T) {
	columns := columnBreakPage(t, "break-after: avoid-column", `<div>a <section>b</section> c d</div>`)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[0], "b", 1, 0, 0)
	wantText(t, columns[0], "c", 2, 0, 0)
	wantText(t, columns[1], "d", 0, 0, 0)
}

func TestColumnsBreakBeforeColumnLast(t *testing.T) {
	columns := columnBreakPage(t, "break-before: column", `<div>a b c <section>d</section></div>`)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[0], "b", 0, 1, 0)
	wantText(t, columns[0], "c", 0, 2, 0)
	wantText(t, columns[1], "d", 0, 0, 0)
}

func TestColumnsBreakBeforeColumnInTheMiddle(t *testing.T) {
	columns := columnBreakPage(t, "break-before: column", `<div>a <section>b</section> c d</div>`)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[1], "b", 0, 0, 0)
	wantText(t, columns[1], "c", 1, 0, 0)
	wantText(t, columns[1], "d", 1, 1, 0)
}

func TestColumnsBreakBeforeAvoidColumn(t *testing.T) {
	columns := columnBreakPage(t, "break-before: avoid-column", `<div>a b <section>c</section> d</div>`)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[0], "b", 0, 1, 0)
	wantText(t, columns[0], "c", 1, 0, 0)
	wantText(t, columns[1], "d", 0, 0, 0)
}

func TestColumnsBreakInsideAvoidColumnFirst(t *testing.T) {
	columns := columnBreakPage(t, "break-inside: avoid-column", `<div><section>a b c</section> d</div>`)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[0], "b", 0, 1, 0)
	wantText(t, columns[0], "c", 0, 2, 0)
	wantText(t, columns[1], "d", 0, 0, 0)
}

func TestColumnsBreakInsideAvoidColumnLast(t *testing.T) {
	columns := columnBreakPage(t, "break-inside: avoid-column", `<div>a <section>b c d</section></div>`)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[1], "b", 0, 0, 0)
	wantText(t, columns[1], "c", 0, 1, 0)
	wantText(t, columns[1], "d", 0, 2, 0)
}

func TestColumnsBreakInsideAvoidColumnNotEmptyPage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 2; column-gap: 1px }
        body { margin: 0; font-family: testfont;
               font-size: 1px; line-height: 1px }
        @page { margin: 0; size: 3px 10px }
        section { break-inside: avoid-column }
      </style>
      <p>p</p>
      <div><section>a b c</section> d</div>
    `)
	wantPages(t, pages, 1)
	_, body := pageBody(t, pages[0])
	children := expectChildren(t, body, 2)
	p, div := children[0], children[1]
	wantText(t, p, "p", 0, 0)
	columns := expectChildren(t, div, 2)
	wantText(t, columns[0], "a", 0, 0, 0)
	wantText(t, columns[0], "b", 0, 1, 0)
	wantText(t, columns[0], "c", 0, 2, 0)
	wantText(t, columns[1], "d", 0, 0, 0)
}

func TestColumnsNotEnoughContent(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 5; column-gap: 0 }
        body { margin: 0; font-family: testfont; font-size: 1px }
        @page { margin: 0; size: 5px }
      </style>
      <div>a b c</div>
    `)
	wantPages(t, pages, 1)
	div, columns := columnsOf(t, pages[0])
	wantFloat(t, "div width", boxWidth(div), 5)
	if len(columns) != 3 {
		t.Fatalf("got %d columns, want 3", len(columns))
	}
	wantValues(t, "widths", columns, boxWidth, 1, 1, 1)
	wantValues(t, "x", columns, posX, 0, 1, 2)
	wantValues(t, "y", columns, posY, 0, 0, 0)
}

func TestColumnsHigherThanPage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 5; column-gap: 0 }
        body { margin: 0; font-family: testfont; font-size: 2px }
        @page { margin: 0; size: 5px 1px }
      </style>
      <div>a b c d e f g h</div>
    `)
	wantPages(t, pages, 2)
	div, columns := columnsOf(t, pages[0])
	wantFloat(t, "div width", boxWidth(div), 5)
	if len(columns) != 5 {
		t.Fatalf("page 1: got %d columns, want 5", len(columns))
	}
	for i, text := range []string{"a", "b", "c", "d", "e"} {
		wantText(t, columns[i], text, 0, 0)
	}

	div, columns = columnsOf(t, pages[1])
	wantFloat(t, "div width", boxWidth(div), 5)
	if len(columns) != 3 {
		t.Fatalf("page 2: got %d columns, want 3", len(columns))
	}
	for i, text := range []string{"f", "g", "h"} {
		wantText(t, columns[i], text, 0, 0)
	}
}

func TestColumnsEmpty(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 3 }
        body { margin: 0; font-family: testfont }
        @page { margin: 0; size: 3px; font-size: 1px }
      </style>
      <div></div>
    `)
	wantPages(t, pages, 1)
	div, columns := columnsOf(t, pages[0])
	wantFloat(t, "div width", boxWidth(div), 3)
	wantFloat(t, "div height", boxHeight(div), 0)
	if len(columns) != 0 {
		t.Fatalf("got %d columns, want 0", len(columns))
	}
}

func TestColumnsFixedHeight(t *testing.T) {
	for _, prop := range []string{"height", "min-height"} {
		t.Run(prop, func(t *testing.T) {
			noLogs(t)
			pages := paginate(t, fmt.Sprintf(`
      <style>
        div { columns: 4; column-gap: 0; %s: 10px }
        body { margin: 0; font-family: testfont; line-height: 1px }
        @page { margin: 0; size: 4px 50px; font-size: 1px }
      </style>
      <div>a b c</div>
    `, prop))
			wantPages(t, pages, 1)
			div, columns := columnsOf(t, pages[0])
			wantFloat(t, "div width", boxWidth(div), 4)
			if len(columns) != 3 {
				t.Fatalf("got %d columns, want 3", len(columns))
			}
			wantValues(t, "widths", columns, boxWidth, 1, 1, 1)
			wantValues(t, "heights", columns, boxHeight, 10, 10, 10)
			wantValues(t, "x", columns, posX, 0, 1, 2)
			wantValues(t, "y", columns, posY, 0, 0, 0)
		})
	}
}

func TestColumnsPadding(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 4; column-gap: 0; padding: 1px }
        body { margin: 0; font-family: testfont; line-height: 1px }
        @page { margin: 0; size: 6px 50px; font-size: 1px }
      </style>
      <div>a b c</div>
    `)
	wantPages(t, pages, 1)
	div, columns := columnsOf(t, pages[0])
	wantFloat(t, "div width", boxWidth(div), 4)
	wantFloat(t, "div height", boxHeight(div), 1)
	wantFloat(t, "div padding width", div.Base().PaddingWidth(), 6)
	wantFloat(t, "div padding height", div.Base().PaddingHeight(), 3)
	if len(columns) != 3 {
		t.Fatalf("got %d columns, want 3", len(columns))
	}
	wantValues(t, "widths", columns, boxWidth, 1, 1, 1)
	wantValues(t, "heights", columns, boxHeight, 1, 1, 1)
	wantValues(t, "x", columns, posX, 1, 2, 3)
	wantValues(t, "y", columns, posY, 1, 1, 1)
}

func TestColumnsBottomMargin(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        div { columns: 2; column-gap: 1px }
        body { margin: 0; font: 2px / 1 testfont }
        p { margin-bottom: 1em }
        @page { margin: 0; size: 5px 7px; font-size: 1px }
      </style>
      <div><p>a b c</p></div>
    `)
	wantPages(t, pages, 1)
	_, columns := columnsOf(t, pages[0])
	if len(columns) != 2 {
		t.Fatalf("got %d columns, want 2", len(columns))
	}
	p := expectChildren(t, columns[0], 1)[0]
	lines := expectChildren(t, p, 2)
	wantText(t, lines[0], "a", 0)
	wantText(t, lines[1], "b", 0)
	p = expectChildren(t, columns[1], 1)[0]
	lines = expectChildren(t, p, 1)
	wantText(t, lines[0], "c", 0)
}

func TestColumnsRelative(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        article { position: absolute; top: 3px }
        div { columns: 4; column-gap: 0; position: relative;
              top: 1px; left: 2px }
        body { margin: 0; font-family: testfont; line-height: 1px }
        @page { margin: 0; size: 4px 50px; font-size: 1px }
      </style>
      <div>a b c d<article>e</article></div>
    `)
	wantPages(t, pages, 1)
	div, columns := columnsOf(t, pages[0])
	wantFloat(t, "div width", boxWidth(div), 4)
	wantValues(t, "widths", columns, boxWidth, 1, 1, 1, 1)
	wantValues(t, "x", columns, posX, 2, 3, 4, 5)
	wantValues(t, "y", columns, posY, 1, 1, 1, 1)
	columnLine := expectChildren(t, columns[len(columns)-1], 1)[0]
	article := expectChildren(t, columnLine, 2)[1]
	absoluteLine := expectChildren(t, article, 1)[0]
	span := expectChildren(t, absoluteLine, 1)[0]
	wantFloat(t, "span x", posX(span), 5) // where the fourth column starts
	wantFloat(t, "span y", posY(span), 4) // 1px for the div and 3px for the article
}

func TestColumnsAfterFullPage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page {margin: 0; width: 100px; height: 100px}
        body {margin: 0; font-size: 1px}
      </style>
      <div style="height:95px">A</div>
      <div style="column-count:2">
        <div style="height:20px">B1</div>
        <div style="height:20px">B2</div>
        <div style="height:20px">B3</div>
      </div>
      <div style="height:95px">C</div>
    `)
	wantPages(t, pages, 3)

	div, _ := columnsOf(t, pages[0])
	wantFloat(t, "page 1 div y", posY(div), 0)
	wantText(t, div, "A", 0, 0)

	div, columns := columnsOf(t, pages[1])
	wantFloat(t, "page 2 div y", posY(div), 0)
	if len(columns) != 2 {
		t.Fatalf("page 2: got %d columns, want 2", len(columns))
	}
	wantFloat(t, "column1 y", posY(columns[0]), 0)
	wantFloat(t, "column2 y", posY(columns[1]), 0)
	divs := expectChildren(t, columns[0], 2)
	div3 := expectChildren(t, columns[1], 1)[0]
	wantFloat(t, "div1 y", posY(divs[0]), 0)
	wantFloat(t, "div3 y", posY(div3), 0)
	wantFloat(t, "div2 y", posY(divs[1]), 20)
	wantText(t, divs[0], "B1", 0, 0)
	wantText(t, divs[1], "B2", 0, 0)
	wantText(t, div3, "B3", 0, 0)

	div, _ = columnsOf(t, pages[2])
	wantFloat(t, "page 3 div y", posY(div), 0)
	wantText(t, div, "C", 0, 0)
}

func TestColumnsSplitOnTwoPagesWithFixedHeights(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page {margin: 0; width: 100px; height: 100px}
        body {margin: 0; font-size: 1px}
      </style>
      <div style="column-count:2">
        <div style="height:20px">B1</div>
        <div style="height:60px">B2</div>
        <div style="height:60px">B3</div>
        <div style="height:60px">B4</div>
      </div>
    `)
	wantPages(t, pages, 2)

	div, columns := columnsOf(t, pages[0])
	wantFloat(t, "page 1 div y", posY(div), 0)
	if len(columns) != 2 {
		t.Fatalf("page 1: got %d columns, want 2", len(columns))
	}
	wantFloat(t, "column1 y", posY(columns[0]), 0)
	wantFloat(t, "column2 y", posY(columns[1]), 0)
	divs := expectChildren(t, columns[0], 2)
	div3 := expectChildren(t, columns[1], 1)[0]
	wantFloat(t, "div1 y", posY(divs[0]), 0)
	wantFloat(t, "div3 y", posY(div3), 0)
	wantFloat(t, "div2 y", posY(divs[1]), 20)
	wantText(t, divs[0], "B1", 0, 0)
	wantText(t, divs[1], "B2", 0, 0)
	wantText(t, div3, "B3", 0, 0)

	div, columns = columnsOf(t, pages[1])
	wantFloat(t, "page 2 div y", posY(div), 0)
	if len(columns) != 1 {
		t.Fatalf("page 2: got %d columns, want 1", len(columns))
	}
	wantFloat(t, "column1 y", posY(columns[0]), 0)
	div1 := expectChildren(t, columns[0], 1)[0]
	wantFloat(t, "div1 y", posY(div1), 0)
	wantText(t, div1, "B4", 0, 0)
}

func TestColumnsChildWithMargin(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page {margin: 0; width: 100px; height: 100px}
        body {margin: 0; font-size: 10px}
      </style>
      <div style="column-count:2">
        <div style="height:20px; margin:5px">B1</div>
        <div style="height:60px">B2</div>
        <div style="height:60px">B3</div>
      </div>
    `)
	wantPages(t, pages, 1)
	div, columns := columnsOf(t, pages[0])
	wantFloat(t, "div y", posY(div), 0)
	if len(columns) != 2 {
		t.Fatalf("got %d columns, want 2", len(columns))
	}
	wantFloat(t, "column1 y", posY(columns[0]), 0)
	wantFloat(t, "column2 y", posY(columns[1]), 0)
	divs := expectChildren(t, columns[0], 2)
	div3 := expectChildren(t, columns[1], 1)[0]
	wantFloat(t, "div1 y", posY(divs[0]), 0)
	wantFloat(t, "div3 y", posY(div3), 0)
	wantFloat(t, "div2 y", posY(divs[1]), 30)
	wantFloat(t, "div height", boxHeight(div), 5+20+5+60)
	wantText(t, divs[0], "B1", 0, 0)
	wantText(t, divs[1], "B2", 0, 0)
	wantText(t, div3, "B3", 0, 0)
}

func TestColumnsInAbsoluteBox(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <div style="position:absolute">
        <div style="column-count:2">
          <div>a</div>
        </div>
      </div>
    `)
	wantPages(t, pages, 1)
	_, body := pageBody(t, pages[0])
	absolute := unwrapPlaceholder(expectChildren(t, body, 1)[0])
	wantFloat(t, "absolute y", posY(absolute), 0)
	div := expectChildren(t, absolute, 1)[0]
	wantFloat(t, "columns y", posY(div), 0)
	column := expectChildren(t, div, 1)[0]
	wantFloat(t, "column y", posY(column), 0)
}

func TestColumnsAvoidedBreaksAfterFullPage(t *testing.T) {
	noLogs(t)
	paginate(t, `
      <style>
        @page {width: 100px; height: 100px}
      </style>
      <div style="height: 1px"></div>
      <div style="columns: 2">
        <div style="break-after: avoid">
          <div style="height: 50px"></div>
        </div>
        <div style="break-after: avoid">
          <div style="height: 50px"></div>
          <p>a</p>
        </div>
      </div>
      <div style="height: 50px"></div>
    `)
}

func TestColumnsWiderThanTheContainer(t *testing.T) {
	noLogs(t)
	paginate(t, `
      <style>
        @page {width: 100px; height: 100px}
      </style>
      <div style="columns: 2; column-width: 100px; width: 10px">abc def</div>
    `)
}

func TestColumnsMovedToTheNextPage(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 50px 10px }
        body { font-size: 2px; line-height: 1 }
      </style>
      <div style="height: 8px"></div>
      <div style="column-count: 2">
        <div>a</div>
        <div style="break-inside: avoid">b<br>c<br>d</div>
      </div>
    `)
	wantPages(t, pages, 2)
	div, _ := columnsOf(t, pages[0])
	wantFloat(t, "page 1 div y", posY(div), 0)
	expectChildren(t, div, 0)
	_, columns := columnsOf(t, pages[1])
	if len(columns) != 2 {
		t.Fatalf("page 2: got %d columns, want 2", len(columns))
	}
	wantFloat(t, "column1 y", posY(columns[0]), 0)
	wantFloat(t, "column2 y", posY(columns[1]), 0)
}

func TestColumnsMarginTop(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 50px 10px }
        body { font-size: 2px; line-height: 1 }
      </style>
      <div style="column-count: 2; margin-top: 1em">
        a<br>b
      </div>
    `)
	wantPages(t, pages, 1)
	div, columns := columnsOf(t, pages[0])
	wantFloat(t, "div y", posY(div), 0)
	if len(columns) != 2 {
		t.Fatalf("got %d columns, want 2", len(columns))
	}
	wantFloat(t, "column1 y", posY(columns[0]), 2)
	wantFloat(t, "column2 y", posY(columns[1]), 2)
	wantFloat(t, "column1 child y", posY(at(t, columns[0], 0)), 2)
	wantFloat(t, "column2 child y", posY(at(t, columns[1], 0)), 2)
}

func TestColumnsGrid(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <div style="columns: 2">
        <div>1</div>
        <div style="display: grid">2</div>
      </div>
    `)
	wantPages(t, pages, 1)
	_, columns := columnsOf(t, pages[0])
	if len(columns) != 2 {
		t.Fatalf("got %d columns, want 2", len(columns))
	}
}

func TestColumnsFirstLetter(t *testing.T) {
	noLogs(t)
	pages := paginate(t, `
      <style>
        h1:first-letter { font-size: 120% }
        div { columns: 2 }
      </style>
      <div>
        <h1>test</h1>
        <h1>test</h1>
      </div>
    `)
	wantPages(t, pages, 1)
	_, columns := columnsOf(t, pages[0])
	if len(columns) != 2 {
		t.Fatalf("got %d columns, want 2", len(columns))
	}
	h1 := expectChildren(t, columns[0], 1)[0]
	h2 := expectChildren(t, columns[1], 1)[0]
	if h1.Base().ElementTag != "h1" || h2.Base().ElementTag != "h1" {
		t.Fatalf("column children are %q and %q, want h1", h1.Base().ElementTag, h2.Base().ElementTag)
	}
}

// A column count beyond the range of int is as large as possible on every
// platform: the columns are almost empty, one word in each.
func TestColumnCountBeyondTheIntegerRange(t *testing.T) {
	for _, count := range []string{"99999999999999999999", "calc(1e300)"} {
		t.Run(count, func(t *testing.T) {
			pages := paginate(t, fmt.Sprintf(`
      <style>
        div { column-count: %s; column-gap: 0 }
        body { margin: 0; font-family: testfont }
        @page { margin: 0; size: 400px 1000px }
      </style>
      <div>Ipsum dolor sit amet</div>
    `, count))
			wantPages(t, pages, 1)
			_, columns := columnsOf(t, pages[0])
			if len(columns) != 4 {
				t.Fatalf("got %d columns, want 4", len(columns))
			}
		})
	}
}
