package layout

import (
	"testing"
	"time"
)

// Items that span thousands of tracks back from a line before the explicit
// grid add as many implicit tracks before it: adding them one by one copied
// all the tracks each time, and such a page took seconds.
func TestGridTracksFarBeforeTheExplicitGridAreAddedAtOnce(t *testing.T) {
	source := `<style>body{font:2px/1 testfont}</style><div style="display:grid">` +
		`<div style="grid-row:span 9000/-999;grid-column:span 9000/-999">a</div>` +
		`<div style="grid-row:span 8000/-998;grid-column:span 8000/-998">b</div></div>`
	start := time.Now()
	paginate(t, source)
	if d := time.Since(start); d > 2*time.Second*raceSlowdown {
		t.Errorf("layout took %v", d)
	}
}
