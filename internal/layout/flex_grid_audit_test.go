package layout_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// renderWithin lays out a document and fails the test when it takes longer
// than limit, which is how a loop that makes no progress shows up.
func renderWithin(t *testing.T, limit time.Duration, source string) []*boxes.PageBox {
	t.Helper()
	limit *= layout.RaceSlowdown
	var pages []*boxes.PageBox
	done := make(chan struct{})
	go func() {
		defer close(done) // also when RenderPages fails the test
		pages = boxtest.RenderPages(t, `<style>@page{size:200px 200px}</style>`+source)
	}()
	select {
	case <-done:
		return pages
	case <-time.After(limit):
		t.Fatalf("layout did not finish in %v", limit)
		return nil
	}
}

// assertFiniteGeometry walks the boxes and fails on a position or a size that
// is NaN or infinite.
func assertFiniteGeometry(t *testing.T, box boxes.Box) {
	t.Helper()
	b := box.Base()
	for name, v := range map[string]float64{
		"x": b.PositionX, "y": b.PositionY, "width": b.Width.Or(0), "height": b.Height.Or(0),
	} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatalf("%v has a non-finite %s: %v", box, name, v)
		}
	}
	for _, c := range boxes.ChildrenOf(box) {
		assertFiniteGeometry(t, c)
	}
}

func TestGridSpanOfNamedLineTerminates(t *testing.T) {
	for _, flow := range []string{"row", "row dense", "column", "column dense"} {
		t.Run(flow, func(t *testing.T) {
			renderWithin(t, 20*time.Second, fmt.Sprintf(
				`<div style="display:grid;grid-auto-flow:%s"><div style="grid-row:span foo;grid-column:1">a</div>`+
					`<div style="grid-column:span foo;grid-row:1">b</div><div>c</div></div>`, flow))
		})
	}
}

func TestGridImplicitTracksAreCapped(t *testing.T) {
	// 400 items that each span 10000 rows would add four million implicit
	// tracks.
	items := strings.Repeat(`<div style="grid-row:span 10000">a</div>`, 400)
	pages := renderWithin(t, 20*time.Second, `<div style="display:grid">`+items+`</div>`)
	for _, p := range pages {
		assertFiniteGeometry(t, p)
	}
}

func TestGridImplicitColumnsAreCapped(t *testing.T) {
	items := strings.Repeat(`<div style="grid-column:span 10000">a</div>`, 400)
	renderWithin(t, 20*time.Second, `<div style="display:grid;grid-auto-flow:column">`+items+`</div>`)
}

func TestGridPlacementWorkIsBounded(t *testing.T) {
	for name, style := range map[string]string{
		"dense":  `grid-auto-flow:row dense`,
		"sparse": ``,
	} {
		t.Run(name, func(t *testing.T) {
			count := 1500
			if layout.RaceSlowdown > 1 {
				// The items placed take gigabytes under the race detector.
				count = 500
			}
			items := strings.Repeat(`<div style="grid-column:1;grid-row:span 3">a</div>`, count)
			renderWithin(t, 20*time.Second, `<div style="display:grid;grid-auto-rows:0;`+style+`">`+items+`</div>`)
		})
	}
}

func TestGridRepeatCountIsCapped(t *testing.T) {
	for name, template := range map[string]string{
		"tracks": `repeat(100000000, 1px)`,
		"nested": `repeat(100000, repeat(100000, 1px))`,
		"names":  `repeat(100000, repeat(100000, [a]))`,
	} {
		t.Run(name, func(t *testing.T) {
			pages := renderWithin(t, 20*time.Second,
				`<div style="display:grid;grid-template-columns:`+template+`"><div>x</div><div>y</div></div>`)
			for _, p := range pages {
				assertFiniteGeometry(t, p)
			}
		})
	}
}

// nested wraps leaf in depth containers whose styles repeat from styles.
func nested(depth int, styles []string, leaf string) string {
	s := leaf
	for i := 0; i < depth; i++ {
		s = fmt.Sprintf(`<div style="%s">%s</div>`, styles[i%len(styles)], s)
	}
	return s
}

// limitFlexGridUnderRace lowers the layout limit of nested containers under the
// race detector, whose slowdown and memory would otherwise be too much for the
// tests that spend all of it.
func limitFlexGridUnderRace(t *testing.T) {
	t.Helper()
	if layout.RaceSlowdown > 1 {
		layout.LimitFlexGridLayouts(t, 2000)
	}
}

func TestDeeplyNestedFlexAndGridTerminate(t *testing.T) {
	limitFlexGridUnderRace(t)
	for name, styles := range map[string][]string{
		"row":    {"display:flex"},
		"column": {"display:flex;flex-direction:column"},
		"grid":   {"display:grid"},
		"mixed":  {"display:flex", "display:grid", "display:flex;flex-direction:column"},
	} {
		t.Run(name, func(t *testing.T) {
			pages := renderWithin(t, 20*time.Second, nested(40, styles, "x"))
			for _, p := range pages {
				assertFiniteGeometry(t, p)
			}
		})
	}
}

func TestWideTreeOfFlexContainersTerminates(t *testing.T) {
	limitFlexGridUnderRace(t)
	// Three branches per level and about 90 kB: without a limit the layouts
	// of the items multiply at every level.
	src := "x"
	for len(src) < 90000/(layout.RaceSlowdown*4) {
		src = fmt.Sprintf(`<div style="display:flex;flex-direction:column">%s%s%s</div>`, src, src, src)
	}
	renderWithin(t, 60*time.Second, src)
}

// Nested grids with a padding that is a negative percentage would grow at
// each level: the padding is clamped to zero, and the pages progress.
func TestNestedGridsWithNegativeCalcPaddingTerminate(t *testing.T) {
	failure := &layoutError{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		boxtest.RenderPages(failure, `<style>.a{display:grid;padding:calc(-50% - 7.5px)}</style>`+
			`<div class="a"><div class="a"><div class="a">word</div></div></div>`)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second * layout.RaceSlowdown):
		t.Fatal("layout did not finish in time")
	}
	if failure.message != "" {
		t.Fatalf("unexpected layout error: %s", failure.message)
	}
}

// Containers that each hold many plain items multiply the work of their items
// with the depth, like containers with one item.
func TestDeepFlexChainsOfManyItemsTerminate(t *testing.T) {
	depth, items := 8, 50
	if layout.RaceSlowdown > 1 {
		depth, items = 4, 10
	}
	leaf := "x"
	for i := 0; i < depth; i++ {
		leaf = `<div style="display:flex">` + strings.Repeat(`<div>a</div>`, items) + leaf + `</div>`
	}
	pages := renderWithin(t, 20*time.Second, leaf)
	for _, p := range pages {
		assertFiniteGeometry(t, p)
	}
}
