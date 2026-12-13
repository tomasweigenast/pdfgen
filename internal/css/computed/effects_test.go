package computed

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestMaskComputesLengthsAndIsNotInherited(t *testing.T) {
	styles := family(t,
		"font-size: 10px; mask-image: linear-gradient(black 1em, transparent); mask-position: 2em 3em; mask-size: 1em 50%; filter: opacity(0.5)",
		"font-size: 20px")
	got := styles[0]
	if p := got.MaskPosition(); len(p) != 1 || p[0].X != props.Px(20) || p[0].Y != props.Px(30) {
		t.Errorf("mask-position = %+v, want 20px 30px", p)
	}
	if s := got.MaskSize(); len(s) != 1 || s[0].Width != props.Px(10) || s[0].Height.Dimension != (props.Dimension{Value: 50, Unit: "%"}) {
		t.Errorf("mask-size = %+v, want 10px 50%%", s)
	}
	images := got.MaskImage()
	if len(images) != 1 || images[0].Linear == nil {
		t.Fatalf("mask-image = %+v, want a linear gradient", images)
	}
	if stop := images[0].Linear.ColorStops[0].Position; stop == nil || *stop != props.Px(10) {
		t.Errorf("color stop position = %v, want 10px", stop)
	}

	child := styles[1]
	if images := child.MaskImage(); len(images) != 1 || images[0].Type != "none" {
		t.Errorf("inherited mask-image = %+v, want none", images)
	}
	if f := child.Filter(); len(f) != 0 {
		t.Errorf("inherited filter = %+v, want none", f)
	}
}

func TestMaskAndFilterInitialValues(t *testing.T) {
	s := family(t, "")[0]
	if f := s.Filter(); len(f) != 0 {
		t.Errorf("filter = %+v, want none", f)
	}
	if m := s.MaskMode(); len(m) != 1 || m[0] != "match-source" {
		t.Errorf("mask-mode = %v", m)
	}
	if o, c := s.MaskOrigin(), s.MaskClip(); len(o) != 1 || o[0] != "border-box" || len(c) != 1 || c[0] != "border-box" {
		t.Errorf("mask-origin = %v, mask-clip = %v, want border-box", o, c)
	}
	if r := s.MaskRepeat(); len(r) != 1 || r[0] != (props.Repeat{X: "repeat", Y: "repeat"}) {
		t.Errorf("mask-repeat = %v", r)
	}
	if c := s.MaskComposite(); len(c) != 1 || c[0] != "add" {
		t.Errorf("mask-composite = %v", c)
	}
}

// The lengths of blur() and drop-shadow() are computed to px, and the color
// of drop-shadow() is kept for currentColor to be resolved when drawn.
func TestFilterComputesLengths(t *testing.T) {
	s := family(t, "font-size: 10px; filter: blur(1em) drop-shadow(1em calc(2em + 1px) 0.5em) grayscale(0.5)")[0]
	f := s.Filter()
	if len(f) != 3 {
		t.Fatalf("filter = %+v, want three functions", f)
	}
	if f[0].Length != props.Px(10) {
		t.Errorf("blur length = %+v, want 10px", f[0].Length)
	}
	sh := f[1].Shadow
	if sh.X != props.Px(10) || sh.Y != props.Px(21) || sh.Blur != props.Px(5) || !sh.Color.IsCurrentColor() {
		t.Errorf("drop-shadow = %+v, want 10px 21px 5px currentColor", sh)
	}
	if f[2].Name != "grayscale" || f[2].Amount != 0.5 {
		t.Errorf("grayscale = %+v", f[2])
	}
}

// A drop-shadow() whose blur radius resolves to a negative length makes the
// declaration invalid at computed-value time: filter, which is not
// inherited, then takes its initial value, with a warning.
func TestFilterNegativeComputedBlurIsInvalid(t *testing.T) {
	capture := testutil.CaptureLogs(t)
	s := family(t, "font-size: 10px; filter: drop-shadow(1px 1px calc(1px - 1em))")[0]
	if f := s.Filter(); len(f) != 0 {
		t.Errorf("filter = %+v, want none", f)
	}
	if logs := capture.Warnings(); len(logs) != 1 || !strings.Contains(logs[0], "filter") {
		t.Errorf("logs = %q, want one warning about filter", logs)
	}
}
