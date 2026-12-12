package syntax

import (
	"math"
	"testing"
)

// inputColors are colors of every space that color-mix() accepts as input,
// all within the sRGB gamut.
var inputColors = []string{
	"red",
	"#336699",
	"rgb(10% 40% 90%)",
	"hsl(200 60% 40%)",
	"hwb(200 10% 30%)",
	"color(srgb 0.1 0.4 0.9)",
	"color(srgb-linear 0.1 0.4 0.9)",
	"color(display-p3 0.2 0.4 0.8)",
	"color(xyz-d65 0.2 0.3 0.6)",
	"color(xyz-d50 0.2 0.3 0.6)",
	"lab(45 20 -30)",
	"lch(45 30 200)",
	"oklab(0.5 0.05 -0.08)",
	"oklch(0.5 0.1 200)",
}

// mixSelf returns the channels and the alpha of a color mixed with itself in
// space.
func mixSelf(t *testing.T, color, space string) ([3]float64, float64) {
	t.Helper()
	css := "color-mix(in " + space + ", " + color + ", " + color + ")"
	c, ok := ParseColorString(css)
	if !ok {
		t.Fatalf("%s: not accepted", css)
	}
	if c.Space != SRGB {
		t.Fatalf("%s: space %s, want srgb", css, c.Space)
	}
	var out [3]float64
	for i, v := range c.Coordinates {
		out[i] = math.Max(0, math.Min(1, v))
	}
	return out, c.Alpha
}

func assertChannels(t *testing.T, name string, got, want [3]float64) {
	t.Helper()
	for i, w := range want {
		if math.Abs(got[i]-w) > 1.0/255 {
			t.Errorf("%s: channel %d = %v, want %v", name, i, got[i], w)
		}
	}
}

// Mixing a color with itself in the sRGB space gives the color itself, for
// every input space: the conversion of the input to sRGB must keep it.
func TestColorMixOfAColorWithItselfInSRGB(t *testing.T) {
	for _, color := range inputColors {
		got, alpha := mixSelf(t, color, "srgb")
		if math.Abs(alpha-1) > 1.0/255 {
			t.Errorf("%s: alpha %v, want 1", color, alpha)
		}
		// Colors whose conversion to sRGB is implemented can be checked
		// against it; the others still take part in the cross-space test
		// below.
		c, _ := ParseColorString(color)
		if rgb, ok := c.To(SRGB); ok {
			var want [3]float64
			for i, v := range rgb.Coordinates {
				want[i] = math.Max(0, math.Min(1, v))
			}
			assertChannels(t, "color-mix(in srgb, "+color+", "+color+")", got, want)
		}
	}
}

// The interpolation space does not change the result when the colors are
// equal, so every space must give the channels of the sRGB mix, including the
// conversions through XYZ, Oklab and Oklch.
func TestColorMixOfAColorWithItselfInEverySpace(t *testing.T) {
	for _, color := range inputColors {
		want, wantAlpha := mixSelf(t, color, "srgb")
		for _, space := range []string{"srgb-linear", "oklab", "oklch"} {
			got, alpha := mixSelf(t, color, space)
			assertChannels(t, "color-mix(in "+space+", "+color+", "+color+")", got, want)
			if math.Abs(alpha-wantAlpha) > 1.0/255 {
				t.Errorf("%s in %s: alpha %v, want %v", color, space, alpha, wantAlpha)
			}
		}
	}
}

// A percentage on each of the two colors still selects the colors themselves,
// so the conversions cannot depend on the weights.
func TestColorMixWithExplicitPercentagesOfTheSameColor(t *testing.T) {
	for _, color := range inputColors {
		want, _ := mixSelf(t, color, "srgb")
		css := "color-mix(in oklab, " + color + " 30%, " + color + " 70%)"
		c, ok := ParseColorString(css)
		if !ok {
			t.Errorf("%s: not accepted", css)
			continue
		}
		var got [3]float64
		for i, v := range c.Coordinates {
			got[i] = math.Max(0, math.Min(1, v))
		}
		assertChannels(t, css, got, want)
	}
}
