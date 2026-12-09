package layout

import (
	"strings"
	"testing"
	"time"
)

// A margin box with a long text on one line is a few boxes, but its text
// costs about 125 bytes a letter on every page: 20 kB of a document with
// sixteen such boxes took more than 4 GB on 2000 pages. The repeated text
// counts too, one box for each repeatedTextBytes bytes.
func TestRepeatedMarginBoxTextIsCounted(t *testing.T) {
	page := func(text string) string {
		return `<style>
        @page { size: 100px 40px; margin: 10px;
                @top-center { content: '` + text + `'; white-space: nowrap } }
        body { margin: 0; font-family: testfont }
        p { margin: 0; height: 20px }
      </style>` + strings.Repeat("<p></p>", 10)
	}
	// Ten pages repeat three boxes each: the margin box, its line and its
	// text.
	if _, err := paginateWithin(t, 20*time.Second, page("x"), lowRepeatedBoxesLimit(300)); err != nil {
		t.Fatalf("short margin text: %v", err)
	}
	_, err := paginateWithin(t, 20*time.Second, page(strings.Repeat("x", 1000)), lowRepeatedBoxesLimit(300))
	if err == nil || !strings.Contains(err.Error(), "repeat more than 300 boxes") {
		t.Fatalf("long margin text: got error %v, want the repeated boxes limit", err)
	}
}
