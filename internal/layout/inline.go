package layout

import (
	"math"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

func splitTextBox(ctx *Context, box *boxes.TextBox, width float64, skip int, lineStart bool) textResult {
	if box.Style.FontSize() == 0 || skip >= len(box.Text) {
		return textResult{}
	}
	text := box.Text[skip:]
	// The lines of justified text are drawn from the glyphs they were split
	// with, which saves shaping them again with the spaces widened.
	justified := box.Style.TextAlignAll() == "justify" || box.Style.TextAlignLast() == "justify"
	split := ctx.splitFirstLine(box.Text, skip, box.Style.LineBreakStyle(), width, box.JustificationSpacing, lineStart, justified)
	result := textResult{}
	if split.Length > 0 {
		fragment := box.CopyWithText(split.Layout.Text)
		fragment.Width, fragment.Height = units.F(split.Width), units.F(split.Height)
		fragment.Layout = split.Layout
		lineHeight, _ := box.Style.Strut()
		halfLeading := (lineHeight - split.Height) / 2
		fragment.MarginTop, fragment.MarginBottom = units.F(halfLeading), units.F(halfLeading)
		baseline := split.Baseline + halfLeading
		fragment.Baseline = &baseline
		result.Box = fragment
	}
	if split.ResumeIndex >= 0 {
		// A lone space with word-spacing is laid out with a zero-width space
		// after it, so the length of its line can exceed the offset where the
		// next line starts.
		var between string
		if split.Length < split.ResumeIndex {
			between = text[split.Length:split.ResumeIndex]
		}
		result.PreservedLineBreak = split.Length != split.ResumeIndex && strings.Trim(between, " ") != ""
		resume := skip + split.ResumeIndex
		result.ResumeIndex = &resume
	}
	return result
}

// textSplitKey identifies a split of the first line of a text.
type textSplitKey struct {
	text          string
	style         *linebreak.Style
	width         float64
	justification float64
	lineStart     bool
	keep          bool
}

// splitFirstLine splits the first line of source[skip:] at width px, or at
// no width when width is +Inf. The lines of a source share what is computed
// from it before its lines are known (see linebreak.SplitLine). The layout
// lays the same lines out again: column balancing tries several heights,
// and floats, footnotes and repeated passes lay a page out again. Each split is made once per layout: the lines are
// the same, as the text, its style, the width and the justification are.
// The split layouts are only read until they are drawn, so the fragments of
// the same line share theirs.
func (ctx *Context) splitFirstLine(source string, skip int, style *linebreak.Style, width, justification float64, lineStart, keep bool) linebreak.SplitResult {
	text := source[skip:]
	key := textSplitKey{text: text, style: style, width: width, justification: justification, lineStart: lineStart, keep: keep}
	if split, ok := ctx.textSplits[key]; ok {
		return split
	}
	var maxWidth *float64
	if !math.IsInf(width, 1) {
		maxWidth = new(width)
	}
	splitLine := linebreak.SplitLine
	if keep {
		splitLine = linebreak.SplitLineKeeping
	}
	split := splitLine(ctx.Text, source, skip, style, maxWidth, justification, lineStart, false)
	if ctx.splitAgain {
		return split
	}
	if ctx.textSplits == nil {
		ctx.textSplits = make(map[textSplitKey]linebreak.SplitResult)
	}
	ctx.textSplits[key] = split
	return split
}

func firstResume(resume ResumeAt) (int, ResumeAt) {
	if len(resume) == 0 {
		return 0, nil
	}
	index := math.MaxInt
	for child := range resume {
		index = min(index, child)
	}
	return index, resume[index]
}

func skipFirstWhitespace(box boxes.Box, skip ResumeAt) (ResumeAt, bool) {
	index, childSkip := firstResume(skip)
	if text, ok := box.(*boxes.TextBox); ok {
		if index == len(text.Text) {
			return nil, true
		}
		if collapsesSpaces(text) {
			for index < len(text.Text) && text.Text[index] == ' ' {
				index++
			}
		}
		if index == 0 {
			return nil, false
		}
		return ResumeAt{index: nil}, false
	}
	if box.Kind() != boxes.KindLine && box.Kind() != boxes.KindInline {
		// An inline-level flex or grid container split by a forced break
		// inside one of its items resumes inside it on the next line: its
		// resume point is kept, or the line would start it over again and
		// never get past the break.
		if len(skip) == 0 {
			return nil, false
		}
		return skip, false
	}
	children := boxes.ChildrenOf(box)
	if len(children) == 0 && index == 0 {
		return nil, false
	}
	for index < len(children) {
		result, exhausted := skipFirstWhitespace(children[index], childSkip)
		if !exhausted {
			if index == 0 && result == nil {
				return nil, false
			}
			return ResumeAt{index: result}, false
		}
		index++
		childSkip = nil
	}
	return nil, true
}

func collapsesSpaces(box boxes.Box) bool {
	switch box.Base().Style.WhiteSpace() {
	case "normal", "nowrap", "pre-line":
		return true
	}
	return false
}
