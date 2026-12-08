package layout

import (
	"strings"
	"testing"
	"time"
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
	_, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(5000))
	if err == nil || !strings.Contains(err.Error(), "repeat more than 5000 boxes") {
		t.Fatalf("got error %v, want the repeated boxes limit", err)
	}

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
	_, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(2000))
	if err == nil || !strings.Contains(err.Error(), "repeat more than 2000 boxes") {
		t.Fatalf("got error %v, want the repeated boxes limit", err)
	}
}

// A running element is copied into the margin boxes of every page.
func TestRepeatedRunningElementsAreBounded(t *testing.T) {
	source := `<style>
        @page { size: 100px 40px; margin: 10px; @top-center { content: element(header) } }
        body { margin: 0; font-family: testfont }
        h1 { position: running(header) }
        p { margin: 0; height: 20px }
      </style><h1>` + strings.Repeat("<span>x</span> ", 100) + `</h1>` + strings.Repeat("<p></p>", 200)
	_, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(10000))
	if err == nil || !strings.Contains(err.Error(), "repeat more than 10000 boxes") {
		t.Fatalf("got error %v, want the repeated boxes limit", err)
	}
	wantPages(t, paginate(t, source), 200)
}
