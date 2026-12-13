package draw_test

import (
	"fmt"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/draw"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// filterPage is a 10px page with a 6px box at (2, 2), filled with color,
// the filter applying to it.
func filterPage(color, filter string) string {
	return fmt.Sprintf(`<style>
		@page { size: 10px; margin: 0 }
		body { margin: 0 }
		div { margin: 2px; width: 6px; height: 6px; background: %s; filter: %s }
	</style><div></div>`, color, filter)
}

func renderFilter(t *testing.T, html string) *image.NRGBA {
	t.Helper()
	testutil.RequireGhostscript(t)
	return testutil.RasterizePDF(t, rendertest.PDF(t, html), testutil.PixelZoom)
}

// assertRGB checks that the pixel (x, y) of img is want, within tolerance on
// each channel.
func assertRGB(t *testing.T, img *image.NRGBA, x, y int, want [3]float64, tolerance float64) {
	t.Helper()
	c := img.NRGBAAt(x, y)
	got := [3]float64{float64(c.R), float64(c.G), float64(c.B)}
	for i := range got {
		if math.Abs(got[i]-want[i]) > tolerance {
			t.Errorf("pixel (%d, %d) = %v, want %v ± %g", x, y, got, want, tolerance)
			return
		}
	}
}

// clamp255 clamps the channels of c to [0, 255].
func clamp255(c [3]float64) [3]float64 {
	for i := range c {
		c[i] = math.Max(0, math.Min(255, c[i]))
	}
	return c
}

// matrix applies the 3×3 color matrix m to c, in 0–255 sRGB values, as
// the filter functions of Filter Effects 1 §13 do.
func matrix(m [9]float64, c [3]float64) [3]float64 {
	return clamp255([3]float64{
		m[0]*c[0] + m[1]*c[1] + m[2]*c[2],
		m[3]*c[0] + m[4]*c[1] + m[5]*c[2],
		m[6]*c[0] + m[7]*c[1] + m[8]*c[2],
	})
}

func grayscaleMatrix(a float64) [9]float64 {
	b := 1 - a
	return [9]float64{
		0.2126 + 0.7874*b, 0.7152 - 0.7152*b, 0.0722 - 0.0722*b,
		0.2126 - 0.2126*b, 0.7152 + 0.2848*b, 0.0722 - 0.0722*b,
		0.2126 - 0.2126*b, 0.7152 - 0.7152*b, 0.0722 + 0.9278*b,
	}
}

func sepiaMatrix(a float64) [9]float64 {
	b := 1 - a
	return [9]float64{
		0.393 + 0.607*b, 0.769 - 0.769*b, 0.189 - 0.189*b,
		0.349 - 0.349*b, 0.686 + 0.314*b, 0.168 - 0.168*b,
		0.272 - 0.272*b, 0.534 - 0.534*b, 0.131 + 0.869*b,
	}
}

func saturateMatrix(s float64) [9]float64 {
	return [9]float64{
		0.213 + 0.787*s, 0.715 - 0.715*s, 0.072 - 0.072*s,
		0.213 - 0.213*s, 0.715 + 0.285*s, 0.072 - 0.072*s,
		0.213 - 0.213*s, 0.715 - 0.715*s, 0.072 + 0.928*s,
	}
}

// linear applies the transfer function slope·c + intercept·255 to each
// channel, as brightness(), contrast() and invert() do.
func linear(slope, intercept float64, c [3]float64) [3]float64 {
	for i := range c {
		c[i] = slope*c[i] + intercept*255
	}
	return clamp255(c)
}

var filterInput = [3]float64{200, 100, 50}

const filterInputCSS = "rgb(200, 100, 50)"

// Each color filter function changes the color of the box as its matrix or
// transfer function does (Filter Effects 1 §13), and leaves the page around
// it white. The exact ones are drawn with blend modes that compute the same
// function; grayscale(), sepia() and saturate() weigh the luminance of the
// channels as PDF blend modes do, which shifts the result by a few levels.
func TestFilterColorFunctions(t *testing.T) {
	c := filterInput
	tests := []struct {
		filter    string
		want      [3]float64
		tolerance float64
	}{
		{"invert(1)", linear(-1, 1, c), 2},
		{"invert(0.25)", linear(0.5, 0.25, c), 2},
		{"invert(0)", c, 1},
		{"brightness(0.5)", linear(0.5, 0, c), 2},
		{"brightness(0)", linear(0, 0, c), 1},
		{"brightness(1.5)", linear(1.5, 0, c), 3},
		{"brightness(4)", linear(4, 0, c), 3},
		{"contrast(0.5)", linear(0.5, 0.25, c), 2},
		{"contrast(0)", linear(0, 0.5, c), 2},
		{"contrast(2)", linear(2, -0.5, c), 3},
		{"contrast(1.3)", linear(1.3, -0.15, c), 3},
		{"grayscale(1)", matrix(grayscaleMatrix(1), c), 8},
		{"grayscale(0.5)", matrix(grayscaleMatrix(0.5), c), 5},
		{"sepia(1)", matrix(sepiaMatrix(1), c), 6},
		{"sepia(0.5)", matrix(sepiaMatrix(0.5), c), 5},
		{"saturate(0.5)", matrix(saturateMatrix(0.5), c), 5},
		{"saturate(0)", matrix(saturateMatrix(0), c), 8},
		{"saturate(2)", matrix(saturateMatrix(2), c), 8},
	}
	for _, tt := range tests {
		t.Run(tt.filter, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			img := renderFilter(t, filterPage(filterInputCSS, tt.filter))
			assertRGB(t, img, 5, 5, tt.want, tt.tolerance)
			assertRGB(t, img, 0, 0, [3]float64{255, 255, 255}, 0)
			assertRGB(t, img, 9, 9, [3]float64{255, 255, 255}, 0)
		})
	}
}

// A grayscale image has its three channels equal.
func TestFilterGrayscaleIsGray(t *testing.T) {
	testutil.AssertNoLogs(t)
	for _, color := range []string{"red", "rgb(10, 200, 90)", "blue"} {
		img := renderFilter(t, filterPage(color, "grayscale(100%)"))
		if c := img.NRGBAAt(5, 5); c.R != c.G || c.G != c.B {
			t.Errorf("grayscale(%s) = %v, want a gray", color, c)
		}
	}
}

// The functions of a list apply in order, each to the result of the one
// before.
func TestFilterChainAppliesInOrder(t *testing.T) {
	testutil.AssertNoLogs(t)
	c := filterInput
	img := renderFilter(t, filterPage(filterInputCSS, "invert(1) brightness(0.5)"))
	assertRGB(t, img, 5, 5, linear(0.5, 0, linear(-1, 1, c)), 3)
	img = renderFilter(t, filterPage(filterInputCSS, "brightness(0.5) invert(1)"))
	assertRGB(t, img, 5, 5, linear(-1, 1, linear(0.5, 0, c)), 3)
	img = renderFilter(t, filterPage(filterInputCSS, "contrast(2) opacity(0.5) invert(1)"))
	assertRGB(t, img, 5, 5, linear(0.5, 127.5/255, linear(-1, 1, linear(2, -0.5, c))), 3)
}

// The color functions apply to the color of semi-transparent content, not
// to the transparency: an inverted half-transparent box is the inverted
// color, half transparent over the page.
func TestFilterColorKeepsTransparency(t *testing.T) {
	testutil.AssertNoLogs(t)
	img := renderFilter(t, filterPage("rgba(200, 100, 50, 0.5)", "invert(1)"))
	assertRGB(t, img, 5, 5, linear(0.5, 0.5, linear(-1, 1, filterInput)), 3)
	img = renderFilter(t, filterPage("rgba(200, 100, 50, 0.5)", "brightness(0)"))
	assertRGB(t, img, 5, 5, [3]float64{127.5, 127.5, 127.5}, 3)
}

// hue-rotate() cannot be drawn: it is skipped with a warning, and the other
// functions of the list still apply.
func TestFilterHueRotateIsSkipped(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	img := renderFilter(t, filterPage(filterInputCSS, "hue-rotate(90deg) invert(1)"))
	assertRGB(t, img, 5, 5, linear(-1, 1, filterInput), 2)
	if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "hue-rotate") {
		t.Errorf("warnings = %q, want one about hue-rotate()", w)
	}

	testutil.AssertNoLogs(t)
	testutil.AssertSameRenderings(t, 0,
		filterPage(filterInputCSS, "none"),
		filterPage(filterInputCSS, "hue-rotate(0deg)"),
	)
}

// blur() spreads the element by a Gaussian whose standard deviation is its
// argument (Filter Effects 1 §13.2), keeping its color: the edge of a red
// square glyph fades from red to white, and red is neither added nor lost.
func TestFilterBlurProfile(t *testing.T) {
	for _, tt := range []struct {
		name         string
		blur, margin float64
	}{
		{"small", 2, 8},
		{"large", 4, 16},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			const side = 10
			size := int(2*tt.margin) + side
			img := renderFilter(t, fmt.Sprintf(`<style>
				@page { size: %dpx; margin: 0 }
				body { margin: 0; font-family: testfont; font-size: %dpx; line-height: 1; color: red }
				p { margin: %gpx; filter: blur(%gpx) }
			</style><p>a`, size, side, tt.margin, tt.blur))
			var worst, total float64
			var worstAt [2]int
			for y := range size {
				for x := range size {
					c := img.NRGBAAt(x, y)
					if c.R < 248 || c.B != c.G {
						t.Fatalf("pixel (%d, %d) = %v is not a tint of red", x, y, c)
					}
					got := 1 - float64(c.G)/255
					total += got
					want := blurredSquare(float64(x), float64(y), tt.margin, side, tt.blur)
					if d := math.Abs(got - want); d > worst {
						worst, worstAt = d, [2]int{x, y}
					}
				}
			}
			if worst > 0.08 {
				t.Errorf("coverage differs by %.3f at %v from the blurred square", worst, worstAt)
			}
			if math.Abs(total-side*side) > 0.06*side*side {
				t.Errorf("total coverage = %.1f, want %d", total, side*side)
			}
		})
	}
}

// blur(0) leaves the box as it is.
func TestFilterBlurZero(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertSameRenderings(t, 0,
		filterPage("red", "none"),
		filterPage("red", "blur(0)"),
		filterPage("red", "blur()"),
	)
}

// drop-shadow() paints the alpha of the element, moved by the offset, in
// the color of the shadow, under the element.
func TestFilterDropShadowSharp(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		__________
		__rrrrrr__
		__rrrrrr__
		__rrrrrrBB
		__rrrrrrBB
		__rrrrrrBB
		__rrrrrrBB
		____BBBBBB
		____BBBBBB
	`, filterPage("red", "drop-shadow(2px 2px blue)"))
}

// The color of drop-shadow() defaults to currentColor, and a transparent
// color makes a transparent shadow.
func TestFilterDropShadowColor(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertSameRenderings(t, 0,
		filterPage("red", "drop-shadow(2px 2px blue)"),
		strings.Replace(filterPage("red", "drop-shadow(2px 2px)"), "div {", "div { color: blue;", 1),
	)
	img := renderFilter(t, filterPage("red", "drop-shadow(2px 2px rgba(0, 0, 255, 0.5))"))
	assertRGB(t, img, 9, 9, [3]float64{127.5, 127.5, 255}, 2)
}

// The shadow of drop-shadow() follows the alpha of the content, not its
// box: a box with only a border casts the shadow of its border.
func TestFilterDropShadowFollowsAlpha(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		__________
		__rrrrrr__
		__rBBBBrB_
		__rB___rB_
		__rB___rB_
		__rB___rB_
		__rrrrrrB_
		___BBBBBB_
		__________
	`, `<style>
		@page { size: 10px; margin: 0 }
		body { margin: 0 }
		div { margin: 2px; width: 4px; height: 4px; border: 1px solid red; filter: drop-shadow(1px 1px blue) }
	</style><div></div>`)
}

// The blur radius of drop-shadow() is twice the standard deviation, as for
// text-shadow: the shadow is the square glyph blurred by half the radius.
func TestFilterDropShadowBlurProfile(t *testing.T) {
	testutil.AssertNoLogs(t)
	const side, margin, offset, radius = 6, 4, 10, 4
	const width, height = 2*margin + side + offset, 2*margin + side
	img := renderFilter(t, fmt.Sprintf(`<style>
		@page { size: %dpx %dpx; margin: 0 }
		body { margin: 0; font-family: testfont; font-size: %dpx; line-height: 1; color: red }
		p { margin: %dpx; filter: drop-shadow(%dpx 0 %dpx blue) }
	</style><p>a`, width, height, side, margin, offset, radius))
	var worst float64
	var worstAt [2]int
	for y := range height {
		for x := margin + side; x < width; x++ {
			c := img.NRGBAAt(x, y)
			if c.B < 250 || c.R != c.G {
				t.Fatalf("pixel (%d, %d) = %v is not a tint of blue", x, y, c)
			}
			got := 1 - float64(c.R)/255
			want := blurredSquare(float64(x-offset), float64(y), margin, side, radius/2)
			if d := math.Abs(got - want); d > worst {
				worst, worstAt = d, [2]int{x, y}
			}
		}
	}
	if worst > 0.08 {
		t.Errorf("shadow differs by %.3f at %v from the blurred square", worst, worstAt)
	}
}

// Several drop shadows in a list cast shadows of the shadows before them.
func TestFilterDropShadowChain(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		__________
		__rrrrrr__
		__rrrrrrB_
		__rrrrrrBG
		__rrrrrrBG
		__rrrrrrBG
		__rrrrrrBG
		___BBBBBBG
		____GGGGGG
	`, filterPage("red", "drop-shadow(1px 1px blue) drop-shadow(1px 1px lime)"))
}

// A long filter list draws its first functions only, with one warning:
// each function is a group painting the one before.
func TestFilterListIsBounded(t *testing.T) {
	list := strings.Repeat("invert(1) ", draw.MaxFilterFunctions+1)
	logs := testutil.CaptureLogs(t)
	img := renderFilter(t, filterPage(filterInputCSS, list))
	if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "functions") {
		t.Errorf("warnings = %q, want one about the number of functions", w)
	}
	// An even number of inversions leaves the color as it is.
	assertRGB(t, img, 5, 5, filterInput, 3)
}

// Hostile filters stay bounded: huge blurs, shadows and amounts make a
// small document that readers can show, the functions beyond the bound of
// repeated painting being left out with a warning.
func TestFilterHostileValues(t *testing.T) {
	var body strings.Builder
	for range 20 {
		body.WriteString(`<div style="filter: blur(1e9px) drop-shadow(1e9px 1e9px 1e9px red) blur(30px) sepia(1) contrast(1e30) brightness(1e30)">a</div>`)
	}
	logs := testutil.CaptureLogs(t)
	pdf := rendertest.PDF(t, `<style>@page { size: 20px } div { width: 2px; height: 2px; background: red }</style>`+body.String())
	if len(pdf) > 4<<20 {
		t.Errorf("PDF is %d bytes, want at most 4 MB", len(pdf))
	}
	if w := logs.Warnings(); len(w) != 2 {
		t.Errorf("warnings = %q, want one about sharp shadows and one about functions left out", w)
	}
	testutil.RasterizePDF(t, pdf, 1)
}

// Consecutive blurs are one blur, whose variance is the sum of theirs.
func TestFilterConsecutiveBlursMerge(t *testing.T) {
	testutil.AssertNoLogs(t)
	page := func(filter string) string {
		return fmt.Sprintf(`<style>
			@page { size: 30px; margin: 0 }
			body { margin: 0; font-family: testfont; font-size: 10px; line-height: 1; color: red }
			p { margin: 10px; filter: %s }
		</style><p>a`, filter)
	}
	testutil.AssertSameRenderings(t, 0, page("blur(5px)"), page("blur(3px) blur(4px)"))
	testutil.AssertDifferentRenderings(t, page("blur(5px)"), page("blur(3px)"))
}

// A blur paints its input many times, which readers do not cache: blurs
// within blurs are left out, and blurred shadows drawn sharp, so that the
// number of times readers paint something stays bounded. One blur in each
// filter is drawn.
func TestFilterNestedBlursAreBounded(t *testing.T) {
	const css = `@page { size: 20px; margin: 0 } body { margin: 0 } div { width: 10px; height: 10px; background: red }`
	t.Run("blur and color", func(t *testing.T) {
		testutil.AssertNoLogs(t)
		rendertest.PDF(t, `<style>`+css+`</style><div style="filter: blur(30px) sepia(1)"></div>`)
	})
	t.Run("shadow of a blur", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		rendertest.PDF(t, `<style>`+css+`</style><div style="filter: blur(30px) drop-shadow(1px 1px 4px blue)"></div>`)
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "sharp") {
			t.Errorf("warnings = %q, want one about sharp shadows", w)
		}
	})
	t.Run("blur in a blur", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		rendertest.PDF(t, `<style>`+css+`</style><section style="filter: blur(30px)"><div style="filter: blur(30px)"></div></section>`)
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "left out") {
			t.Errorf("warnings = %q, want one about functions left out", w)
		}
	})
	t.Run("text shadow in a blur", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		rendertest.PDF(t, `<style>`+css+`</style><section style="filter: blur(30px)"><p style="text-shadow: 1px 1px 30px blue">a</p></section>`)
		if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "text-shadow") {
			t.Errorf("warnings = %q, want one about text-shadow", w)
		}
	})
}

// The filter applies before the transform of the element (CSS Transforms 1
// §6): the offset of drop-shadow() is scaled with the element.
func TestFilterFollowsTransforms(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		__________
		__rrrrBB__
		__rrrrBB__
		__rrrrBB__
		__rrrrBB__
		__________
		__________
		__________
		__________
		__________
	`, `<style>
		@page { size: 10px; margin: 0 }
		body { margin: 0 }
		div { margin: 1px 2px; width: 2px; height: 2px; background: red;
		      transform-origin: 0 0; transform: scale(2);
		      filter: drop-shadow(1px 0 blue) }
	</style><div></div>`)
}

// A filter list that only holds hue-rotate() still warns that it is skipped.
func TestFilterLoneHueRotateWarns(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	renderFilter(t, filterPage("red", "hue-rotate(90deg)"))
	if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "hue-rotate") {
		t.Errorf("warnings = %q, want one about hue-rotate()", w)
	}
}

// A transform that shrinks the element a lot would make the page huge in
// its space: the filter then applies in the space of the page, and readers
// still draw it.
func TestFilterTinyTransformsStayReadable(t *testing.T) {
	testutil.AssertNoLogs(t)
	renderFilter(t, strings.Replace(filterPage("red", "blur(1px) drop-shadow(1px 1px 2px blue)"),
		"div {", "div { transform: scale(1e-7);", 1))
}
