package linebreak

import "github.com/tomasweigenast/pdfgen/internal/text/fonts"

// LineSize returns the logical width and height of a line in px. The
// letter-spacing that the ends of the line lose is added back to the
// width, as text boxes keep the spacing after their last character.
func LineSize(line *Line, style *Style) (width, height float64) {
	// Long lines are wider than 32-bit units can hold.
	_, h := line.extents()
	width = float64(line.Width())/fonts.UnitsPerPx + clampSpacing(style.LetterSpacing)
	return width, float64(h) / fonts.UnitsPerPx
}

// Baseline returns the distance in px from the top of the first line to
// its baseline.
func (l *Layout) Baseline() float64 {
	y, h := l.FirstLine().extents()
	if l.Style.vertical() {
		// Vertical lines have a central baseline (CSS Writing Modes 4
		// §4.2).
		return fonts.FromUnits(int32(h)) / 2
	}
	return fonts.FromUnits(int32(-y))
}

// Strut returns the height of a line box for the style and the position
// of its baseline from the top (CSS 2.1 §10.8.1). A normal line-height
// gives the height of the font.
func Strut(ctx *Context, style *Style) (height, baseline float64) {
	return ctx.Fonts.Strut(style.fontSpec(), style.LineHeight)
}

// CharacterRatio returns the size of a font-relative unit ("ex", "ch",
// "cap" or "ic") as a fraction of the font size.
func CharacterRatio(ctx *Context, style *Style, unit string) float64 {
	return ctx.Fonts.CharacterRatio(style.fontSpec(), unit)
}

// Metrics returns the vertical metrics of the font of the layout, used to
// draw text decorations.
func (l *Layout) Metrics() fonts.Metrics {
	face := l.primaryFace()
	if face == nil {
		return fonts.Metrics{}
	}
	return face.Metrics(l.Style.Font.Size)
}
