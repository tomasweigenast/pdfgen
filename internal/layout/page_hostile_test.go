package layout

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func lowRepeatedBoxesLimit(limit int) func(*Context) {
	return func(ctx *Context) { ctx.repeatedBoxesLimit = limit }
}

// Every page repeats the fixed boxes of all the others: 120 pages with one
// fixed box each ask for 14400 copies.
func TestRepeatedFixedBoxesAreBounded(t *testing.T) {
	source := `<style>
        @page { size: 100px 20px; margin: 0 }
        body { margin: 0; font-family: testfont }
        p { margin: 0; height: 20px }
        i { position: fixed }
      </style>` + strings.Repeat("<p><i>x</i></p>", 120)
	wantRepeatedBoxesLimit(t, source, 5000)

	// Below the limit, each page has the fixed boxes of the others.
	pages, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(1<<20))
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	wantPages(t, pages, 120)
	html, _ := pageBody(t, pages[60])
	fixed := 0
	for _, child := range expectChildren(t, html, 120) {
		if tag := unwrapPlaceholder(child).Base().ElementTag; tag == "i" {
			fixed++
		}
	}
	if fixed != 119 {
		t.Fatalf("page 61 has %d fixed boxes of other pages, want 119", fixed)
	}
}

// Margin boxes are made again on every page, with their whole content.
func TestRepeatedMarginBoxContentIsBounded(t *testing.T) {
	source := `<style>
        @page { size: 100px 40px; margin: 10px;
                @top-center { content: '` + strings.Repeat("x ", 100) + `' } }
        body { margin: 0; font-family: testfont }
        p { margin: 0; height: 20px }
      </style>` + strings.Repeat("<p></p>", 200)
	wantRepeatedBoxesLimit(t, source, 2000)
}

// A running element is copied into the margin boxes of every page.
func TestRepeatedRunningElementsAreBounded(t *testing.T) {
	source := `<style>
        @page { size: 100px 40px; margin: 10px; @top-center { content: element(header) } }
        body { margin: 0; font-family: testfont }
        h1 { position: running(header) }
        p { margin: 0; height: 20px }
      </style><h1>` + strings.Repeat("<span>x</span> ", 100) + `</h1>` + strings.Repeat("<p></p>", 200)
	wantRepeatedBoxesLimit(t, source, 10000)
	wantPages(t, paginate(t, source), 200)
}

// wantRepeatedBoxesLimit lays out source with the limit of repeated boxes
// lowered to limit, and checks that the layout warns about the limit and
// keeps the pages, once without the limit and once with it.
func wantRepeatedBoxesLimit(t *testing.T, source string, limit int) {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	full, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(1<<30))
	if err != nil {
		t.Fatalf("layout without the limit: %v", err)
	}
	pages, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(limit))
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	if want := fmt.Sprintf("repeat more than %d boxes", limit); !strings.Contains(strings.Join(logs.Warnings(), "\n"), want) {
		t.Errorf("no warning about the limit: %q", logs.Warnings())
	}
	if len(pages) != len(full) {
		t.Errorf("got %d pages, want %d", len(pages), len(full))
	}
	repeated := 0
	for _, page := range pages {
		repeated += len(page.Children) - 1
	}
	fullRepeated := 0
	for _, page := range full {
		fullRepeated += len(page.Children) - 1
	}
	if fixed := countFixedCopies(pages); repeated >= fullRepeated && fixed >= countFixedCopies(full) {
		t.Errorf("the pages repeat as much content as without the limit")
	}
}

// countFixedCopies counts the boxes of the page roots that are not their
// original children.
func countFixedCopies(pages []*boxes.PageBox) int {
	n := 0
	for _, page := range pages {
		n += len(boxes.ChildrenOf(page.Children[0]))
	}
	return n
}
