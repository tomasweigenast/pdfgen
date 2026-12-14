package draw

import (
	"slices"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// minFontSize is the smallest font size worth drawing.
const minFontSize = stream.MinFontSize

// drawText paints the text of tb, moved by offsetX, over its text shadows.
// textOverflow and blockEllipsis are the values of the line that contains
// it. mark wraps the drawing of the text itself, which may be tagged, while
// the shadows are artifacts drawn before it; nil draws the text unwrapped.
//
// It returns the function that draws the emphasis marks of the text, nil when
// it has none. The caller runs it once the marked content of the text is over.
func drawText(s *stream.Stream, tb *boxes.TextBox, offsetX float64, textOverflow props.Keyword, blockEllipsis props.KeywordOrString, mark func(func())) func() {
	p := newTextPainter(s, tb, offsetX, textOverflow, blockEllipsis)
	if p != nil {
		p.drawShadows()
	}
	return p.drawText(mark)
}

// newTextPainter prepares the drawing of the text of tb, moved by offsetX,
// with the line ellipsized as textOverflow and blockEllipsis ask. It returns
// nil when the box draws nothing.
func newTextPainter(s *stream.Stream, tb *boxes.TextBox, offsetX float64, textOverflow props.Keyword, blockEllipsis props.KeywordOrString) *textPainter {
	style := tb.Style
	if tb.Layout == nil || float64(style.FontSize()) < minFontSize || style.Visibility() != "visible" {
		return nil
	}
	// The text is laid out again on a copy, which is dropped once drawn:
	// the box keeps the layout the line was split with, which holds no
	// lines, and the pages kept until the document is written do not hold
	// the shaped text of every box.
	lay := *tb.Layout
	lay.Reactivate(style.LineBreakStyle())
	shown, line := firstLine(s, tb, &lay, textOverflow, blockEllipsis)
	return &textPainter{s: s, tb: tb, offsetX: offsetX, line: line, base: &lay, lay: shown}
}

// drawText paints the text itself, without its shadows, wrapped by mark as
// drawText does, and returns the function that draws its emphasis marks. A
// nil painter only calls mark.
func (p *textPainter) drawText(mark func(func())) func() {
	if mark == nil {
		mark = func(fn func()) { fn() }
	}
	if p == nil {
		mark(func() {})
		return nil
	}
	var emphasis func()
	mark(func() { emphasis = p.paint(0, 0, nil) })
	return emphasis
}

// textPainter draws the decorations and the first line of a text box, for
// the text itself or for one of its shadows.
type textPainter struct {
	s       *stream.Stream
	tb      *boxes.TextBox
	offsetX float64
	// line is the line to show and lay the layout it belongs to, whose text
	// its clusters point into; line is nil when there is nothing to show.
	// base is the layout of the box laid out again for drawing, which lay
	// is unless the line is ellipsized.
	line *linebreak.Line
	lay  *linebreak.Layout
	base *linebreak.Layout
}

// paint draws the text moved by (dx, dy). A nil shadow paints the text in
// its colors with its color glyphs; otherwise the text and its decorations
// are all painted in *shadow, without color glyphs. It returns the function
// that draws the emphasis marks, which only the text itself has.
func (p textPainter) paint(dx, dy float64, shadow *syntax.Color) func() {
	if isVertical(p.base) {
		return p.paintVertical(dx, dy, shadow)
	}
	s, tb := p.s, p.tb
	style := tb.Style
	fontSize := float64(style.FontSize())
	lines := style.TextDecorationLine()
	hasLine := func(name props.Keyword) bool {
		return slices.Contains(lines, name)
	}
	metrics := p.base.Metrics()
	baseline := 0.0
	if tb.Baseline != nil {
		baseline = *tb.Baseline
	}
	x, y := tb.PositionX+dx, tb.PositionY+dy
	color := getColor(style, props.PropTextDecorationColor)
	textColor := getColor(style, props.PropColor)
	if shadow != nil {
		color, textColor = *shadow, *shadow
	}
	decorate := func(offsetY, thickness float64) {
		drawLine(s, x, y+offsetY, x+tb.Width.V, y+offsetY, thickness,
			style.TextDecorationStyle(), [2]syntax.Color{color, color}, p.offsetX)
	}

	// Underline and overline are drawn under the text, line-through over it.
	var thickness float64
	if hasLine("underline") || hasLine("overline") {
		thickness = unitsToPx(metrics.UnderlineThickness)
		if t := style.TextDecorationThickness(); !t.IsKeyword() {
			thickness = lengthOrPercent(t, style, fontSize)
		}
	}
	if hasLine("overline") {
		decorate(baseline-metrics.Baseline()+thickness/2, thickness)
	}
	if hasLine("underline") {
		offset := -unitsToPx(metrics.UnderlinePosition)
		if o := style.TextUnderlineOffset(); !o.IsAuto() {
			offset = lengthOrPercent(o, style, fontSize)
		}
		decorate(baseline+offset+thickness/2, thickness)
	}

	s.SetColor(textColor, false)
	s.BeginText()
	if p.line != nil {
		s.SetTextMatrix(1, 0, 0, -1, x, y+baseline)
		s.ShowLine(p.line, p.lay.Text)
	}
	s.EndText()
	var emphasis func()
	if emojis := s.TakeEmojis(); shadow == nil {
		images.DrawEmojis(s, fontSize, x, y+baseline, baseline, string(style.ImageRendering()), emojis)
		emphasis = prepareTextEmphasis(s, tb, p.lay, p.line, y+baseline)
	}

	if hasLine("line-through") {
		decorate(baseline-unitsToPx(metrics.StrikethroughPosition), unitsToPx(metrics.StrikethroughThickness))
	}
	return emphasis
}

// lengthOrPercent returns l in px, a percentage being of referTo.
func lengthOrPercent(l props.Length, style *computed.Style, referTo float64) float64 {
	if v := layout.Percentage(l, style, referTo); !v.Auto {
		return v.V
	}
	return 0
}

func unitsToPx(u int32) float64 { return float64(u) / 1024 }

// firstLine returns the layout that the line to draw belongs to, which is
// lay, the layout of tb laid out for drawing, or a copy of it when the text
// is ellipsized, and the first line,
// whose clusters point into the text of that layout; both are nil when there
// is nothing to show. The line is ellipsized as textOverflow and blockEllipsis
// ask. The page is y-down and glyphs y-up, so the caller's text matrix flips
// the vertical axis.
func firstLine(s *stream.Stream, tb *boxes.TextBox, lay *linebreak.Layout, textOverflow props.Keyword, blockEllipsis props.KeywordOrString) (*linebreak.Layout, *linebreak.Line) {
	// Lines with only invisible characters have nothing to show.
	if strings.TrimSpace(lay.Text) == "" {
		return nil, nil
	}

	// Ellipsizing changes the text and the width of a layout, so it works
	// on a copy: drawing the box again must start from its own layout.
	if textOverflow == "ellipsis" || blockEllipsis.Keyword != "none" && blockEllipsis != (props.KeywordOrString{}) {
		c := *lay
		lay = &c
	}

	style := tb.Style
	lang := string(style.Lang())
	var line *linebreak.Line
	switch {
	case textOverflow == "ellipsis":
		if lay.MaxWidth == nil {
			logging.Warnf(s.Logger(), "text-overflow: ellipsis needs a width, ignored")
			line = lay.FirstLine()
			break
		}
		lay.EllipsizeEnd(*lay.MaxWidth)
		line = lay.FirstLine()
	case blockEllipsis.Keyword != "none" && blockEllipsis != (props.KeywordOrString{}):
		line = blockEllipsized(lay, tb, blockEllipsis, lang)
	default:
		line = lay.FirstLine()
	}
	return lay, line
}

// blockEllipsized wraps the text at its available width and ends it with the
// ellipsis, shortening it a word at a time until what follows the first
// line is gone (CSS Overflow 4 §3.3).
func blockEllipsized(lay *linebreak.Layout, tb *boxes.TextBox, blockEllipsis props.KeywordOrString, lang string) *linebreak.Line {
	if lay.MaxWidth == nil {
		return lay.FirstLine()
	}
	lay.Wrap(*lay.MaxWidth)

	ellipsis := "…"
	if blockEllipsis.Keyword != "auto" {
		ellipsis = blockEllipsis.String
	}

	// A hyphenated word loses its last word along with the hyphen.
	text := lay.Text
	if hyphen := string(tb.Style.HyphenateCharacter()); hyphen != "" && strings.HasSuffix(text, hyphen) {
		text = text[:len(text)-len(hyphen)]
		if end, ok := linebreak.LastWordEnd(text, lang); ok && end > 0 {
			text = text[:end]
		}
	}
	lay.SetText(text + ellipsis)
	line, rest := lay.FirstLineAndRemainder()
	for rest >= 0 {
		end, ok := linebreak.LastWordEnd(strings.TrimSuffix(lay.Text, ellipsis), lang)
		if !ok {
			break
		}
		lay.SetText(lay.Text[:end] + ellipsis)
		line, rest = lay.FirstLineAndRemainder()
	}
	return line
}
