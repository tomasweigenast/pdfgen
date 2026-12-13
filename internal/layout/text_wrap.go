package layout

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
)

// Limits of text-wrap: balance. A block with more lines than maxBalanceLines
// is laid out as auto (CSS Text 4 §6.1 lets the user agent limit the number
// of lines it balances). The search for the width takes at most
// maxBalanceProbes trials of at most maxBalanceLines+1 lines each, and the
// content it inspects is limited to maxBalanceBoxes boxes.
const (
	maxBalanceLines  = 10
	maxBalanceProbes = 14
	maxBalanceBoxes  = 2000
	// balancePrecision is the width, in px, under which the search stops.
	balancePrecision = 0.5
)

// balancedWidth returns the width that text-wrap: balance gives to the lines
// of linebox from skip on, or 0 when the lines are laid out as auto.
//
// Balancing finds the narrowest width that keeps the number of lines that the
// full width makes (CSS Text 4 §6.1). The lines keep their alignment inside
// the full width. The width is searched in each fragment of the block: when
// the block breaks across pages, the lines of each page are balanced on
// their own, since the lines that follow the break are not known to the
// fragment before it.
//
// Balancing is left for content whose layout has no side effect, because it
// is laid out several times: floats, positioned boxes, atomic inlines and
// content next to floats are laid out as auto.
func balancedWidth(
	ctx *Context,
	linebox *boxes.LineBox,
	containing boxes.Box,
	positionY, bottomSpace float64,
	skip ResumeAt,
	firstLineStyle *computed.Style,
) float64 {
	if linebox.Style.TextWrapStyle() != "balance" || len(excludedShapes(ctx)) != 0 {
		return 0
	}
	if linebox.Style.WrapWhiteSpace() == "nowrap" || linebox.Style.WrapWhiteSpace() == "pre" {
		return 0
	}
	budget := maxBalanceBoxes
	if !isPlainInlineContent(linebox, &budget) {
		return 0
	}
	full := containing.Base().Width.V
	if full <= 0 {
		return 0
	}
	trial := func(width float64) int {
		return countLines(ctx, linebox, containing, positionY, bottomSpace, skip, firstLineStyle, width)
	}
	lines := trial(0)
	if lines < 2 || lines > maxBalanceLines {
		return 0
	}
	lo, hi := 0.0, full
	for i := 0; i < maxBalanceProbes && hi-lo > balancePrecision; i++ {
		mid := (lo + hi) / 2
		if trial(mid) == lines {
			hi = mid
		} else {
			lo = mid
		}
	}
	if hi >= full {
		return 0
	}
	return hi
}

// isPlainInlineContent reports whether a box holds only text and inline
// boxes in normal flow, in at most *budget boxes.
func isPlainInlineContent(box boxes.Box, budget *int) bool {
	for _, child := range boxes.ChildrenOf(box) {
		if *budget--; *budget < 0 {
			return false
		}
		switch child.Kind() {
		case boxes.KindText:
		case boxes.KindInline:
			b := child.Base()
			if !child.IsInNormalFlow() || child.IsFloated() || b.IsLeader || child.IsRunning() {
				return false
			}
			if !isPlainInlineContent(child, budget) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// countLines returns the number of lines that the content of linebox makes
// from skip on in a width of at most width (all the width available when it
// is 0), or maxBalanceLines+1 when there are more of them.
func countLines(
	ctx *Context,
	linebox *boxes.LineBox,
	containing boxes.Box,
	positionY, bottomSpace float64,
	skip ResumeAt,
	firstLineStyle *computed.Style,
	width float64,
) int {
	indent := linebox.TextIndent
	defer func() { linebox.TextIndent = indent }()
	count := 0
	for {
		result := getNextLinebox(ctx, linebox, containing, positionY, bottomSpace, skip,
			&positionedBoxes{}, nil, firstLineStyle, width)
		firstLineStyle = nil
		if result.Line == nil {
			return count
		}
		if count++; count > maxBalanceLines {
			return count
		}
		if result.ResumeAt == nil {
			return count
		}
		if result.ResumeAt.Equal(skip) {
			return maxBalanceLines + 1
		}
		skip = result.ResumeAt
		linebox.TextIndent = 0
	}
}
