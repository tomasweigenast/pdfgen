package draw

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// emphasisMarks are the characters of the predefined text-emphasis shapes,
// as filled and open forms (CSS Text Decoration 3 §3.1).
var emphasisMarks = map[props.Keyword][2]string{
	"dot":           {"•", "◦"},
	"circle":        {"●", "○"},
	"double-circle": {"◉", "◎"},
	"triangle":      {"▲", "△"},
	"sesame":        {"﹅", "﹆"},
}

// emphasisMark returns the text of the mark of style, empty for none.
func emphasisMark(style props.TextEmphasisStyle) string {
	switch {
	case style.IsNone():
		return ""
	case style.Shape == "string":
		return style.String
	}
	marks, ok := emphasisMarks[style.Shape]
	if !ok {
		return ""
	}
	if style.Fill == "open" {
		return marks[1]
	}
	return marks[0]
}

// emphasisPunctuation are the punctuation characters that still take a mark:
// the ones whose compatibility decomposition is one of these.
const emphasisPunctuation = "#%\u2030\u2031\u066A\u0609\u060A&\u204A@\u00A7\u00B6\u204B\u2053\u303D"

// hasEmphasis reports whether the grapheme cluster text takes a mark: spaces,
// word separators, control characters and punctuation do not, except the
// punctuation that decomposes to one of emphasisPunctuation, and a separator
// that combines with other characters (CSS Text Decoration 3 §3.2).
func hasEmphasis(text string) bool {
	r, size := utf8.DecodeRuneInString(text)
	switch {
	case r == utf8.RuneError:
		return false
	case unicode.IsControl(r):
		return false
	case unicode.IsSpace(r) || unicode.In(r, unicode.Z):
		return size < len(text)
	case unicode.In(r, unicode.Cf):
		return false
	case unicode.In(r, unicode.P):
		d, _ := utf8.DecodeRuneInString(norm.NFKD.String(string(r)))
		return strings.ContainsRune(emphasisPunctuation, d)
	}
	return true
}

// prepareTextEmphasis returns the function that draws the emphasis marks of
// the text of tb, whose first line is line and was laid out with lay, or nil
// when there are none. There is one mark per grapheme cluster, at half the
// font size, centered on the cluster and set over or under the em
// box of the text. The marks take no room: the height of the line stays
// what it is, so a mark can reach the line next to it (§3.3 allows this).
//
// The marks are decoration, drawn as artifacts that extract as no text.
func prepareTextEmphasis(s *stream.Stream, tb *boxes.TextBox, lay *linebreak.Layout, line *linebreak.Line, baselineY float64) func() {
	style := tb.Style
	emphasis := style.TextEmphasisStyle()
	mark := emphasisMark(emphasis)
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

	// The mark box sits next to the em box of the text.
	base, markMetrics := lay.Metrics(), markLayout.Metrics()
	y := baselineY - unitsToPx(base.Ascent) - unitsToPx(markMetrics.Descent)
	if position := style.TextEmphasisPosition(); len(position) > 0 && position[0] == "under" {
		y = baselineY + unitsToPx(base.Descent) + unitsToPx(markMetrics.Ascent)
	}

	return func() {
		s.Artifact(func() {
			hidden := writer.NewDict()
			hidden.Set("ActualText", writer.Text(""))
			s.BeginMarkedContent("Span", hidden)
			s.SetColor(getColor(style, props.PropTextEmphasisColor), false)
			for _, span := range spans {
				x := tb.PositionX + span.X + (span.Width-markWidth)/2
				s.BeginText()
				s.SetTextMatrix(1, 0, 0, -1, x, y)
				s.ShowLine(markLine, markLayout.Text)
				s.EndText()
				images.DrawEmojis(s, size, x, y, unitsToPx(markMetrics.Ascent), string(style.ImageRendering()), s.TakeEmojis())
			}
			s.EndMarkedContent()
		})
	}
}
