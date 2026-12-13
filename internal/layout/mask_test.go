package layout_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// The mask layer of a box is laid out like a background layer, with the
// border box as default origin and clip, and the SVG boxes mapped to the
// boxes of the CSS layout (CSS Masking 1 §6.6, §6.7).
func TestMaskLayerAreas(t *testing.T) {
	const source = `<style>
		@page { size: 100px; margin: 0 }
		body { margin: 0 }
		div { margin: 1px; border: 2px solid; padding: 3px; width: 10px; height: 10px }
	</style>`
	border := boxes.Rect{X: 1, Y: 1, Width: 20, Height: 20}
	padding := boxes.Rect{X: 3, Y: 3, Width: 16, Height: 16}
	content := boxes.Rect{X: 6, Y: 6, Width: 10, Height: 10}
	for _, tt := range []struct {
		style            string
		painting, origin boxes.Rect
		unbounded        bool
		luminance        bool
		position, size   [2]float64
	}{
		{"mask-image: linear-gradient(red, red)", border, border, false, false, [2]float64{}, [2]float64{20, 20}},
		{"mask: linear-gradient(red, red) padding-box luminance", padding, padding, false, true, [2]float64{}, [2]float64{16, 16}},
		{"mask: linear-gradient(red, red) fill-box", content, content, false, false, [2]float64{}, [2]float64{10, 10}},
		{"mask: linear-gradient(red, red) stroke-box view-box", border, border, false, false, [2]float64{}, [2]float64{20, 20}},
		{"mask: linear-gradient(red, red) content-box no-clip", border, content, true, false, [2]float64{}, [2]float64{10, 10}},
		{"mask: linear-gradient(red, red) right 2px bottom / 4px 5px", border, border, false, false, [2]float64{14, 15}, [2]float64{4, 5}},
		{"mask-image: none, linear-gradient(red, red), none; mask-size: 1px, 2px 3px; mask-mode: alpha, luminance", border, border, false, true, [2]float64{}, [2]float64{2, 3}},
	} {
		t.Run(tt.style, func(t *testing.T) {
			pages := renderPages(t, source+`<div style="`+tt.style+`"></div>`)
			if len(pages) != 1 || len(pages[0].Masks) != 1 {
				t.Fatalf("%d pages, want 1 with 1 mask", len(pages))
			}
			for _, mask := range pages[0].Masks {
				var drawn []boxes.MaskLayer
				for _, layer := range mask.Layers {
					if !layer.None {
						drawn = append(drawn, layer)
					}
				}
				if len(drawn) != 1 {
					t.Fatalf("%d drawn layers, want 1", len(drawn))
				}
				l := drawn[0].Layer
				if l.PaintingArea != tt.painting || l.PositioningArea != tt.origin {
					t.Errorf("painting area %+v, positioning area %+v, want %+v and %+v", l.PaintingArea, l.PositioningArea, tt.painting, tt.origin)
				}
				if l.Unbounded != tt.unbounded || drawn[0].Luminance != tt.luminance {
					t.Errorf("unbounded %v, luminance %v, want %v and %v", l.Unbounded, drawn[0].Luminance, tt.unbounded, tt.luminance)
				}
				if l.Position != tt.position || l.Size != tt.size {
					t.Errorf("position %v, size %v, want %v and %v", l.Position, l.Size, tt.position, tt.size)
				}
			}
		})
	}
}

func TestNoMaskWithoutMaskImage(t *testing.T) {
	pages := renderPages(t, `<div style="mask-mode: luminance; mask-image: none, none">a</div>`)
	if n := len(pages[0].Masks); n != 0 {
		t.Errorf("%d masks, want none", n)
	}
}

// Like opacity, a mask applies to the table wrapper box, caption included.
func TestTableMaskIsOnTheWrapper(t *testing.T) {
	pages := renderPages(t, `<table style="mask-image: linear-gradient(red, red); filter: opacity(0.5)"><caption>a</caption><tr><td>b</td></tr></table>`)
	if len(pages[0].Masks) != 1 {
		t.Fatalf("%d masks, want 1", len(pages[0].Masks))
	}
	for box := range pages[0].Masks {
		if !box.Base().IsTableWrapper {
			t.Errorf("the mask is on a %v box, want the table wrapper", box.Kind())
		}
		if f := box.Base().Style.Filter(); len(f) != 1 {
			t.Errorf("wrapper filter = %v, want the filter of the table", f)
		}
	}
}
