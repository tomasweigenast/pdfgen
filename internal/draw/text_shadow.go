package draw

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// maxTextShadows is the number of shadows of a text-shadow list that are
// drawn: the first ones, closest to the viewer. Each shadow repeats the
// whole text, so a long list given to every element would multiply the page
// content without bound.
const maxTextShadows = 32

// textShadowGlyphsPerNode is the number of glyphs of a text shadow that
// cost one node of the budget of drawn nodes of the document
// (stream.MaxDrawnNodes), about 200 bytes of page content. Each shadow costs
// one more node for its operators and decorations.
const textShadowGlyphsPerNode = 32

// drawShadows paints the text shadows of the text box, last to first so that
// the first one is on top (CSS Text Decoration 3 §4). Each shadow is the text
// and its decorations, moved by the shadow offset and painted in the shadow
// color.
//
// The shadows are artifacts with an empty replacement text, so that neither
// the structure nor the text extracted from the page repeats the text (see
// beginShadows). A blur
// radius is not drawn: the shadow is drawn sharp. A shadow with transparency
// is left out when the standard of the document forbids transparency.
func (p textPainter) drawShadows() {
	s, style := p.s, p.tb.Style
	shadows := style.TextShadow()
	// A box that shows nothing, such as a space, casts no shadow unless it
	// is decorated.
	if len(shadows) == 0 || p.line == nil && !decorated(style.TextDecorationLine()) {
		return
	}
	if len(shadows) > maxTextShadows {
		s.WarnOnce("text-shadow-count", "text-shadow: only the first %d shadows of a list are drawn", maxTextShadows)
		shadows = shadows[:maxTextShadows]
	}
	cost := 1
	if p.line != nil {
		glyphs := 0
		for _, run := range p.line.Runs {
			glyphs += len(run.Glyphs)
		}
		cost += glyphs / textShadowGlyphsPerNode
	}

	begun := false
	for i := len(shadows) - 1; i >= 0; i-- {
		sh := shadows[i]
		x, y, blur := sh.X.Dimension.Value, sh.Y.Dimension.Value, sh.Blur.Dimension.Value
		// A shadow that reaches farther than a PDF can hold is not drawn.
		if reach := math.Abs(x) + math.Abs(y) + 2*math.Abs(blur); !(reach <= maxShadowReach) {
			continue
		}
		c := sh.Color.Color
		if sh.Color.IsCurrentColor() {
			c = getColor(style, props.PropColor)
		}
		if !(c.Alpha > 0) {
			continue
		}
		if c.Alpha < 1 && s.NoTransparency() {
			s.WarnOnce("text-shadow-alpha", "text-shadow: shadows with transparency are left out, the PDF standard forbids transparency")
			continue
		}
		if blur != 0 {
			s.WarnOnce("text-shadow-blur", "text-shadow: blur radius is not supported, shadows are drawn sharp")
		}
		if !s.ChargeNodes(cost) {
			break
		}
		if !begun {
			begun = true
			beginShadows(s)
		}
		p.paint(x, y, &c)
	}
	if begun {
		endShadows(s)
	}
}

// beginShadows opens the marked content of the shadows of a text box: an
// artifact (ISO 32000-1 §14.8.2.2), so that the structure leaves them out,
// holding a span whose replacement text is empty (§14.9.4), so that text
// extraction leaves out the repeated glyphs. Readers such as Poppler only
// read the replacement text of a span. Both are marked in untagged
// documents too; endShadows closes them.
func beginShadows(s *stream.Stream) {
	s.BeginMarkedContent("Artifact", nil)
	s.BeginMarkedContent("Span", writer.NewDict("ActualText", writer.Text("")))
}

// endShadows closes the marked content opened by beginShadows.
func endShadows(s *stream.Stream) {
	s.EndMarkedContent()
	s.EndMarkedContent()
}

// decorated reports whether the text-decoration-line value draws a line.
func decorated(lines props.Keywords) bool {
	for _, l := range lines {
		if l == "underline" || l == "overline" || l == "line-through" {
			return true
		}
	}
	return false
}
