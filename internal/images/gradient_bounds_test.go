package images

import (
	"fmt"
	"strings"
	"testing"
)

// manyStops returns n color stops alternating red and blue from 0 to end px.
func manyStops(n int, end float64) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteString(", ")
		}
		color := "red"
		if i%2 == 1 {
			color = "blue"
		}
		fmt.Fprintf(&b, "%s %gpx", color, end*float64(i)/float64(n-1))
	}
	return b.String()
}

// Repeating gradients whose period is too small for the box are painted
// with their average color instead of being unrolled into millions of stops
// (CSS Images 3 §3.6).
func TestRepeatingGradientsUnrollABoundedNumberOfStops(t *testing.T) {
	for _, css := range []string{
		// Repeated outwards from a tiny ring.
		"repeating-radial-gradient(red 0px, blue 0.00001px)",
		// Repeated inwards from a large inner circle.
		"repeating-radial-gradient(red 300px, blue 300.00001px)",
		// Few periods of many stops each.
		"repeating-radial-gradient(" + manyStops(2000, 1) + ")",
		"repeating-linear-gradient(" + manyStops(2000, 0.1) + ")",
	} {
		name := css
		if len(name) > 60 {
			name = name[:60]
		}
		t.Run(name, func(t *testing.T) {
			l := gradientLayoutFor(t, css)
			if n := len(l.colors); n > maxRepeatedStops {
				t.Fatalf("%d stops, want at most %d", n, maxRepeatedStops)
			}
			if l.kind != gradientSolid {
				t.Fatalf("kind %d with %d stops, want the average color", l.kind, len(l.colors))
			}
		})
	}
}

// A repeating gradient whose stops fit in the limit is still unrolled.
func TestRepeatingGradientsBelowTheLimitAreUnrolled(t *testing.T) {
	for _, css := range []string{
		"repeating-radial-gradient(red 0px, blue 0.05px)",
		"repeating-linear-gradient(red 0px, blue 0.05px)",
	} {
		if l := gradientLayoutFor(t, css); l.kind == gradientSolid || len(l.colors) < 1000 {
			t.Errorf("%s: kind %d with %d stops, want it unrolled", css, l.kind, len(l.colors))
		}
	}
}
