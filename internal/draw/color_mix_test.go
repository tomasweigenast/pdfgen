package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

func TestColorMixAndUnsetPixels(t *testing.T) {
	testutil.AssertNoLogs(t)
	testutil.AssertPixels(t, `
		RR_
		RR_
		___
	`, `
		<style>@page { size: 3px }</style>
		<div style="width: 2px; height: 2px; background: color-mix(in oklab, red 75%, red 25%)"></div>`)
	// currentcolor is the color of the element; unset on a non-inherited
	// property is its initial value, a transparent background.
	testutil.AssertPixels(t, `
		GG_
		GG_
		___
	`, `
		<style>@page { size: 3px }</style>
		<div style="color: lime; width: 2px; height: 2px;
		            background: color-mix(in srgb, currentcolor 50%, lime 50%)">
			<p style="background: blue; background-color: unset; width: 1px; height: 1px; margin: 0"></p>
		</div>`)
}
