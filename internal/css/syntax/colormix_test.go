package syntax

import (
	"math"
	"strings"
	"testing"
)

// The expected channels come from an independent implementation of the
// conversions of CSS Color 4 §17 and the interpolation of §12.
func TestColorMixValues(t *testing.T) {
	tests := []struct {
		css   string
		rgb   [3]float64
		alpha float64
	}{
		{"color-mix(in srgb, red, blue)", [3]float64{0.5, 0, 0.5}, 1},
		{"color-mix(in srgb, red 25%, blue)", [3]float64{0.25, 0, 0.75}, 1},
		{"color-mix(in srgb, red, blue 75%)", [3]float64{0.25, 0, 0.75}, 1},
		{"color-mix(in srgb, 25% red, 75% blue)", [3]float64{0.25, 0, 0.75}, 1},
		{"color-mix(in srgb-linear, red, blue)", [3]float64{0.735357, 0, 0.735357}, 1},
		{"color-mix(in oklab, red, blue)", [3]float64{0.550441, 0.325621, 0.636501}, 1},
		{"color-mix(in oklab, white, black)", [3]float64{0.388573, 0.388573, 0.388573}, 1},
		{"color-mix(in oklab, red 30%, green)", [3]float64{0.488824, 0.459689, 0.000658}, 1},
		{"color-mix(in oklch, red, blue)", [3]float64{0.729907, 0, 0.760083}, 1},
		{"color-mix(in oklch shorter hue, red, blue)", [3]float64{0.729907, 0, 0.760083}, 1},
		{"color-mix(in oklch longer hue, red, blue)", [3]float64{0, 0.575778, 0}, 1},
		{"color-mix(in oklch increasing hue, red, blue)", [3]float64{0, 0.575778, 0}, 1},
		{"color-mix(in oklch decreasing hue, red, blue)", [3]float64{0.729907, 0, 0.760083}, 1},
		{"color-mix(in oklch, red, yellow)", [3]float64{1, 0.595674, 0}, 1},
		// Premultiplied interpolation.
		{"color-mix(in srgb, red, rgb(0 0 255 / 40%))", [3]float64{0.714286, 0, 0.285714}, 0.7},
		{"color-mix(in srgb, transparent, blue)", [3]float64{0, 0, 1}, 0.5},
		{"color-mix(in oklab, rgb(255 255 0 / 50%), blue)", [3]float64{0.225728, 0.540587, 0.868697}, 0.75},
		// Percentages that add up to less than 100% make the result
		// transparent, those that add up to more are scaled.
		{"color-mix(in srgb, red 20%, blue 20%)", [3]float64{0.5, 0, 0.5}, 0.4},
		{"color-mix(in srgb, red 60%, blue 60%)", [3]float64{0.5, 0, 0.5}, 1},
		{"color-mix(in srgb, red 100%, blue 0%)", [3]float64{1, 0, 0}, 1},
		{"color-mix(in srgb, red 0%, blue)", [3]float64{0, 0, 1}, 1},
		// Several colors.
		{"color-mix(in srgb, red, lime, blue)", [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}, 1},
		{"color-mix(in srgb, red 50%, lime, blue)", [3]float64{0.5, 0.25, 0.25}, 1},
		// A missing component takes the value of the other color.
		{"color-mix(in srgb, rgb(none 0 0), rgb(100% 100% 100%))", [3]float64{1, 0.5, 0.5}, 1},
		// Colors of other spaces and nesting.
		{"color-mix(in srgb, color(srgb 1 0 0), hsl(240 100% 50%))", [3]float64{0.5, 0, 0.5}, 1},
		{"color-mix(in srgb, color-mix(in srgb, red, blue), white)", [3]float64{0.75, 0.5, 0.75}, 1},
		{"COLOR-MIX(IN SRGB, RED, BLUE)", [3]float64{0.5, 0, 0.5}, 1},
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

func TestColorMixClipsToTheGamut(t *testing.T) {
	c, ok := ParseColorString("color-mix(in oklab, oklab(0.5 0.4 0.4), oklab(0.5 0.4 0.4))")
	if !ok {
		t.Fatal("not accepted")
	}
	for i, v := range c.Coordinates {
		if v < 0 || v > 1 {
			t.Errorf("channel %d = %v is out of the gamut", i, v)
		}
	}
}

func TestColorMixInvalid(t *testing.T) {
	for _, css := range []string{
		"color-mix()",
		"color-mix(red, blue)",
		"color-mix(in srgb, red)",
		"color-mix(in srgb)",
		"color-mix(in srgb red, blue)",
		"color-mix(in, red, blue)",
		"color-mix(in srgb, red blue)",
		"color-mix(in srgb, red 50% 50%, blue)",
		"color-mix(in srgb, red -10%, blue)",
		"color-mix(in srgb, red 110%, blue)",
		"color-mix(in srgb, red 0%, blue 0%)",
		"color-mix(in srgb, red 5, blue)",
		"color-mix(in srgb, 1px, blue)",
		"color-mix(in srgb, notacolor, blue)",
		"color-mix(in oklab longer hue, red, blue)",
		"color-mix(in oklch sideways hue, red, blue)",
		"color-mix(in oklch longer, red, blue)",
		"color-mix(in nospace, red, blue)",
		// Spaces that are not supported.
		"color-mix(in lab, red, blue)",
		"color-mix(in lch, red, blue)",
		"color-mix(in hsl, red, blue)",
		"color-mix(in hwb, red, blue)",
		"color-mix(in xyz, red, blue)",
		"color-mix(in display-p3, red, blue)",
		// currentcolor needs the color of the element.
		"color-mix(in srgb, currentcolor, blue)",
		"color-mix(in srgb, red, color-mix(in srgb, currentColor, blue))",
	} {
		if c, ok := ParseColorString(css); ok {
			t.Errorf("%s: accepted as %v", css, c)
		}
	}
}

func TestColorMixCurrentColor(t *testing.T) {
	current := NewColor(SRGB, []float64{0, 1, 0}, 1)
	node := ParseOneComponentValue("color-mix(in srgb, currentColor, blue 75%)", true)
	c, used, ok := ParseColorCurrent(node, current)
	if !ok || !used {
		t.Fatalf("ok %v, used %v", ok, used)
	}
	want := []float64{0, 0.25, 0.75}
	for i, w := range want {
		if math.Abs(c.Coordinates[i]-w) > 1e-9 {
			t.Fatalf("got %v, want %v", c.Coordinates, want)
		}
	}
	node = ParseOneComponentValue("color-mix(in srgb, red, blue)", true)
	if _, used, ok := ParseColorCurrent(node, current); !ok || used {
		t.Errorf("a mix without currentcolor: ok %v, used %v", ok, used)
	}
	// currentcolor alone is still the keyword.
	node = ParseOneComponentValue("currentcolor", true)
	if c, used, ok := ParseColorCurrent(node, current); !ok || used || !c.IsCurrentColor() {
		t.Errorf("currentcolor: %v, used %v, ok %v", c, used, ok)
	}
}

func TestColorMixLimits(t *testing.T) {
	nest := func(depth int) string {
		css := "red"
		for range depth {
			css = "color-mix(in srgb, " + css + ", blue)"
		}
		return css
	}
	if _, ok := ParseColorString(nest(MaxColorMixDepth)); !ok {
		t.Errorf("a depth of %d is not accepted", MaxColorMixDepth)
	}
	if c, ok := ParseColorString(nest(MaxColorMixDepth + 1)); ok {
		t.Errorf("a depth of %d is accepted: %v", MaxColorMixDepth+1, c)
	}
	// The tokenizer bounds the nesting, which must not overflow the stack.
	ParseColorString(nest(10 * MaxNestingDepth))
	ParseColorString(strings.Repeat("color-mix(in srgb, light-dark(", 4*MaxNestingDepth))

	many := "color-mix(in srgb" + strings.Repeat(", red", maxColorMixItems) + ")"
	if _, ok := ParseColorString(many); !ok {
		t.Errorf("%d colors are not accepted", maxColorMixItems)
	}
	many = "color-mix(in srgb" + strings.Repeat(", red", maxColorMixItems+1) + ")"
	if _, ok := ParseColorString(many); ok {
		t.Errorf("%d colors are accepted", maxColorMixItems+1)
	}
}
