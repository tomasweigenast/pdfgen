package draw_test

import "testing"

// A wave decoration advances by its thickness, so a thin one on a long line
// is bounded instead of looping for the length of the line over the thickness.
func TestThinWavyDecorationIsBounded(t *testing.T) {
	tests := []struct{ name, html string }{
		{"thin", `<div style="text-decoration:underline wavy;text-decoration-thickness:0.0005px;font-size:100px">hello</div>`},
		{"wide", `<div style="text-decoration:underline wavy;text-decoration-thickness:0.005px;letter-spacing:2000px;white-space:nowrap">hello</div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renderBounded(t, tt.html, 1<<20)
		})
	}
}
