package layout

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// A block that cannot leave the previous one (break-before: avoid) moves it
// to the next column, so the measured "next box" is only 1px high and the
// balancing height grows 1px per pass, from half the content up to the page
// height. Each pass lays out the whole text again.
func TestColumnBalancingIsBounded(t *testing.T) {
	text := strings.Repeat("lorem ", 200)
	// The bounded balancing takes a fraction of a second, or a few on a slow
	// CI runner, the unbounded one more than fifteen.
	pages, err := paginateWithin(t, 10*time.Second, `
      <style>
        @page { size: 800px 40000px; margin: 0 }
        body { margin: 0; font-family: testfont }
        p { margin: 0; font-size: 1px; line-height: 1px }
      </style>
      <div style="columns: 2; column-gap: 0">
        <p>`+text+`</p>
        <div style="height: 1px"></div>
        <div style="height: 36000px; break-before: avoid"></div>
      </div>`)
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	wantPages(t, pages, 1)
	_, columns := columnsOf(t, pages[0])
	if len(columns) != 2 {
		t.Fatalf("got %d columns, want 2", len(columns))
	}
	// The text stays in the first column, the two blocks go together to
	// the second one, which is as high as they are.
	if got := len(boxes.ChildrenOf(columns[0])); got != 1 {
		t.Fatalf("first column has %d children, want 1", got)
	}
	if got := len(boxes.ChildrenOf(columns[1])); got != 2 {
		t.Fatalf("second column has %d children, want 2", got)
	}
}

// Past the linear passes, the search finds the height that 1px steps from
// the last failing height would find, when higher columns always fit.
func TestBalanceSearch(t *testing.T) {
	for _, tt := range []struct {
		name                 string
		low, fitsAt, maximum float64
		want                 float64
		overflow             bool
	}{
		{"next pixel", 10, 11, 1000, 11, false},
		{"far", 10.5, 777.25, 1000, 777.5, false},
		{"at maximum", 10, 1000, 1000, 1000, false},
		{"never", 10, 2000, 1000, 1000, true},
		{"huge page", 0, 3e6, 1e300, 3e6, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			search := balanceSearch{step: 1, low: tt.low}
			height := tt.low + 1
			for passes := 0; ; passes++ {
				if passes > maxSearchBalancingPasses {
					t.Fatalf("search did not end after %d passes", passes)
				}
				next, done, overflow := search.next(height, height >= tt.fitsAt, tt.maximum)
				height = next
				if done {
					if height != tt.want || overflow != tt.overflow {
						t.Fatalf("got %v (overflow %v), want %v (overflow %v)", height, overflow, tt.want, tt.overflow)
					}
					return
				}
			}
		})
	}
}

// A column width and a gap of 0 fit infinitely many columns: the count
// must not depend on how the platform converts an infinite float to int.
func TestZeroColumnWidth(t *testing.T) {
	pages := paginate(t, `
      <style>
        @page { size: 200px 200px; margin: 0 }
        body { margin: 0; font-family: testfont }
      </style>
      <div style="columns: 0px 5; column-gap: 0; height: 50px"><p>a b c d e f</p></div>`)
	wantPages(t, pages, 1)
	_, columns := columnsOf(t, pages[0])
	// Five columns of 40px, three of them with content.
	if len(columns) != 3 {
		t.Fatalf("got %d columns, want 3", len(columns))
	}
	for _, column := range columns {
		if width := boxWidth(column); width != 40 {
			t.Fatalf("column width = %v, want 40", width)
		}
	}
}

func TestColumnsThatFit(t *testing.T) {
	for _, tt := range []struct {
		available, gap, width float64
		want                  int
	}{
		{300, 0, 100, 3},
		{300, 10, 100, 2},
		{50, 0, 100, 1},
		{200, 0, 0, maxColumnsThatFit},
		{0, 0, 0, 1},
		{1e300, 0, 1, maxColumnsThatFit},
	} {
		if got := columnsThatFit(tt.available, tt.gap, tt.width); got != tt.want {
			t.Errorf("columnsThatFit(%v, %v, %v) = %d, want %d", tt.available, tt.gap, tt.width, got, tt.want)
		}
	}
}

func nestedColumns(depth int) string {
	return `
      <style>
        @page { size: 200px 100px; margin: 0 }
        body { margin: 0; font-family: testfont; font-size: 2px; line-height: 2px }
        div { columns: 2; column-gap: 0 }
      </style>` + strings.Repeat("<div>", depth) + strings.Repeat("x ", 50) + strings.Repeat("</div>", depth)
}

// Each multi-column container lays out its content several times: nested
// containers take exponential time and memory. The deeper ones are laid out
// as blocks.
func TestDeeplyNestedColumnsAreBounded(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	if _, err := paginateWithin(t, 20*time.Second, nestedColumns(12)); err != nil {
		t.Fatalf("layout: %v", err)
	}
	warned := false
	for _, warning := range logs.Warnings() {
		warned = warned || strings.Contains(warning, "Multi-column layout nested")
	}
	if !warned {
		t.Fatalf("no warning about nested multi-column layout in %q", logs.Warnings())
	}
}

func TestNestedColumnsUpToTheLimit(t *testing.T) {
	noLogs(t)
	pages := paginate(t, nestedColumns(maxColumnNesting))
	_, columns := columnsOf(t, pages[0])
	if len(columns) != 2 || !columns[0].Base().IsColumn {
		t.Fatalf("outer container has %d children, want 2 columns", len(columns))
	}
	inner := boxes.ChildrenOf(columns[0])
	if len(inner) != 1 {
		t.Fatalf("first column has %d children, want the inner container", len(inner))
	}
	if got := boxes.ChildrenOf(inner[0]); len(got) != 2 || !got[0].Base().IsColumn {
		t.Fatalf("inner container has %d children, want 2 columns", len(got))
	}
}

// Columns of zero width hold a word each, and splitting the paragraph for
// each of them read the whole rest of its text: the layout took a time
// quadratic in the length of the paragraph.
func TestManyNarrowColumnsAreLinear(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector makes the layout of 4000 columns too slow")
	}
	for _, style := range []string{"column-width: 0; column-gap: 0", "column-count: 20000; column-gap: 0"} {
		t.Run(style, func(t *testing.T) {
			_, err := paginateWithin(t, 20*time.Second, `
      <style>
        @page { size: 200px 200px; margin: 0 }
        body { margin: 0; font-family: testfont; font-size: 2px; line-height: 2px }
      </style>
      <div style="`+style+`"><p>`+strings.Repeat("word ", 4000)+`</p></div>`)
			if err != nil {
				t.Fatalf("layout: %v", err)
			}
		})
	}
}

// Hyphenating the paragraph in each narrow column looked for the next break
// in the whole rest of the paragraph, and tried every soft hyphen of it.
func TestManyNarrowColumnsOfHyphenatedText(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector makes the layout of hundreds of columns too slow")
	}
	for _, test := range []struct {
		name, paragraph, word string
		words                 int
	}{
		{"auto", `lang="en" style="hyphens: auto"`, "wonderfully ", 1000},
		{"manual", `style="hyphens: manual"`, "won\u00adder\u00adful\u00adly ", 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := paginateWithin(t, 20*time.Second, `
      <style>
        @page { size: 200px 200px; margin: 0 }
        body { margin: 0; font-family: testfont; font-size: 2px; line-height: 2px }
      </style>
      <div style="column-width: 0; column-gap: 0"><p `+test.paragraph+`>`+strings.Repeat(test.word, test.words)+`</p></div>`)
			if err != nil {
				t.Fatalf("layout: %v", err)
			}
		})
	}
}

// A multi-column container laid out as a block, because it is nested too
// deep, is placed beside a float as the block it becomes: its box keeps the
// full width and its lines go around the float.
func TestTooDeepColumnsBesideAFloat(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	pages := paginate(t, `
      <style>
        @page { size: 200px 200px; margin: 0 }
        body { margin: 0; font-family: testfont; font-size: 2px }
        div { columns: 1 }
      </style>`+strings.Repeat("<div>", maxColumnNesting)+`
      <i style="display: block; float: left; width: 30px; height: 50px"></i>
      <section style="columns: 2; column-gap: 0">x</section>
      <article>x</article>`)
	if len(logs.Warnings()) == 0 {
		t.Fatal("no warning about nested multi-column layout")
	}
	placed := map[string][2]float64{}
	for box := range boxes.Descendants(pages[0], true) {
		tag := box.Base().ElementTag
		if tag != "section" && tag != "article" {
			continue
		}
		if _, ok := placed[tag]; !ok {
			placed[tag] = [2]float64{box.Base().PositionX, boxWidth(box)}
		}
		if line, ok := box.(*boxes.LineBox); ok {
			placed[tag+" line"] = [2]float64{line.PositionX, boxWidth(line)}
		}
	}
	for _, key := range []string{"section", "section line"} {
		article := strings.Replace(key, "section", "article", 1)
		if placed[key] != placed[article] {
			t.Errorf("%s at x, width %v, want %v as the %s", key, placed[key], placed[article], article)
		}
	}
	if got := placed["section line"][0]; got != 30 {
		t.Errorf("section line at x=%v, want 30 beside the float", got)
	}
}

// A column width and a gap of 0 fit as many columns as the count can hold.
// Content that no column of the measured height takes, such as a float
// wider than the columns, would be measured in each of them.
func TestUnboundedColumnsWithContentThatDoesNotFit(t *testing.T) {
	pages, err := paginateWithin(t, 20*time.Second, `
      <style>
        @page { size: 200px 200px; margin: 0 }
        body { margin: 0; font-family: testfont; font-size: 8px }
      </style>
      <div style="columns: 0; column-gap: 0">a
        <h1>b c d e
          <p style="columns: 18">f<br></p>
          <span style="float: right; font-size: 30px">g h <i style="display: block"></i></span>
        </h1>
      </div>`)
	if err != nil {
		t.Logf("layout: %v", err)
		return
	}
	if len(pages) > 50 {
		t.Fatalf("got %d pages", len(pages))
	}
}
