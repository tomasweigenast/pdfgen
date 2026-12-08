package computed

import (
	"math"
	"testing"
)

// Lengths come from untrusted CSS, and a product of two large ones leaves
// the range of a float: the computed values stay finite so that layout never
// meets an infinity or a NaN.
func TestExtremeLengthsStayFinite(t *testing.T) {
	s := family(t,
		"font-size: 1e300px; width: 1e300px",
		"font-size: 1e300em; width: calc(1e300px * 1e300); margin-left: calc(1e308px + 1e308px); line-height: 1e300; padding-top: 1e300em",
	)[1]
	for name, v := range map[string]float64{
		"font-size":    float64(s.FontSize()),
		"margin-left":  s.MarginLeft().Dimension.Value,
		"padding-top":  s.PaddingTop().Dimension.Value,
		"width":        s.Width().Dimension.Value,
		"line-height":  s.LineHeight().Dimension.Value,
		"border-width": float64(s.BorderTopWidth()),
	} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Errorf("%s = %v", name, v)
		}
	}
}
