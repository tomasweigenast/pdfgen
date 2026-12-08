package svg

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

const auditHead = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="100" height="100">`

// mustDraw draws the document and fails the test on a panic that is not a
// render error, which is what the callers recover from.
func mustDraw(t *testing.T, doc string) (content string, err error) {
	t.Helper()
	c, _, err := drawForFuzz([]byte(doc))
	return string(c), err
}

// A repeated radial gradient whose inner circle is larger than the outer one
// has a negative repeat count; the drawing fails as a render error instead of
// indexing outside the stops.
func TestRadialGradientWithInnerCircleLargerThanOuter(t *testing.T) {
	_, err := mustDraw(t, auditHead+`<radialGradient id="g" r="5" fr="12.5" spreadMethod="repeat">
		<stop offset="0" stop-color="red"/><stop offset="1" stop-color="blue"/></radialGradient>
		<rect width="100" height="100" fill="url(#g)"/></svg>`)
	if err == nil || !strings.Contains(err.Error(), "repeat") {
		t.Fatalf("err = %v, want a failure about the repeat count", err)
	}
}

// The bounding box of a path is computed in one pass over its data: a path of
// n commands used to copy the rest of the data for each of them, which took
// minutes for a few hundred kilobytes.
func TestPathBoundingBoxDoesNotCopyTheRestOfTheData(t *testing.T) {
	for name, command := range map[string]string{
		"arcs":        " a5 5 0 1 1 10 0",
		"horizontals": " h1",
		"verticals":   " v1",
	} {
		t.Run(name, func(t *testing.T) {
			d := "M0 0" + strings.Repeat(command, 6000)
			doc, err := Parse([]byte(auditHead+`<path d="`+d+`"/></svg>`), "", Env{})
			if err != nil {
				t.Fatal(err)
			}
			doc.setSVGSize(doc.tree, 100, 100)
			node := doc.tree.Children()[0]

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			boundingBoxPath(doc, node, 12)
			runtime.ReadMemStats(&after)
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 32<<20 {
				t.Errorf("allocated %d MB for %d bytes of path data", allocated>>20, len(d))
			}
		})
	}
}

// A dash array is repeated by every shape that inherits it, so a long one
// would multiply the size of the content stream by the number of shapes.
func TestLongDashArrayFailsTheDocument(t *testing.T) {
	long := strings.Repeat("1 ", maxDashArrayLength+1)
	_, err := mustDraw(t, auditHead+`<g stroke="red" stroke-dasharray="`+long+`"><rect width="5" height="5"/></g></svg>`)
	if err == nil || !strings.Contains(err.Error(), "dash") {
		t.Fatalf("err = %v, want a failure about the dash array", err)
	}

	ok := strings.Repeat("1 ", maxDashArrayLength)
	if _, err := mustDraw(t, auditHead+`<g stroke="red" stroke-dasharray="`+ok+`"><rect width="5" height="5"/></g></svg>`); err != nil {
		t.Errorf("dash array of %d values: %v", maxDashArrayLength, err)
	}
}

func segments(n int) string {
	var b strings.Builder
	b.WriteString("M0 0")
	for i := 0; i < n; i++ {
		b.WriteString(" L")
		b.WriteString(strings.Repeat("1", 1+i%3))
		b.WriteString(" 2")
	}
	return b.String()
}

// The nodes budget also counts the work of each node: a marker holding a path
// is drawn at every vertex of the path it marks, so two paths of a few
// thousand segments would write tens of millions of segments.
func TestMarkersMultiplyingPathsExhaustTheBudget(t *testing.T) {
	doc := auditHead + `<marker id="m" markerWidth="5" markerHeight="5"><path d="` + segments(3000) +
		`"/></marker><path stroke="red" marker-mid="url(#m)" d="` + segments(3000) + `"/></svg>`
	_, err := mustDraw(t, doc)
	if err == nil || !strings.Contains(err.Error(), "too much") {
		t.Fatalf("err = %v, want the drawing budget to be exhausted", err)
	}
}

func TestUsesMultiplyingPolylinesExhaustTheBudget(t *testing.T) {
	var points strings.Builder
	for i := 0; i < 4000; i++ {
		points.WriteString("1,2 ")
	}
	doc := auditHead + `<defs><polyline id="p" points="` + points.String() + `"/></defs>` +
		strings.Repeat(`<use href="#p"/>`, 1200) + `</svg>`
	_, err := mustDraw(t, doc)
	if err == nil || !strings.Contains(err.Error(), "too much") {
		t.Fatalf("err = %v, want the drawing budget to be exhausted", err)
	}
}

func TestUsesMultiplyingTextExhaustTheBudget(t *testing.T) {
	doc := auditHead + `<defs><text id="t">` + strings.Repeat("a", 4000) + `</text></defs>` +
		strings.Repeat(`<use href="#t"/>`, 300) + `</svg>`
	_, err := mustDraw(t, doc)
	if err == nil || !strings.Contains(err.Error(), "too much") {
		t.Fatalf("err = %v, want the drawing budget to be exhausted", err)
	}
}

// A document that stays within the budget is not affected by it.
func TestLargeShapesWithinTheBudgetAreDrawn(t *testing.T) {
	doc := auditHead + `<path d="` + segments(200000) + `"/></svg>`
	if _, err := mustDraw(t, doc); err != nil {
		t.Fatal(err)
	}
}

// Every shape painted with a gradient writes the whole color function, so a
// gradient with thousands of stops on thousands of shapes is a product too.
func TestGradientsMultiplyingStopsExhaustTheBudget(t *testing.T) {
	var stops strings.Builder
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&stops, `<stop offset="%g" stop-color="#%06x"/>`, float64(i)/2000, i*37%0xffffff)
	}
	doc := auditHead + `<linearGradient id="g">` + stops.String() + `</linearGradient>` +
		strings.Repeat(`<rect width="5" height="5" fill="url(#g)"/>`, 400) + `</svg>`
	_, err := mustDraw(t, doc)
	if err == nil || !strings.Contains(err.Error(), "too much") {
		t.Fatalf("err = %v, want the drawing budget to be exhausted", err)
	}
}

// Each element with a filter runs all its primitives, and each feOffset
// writes a transform.
func TestFiltersMultiplyingPrimitivesExhaustTheBudget(t *testing.T) {
	doc := auditHead + `<filter id="f">` + strings.Repeat(`<feOffset dx="1"/>`, 3000) + `</filter>` +
		strings.Repeat(`<rect width="5" height="5" filter="url(#f)"/>`, 1500) + `</svg>`
	_, err := mustDraw(t, doc)
	if err == nil || !strings.Contains(err.Error(), "too much") {
		t.Fatalf("err = %v, want the drawing budget to be exhausted", err)
	}
}
