package layout

import (
	"strings"
	"testing"
	"time"
)

// Each float shrinks to fit its content, which holds all the floats inside
// it: measuring that content again at each level is quadratic in the depth,
// and this page took fifteen seconds.
func TestDeeplyNestedFloatsMeasureTheirContentOnce(t *testing.T) {
	noLogs(t)
	const depth = 400
	source := `<style>body{font:10px/1 testfont} div{float:left}</style>` +
		strings.Repeat("<div>"+strings.Repeat("x y ", 10), depth) + strings.Repeat("</div>", depth)
	start := time.Now()
	paginate(t, source)
	if d := time.Since(start); d > 5*time.Second*raceSlowdown {
		t.Errorf("layout took %v", d)
	}
}
