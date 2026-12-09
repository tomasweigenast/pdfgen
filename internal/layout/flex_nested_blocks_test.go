package layout

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// nestedFlexColumns returns depth nested flex columns around a word, repeated
// copies times.
func nestedFlexColumns(depth, copies int) string {
	chain := strings.Repeat(`<div style="display:flex;flex-direction:column">`, depth) + "word" + strings.Repeat("</div>", depth)
	return `<style>body{font:10px/1 testfont}</style>` + strings.Repeat(chain, copies)
}

// countWords counts the text boxes holding "word" in the pages.
func countWords(pages []*boxes.PageBox) int {
	n := 0
	for _, page := range pages {
		for d := range boxes.Descendants(page, false) {
			if text, ok := d.(*boxes.TextBox); ok && text.Text == "word" {
				n++
			}
		}
	}
	return n
}

// A few levels of nested flex containers are a plain document, laid out in
// full.
func TestNestedFlexColumnsAreLaidOut(t *testing.T) {
	if raceEnabled {
		t.Skip("lays out nested flex containers, too large for the race detector")
	}
	noLogs(t)
	if got := countWords(paginate(t, nestedFlexColumns(7, 1))); got != 1 {
		t.Errorf("laid out %d words, want 1", got)
	}
}

// Past the work that nested containers may take, the deepest ones are laid
// out as blocks: the content stays, even when the document repeats them.
func TestDeepFlexColumnsKeepTheirContent(t *testing.T) {
	// A lower base keeps the test small: five levels instead of nine.
	LimitFlexGridLayouts(t, 20000)
	for _, tt := range []struct{ depth, copies int }{{16, 1}, {7, 20}} {
		logs := testutil.CaptureLogs(t)
		pages, err := paginateWithin(t, 30*time.Second, nestedFlexColumns(tt.depth, tt.copies))
		if err != nil {
			t.Fatalf("layout: %v", err)
		}
		if got := countWords(pages); got != tt.copies {
			t.Errorf("depth %d, %d copies: laid out %d words", tt.depth, tt.copies, got)
		}
		if !strings.Contains(strings.Join(logs.Warnings(), "\n"), "laid out as blocks") {
			t.Errorf("depth %d, %d copies: no warning: %q", tt.depth, tt.copies, logs.Warnings())
		}
	}
}
