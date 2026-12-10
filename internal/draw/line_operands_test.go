package draw_test

import (
	"regexp"
	"testing"
)

var (
	// zeroDash is a dash array in which no element is positive: PDF readers
	// have no pattern to follow (ISO 32000-2 §8.4.3.6).
	zeroDash = regexp.MustCompile(`\[(0 ?)+\] -?[0-9.]+ d\b`)
	// negativeOperand is a line width or dash that is below zero.
	negativeOperand = regexp.MustCompile(`(?m)^(-[0-9.]+ w|\[[^\]]*-[0-9.]+[^\]]*\] -?[0-9.]+ d)$`)
)

// A line with a thickness that cannot be drawn dashed, or with a negative one,
// is not drawn: its dash array or its width would be invalid.
func TestDecorationLinesWithoutUsableThicknessAreNotDrawn(t *testing.T) {
	for _, tt := range []struct{ name, style, thickness string }{
		{"zero dashed", "dashed", "0"},
		{"zero dotted", "dotted", "0"},
		{"negative dashed", "dashed", "-5px"},
		{"negative solid", "solid", "-5px"},
		{"negative double", "double", "-5px"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pdf := renderBounded(t, `<div style="text-decoration:underline `+tt.style+`;text-decoration-thickness:`+tt.thickness+`">hello</div>`, 1<<16)
			if zeroDash.MatchString(pdf) {
				t.Errorf("a dash array without a positive element in %q", zeroDash.FindString(pdf))
			}
			if negativeOperand.MatchString(pdf) {
				t.Errorf("a negative line width or dash: %q", negativeOperand.FindString(pdf))
			}
		})
	}
}
