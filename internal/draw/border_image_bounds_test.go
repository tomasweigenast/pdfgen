package draw_test

import "testing"

// A border image that repeats a tile much smaller than its area is bounded.
func TestBorderImageRepeatIsBounded(t *testing.T) {
	for _, repeat := range []string{"repeat", "space", "round"} {
		t.Run(repeat, func(t *testing.T) {
			renderBounded(t, `<div style="width:20000px;height:20px;border:1px solid;border-image:url(pattern.png) 1 / 0.01px / 0 `+repeat+`"></div>`, 1<<20)
		})
	}
	t.Run("fill", func(t *testing.T) {
		renderBounded(t, `<div style="width:3000px;height:3000px;border:1px solid;border-image:url(pattern.png) 1 fill / 0.01px / 0 repeat"></div>`, 1<<20)
	})
}
