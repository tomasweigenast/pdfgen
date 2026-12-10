package layout

import (
	"strings"
	"testing"
)

// A grid has at most maxGridTracks rows past each end, whatever the spans of
// its items ask for: with rows of one pixel, the height of the grid is the
// count of its tracks.
func TestGridTrackCountIsBounded(t *testing.T) {
	items := strings.Repeat(`<div style="grid-row:span 100000">a</div>`, 3) +
		`<div style="grid-row:-100000 / span 2">b</div>`
	pages := gridPages(t, 1, `<style>@page{size:100px 100000px}body{font:1px/1 testfont}</style>
      <article style="display:grid;grid-auto-rows:1px">`+items+`</article>`)
	_, body := pageBody(t, pages[0])
	article := expectChildren(t, body, 1)[0]
	if h := boxHeight(article); h > 2*maxGridTracks {
		t.Fatalf("the grid has %v rows, want at most %d", h, 2*maxGridTracks)
	}
}
