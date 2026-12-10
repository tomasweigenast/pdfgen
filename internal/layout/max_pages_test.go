package layout

import (
	"fmt"
	"strings"
	"testing"
)

// A page costs about 100 kB, and a tiny page with one word on it two bytes
// of the document: 100 kB of words made 50 000 pages and more than 4 GB.
// The layout fails past maxPages pages.
func TestTooManyPagesFail(t *testing.T) {
	if testing.Short() {
		t.Skip("lays out thousands of pages")
	}
	if raceEnabled {
		// The pages take about 700 MB, and five times as much under the
		// race detector.
		t.Skip("lays out thousands of pages, too large for the race detector")
	}
	source := `<style>@page{size:4px;margin:0}body{margin:0}p{margin:0;font-size:2px;line-height:4px;width:1px}</style><p>` +
		strings.Repeat("a ", maxPages+1) + `</p>`
	_, err := paginateWithError(t, source)
	if want := fmt.Sprintf("more than %d pages", maxPages); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
}
