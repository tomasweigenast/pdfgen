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
