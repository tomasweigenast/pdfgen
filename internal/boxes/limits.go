package boxes

import (
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

const (
	// maxSpan is the largest value of the span and colspan attributes:
	// HTML parses larger values as 1000 (HTML Living Standard §4.9.3,
	// §4.9.11).
	maxSpan = 1000
	// maxRowSpan is the largest value of the rowspan attribute, as HTML
	// parses it (HTML Living Standard §4.9.11).
	maxRowSpan = 65534
	// maxSpannedColumns bounds the column boxes that span attributes add to
	// a box tree. Each one is a box of its own, so without it a few bytes of
	// span=1000 attributes make millions of boxes; past it, a span counts
	// as 1. The reference has no limit.
	maxSpannedColumns = 1 << 15
	// collapsedCellRatio and collapsedGridBase bound the collapsed border
	// grid of a table, which has an entry for each side of each slot of the
	// grid, by the boxes of the table: its cells, rows and columns. Spans
	// make slots without boxes, so a cell with colspan=1000 above 1000 empty
	// rows made two million entries from a few kilobytes. A table over the
	// bound is drawn with separated borders. The reference has no limit.
	collapsedCellRatio = 32
	collapsedGridBase  = 256
)

// collapsedGridFits reports whether the collapsed border grid of a table of
// width × height slots, made of the given number of boxes, is within the
// bound.
func collapsedGridFits(width, height, boxes int) bool {
	entries := (width+1)*height + width*(height+1)
	return entries <= collapsedCellRatio*boxes+collapsedGridBase
}

// clampSpan returns the value of a span or colspan attribute as HTML
// parses it.
func clampSpan(n int) int { return min(max(n, 1), maxSpan) }

// spanBudget counts the columns that span attributes can still add to a
// box tree.
type spanBudget struct {
	left   int
	warned bool
}

func newSpanBudget() *spanBudget { return &spanBudget{left: maxSpannedColumns} }

// take returns the number of columns that a span of n makes: n while the
// budget lasts, 1 afterwards.
func (s *spanBudget) take(n int, style *computed.Style) int {
	n = clampSpan(n)
	if n == 1 {
		return 1
	}
	if n-1 > s.left {
		if !s.warned {
			s.warned = true
			logging.Warnf(style.Logger(), "Too many table columns made by span attributes, the following spans are ignored")
		}
		return 1
	}
	s.left -= n - 1
	return n
}
