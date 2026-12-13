package draw

import (
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

func init() {
	layout.DrawIsland = drawIsland
}

// drawIsland draws a box laid out horizontally in a vertical document, at
// the origin of s. Its content is part of the replaced box that shows it, so
// it is not tagged on its own.
func drawIsland(s *stream.Stream, box boxes.Box, page *boxes.PageBox) {
	s.Untagged(func() { drawStackingContext(s, FromBox(box, page)) })
}

// isVertical reports whether the text of tb is set in a vertical line.
func isVertical(tb *boxes.TextBox) bool {
	if tb.Layout == nil || tb.Layout.Style == nil {
		return false
	}
	switch tb.Layout.Style.WritingMode {
	case "vertical-rl", "vertical-lr":
		return true
	}
	return false
}

// paintVertical is paint for the text of a vertical line, whose box is on
// the page: its width is the thickness of the line and its height its
// length. The glyphs are centered on the central baseline, in the middle of
// the box. Sideways glyphs have their tops to the right, so the underline is
// on the left of the line, the overline on its right, and the line-through
// on the central baseline (CSS Text Decoration 3 §2.4).
func (p textPainter) paintVertical(dx, dy float64, shadow *syntax.Color) func() {
	s, tb := p.s, p.tb
	style := tb.Style
	fontSize := float64(style.FontSize())
	lines := style.TextDecorationLine()
	hasLine := func(name props.Keyword) bool {
		return slices.Contains(lines, name)
	}
	metrics := tb.Layout.Metrics()
	ascent, descent := unitsToPx(metrics.Ascent), unitsToPx(metrics.Descent)
	x, y := tb.ContentBoxX()+dx, tb.ContentBoxY()+dy
	central := x + tb.Width.V/2
	alphabetic := central - (ascent-descent)/2
	length := tb.Height.V
	color := getColor(style, props.PropTextDecorationColor)
	textColor := getColor(style, props.PropColor)
	if shadow != nil {
		color, textColor = *shadow, *shadow
	}
	// decorate draws a line down the text, centered on lineX: the line is
	// drawn horizontally in a space turned 90° clockwise.
	decorate := func(lineX, thickness float64) {
		s.PushState()
		s.Transform(0, 1, -1, 0, lineX, y)
		drawLine(s, 0, 0, length, 0, thickness, style.TextDecorationStyle(), [2]syntax.Color{color, color}, p.offsetX)
		s.PopState()
	}

	var thickness float64
	if hasLine("underline") || hasLine("overline") {
		thickness = unitsToPx(metrics.UnderlineThickness)
		if t := style.TextDecorationThickness(); !t.IsKeyword() {
			thickness = lengthOrPercent(t, style, fontSize)
		}
	}
	if hasLine("overline") {
		decorate(alphabetic+ascent-thickness/2, thickness)
	}
	if hasLine("underline") {
		offset := -unitsToPx(metrics.UnderlinePosition)
		if o := style.TextUnderlineOffset(); !o.IsAuto() {
			offset = lengthOrPercent(o, style, fontSize)
		}
		decorate(alphabetic-offset-thickness/2, thickness)
	}

	s.SetColor(textColor, false)
	s.BeginText()
	if p.line != nil {
		s.ShowVerticalLine(p.line, p.lay.Text, central, y)
	}
	s.EndText()
	// Color glyphs are not drawn in vertical lines.
	s.TakeEmojis()
	var emphasis func()
	if shadow == nil {
		emphasis = prepareVerticalTextEmphasis(s, tb, p.lay, p.line, central, y)
	}

	if hasLine("line-through") {
		decorate(central, unitsToPx(metrics.StrikethroughThickness))
	}
	return emphasis
}

// prepareVerticalTextEmphasis is prepareTextEmphasis for a vertical line
// whose central baseline is at x and that starts at y. The marks are upright
// and centered on their cluster, to the right of the em box of the text,
// or to its left with text-emphasis-position: left (CSS Text Decoration 3
// §3.3).
func prepareVerticalTextEmphasis(s *stream.Stream, tb *boxes.TextBox, lay *linebreak.Layout, line *linebreak.Line, x, y float64) func() {
	style := tb.Style
	mark := emphasisMark(style.TextEmphasisStyle())
	if mark == "" || line == nil || lay == nil {
		return nil
	}
	size := float64(style.FontSize()) / 2
	if size < minFontSize {
		return nil
	}

	markStyle := *lay.Style
	markStyle.Font.Size = size
	markStyle.LetterSpacing, markStyle.WordSpacing = 0, 0
	markStyle.WritingMode, markStyle.TextOrientation = "", ""
	markLayout := lay.Derive(mark, &markStyle)
	markLine := markLayout.FirstLine()
	if markLine == nil {
		return nil
	}
	markWidth := float64(markLine.Width()) / 1024

	var spans []linebreak.Span
	for _, span := range line.GraphemeSpans() {
		if hasEmphasis(lay.Text[span.Start:span.End]) {
			spans = append(spans, span)
		}
	}
	if len(spans) == 0 {
		return nil
	}

	base, markMetrics := lay.Metrics(), markLayout.Metrics()
	half := (unitsToPx(base.Ascent) + unitsToPx(base.Descent)) / 2
	markX := x + half
	if slices.Contains(style.TextEmphasisPosition(), "left") {
		markX = x - half - markWidth
	}
	markAscent, markDescent := unitsToPx(markMetrics.Ascent), unitsToPx(markMetrics.Descent)

	return func() {
		s.Artifact(func() {
			hidden := writer.NewDict()
			hidden.Set("ActualText", writer.Text(""))
			s.BeginMarkedContent("Span", hidden)
			s.SetColor(getColor(style, props.PropTextEmphasisColor), false)
			for _, span := range spans {
				// The em box of the mark is centered on the cluster.
				baseline := y + span.X + span.Width/2 + (markAscent-markDescent)/2
				s.BeginText()
				s.SetTextMatrix(1, 0, 0, -1, markX, baseline)
				s.ShowLine(markLine, markLayout.Text)
				s.EndText()
				s.TakeEmojis()
			}
			s.EndMarkedContent()
		})
	}
}
