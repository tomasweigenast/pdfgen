package draw_test

import (
	"strings"
	"testing"
)

// A gradient is a border image source, and as a mask-border-source it paints
// the alpha of the border: both draw their parts through a shading.
func TestBorderImageSourceIsAGradient(t *testing.T) {
	tests := []struct{ name, style string }{
		{"border image", "border:8px solid;border-image:linear-gradient(red, blue) 4"},
		{"border image width in percent", "border:8px solid;border-image:linear-gradient(red, blue) 4 / 25%"},
		{"mask border alpha", "border:8px solid;mask-border:linear-gradient(black, transparent) 4;mask-border-mode:alpha"},
		{"mask border luminance", "border:8px solid;mask-border:linear-gradient(black, white) 4;mask-border-mode:luminance"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdf := renderBounded(t, `<div style="width:80px;height:80px;`+tt.style+`"></div>`, 1<<18)
			if !strings.Contains(pdf, "/ShadingType") {
				t.Errorf("the PDF has no shading")
			}
		})
	}
}

// A region that tiles both axes is bounded as a whole: the axis that would
// have more tiles is the one that is stretched, whichever it is.
func TestBorderImageFillOfBothAxesIsBounded(t *testing.T) {
	for _, size := range []string{"width:6000px;height:1500px", "width:1500px;height:6000px", "width:3000px;height:3000px"} {
		t.Run(size, func(t *testing.T) {
			renderBounded(t, `<div style="`+size+`;border:1px solid;border-image:url(pattern.png) 1 fill / 0.05px / 0 repeat"></div>`, 1<<20)
		})
	}
}

// Values that are far beyond what a PDF real holds are not written as they
// are, wherever they come from.
func TestBackgroundPositionBeyondPDFRealsIsNotDrawn(t *testing.T) {
	for _, repeat := range []string{"repeat", "repeat-x", "space", "round"} {
		t.Run(repeat, func(t *testing.T) {
			renderBounded(t, `<div style="width:50px;height:50px;background:url(pattern.png) 1e300px 1e300px/1e300px 1e300px `+repeat+`"></div>`, 1<<16)
		})
	}
}
