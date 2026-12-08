package draw_test

import (
	"strings"
	"testing"
)

// Transforms that no reader can apply are not emitted: the box is not drawn,
// as with a transform that has no inverse.
func TestUnusableTransformsAreNotDrawn(t *testing.T) {
	tests := []struct{ name, html string }{
		{"not a number", `<div style="transform:rotate(calc(infinity * 1deg));background:red;height:10px">x</div>`},
		{"overflow", `<div style="transform:scale(1e200);background:red;height:10px">x</div>`},
		{"nested overflow", `<div style="transform:scale(1e30)"><div style="transform:scale(1e30)"><div style="transform:scale(1e30);background:red;height:10px">x</div></div></div>`},
		{"nested overflow with tiles", `<div style="transform:scale(1e200)"><div style="transform:scale(1e200);background:url(pattern.png);height:10px">x</div></div>`},
		{"underflow", `<div style="transform:scale(1e-200);background:red;height:10px">x</div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renderBounded(t, tt.html, 1<<16)
		})
	}
}

// Scaled content stays visible when the scale is only large.
func TestLargeButUsableTransformIsDrawn(t *testing.T) {
	pdf := renderBounded(t, `<div style="transform:scale(1000);background:red;width:1px;height:1px"></div>`, 1<<16)
	if !strings.Contains(pdf, "1000 0 0 1000 ") {
		t.Errorf("the transform is missing from %q", pdf)
	}
}

// Values that are not numbers do not reach the content stream.
func TestNonNumbersInClipsAndShadowsAreDropped(t *testing.T) {
	tests := []struct{ name, html string }{
		{"clip", `<div style="position:absolute;clip:rect(calc(NaN*1px),10px,10px,0);background:red;width:50px;height:50px"></div>`},
		{"shadow blur", `<div style="box-shadow:0 0 calc(NaN*1px) red;width:50px;height:50px;border-radius:5px"></div>`},
		{"shadow offset", `<div style="box-shadow:calc(infinity*1px) 0 3px red;width:50px;height:50px"></div>`},
		{"shadow spread", `<div style="box-shadow:0 0 3px calc(NaN*1px) red;width:50px;height:50px"></div>`},
		{"shadow reach", `<div style="box-shadow:0 0 1e308px 1e308px red;width:50px;height:50px;border-radius:5px"></div>`},
		{"inset shadow reach", `<div style="box-shadow:inset 1e308px 0 1e308px red;width:50px;height:50px;border-radius:5px"></div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renderBounded(t, tt.html, 1<<16)
		})
	}
}

// A pattern needs a step that is not zero: a box that is empty along an axis
// has nothing to tile.
func TestTiledBackgroundOfEmptyBoxHasNoPattern(t *testing.T) {
	for _, repeat := range []string{"space", "repeat", "round"} {
		t.Run(repeat, func(t *testing.T) {
			pdf := renderBounded(t, `<div style="width:0;height:50px;background:url(pattern.png) `+repeat+`"></div>`, 1<<16)
			if strings.Contains(pdf, "/XStep 0") || strings.Contains(pdf, "/YStep 0") {
				t.Errorf("a pattern with a step of zero in %q", pdf)
			}
		})
	}
}
