package layout

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// nestedFootnotes returns a paragraph with footnotes that call each other,
// depth levels deep.
func nestedFootnotes(depth int) string {
	return `
      <style>
        @page { size: 100px 1000px; margin: 0 }
        body { margin: 0; font-family: testfont; font-size: 2px; line-height: 2px }
        .note { float: footnote; margin: 0 }
      </style>
      <p>` + strings.Repeat(`<span class="note">x`, depth) + strings.Repeat("</span>", depth) + `</p>`
}

// Laying out a footnote lays out the footnotes it calls while its area is
// laid out, keeping a copy of the area at each level: time and memory grow
// as the square of the depth. Footnotes nested deeper than the limit are
// left out with a warning.
func TestDeeplyNestedFootnotesAreLeftOut(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	pages := paginate(t, nestedFootnotes(maxFootnoteNesting+10))
	notes := 0
	for _, page := range pages {
		notes += footnotesOn(page)
	}
	if notes != maxFootnoteNesting {
		t.Fatalf("got %d footnotes, want %d", notes, maxFootnoteNesting)
	}
	warned := false
	for _, warning := range logs.Warnings() {
		warned = warned || strings.Contains(warning, "nested")
	}
	if !warned {
		t.Fatalf("no warning about nested footnotes in %q", logs.Warnings())
	}
}

func TestNestedFootnotesUpToTheLimit(t *testing.T) {
	noLogs(t)
	pages := paginate(t, nestedFootnotes(maxFootnoteNesting))
	wantPages(t, pages, 1)
	if got := footnotesOn(pages[0]); got != maxFootnoteNesting {
		t.Fatalf("got %d footnotes, want %d", got, maxFootnoteNesting)
	}
}

// Each footnote laid out on a page lays out all those of the page again, so
// a page of thousands of footnotes that take no room (they never fill the
// page) took time and memory as the square of their number: 1000 calls in 55
// kB went through 3 GB. At most maxPageFootnotes stay on a page; the others
// go to the following ones, none is lost.
func TestFootnotesPerPageAreBounded(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	const calls = 3*maxPageFootnotes + 20
	pages := paginate(t, `
      <style>
        @page { size: 100px 1000px; margin: 0 }
        body { margin: 0; font-family: testfont; font-size: 2px; line-height: 2px }
        .note { float: footnote; margin: 0; height: 0 }
      </style>
      <p>`+strings.Repeat(`a<span class="note">n</span>`, calls)+`</p>`)
	total := 0
	for i, page := range pages {
		n := footnotesOn(page)
		if n > maxPageFootnotes {
			t.Errorf("page %d has %d footnotes, more than %d", i+1, n, maxPageFootnotes)
		}
		total += n
	}
	if total != calls {
		t.Errorf("got %d footnotes, want %d", total, calls)
	}
	warned := false
	for _, warning := range logs.Warnings() {
		warned = warned || strings.Contains(warning, "footnotes")
	}
	if !warned {
		t.Errorf("no warning about moving footnotes in %q", logs.Warnings())
	}
}
