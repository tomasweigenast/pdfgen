package syntax

import (
	"math"
	"testing"
)

// The expected channels below come from an independent implementation of the
// conversions of CSS Color 4 §16-17 and the interpolation of §12. They are
// compared at 8-bit resolution, which is what the renderer needs.
func TestColorMixIndependentReference(t *testing.T) {
	tests := []struct {
		css   string
		rgb   [3]float64
		alpha float64
	}{
		{"color-mix(in srgb, red, lime)", [3]float64{0.5, 0.5, 0}, 1},
		// Omitted percentages share what the given ones leave.
		{"color-mix(in srgb, lime 10%, red, blue)", [3]float64{0.45, 0.1, 0.45}, 1},
		{"color-mix(in srgb, red 55%, lime, blue 15%)", [3]float64{0.55, 0.3, 0.15}, 1},
		{"color-mix(in srgb, red 60%, lime 60%, blue)", [3]float64{0.5, 0.5, 0}, 1},
		// Premultiplied interpolation and the alpha multiplier of a sum
		// below 100%.
		{"color-mix(in srgb, red 80%, transparent)", [3]float64{1, 0, 0}, 0.8},
		{"color-mix(in srgb, red 20%, transparent, blue 20%)", [3]float64{0.5, 0, 0.5}, 0.4},
		// Hue interpolation methods.
		{"color-mix(in oklch longer hue, red, yellow)", [3]float64{0, 0.756139, 1}, 1},
		{"color-mix(in oklch increasing hue, red, yellow)", [3]float64{1, 0.595674, 0}, 1},
		{"color-mix(in oklch decreasing hue, red, yellow)", [3]float64{0, 0.756139, 1}, 1},
		// A color without chroma has no hue: it takes the other one.
		{"color-mix(in oklch, white, blue)", [3]float64{0.453015, 0.63808, 1}, 1},
		// More than two colors in oklab.
		{"color-mix(in oklab, red 70%, lime)", [3]float64{0.91018, 0.498845, 0.001402}, 1},
		{"color-mix(in oklab, red, lime, blue)", [3]float64{0.524442, 0.57131, 0.565898}, 1},
		{"color-mix(in oklab, red 50%, lime, blue 25%)", [3]float64{0.674222, 0.508032, 0.4702}, 1},
		// Input colors of other spaces are converted.
		{"color-mix(in srgb, hsl(120 100% 50%), blue)", [3]float64{0, 0.5, 0.5}, 1},
		{"color-mix(in srgb, color(display-p3 1 0 0), blue)", [3]float64{0.546533, 0, 0.424933}, 1},
	}
	for _, tt := range tests {
		c, ok := ParseColorString(tt.css)
		if !ok {
			t.Errorf("%s: not accepted", tt.css)
			continue
		}
		if c.Space != SRGB {
			t.Errorf("%s: space %s, want srgb", tt.css, c.Space)
			continue
		}
		for i, want := range tt.rgb {
			if math.Abs(c.Coordinates[i]-want) > 1.0/255 {
				t.Errorf("%s: channel %d = %v, want %v", tt.css, i, c.Coordinates[i], want)
			}
		}
		if math.Abs(c.Alpha-tt.alpha) > 1.0/255 {
			t.Errorf("%s: alpha %v, want %v", tt.css, c.Alpha, tt.alpha)
		}
	}
}

// A color-mix() is a <color>, so it can be the input of another space or of a
// color function such as light-dark().
func TestColorMixIsAValidInputColor(t *testing.T) {
	for _, css := range []string{
		"color-mix(in oklab, color-mix(in srgb, red, blue), lime)",
		"light-dark(color-mix(in srgb, red, blue), lime)",
		"color-mix(in oklch, color-mix(in oklab, red, blue), lime)",
	} {
		c, ok := ParseColorString(css)
		if !ok {
			t.Errorf("%s: not accepted", css)
			continue
		}
		if c.Space != SRGB {
			t.Errorf("%s: space %s, want srgb", css, c.Space)
		}
	}
}
