package computed

import (
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// LineBreakStyle copies the properties used to measure and break text into
// lines. Math functions with percentages retain the style to resolve their
// units when the line width and page dimensions are known.
//
// Every text box of a style lays its text out with it, so it is made once
// and shared until a value of the style is set; callers must not modify it.
func (s *Style) LineBreakStyle() *linebreak.Style {
	if s.lineBreak == nil {
		s.lineBreak = s.newLineBreakStyle()
	}
	return s.lineBreak
}

func (s *Style) newLineBreakStyle() *linebreak.Style {
	spec := s.FontSpec()
	return &linebreak.Style{
		Font:             spec.Font,
		Features:         spec.Features,
		Lang:             spec.Lang,
		LanguageOverride: spec.LanguageOverride,
		Direction:        string(s.Direction()),

		LetterSpacing: s.letterSpacing(),
		WordSpacing:   float64(s.WordSpacing()),
		LineHeight:    s.fontLineHeight(),

		WhiteSpace:   string(s.WrapWhiteSpace()),
		WordBreak:    string(s.WordBreak()),
		OverflowWrap: string(s.OverflowWrap()),

		Hyphens:             string(s.Hyphens()),
		HyphenateCharacter:  string(s.HyphenateCharacter()),
		HyphenateLimitChars: hyphenateLimitChars(s.HyphenateLimitChars()),
		HyphenateLimitZone:  s.hyphenateLimitZone(),

		TabSize: s.tabSize(),

		WritingMode:     s.lineWritingMode(),
		TextOrientation: s.lineTextOrientation(),
	}
}

// lineTextOrientation returns the text-orientation of vertical lines, and ""
// for horizontal ones.
func (s *Style) lineTextOrientation() string {
	if !s.VerticalFlow().Vertical() {
		return ""
	}
	return string(s.TextOrientation())
}

// lineWritingMode returns the writing-mode of the lines of s: the one of the
// document, or "" for horizontal lines.
func (s *Style) lineWritingMode() string {
	switch s.VerticalFlow() {
	case VerticalRL:
		return "vertical-rl"
	case VerticalLR:
		return "vertical-lr"
	}
	return ""
}

// letterSpacing returns letter-spacing in px, which is 0 for normal.
func (s *Style) letterSpacing() float64 {
	l := s.LetterSpacing()
	switch {
	case l.Keyword != "":
		return 0
	case l.Calc != nil:
		return s.resolveCalc(l.Calc, props.PropLetterSpacing, 0)
	}
	return l.Dimension.Value
}

func hyphenateLimitChars(t props.IntTriple) linebreak.HyphenateLimitChars {
	return linebreak.HyphenateLimitChars{Total: t[0], Before: t[1], After: t[2]}
}

// hyphenateLimitZone returns hyphenate-limit-zone. The percentages of a
// math function refer to the width of the line, which is only known when
// text is laid out.
func (s *Style) hyphenateLimitZone() linebreak.LengthPercentage {
	l := s.HyphenateLimitZone()
	switch {
	case l.Calc != nil:
		calc := l.Calc
		return linebreak.LengthPercentage{Calc: func(base float64) float64 {
			return s.resolveCalc(calc, props.PropHyphenateLimitZone, base)
		}}
	case l.Dimension.Unit == "%":
		return linebreak.LengthPercentage{Value: l.Dimension.Value, Percent: true}
	}
	return linebreak.LengthPercentage{Value: l.Dimension.Value}
}

// tabSize returns tab-size, a number of spaces or a length in px. The
// number of spaces is never zero: tab-size: 0 is a length (CSS Text 3 §7.2).
func (s *Style) tabSize() linebreak.TabSize {
	l := s.TabSize()
	switch {
	case l.Calc != nil:
		return linebreak.TabSize{Length: s.resolveCalc(l.Calc, props.PropTabSize, 0), IsLength: true}
	case l.Dimension.Unit == "" && l.Dimension.Value > 0:
		return linebreak.TabSize{Spaces: int(min(l.Dimension.Value, maxTabSpaces))}
	case l.Dimension.Unit == "" && l.Dimension.Value < 0:
		// A negative number of characters is no distance at all.
		return linebreak.TabSize{IsLength: true}
	}
	return linebreak.TabSize{Length: min(max(l.Dimension.Value, 0), maxTabLength), IsLength: true}
}

const (
	// maxTabSpaces is the largest tab-size, in characters, that is kept.
	// Text layout sets a string of that many spaces to measure a tab stop,
	// so a tab-size of billions took gigabytes.
	// It matches the bound validation applies, so both layers agree.
	maxTabSpaces = 1000
	// maxTabLength is the largest tab-size, in px, that is kept: far past
	// any page, and small enough to convert to layout units.
	maxTabLength = 1 << 20
)

// WrapWhiteSpace returns white-space combined with text-wrap-mode: the
// shorthand keyword that has the white space handling of white-space and the
// wrapping of text-wrap-mode (CSS Text 4 §3). pre-line has no non-wrapping
// counterpart among the keywords, so it keeps wrapping.
func (s *Style) WrapWhiteSpace() props.Keyword {
	ws := s.WhiteSpace()
	if s.TextWrapMode() == "nowrap" {
		switch ws {
		case "normal":
			return "nowrap"
		case "pre-wrap":
			return "pre"
		}
		return ws
	}
	switch ws {
	case "nowrap":
		return "normal"
	case "pre":
		return "pre-wrap"
	}
	return ws
}
