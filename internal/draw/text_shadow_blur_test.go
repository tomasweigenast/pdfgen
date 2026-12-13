package draw_test

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// blurredSquare is the mean coverage, over the pixel (x, y), of the square
// [x0, x0+side]² blurred by a Gaussian of standard deviation sigma; a sigma
// of 0 is the coverage of the sharp square.
func blurredSquare(x, y, x0, side, sigma float64) float64 {
	// edge is the integral of the blurred step at 0, whose value at t is
	// Φ(t/σ): σ(uΦ(u) + φ(u)) with u = t/σ.
	edge := func(t float64) float64 {
		u := t / sigma
		return sigma * (u*0.5*math.Erfc(-u/math.Sqrt2) + math.Exp(-u*u/2)/math.Sqrt(2*math.Pi))
	}
	axis := func(v float64) float64 {
		if sigma == 0 {
			return math.Max(0, math.Min(v+1, x0+side)-math.Max(v, x0))
		}
		return edge(v+1-x0) - edge(v-x0) - edge(v+1-x0-side) + edge(v-x0-side)
	}
	return axis(x) * axis(y)
}

// The shadow of a square glyph, under transparent text, is the square
// blurred by a Gaussian whose standard deviation is half the blur radius
// (CSS Backgrounds 3 §7.2): its edge fades over the blur radius on both
// sides, and a large blur spreads the square so that even its center is
// faint.
func TestTextShadowBlurProfile(t *testing.T) {
	tests := []struct {
		name         string
		blur, margin float64
	}{
		{"blur 0", 0, 4},
		{"small blur", 4, 10},
		{"large blur", 20, 32},
	}
	const side = 10
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			size := int(2*tt.margin) + side
			html := fmt.Sprintf(`<style>
				@page { size: %dpx }
				body { margin: 0; font-family: testfont; font-size: %dpx; line-height: 1; color: transparent }
				p { margin: %gpx }
			</style><p style="text-shadow: 0 0 %gpx red">a`, size, side, tt.margin, tt.blur)
			testutil.RequireGhostscript(t)
			img := testutil.RasterizePDF(t, rendertest.PDF(t, html), testutil.PixelZoom)
			if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
				t.Fatalf("image is %v, want %dpx square", b, size)
			}
			sigma := tt.blur / 2
			var worst, total float64
			var worstAt [2]int
			for y := range size {
				for x := range size {
					c := img.NRGBAAt(x, y)
					if c.R < 250 || c.B != c.G {
						t.Fatalf("pixel (%d, %d) = %v is not a tint of red", x, y, c)
					}
					got := 1 - float64(c.G)/255
					total += got
					want := blurredSquare(float64(x), float64(y), tt.margin, side, sigma)
					if d := math.Abs(got - want); d > worst {
						worst, worstAt = d, [2]int{x, y}
					}
				}
			}
			if worst > 0.08 {
				t.Errorf("coverage differs by %.3f at %v from the blurred square", worst, worstAt)
			}
			// The blur moves the color without adding or removing any.
			if math.Abs(total-side*side) > 0.06*side*side {
				t.Errorf("total coverage = %.1f, want %d", total, side*side)
			}
		})
	}
}

// A blur radius is drawn, not reported: the shadow differs from the sharp
// one, and the text is shown once for the shadow, however many samples the
// blur takes.
func TestTextShadowBlurIsSoft(t *testing.T) {
	testutil.AssertNoLogs(t)
	page := fmt.Sprintf(textShadowPage, "12px 10px")
	testutil.AssertDifferentRenderings(t,
		page+`<p style="text-shadow: 2px 2px 3px red">a`,
		page+`<p style="text-shadow: 2px 2px red">a`,
	)
	out := rendertest.PDF(t, page+`<p style="text-shadow: 2px 2px 3px red">ab`)
	if n := bytes.Count(out, []byte(" TJ")); n != 2 {
		t.Errorf("got %d text showing operators, want the shadow and the text", n)
	}
	if !bytes.Contains(out, []byte("/S /Luminosity")) {
		t.Errorf("the blurred shadow has no luminosity soft mask")
	}
}

// Shadows of the same box with the same blur radius share their mask.
func TestTextShadowBlurSharesTheMaskOfABox(t *testing.T) {
	testutil.AssertNoLogs(t)
	page := fmt.Sprintf(textShadowPage, "20px 10px")
	one := rendertest.PDF(t, page+`<p style="text-shadow: 2px 2px 3px red">a`)
	three := rendertest.PDF(t, page+`<p style="text-shadow: 2px 2px 3px red, 4px 1px 3px lime, 0 4px 3px blue">a`)
	if a, b := bytes.Count(one, []byte("/Subtype /Form")), bytes.Count(three, []byte("/Subtype /Form")); a != b {
		t.Errorf("one shadow makes %d forms, three with the same blur make %d", a, b)
	}
	// The second and third shadows are the first one moved and recolored.
	testutil.AssertSameRenderings(t, 0,
		page+`<p style="color: transparent; text-shadow: 4px 1px 3px lime">a`,
		page+`<p style="color: transparent; text-shadow: 0 0 3px lime; position: relative; left: 4px; top: 1px">a`,
	)
}

// The shadows of the text boxes of an element are all painted under its
// text: the shadow of a later box does not cover an earlier box.
func TestTextShadowsOfABoxAreUnderTheTextOfItsSiblings(t *testing.T) {
	testutil.AssertNoLogs(t)
	page := fmt.Sprintf(textShadowPage, "10px 4px")
	testutil.AssertPixels(t, `
		__________
		rBBBB_____
		rBBBB_____
		__________
	`, page+`<p style="text-shadow: -2px 0 red">a<span></span>b`)
}
