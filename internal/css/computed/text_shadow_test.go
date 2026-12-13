package computed

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// The computed value of a length is absolute, so a math function that
// depends on the style is resolved to pixels (CSS Values 4 §7.1).
func TestTextShadowResolvesCalcLengths(t *testing.T) {
	styles := family(t, "font-size: 20px; text-shadow: calc(1em + 2px) calc(2em - 5px) calc(0.25em) red")
	got := styles[0].TextShadow()
	if len(got) != 1 {
		t.Fatalf("text-shadow = %v, want 1 shadow", got)
	}
	if got[0].X != props.Px(22) || got[0].Y != props.Px(35) || got[0].Blur != props.Px(5) {
		t.Errorf("shadow = %+v, want 22px 35px 5px", got[0])
	}
}

func TestTextShadowComputesLengthsAndInherits(t *testing.T) {
	styles := family(t, "font-size: 10px; text-shadow: 1em 2px 0.5em red, -1px 0 currentcolor", "font-size: 20px", "text-shadow: none")
	got := styles[0].TextShadow()
	if len(got) != 2 {
		t.Fatalf("text-shadow = %v, want 2 shadows", got)
	}
	if got[0].X != props.Px(10) || got[0].Y != props.Px(2) || got[0].Blur != props.Px(5) {
		t.Errorf("first shadow = %+v, want 10px 2px 5px", got[0])
	}
	if !got[1].Color.IsCurrentColor() {
		t.Errorf("second shadow color = %v, want currentcolor kept for the drawing", got[1].Color)
	}
	// The value is inherited as computed: the em of the parent stays.
	if child := styles[1].TextShadow(); len(child) != 2 || child[0].X != props.Px(10) {
		t.Errorf("inherited text-shadow = %v, want the computed value of the parent", child)
	}
	if none := styles[2].TextShadow(); len(none) != 0 {
		t.Errorf("text-shadow: none = %v, want empty", none)
	}
}

// A blur radius that resolves to a negative length, or a function that does
// not resolve to a length, makes the value invalid at computed-value time:
// the parent value is inherited.
func TestTextShadowInvalidAtComputedValueTimeIsInherited(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	styles := family(t,
		"font-size: 10px; text-shadow: 1px 2px red",
		"text-shadow: 1px 1px calc(-1em)",
		"text-shadow: calc(1em) 1px calc(1em - 20px)",
	)
	for i, s := range styles[1:] {
		if got := s.TextShadow(); len(got) != 1 || got[0].X != props.Px(1) || got[0].Y != props.Px(2) {
			t.Errorf("style %d: text-shadow = %+v, want the parent value", i+1, got)
		}
	}
	if w := logs.Warnings(); len(w) != 2 {
		t.Errorf("warnings = %q, want one per invalid value", w)
	}
	// On the root element, the initial value.
	root := family(t, "font-size: 10px; text-shadow: 1px 1px calc(-1em)")[0]
	if got := root.TextShadow(); len(got) != 0 {
		t.Errorf("root text-shadow = %+v, want none", got)
	}
}

// Font-relative units of a math function use the computed font size of the
// element that declares the shadow, and rem the root font size (CSS Values 4
// §6.1.1 and §6.1.2).
func TestTextShadowMathUsesTheComputedFontSizes(t *testing.T) {
	styles := family(t, "font-size: 24px", "font-size: 10px; text-shadow: calc(2em) calc(1rem + 1px) 0 red")
	got := styles[1].TextShadow()
	if len(got) != 1 {
		t.Fatalf("text-shadow = %v, want 1 shadow", got)
	}
	if got[0].X != props.Px(20) || got[0].Y != props.Px(25) {
		t.Errorf("shadow = %+v, want 20px 25px", got[0])
	}
}

// A shadow of a list that is invalid at computed-value time invalidates the
// whole declaration: the parent value is used, not the valid shadows.
func TestTextShadowInvalidShadowHonorsTheWholeList(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	styles := family(t,
		"font-size: 10px; text-shadow: 1px 2px red",
		"text-shadow: 3px 4px blue, 5px 6px calc(-1em)",
	)
	got := styles[1].TextShadow()
	if len(got) != 1 || got[0].X != props.Px(1) || got[0].Y != props.Px(2) {
		t.Errorf("text-shadow = %+v, want the parent value", got)
	}
	if w := logs.Warnings(); len(w) != 1 {
		t.Errorf("warnings = %q, want one", w)
	}
}
