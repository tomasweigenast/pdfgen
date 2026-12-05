package layout

import "testing"

// Kerning and ligatures stay on when word spacing is increased, so the
// ligature keeps the text narrow enough to fit on a single line.
func TestLigaturesWithWordSpacingFitOnOneLine(t *testing.T) {
	d := renderPage(t, `
      <style>
        body { font-family: testfont; word-spacing: 1em; width: 10em }
      </style>
      aa liga aa`)
	kids(t, d.body(t), 1)
}
