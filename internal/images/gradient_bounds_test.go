package images

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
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

// The exponent of a hint very close to the next stop is capped: it would
// otherwise reach 1e15 and more, finite but meaningless in a PDF function.
// Hints and stops so far apart that their distance overflows get finite
// exponents too.
func TestHintExponentsAreBounded(t *testing.T) {
	px := func(v float64) *props.Length { l := props.Px(v); return &l }
	for _, c := range []struct {
		name      string
		length    float64
		positions []*props.Length
		hint      float64
	}{
		{"one ulp before the next stop", 100, []*props.Length{px(0), px(100)}, math.Nextafter(100, 0)},
		{"one ulp after the stop", 100, []*props.Length{px(0), px(100)}, math.Nextafter(0, 1)},
		{"overflowing distances", 100, []*props.Length{px(-math.MaxFloat64), px(math.MaxFloat64)}, math.MaxFloat64 / 2},
		{"rounded to the next stop", 100, []*props.Length{px(-1e290), px(1e-76)}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, hints := processColorStops(nil, c.length, c.positions, []props.Length{props.Px(c.hint)})
			for _, h := range hints {
				if !(h >= 0 && h <= maxHint) {
					t.Fatalf("hint exponent %g, want it in [0, %d]", h, maxHint)
				}
			}
		})
	}
}

// Lengths that overflow a float64 and stops so far apart that their distance
// overflows give finite coordinates: "inf" and "nan" are not PDF numbers.
func TestGradientCoordinatesAreFinite(t *testing.T) {
	for _, css := range []string{
		"linear-gradient(red 1e400px, blue)",
		"linear-gradient(1e400deg, red, blue)",
		"linear-gradient(red -1e400px, blue 1e400px)",
		"linear-gradient(red -1e308px, blue 1e308px)",
		"repeating-linear-gradient(red -1e308px, blue 1e308px)",
		"radial-gradient(1e400px 10px, red, blue)",
		"radial-gradient(red 1e400px, blue)",
		"repeating-radial-gradient(red -1e308px, blue 1e308px)",
	} {
		l := gradientLayoutFor(t, css)
		for _, values := range [][]float64{l.points, l.positions, l.hints, {l.scaleY}} {
			for _, v := range values {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Errorf("%s: points %v, positions %v, hints %v, scaleY %g", css, l.points, l.positions, l.hints, l.scaleY)
				}
			}
		}
	}
}

// The stops of a repeating linear gradient may lie far from the box, and are
// repeated all the way to it.
func TestRepeatingLinearGradientFarFromTheBox(t *testing.T) {
	for _, css := range []string{
		"repeating-linear-gradient(red 3000px, blue 3000.05px)",
		"repeating-linear-gradient(red -3000.05px, blue -3000px)",
	} {
		if l := gradientLayoutFor(t, css); len(l.colors) > maxRepeatedStops {
			t.Errorf("%s: %d stops, want at most %d", css, len(l.colors), maxRepeatedStops)
		}
	}
}
