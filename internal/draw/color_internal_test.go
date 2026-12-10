package draw

import (
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

func TestRGBToHSVRoundTrips(t *testing.T) {
	// One color in each of the six sectors of the hue circle, and the grays.
	for _, c := range [][3]float64{
		{1, 0, 0}, {1, 1, 0}, {0, 1, 0}, {0, 1, 1}, {0, 0, 1}, {1, 0, 1},
		{0.2, 0.4, 0.8}, {0.9, 0.1, 0.5}, {0.5, 0.5, 0.5}, {0, 0, 0}, {1, 0, 0.5},
	} {
		h, s, v := rgbToHSV(c[0], c[1], c[2])
		if h < 0 || h >= 1 || s < 0 || s > 1 {
			t.Errorf("rgbToHSV(%v) = %v, %v, %v, out of range", c, h, s, v)
		}
		r, g, b := hsvToRGB(h, s, v)
		for i, got := range [3]float64{r, g, b} {
			if math.Abs(got-c[i]) > 1e-9 {
				t.Errorf("hsvToRGB(rgbToHSV(%v)) = %v, %v, %v", c, r, g, b)
				break
			}
		}
	}
}

// A hue that wraps around, as a magenta-ish color with the red channel the
// largest and green above blue gives a negative one before the wrap.
func TestRGBToHSVWrapsNegativeHues(t *testing.T) {
	h, _, _ := rgbToHSV(1, 0, 0.5)
	if want := 11. / 12; math.Abs(h-want) > 1e-12 {
		t.Errorf("hue = %v, want %v", h, want)
	}
}

// Colors that are not given by three coordinates read as black.
func TestSRGBChannelsOfIncompleteColors(t *testing.T) {
	r, g, b := srgbChannels(syntax.Color{Space: syntax.SRGB, Coordinates: []float64{1, 1}})
	if r != 0 || g != 0 || b != 0 {
		t.Errorf("channels = %v, %v, %v, want black", r, g, b)
	}
}

func TestDarkenAndLightenKeepAlphaAndStayInRange(t *testing.T) {
	for _, c := range []syntax.Color{
		syntax.NewColor(syntax.SRGB, []float64{1, 0.5, 0}, 0.25),
		syntax.NewColor(syntax.SRGB, []float64{0, 0, 0}, 1),
		syntax.NewColor(syntax.SRGB, []float64{1, 1, 1}, 1),
		syntax.NewColor(syntax.SRGB, []float64{2, -1, 0.3}, 1),
	} {
		for name, f := range map[string]func(syntax.Color) syntax.Color{"darken": darken, "lighten": lighten} {
			got := f(c)
			if got.Alpha != c.Alpha {
				t.Errorf("%s(%v) has alpha %v", name, c, got.Alpha)
			}
			for _, v := range got.Coordinates {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Errorf("%s(%v) = %v, not finite", name, c, got.Coordinates)
				}
			}
		}
	}
}
