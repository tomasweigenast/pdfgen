package linebreak

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/text/fonts"
)

// TestTabWithoutAnyFont lays out tabs when no font is available at all: the
// tab run has a glyph but no face, and measuring it must not crash.
func TestTabWithoutAnyFont(t *testing.T) {
	ctx := NewContext(fonts.NewFontConfiguration(fonts.WithoutSystemFonts()))
	for _, text := range []string{"\t\n", "a\tb\nc", "\t"} {
		for _, ws := range []string{"pre", "normal", "pre-wrap"} {
			style := testStyle()
			style.WhiteSpace = ws
			r := SplitFirstLine(ctx, text, style, width(50), 0, true, false)
			if r.Height != 0 {
				t.Errorf("%q %s: height %v, want 0 without a font", text, ws, r.Height)
			}
			r.Layout.Reactivate(style)
			_ = r.Layout.FirstLine()
		}
	}
}
