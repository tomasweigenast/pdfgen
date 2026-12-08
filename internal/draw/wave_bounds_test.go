package draw_test

import "testing"

// A wave decoration advances by its thickness, so a thin one on a long line
// is bounded instead of looping for the length of the line over the thickness.
func TestThinWavyDecorationIsBounded(t *testing.T) {
	tests := []struct{ name, html string }{
		{"thin", `<div style="text-decoration:underline wavy;text-decoration-thickness:0.0005px;font-size:100px">hello</div>`},
		{"wide", `<div style="text-decoration:underline wavy;text-decoration-thickness:0.005px;letter-spacing:2000px;white-space:nowrap">hello</div>`},
		{"far", `<p style="margin-left:1e17px;text-decoration:underline wavy">hello world hello</p>`},
		{"far thin", `<p style="margin-left:1e17px;text-decoration:underline wavy;text-decoration-thickness:0.1px">hello world hello</p>`},
		{"far relative", `<p style="position:relative;left:1e17px;text-decoration:underline wavy">hello world hello</p>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renderBounded(t, tt.html, 1<<20)
		})
	}
}

// A dotted text decoration along a very long line is drawn solid instead of
// with a dash array of as many dashes as the line is long.
func TestFarDottedDecorationIsBounded(t *testing.T) {
	renderBounded(t, `<p style="margin-left:1e12px;text-decoration:underline dotted;text-decoration-thickness:0.001px;letter-spacing:100000px;white-space:nowrap">hello</p>`, 1<<20)
}
