package computed

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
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
