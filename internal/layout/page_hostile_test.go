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
	wantRepeatedBoxesLimit(t, source, 5000, 120)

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
	wantRepeatedBoxesLimit(t, source, 2000, 200)
}

// A running element is copied into the margin boxes of every page.
func TestRepeatedRunningElementsAreBounded(t *testing.T) {
	source := `<style>
        @page { size: 100px 40px; margin: 10px; @top-center { content: element(header) } }
        body { margin: 0; font-family: testfont }
        h1 { position: running(header) }
        p { margin: 0; height: 20px }
      </style><h1>` + strings.Repeat("<span>x</span> ", 100) + `</h1>` + strings.Repeat("<p></p>", 200)
	wantRepeatedBoxesLimit(t, source, 10000, 200)
	wantPages(t, paginate(t, source), 200)
}

// wantRepeatedBoxesLimit lays out source with the limit of repeated boxes
// lowered to limit, and checks that the layout warns about the limit, keeps
// its pages and leaves the margin boxes out of the last page.
func wantRepeatedBoxesLimit(t *testing.T, source string, limit, wantPageCount int) {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	pages, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(limit))
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	if want := fmt.Sprintf("repeat more than %d boxes", limit); !strings.Contains(strings.Join(logs.Warnings(), "\n"), want) {
		t.Errorf("no warning about the limit: %q", logs.Warnings())
	}
	wantPages(t, pages, wantPageCount)
	last := pages[len(pages)-1]
	for _, child := range last.Children {
		if _, ok := child.(*boxes.MarginBox); ok {
			t.Errorf("the last page has a margin box past the limit")
		}
	}
}

// A running element is copied into the page margins. Its own content is
// not a page margin: an element whose content shows the running element
// again would be copied inside each of its copies.
func TestRunningElementThatShowsItselfIsCopiedOnce(t *testing.T) {
	pages, err := paginateWithin(t, 20*time.Second, `
      <style>
        @page { size: 200px 150px; margin: 30px; @top-center { content: element(e) } }
        html { font-family: testfont; font-size: 8px }
        * { position: running(e); content: element(e) }
      </style>
      <body><span>a b <span>c </span></span></body>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
}
