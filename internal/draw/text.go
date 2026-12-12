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
func drawText(s *stream.Stream, tb *boxes.TextBox, offsetX float64, textOverflow props.Keyword, blockEllipsis props.KeywordOrString, mark func(func())) {
	if mark == nil {
		mark = func(fn func()) { fn() }
	}
	style := tb.Style
	lay := tb.Layout
	fontSize := float64(style.FontSize())
	if lay == nil || fontSize < minFontSize || style.Visibility() != "visible" {
		mark(func() {})
		return
	}

	lay.Reactivate(style.LineBreakStyle())
	line, text := firstLine(s, tb, textOverflow, blockEllipsis)
	p := textPainter{s: s, tb: tb, offsetX: offsetX, line: line, text: text}
	p.drawShadows()
	mark(func() { p.paint(0, 0, nil) })
}

// textPainter draws the decorations and the first line of a text box, for
// the text itself or for one of its shadows.
type textPainter struct {
	s       *stream.Stream
	tb      *boxes.TextBox
	offsetX float64
	// line is the line to show and text the text its clusters point into;
	// line is nil when there is nothing to show.
	line *linebreak.Line
	text string
}

// paint draws the text moved by (dx, dy). A nil shadow paints the text in
// its colors with its color glyphs; otherwise the text and its decorations
// are all painted in *shadow, without color glyphs.
func (p textPainter) paint(dx, dy float64, shadow *syntax.Color) {
	s, tb := p.s, p.tb
	style := tb.Style
	fontSize := float64(style.FontSize())
	lines := style.TextDecorationLine()
	hasLine := func(name props.Keyword) bool {
		return slices.Contains(lines, name)
	}
	metrics := tb.Layout.Metrics()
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
		s.ShowLine(p.line, p.text)
	}
	s.EndText()
	if emojis := s.TakeEmojis(); shadow == nil {
		images.DrawEmojis(s, fontSize, x, y+baseline, baseline, string(style.ImageRendering()), emojis)
	}

	if hasLine("line-through") {
		decorate(baseline-unitsToPx(metrics.StrikethroughPosition), unitsToPx(metrics.StrikethroughThickness))
	}
}

// lengthOrPercent returns l in px, a percentage being of referTo.
func lengthOrPercent(l props.Length, style *computed.Style, referTo float64) float64 {
	if v := layout.Percentage(l, style, referTo); !v.Auto {
		return v.V
	}
	return 0
}

func unitsToPx(u int32) float64 { return float64(u) / 1024 }

// firstLine returns the first line of the layout of tb to draw and the
// text its clusters point into, or a nil line when it has nothing to show.
// The line is ellipsized as textOverflow and blockEllipsis ask.
func firstLine(s *stream.Stream, tb *boxes.TextBox, textOverflow props.Keyword, blockEllipsis props.KeywordOrString) (*linebreak.Line, string) {
	lay := tb.Layout
	// Lines with only invisible characters have nothing to show.
	if strings.TrimSpace(lay.Text) == "" {
		return nil, ""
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
	return line, lay.Text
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
