package layout

import (
	"strings"
	"testing"
	"time"
)

func lowRepeatedBoxesLimit(limit int) func(*Context) {
	return func(ctx *Context) { ctx.repeatedBoxesLimit = limit }
}

// Every page repeats the fixed boxes of all the others: 300 pages with one
// fixed box each ask for 90000 copies.
func TestRepeatedFixedBoxesAreBounded(t *testing.T) {
	source := `<style>
        @page { size: 100px 20px; margin: 0 }
        body { margin: 0; font-family: testfont }
        p { margin: 0; height: 20px }
        i { position: fixed }
      </style>` + strings.Repeat("<p><i>x</i></p>", 300)
	_, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(10000))
	if err == nil || !strings.Contains(err.Error(), "repeat more than 10000 boxes") {
		t.Fatalf("got error %v, want the repeated boxes limit", err)
	}

	// Below the limit, each page has the fixed boxes of the others.
	pages, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(1<<20))
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	wantPages(t, pages, 300)
	html, _ := pageBody(t, pages[150])
	fixed := 0
	for _, child := range expectChildren(t, html, 300) {
		if tag := unwrapPlaceholder(child).Base().ElementTag; tag == "i" {
			fixed++
		}
	}
	if fixed != 299 {
		t.Fatalf("page 151 has %d fixed boxes of other pages, want 299", fixed)
	}
}

// Margin boxes are made again on every page, with their whole content.
func TestRepeatedMarginBoxContentIsBounded(t *testing.T) {
	source := `<style>
        @page { size: 100px 40px; margin: 10px;
                @top-center { content: '` + strings.Repeat("x ", 500) + `' } }
        body { margin: 0; font-family: testfont }
        p { margin: 0; height: 20px }
      </style>` + strings.Repeat("<p></p>", 200)
	_, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(20000))
	if err == nil || !strings.Contains(err.Error(), "repeat more than 20000 boxes") {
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
      </style><h1>` + strings.Repeat("<span>x</span> ", 300) + `</h1>` + strings.Repeat("<p></p>", 200)
	_, err := paginateWithin(t, 20*time.Second, source, lowRepeatedBoxesLimit(50000))
	if err == nil || !strings.Contains(err.Error(), "repeat more than 50000 boxes") {
		t.Fatalf("got error %v, want the repeated boxes limit", err)
	}
	pages, err := paginateWithin(t, 20*time.Second, source)
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	wantPages(t, pages, 200)
}
