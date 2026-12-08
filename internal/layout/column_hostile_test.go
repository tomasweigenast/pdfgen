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
	pages, err := paginateWithin(t, 20*time.Second, `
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
