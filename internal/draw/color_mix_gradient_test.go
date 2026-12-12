package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// A color-mix() is a <color>, so it is accepted in a gradient stop and its
// computed value is the one painted.
func TestColorMixInGradientStops(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		VV_
		VV_
		___
	`, `
		<style>@page { size: 3px }</style>
		<div style="width: 2px; height: 2px;
		            background: linear-gradient(to right,
		                color-mix(in srgb, red 75%, blue 25%),
		                color-mix(in srgb, red 75%, blue 25%))"></div>`)
}
