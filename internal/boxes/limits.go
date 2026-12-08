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
	// as 1. The budget is shared by the whole tree, including the copies of
	// running elements that each page shows. The reference has no limit.
	maxSpannedColumns = 1 << 15
	// collapsedCellRatio and collapsedGridBase bound the collapsed border
	// grid of a table, which has an entry for each side of each slot of the
	// grid, by the boxes of the table: its cells, rows and columns. Spans
	// make slots without boxes, so a cell with colspan=1000 above 1000 empty
	// rows made two million entries from a few kilobytes.
	collapsedCellRatio = 32
	collapsedGridBase  = 256
	// maxCollapsedSpare is the number of grid entries beyond that bound
	// that the tables of a box tree can use together (about 100 MB), so
	// that ordinary tables made of wide cells keep their collapsed borders.
	// A table that does not fit is drawn with separated borders. The
	// reference has no limit.
	maxCollapsedSpare = 1 << 20
)

// collapsedGridFits reports whether the collapsed border grid of a table of
// width × height slots, made of the given number of boxes, is within the
// bound, taking what is beyond it from spare.
func collapsedGridFits(width, height, boxes int, spare *int) bool {
	entries := (width+1)*height + width*(height+1)
	excess := entries - (collapsedCellRatio*boxes + collapsedGridBase)
	if excess <= 0 {
		return true
	}
	if excess > *spare {
		return false
	}
	*spare -= excess
	return true
}

// treeBudget is what is left of the limits of a box tree. It is shared by
// the build of the tree and by the anonymous boxes that layout creates for
// each page, so that a page does not start a new one.
type treeBudget struct {
	spans spanBudget
	// collapsedSpare is what is left of maxCollapsedSpare.
	collapsedSpare int
	// collapsed holds whether the grid of the tables already charged fits.
	collapsed map[collapsedKey]bool
}

// collapsedKey tells the tables charged against the budget apart.
type collapsedKey struct {
	origin               *tableOrigin
	width, height, boxes int
}

// tableOrigin identifies a table box and its copies. It is not empty, so
// that each one has an address of its own.
type tableOrigin struct{ _ byte }

func newTreeBudget() *treeBudget {
	return &treeBudget{spans: spanBudget{left: maxSpannedColumns}, collapsedSpare: maxCollapsedSpare,
		collapsed: map[collapsedKey]bool{}}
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

// take returns the number of columns that a span of n makes: n while the
// budget lasts, 1 afterwards.
func (s *spanBudget) take(n int, style *computed.Style) int {
	n = clampSpan(n)
	if n == 1 || !s.takeCopies(n-1, style) {
		return 1
	}
	return n
}

// takeCopies reports whether the budget has room for n more columns, and
// takes them if it has.
func (s *spanBudget) takeCopies(n int, style *computed.Style) bool {
	if n > s.left {
		if !s.warned {
			s.warned = true
			logging.Warnf(style.Logger(), "Too many table columns made by span attributes, the following spans are ignored")
		}
		s.left = 0
		return false
	}
	s.left -= n
	return true
}
