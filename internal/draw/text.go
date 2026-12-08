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

// drawText paints the text of tb, moved by offsetX. textOverflow and
// blockEllipsis are the values of the line that contains it.
func drawText(s *stream.Stream, tb *boxes.TextBox, offsetX float64, textOverflow props.Keyword, blockEllipsis props.KeywordOrString) {
	style := tb.Style
	lay := tb.Layout
	fontSize := float64(style.FontSize())
	if lay == nil || fontSize < minFontSize || style.Visibility() != "visible" {
		return
	}

	lines := style.TextDecorationLine()
	hasLine := func(name props.Keyword) bool {
		return slices.Contains(lines, name)
	}
	metrics := lay.Metrics()
	baseline := 0.0
	if tb.Baseline != nil {
		baseline = *tb.Baseline
	}
	color := getColor(style, props.PropTextDecorationColor)
	decorate := func(offsetY, thickness float64) {
		y := tb.PositionY + offsetY
		drawLine(s, tb.PositionX, y, tb.PositionX+tb.Width.V, y, thickness,
			style.TextDecorationStyle(), [2]syntax.Color{color, color}, offsetX)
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

	s.SetColor(getColor(style, props.PropColor), false)
	lay.Reactivate(style.LineBreakStyle())
	s.BeginText()
	drawFirstLine(s, tb, textOverflow, blockEllipsis, tb.PositionX, tb.PositionY+baseline)
	s.EndText()
	images.DrawEmojis(s, fontSize, tb.PositionX, tb.PositionY+baseline, baseline, string(style.ImageRendering()), s.TakeEmojis())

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

// drawFirstLine shows the first line of the layout of tb with its baseline
// origin at (x, y). The page is y-down and glyphs y-up, so the text matrix
// flips the vertical axis.
func drawFirstLine(s *stream.Stream, tb *boxes.TextBox, textOverflow props.Keyword, blockEllipsis props.KeywordOrString, x, y float64) {
	lay := tb.Layout
	// Lines with only invisible characters have nothing to show.
	if strings.TrimSpace(lay.Text) == "" {
		return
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

	s.SetTextMatrix(1, 0, 0, -1, x, y)
	s.ShowLine(line, lay.Text)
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
