package draw_test

import (
	"fmt"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	_ "github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// The emoji test fonts have a box outline for each of their glyphs and one
// em of 1024 units that is 4px at the sizes used here. Glyph E has a square
// image and glyph F an image twice as wide as it is high. Fonts with several
// bitmap sizes keep the smaller ones red and the largest blue and green.

func TestEmojiBitmapGlyphs(t *testing.T) {
	for _, font := range []string{"testemoji-sbix.ttf", "testemoji-cbdt.ttf"} {
		t.Run(font, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			// The largest bitmap is drawn, as wide as the advance of the
			// glyph times the ratio of the image. The outlines of the font,
			// the first glyph included, are not drawn.
			testutil.AssertPixels(t, `
				____BBBBGGGGGGGG
				____BBBBGGGGGGGG
				____BBBBGGGGGGGG
				____BBBBGGGGGGGG
			`, fmt.Sprintf(`
				<style>
					@font-face { font-family: testemoji; src: url(%s) }
					@page { size: 16px 4px }
					body { font: 4px testemoji; margin: 0 }
					p { margin: 0 }
				</style>
				<p>AEF</p>`, font))
		})
	}
}

func TestEmojiSVGGlyphs(t *testing.T) {
	testutil.AssertNoLogs(t)
	// The documents are drawn from the baseline origin of their glyph, down
	// and to the right: their em square starts there when they have no
	// viewBox.
	testutil.AssertPixels(t, `
		____________
		____________
		____________
		____RRRRGGGG
		____RRRRGGGG
		____BBBBGGGG
		____BBBB____
		____BBBB____
	`, `
		<style>
			@font-face { font-family: testemoji; src: url(testemoji-svg.ttf) }
			@page { size: 12px 8px }
			body { font: 4px testemoji; margin: 0 }
			p { margin: 0 }
		</style>
		<p>AEF</p>`)
}
