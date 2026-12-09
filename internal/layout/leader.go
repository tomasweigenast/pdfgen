package layout

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// maxLeaderRepetitions caps the copies of the text of one leader. Each copy
// is a box, and the number of copies is the width of the line divided by
// the width of the text, so a small document with a huge width or a tiny
// font would otherwise allocate without bound. A line of a few thousand
// pixels filled with a narrow glyph needs a few thousand copies.
const maxLeaderRepetitions = 1 << 14

// maxLeaderCopiesPerPass caps the copies of all the leaders laid out in one
// pass of the layout. Many leaders of a few bytes each would otherwise
// multiply maxLeaderRepetitions. A copy costs about 1.5 KB once laid out, so
// the cap keeps them under 2 GB, while a table of contents of 5000 entries
// with 150 dots each still fits.
const maxLeaderCopiesPerPass = 1 << 20

// leaderSkipAhead is how many repetitions that fall behind the text after
// the leader are skipped one by one. Beyond that, the skipped ones are
// jumped over at once, so that a line much wider than the space of the
// leader takes no time to fill.
const leaderSkipAhead = 1 << 16

// leaderIndex returns the path of child indexes from box to its first leader
// box, and that box. The path is nil when there is no leader.
func leaderIndex(box boxes.Box) ([]int, boxes.Box) {
	parent, ok := box.(boxes.Parent)
	if !ok {
		return nil, nil
	}
	for i, child := range parent.ParentBase().Children {
		if child.Base().IsLeader {
			return []int{i}, child
		}
		if path, leader := leaderIndex(child); path != nil {
			return append([]int{i}, path...), leader
		}
	}
	return nil, nil
}

// handleLeader fills the free space of a line with the repetitions of the
// text of its leader, if it has one, and moves what follows the leader to
// the end of the line (CSS Generated Content for Paged Media, leader()).
func handleLeader(ctx *Context, line *boxes.LineBox, containing boxes.Box) {
	path, leader := leaderIndex(line)
	if path == nil {
		return
	}
	extraWidth := 0.0
	if children := boxes.ChildrenOf(leader); len(children) != 0 {
		text := children[0]
		textWidth := text.Base().Width.V
		if textWidth <= 0 {
			return
		}

		containingWidth := containingBlockOf(containing).Width.V
		extraWidth = containingWidth
		for _, child := range line.Children {
			if child.Base().IsInNormalFlow() {
				extraWidth -= child.MarginWidth()
			}
		}
		for _, shape := range excludedShapes(ctx) {
			s := shape.Base()
			if s.PositionY+s.Height.V > line.PositionY {
				extraWidth -= s.Width.V
			}
		}

		availableWidth := extraWidth + textWidth
		line.Width = units.F(containingWidth)

		repeated := leaderRepetitions(ctx, text, line.PositionX+containingWidth, containingWidth,
			leader.Base().PositionX, availableWidth)
		leader.(boxes.Parent).ParentBase().Children = repeated

		if line.Style.Direction() == "rtl" {
			leader.Translate(-extraWidth, 0, false)
		}
	}

	rtl := line.Style.Direction() == "rtl"
	var box boxes.Box = line
	for _, i := range path {
		children := box.(boxes.Parent).ParentBase().Children
		for _, child := range children[i+1:] {
			if child.Base().IsInNormalFlow() {
				if rtl {
					child.Translate(-extraWidth, 0, false)
				} else {
					child.Translate(extraWidth, 0, false)
				}
			}
		}
		box = children[i]
		box.Base().Width = units.F(box.Base().Width.V + extraWidth)
	}
}

// leaderRepetitions returns the copies of text that fill the space of a
// leader, from right to left. The copies are aligned on a grid that starts
// at right, the end of the line, and steps by the width of text; only the
// cells of the grid that are inside the space of the leader, from left for
// available px, get a copy.
func leaderRepetitions(ctx *Context, text boxes.Box, right, lineWidth, left, available float64) []boxes.Box {
	textWidth := text.Base().Width.V
	count := math.Floor(lineWidth / textWidth)
	if !(count >= 1) || math.IsInf(right, 0) || math.IsNaN(right) {
		return nil
	}
	copiesLimit := maxLeaderCopiesPerPass
	if ctx.leaderCopiesLimit > 0 {
		copiesLimit = ctx.leaderCopiesLimit
	}
	var repeated []boxes.Box
	x := right
	start := 0.0
	if skip := math.Floor((right-textWidth-left-available)/textWidth) - 2; skip > leaderSkipAhead {
		start = skip
		x -= skip * textWidth
	}
	for i := start; i < count; i++ {
		x -= textWidth
		if x < left {
			// The grid only goes left: no later cell is in the space.
			break
		}
		if x+textWidth > left+available {
			// Repetitions never go behind the text around the leader.
			if i-start > leaderSkipAhead+4 {
				break
			}
			continue
		}
		if len(repeated) == maxLeaderRepetitions || ctx.leaderCopies >= copiesLimit {
			logging.Warnf(ctx.logger(), "Leader truncated: too many repetitions")
			break
		}
		ctx.leaderCopies++
		copied := text.Copy()
		copied.Base().PositionX = x
		repeated = append(repeated, copied)
	}
	return repeated
}
