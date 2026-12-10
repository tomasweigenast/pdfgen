package layout

import (
	"fmt"
	"math"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// isMultiColumn reports whether the style of a block box makes it a
// multi-column container (CSS Multi-column Layout 1 §2).
func isMultiColumn(b *boxes.BoxFields) bool {
	return !b.Style.ColumnWidth().IsAuto() || b.Style.ColumnCount().Keyword != "auto"
}

// multiColumnBoxLayout lays out a multi-column container. When everything
// fits, the container is laid out again with its bottom margin, padding and
// border removed from the available space.
func multiColumnBoxLayout(ctx *Context, box, containing boxes.Box, opts blockOptions) BlockResult {
	if ctx.columnNesting >= maxColumnNesting {
		logging.Warnf(ctx.logger(), "Multi-column layout nested more than %d levels deep ignored", maxColumnNesting)
		return singleColumnLayout(ctx, box, containing, opts)
	}
	if ctx.columnNesting == 0 {
		ctx.nestedColumnPasses = 0
	}
	ctx.columnNesting++
	defer func() { ctx.columnNesting-- }()

	opts = opts.withDefaults()
	result := columnsLayout(ctx, box, containing, opts)
	if result.ResumeAt != nil || result.Box == nil {
		return result
	}
	nb := result.Box.Base()
	if bottom := nb.MarginBottom.V + nb.PaddingBottom + nb.BorderBottomWidth; bottom != 0 {
		ctx.removePlaceholders([]boxes.Box{result.Box}, opts.Positioned)
		opts.BottomSpace += bottom
		result = columnsLayout(ctx, box, containing, opts)
	}
	return result
}

// maxColumnNesting is the number of multi-column containers, one inside the
// other, that are laid out in columns. Each container lays out its content
// several times to find the height of its columns, once at the full height,
// then for each balancing pass and once more for the result, so that the
// time grows exponentially with the depth: 8 levels of 1 kB took more than
// 4 GB, and each level made 100 kB of text 5 times slower. Deeper containers
// are laid out as blocks.
const maxColumnNesting = 2

// maxNestedColumnPasses is the number of times that the multi-column
// containers inside another one render their columns while the outer one is
// laid out. The outer container renders its content for each of its
// balancing passes, and each inner container balances its own columns every
// time, so the passes multiply: a document of 1.7 kB whose margins made the
// columns a million pixels high took 24 000 inner passes and 13 seconds.
// Ordinary nested columns balance in a few passes at each level. Past the
// limit, the inner containers keep the height that their content fits in
// without balancing, as with column-fill: auto.
const maxNestedColumnPasses = 4096

// singleColumnLayout lays out a multi-column container as the block box it
// would be without columns.
func singleColumnLayout(ctx *Context, box, containing boxes.Box, opts blockOptions) BlockResult {
	return blockBoxLayout(ctx, styledCopy(box, map[props.PropID]props.Value{
		props.PropColumnWidth: props.Length{Keyword: "auto"},
		props.PropColumnCount: props.IntOrKeyword{Keyword: "auto"},
	}), containing, opts)
}

// maxLinearBalancingPasses is the number of passes that balancing columns
// makes higher by the lost space, or by 1px, before it searches the height
// with balanceSearch. Each pass lays out the content of the columns again,
// and content that loses no measurable space, such as a block kept with a
// tall one by break-before: avoid, grows the columns 1px per pass up to the
// page height: hours for a tall page.
const maxLinearBalancingPasses = 256

// maxSearchBalancingPasses is the number of passes balanceSearch makes at
// most. Doubling steps reach 2^40px, far beyond any page, in 40 passes; the
// rest goes to the bisection.
const maxSearchBalancingPasses = 64

// balanceSearch looks for the lowest height at which the balanced columns
// hold their content once the linear growth has made too many passes: the
// step doubles until the content fits, then a bisection narrows the height
// down to 1px above the last height that did not fit. When the content fits
// in more columns as they get higher, that is the height the 1px growth
// would reach.
type balanceSearch struct {
	low, high float64 // low does not fit, high fits when found is set
	step      float64
	found     bool
	passes    int
}

// next records whether the content fits at height and returns the next
// height to try. done tells that height is the result; overflow that the
// content did not fit below maxHeight, which then is the height.
func (s *balanceSearch) next(height float64, fits bool, maxHeight float64) (next float64, done, overflow bool) {
	s.passes++
	if fits {
		s.high, s.found = height, true
	} else {
		s.low = height
	}
	if s.passes >= maxSearchBalancingPasses {
		if s.found {
			return s.high, true, false
		}
		return maxHeight, true, true
	}
	if !s.found {
		if s.low >= maxHeight {
			return maxHeight, true, true
		}
		s.step *= 2
		return min(s.low+s.step, maxHeight), false, false
	}
	gap := s.high - s.low
	if gap <= 1 {
		return s.high, true, false
	}
	middle := s.low + max(1, math.Floor(gap/2))
	if middle >= s.high {
		return s.high, true, false
	}
	return middle, false, false
}

// maxColumnsThatFit bounds the number of columns of a given width that
// fit in a container. More columns than this are narrower than any device
// pixel; the bound keeps the conversion to int defined.
const maxColumnsThatFit = math.MaxInt32

// columnsThatFit returns how many columns of a given width, separated by
// gap, fit in a container, at least 1 (CSS Multi-column Layout 1 §3.4:
// N = max(1, floor((U + column-gap) / (column-width + column-gap)))). A
// column width and gap of 0 give an infinite number of columns, or NaN for
// an empty container, whose conversion to int depends on the platform.
func columnsThatFit(available, gap, columnWidth float64) int {
	n := math.Floor((available + gap) / (columnWidth + gap))
	switch {
	case math.IsNaN(n) || n < 1:
		return 1
	case n > maxColumnsThatFit:
		return maxColumnsThatFit
	}
	return int(n)
}

// columnGroup is a run of children of a multi-column container: either the
// children shared between columns, or one spanning element.
type columnGroup struct {
	index    int
	children []boxes.Box
	spanning boxes.Box
}

// columnsLayout lays out the children of a multi-column container in
// columns (CSS Multi-column Layout 1 §3).
//
// The height of the columns is found by rendering them: the whole available
// height is tried first. If the content does not fit, the columns are kept
// as they are and the rest goes to the next page. If it fits, the columns are
// balanced: the height starts at the total content height divided by the
// number of columns, and grows until the content fits, each time at least by
// the height needed to move the first child of a column to the end of the
// previous one.
func columnsLayout(ctx *Context, box, containing boxes.Box, opts blockOptions) BlockResult {
	style := box.Base().Style
	cb := containingBlockOf(containing)
	bottomSpace := opts.BottomSpace
	originalBottomSpace := bottomSpace
	skipStack := opts.SkipStack
	pageIsEmpty := opts.PageIsEmpty
	ctx.InColumn = true

	positioned := opts.Positioned
	if style.Position().Keyword == "relative" {
		// The container is a new containing block for its absolute boxes.
		outer := positioned
		positioned = &positionedBoxes{Fixed: outer.Fixed}
		defer func() { outer.Fixed = positioned.Fixed }()
	}

	box = box.(boxes.Parent).CopyWithChildren(boxes.ChildrenOf(box))
	b := box.Base()
	b.PositionY += opts.AdjoiningMargins.collapse()

	heightDefined := false
	if height := style.Height(); !height.IsKeyword() && height.Calc == nil && height.Dimension.Unit != "%" {
		heightDefined = true
		emptySpace := ctx.PageBottom - b.ContentBoxY() - height.Dimension.Value
		bottomSpace = max(bottomSpace, emptySpace)
	}

	blockLevelWidth(b, cb, containing.Base().Style.Direction())

	var gap float64
	if columnGap := style.ColumnGap(); columnGap.Keyword == "normal" {
		gap = float64(style.FontSize()) // 1em
	} else {
		gap = percentage(columnGap, style, b.Width).V
	}

	// The number and the width of the columns (§3.4).
	columnWidth, columnCount := style.ColumnWidth(), style.ColumnCount()
	var width float64
	var count int
	switch {
	case columnWidth.IsAuto() && columnCount.Keyword != "auto":
		count = columnCount.N
		width = max(0, b.Width.V-float64(count-1)*gap) / float64(count)
	case !columnWidth.IsAuto() && columnCount.Keyword == "auto":
		count = columnsThatFit(b.Width.V, gap, columnWidth.Dimension.Value)
		width = (b.Width.V+gap)/float64(count) - gap
	default:
		count = min(columnCount.N, columnsThatFit(b.Width.V, gap, columnWidth.Dimension.Value))
		width = (b.Width.V+gap)/float64(count) - gap
	}

	// Split the children into runs shared between columns and spanning
	// elements (§6).
	children := boxes.ChildrenOf(box)
	skip := 0
	if skipStack != nil {
		index, _, ok := onlyResume(skipStack)
		if !ok {
			ctx.fail(fmt.Errorf("multi-column continuation with %d entries", len(skipStack)))
			return BlockResult{}
		}
		skip = index
	}
	var groups []columnGroup
	var columnChildren []boxes.Box
	i := skip
	for ; i < len(children); i++ {
		child := children[i]
		if child.Base().Style.ColumnSpan() == "all" {
			if len(columnChildren) != 0 {
				groups = append(groups, columnGroup{index: i - len(columnChildren), children: columnChildren})
			}
			groups = append(groups, columnGroup{index: i, spanning: child.Copy()})
			columnChildren = nil
			continue
		}
		columnChildren = append(columnChildren, child.Copy())
	}
	if len(columnChildren) != 0 {
		groups = append(groups, columnGroup{index: i - len(columnChildren), children: columnChildren})
	}

	// The continuation of the first group: inside the child at index skip.
	// Column groups wrap it again, as their column box starts at that child.
	if skipStack != nil {
		skipStack = skipStack[skip]
	}

	var nextPage PageBreak
	if len(children) == 0 {
		nextPage = PageBreak{Break: "any"}
		skipStack = nil
	}

	adjoining := &marginList{}
	currentPositionY := b.ContentBoxY()
	var newChildren []boxes.Box
	var columnSkipStack ResumeAt
	lastLoop, breakPage := false, false
	footnoteAreaHeights := []float64{ctx.footnoteAreaHeight()}
	index := 0
	for _, group := range groups {
		index = group.index
		if group.spanning != nil {
			// A spanning element is laid out like other blocks.
			block := group.spanning
			resolvePercentages(block, cb)
			block.Base().PositionX = b.ContentBoxX()
			block.Base().PositionY = currentPositionY
			result := blockLevelLayout(ctx, block, containing, blockOptions{
				BottomSpace:      originalBottomSpace,
				SkipStack:        skipStack,
				PageIsEmpty:      pageIsEmpty,
				Positioned:       positioned,
				AdjoiningMargins: adjoining,
				FirstLetterStyle: opts.FirstLetterStyle,
				FirstLineStyle:   opts.FirstLineStyle,
			})
			nextPage = result.NextPage
			adjoining = result.AdjoiningMargins
			if adjoining == nil {
				adjoining = &marginList{}
			}
			skipStack = nil
			if result.Box == nil {
				lastLoop, breakPage = true, true
				break
			}
			newChild := result.Box
			newChildren = append(newChildren, newChild)
			currentPositionY = newChild.Base().BorderHeight() + newChild.Base().BorderBoxY()
			adjoining.add(newChild.Base().MarginBottom.V)
			if result.ResumeAt != nil {
				lastLoop, breakPage = true, true
				columnSkipStack = ResumeAt{0: result.ResumeAt}
				break
			}
			pageIsEmpty = false
			continue
		}

		columnChildren := group.children

		// The total height available for the first attempt.
		currentPositionY += adjoining.collapse()
		adjoining = &marginList{}
		columnBox := createColumnBox(box, cb, columnChildren, width, currentPositionY)
		height := ctx.PageBottom - currentPositionY - originalBottomSpace
		maxHeight := height

		// Render the columns until the content fits, making them higher
		// step by step.
		lostSpace := math.Inf(1)
		var originalShapes int
		if ctx.ExcludedShapes != nil {
			originalShapes = len(*ctx.ExcludedShapes)
		}
		originalPageIsEmpty := pageIsEmpty
		pageIsEmpty = false
		stopRendering, balancing := false, false
		passes, search := 0, balanceSearch{step: 1}
		if skipStack != nil {
			skipStack = ResumeAt{0: skipStack}
		}
		for {
			// Remove the floats added by the previous attempt.
			if ctx.ExcludedShapes != nil && len(*ctx.ExcludedShapes) > originalShapes {
				*ctx.ExcludedShapes = (*ctx.ExcludedShapes)[:originalShapes]
			}

			columnSkipStack = skipStack
			var consumedHeights []float64
			var newBoxes []boxes.Box
			for range count {
				// Render one column.
				result := blockBoxLayout(ctx, columnBox, containing, blockOptions{
					BottomSpace:      ctx.PageBottom - currentPositionY - height,
					SkipStack:        columnSkipStack,
					PageIsEmpty:      pageIsEmpty || !balancing,
					Positioned:       &positionedBoxes{},
					AdjoiningMargins: &marginList{},
					FirstLetterStyle: opts.FirstLetterStyle,
					FirstLineStyle:   opts.FirstLineStyle,
				})
				if result.Box == nil {
					// Nothing was rendered, retry.
					columnSkipStack = ResumeAt{0: nil}
					break
				}
				newBoxes = append(newBoxes, result.Box)
				stalled := len(newBoxes) > 1 && result.ResumeAt != nil && result.ResumeAt.Equal(columnSkipStack)
				columnSkipStack = result.ResumeAt
				if stalled {
					// The column ends where it starts: every other column
					// of this height would be the same, and there can be
					// as many as maxColumnsThatFit.
					break
				}

				// The consumed height, the empty space and the height of the
				// next box.
				var consumedHeight, emptySpace, nextBoxHeight float64
				var inFlow []boxes.Box
				for _, child := range boxes.ChildrenOf(result.Box) {
					if child.IsInNormalFlow() {
						inFlow = append(inFlow, child)
					}
				}
				if len(inFlow) != 0 {
					// The empty space at the bottom of the column box.
					last := inFlow[len(inFlow)-1]
					consumedHeight = last.MarginHeight() + last.Base().PositionY - currentPositionY
					emptySpace = height - consumedHeight
					consumedHeight -= last.Base().MarginBottom.V

					// The minimum height needed to render the next box.
					if columnSkipStack != nil {
						nextBox := blockBoxLayout(ctx, columnBox, containing, blockOptions{
							BottomSpace:      math.Inf(1),
							SkipStack:        columnSkipStack,
							PageIsEmpty:      true,
							Positioned:       &positionedBoxes{},
							AdjoiningMargins: &marginList{},
							FirstLetterStyle: opts.FirstLetterStyle,
							FirstLineStyle:   opts.FirstLineStyle,
						}).Box
						if nextBox != nil {
							for _, child := range boxes.ChildrenOf(nextBox) {
								if child.IsInNormalFlow() {
									nextBoxHeight = child.MarginHeight()
									break
								}
							}
							ctx.removePlaceholders([]boxes.Box{nextBox}, &positionedBoxes{})
						}
					}
				}
				consumedHeights = append(consumedHeights, consumedHeight)

				// The next box can be smaller than the empty space, for
				// example when it can't be separated from its own next box.
				// The real value is not searched for, the increment below
				// handles this case. Lost spaces lower than 1px, that may
				// come from rounding errors, are ignored too, as the
				// increment is at least 1px.
				if nextBoxHeight-emptySpace > 1 {
					lostSpace = min(lostSpace, nextBoxHeight-emptySpace)
				}

				// Stop when the whole content is rendered.
				if result.ResumeAt == nil {
					break
				}
			}

			// Remove the placeholders but keep the height of the current
			// footnote area.
			lastFootnotesHeight := ctx.footnoteAreaHeight()
			ctx.removePlaceholders(newBoxes, &positionedBoxes{})

			if lastLoop {
				break
			}

			if balancing && ctx.columnNesting > 1 {
				ctx.nestedColumnPasses++
				if ctx.nestedColumnPasses > maxNestedColumnPasses && columnSkipStack != nil {
					if ctx.nestedColumnPasses == maxNestedColumnPasses+1 {
						logging.Warnf(ctx.logger(), "Too much work to balance nested columns: the inner columns are not balanced")
					}
					height = maxHeight
					break
				}
			}
			if balancing {
				passes++
				if passes > maxLinearBalancingPasses {
					// Too many passes: search the height instead.
					next, done, overflow := search.next(height, columnSkipStack == nil, maxHeight)
					height = next
					if overflow {
						stopRendering = true
					}
					if done {
						break
					}
					continue
				}
				if columnSkipStack == nil {
					// The whole content is rendered.
					break
				}
				// Make the columns higher and render them again.
				addHeight := lostSpace
				if math.IsInf(lostSpace, 1) {
					addHeight = 1
				}
				search.low = height
				height += addHeight
				if height > maxHeight {
					// The maximum height is reached.
					height = maxHeight
					stopRendering = true
					break
				}
				continue
			}

			if !slices.Contains(footnoteAreaHeights, lastFootnotesHeight) {
				// Footnotes were rendered, try again with the new height of
				// the footnote area.
				height -= lastFootnotesHeight - footnoteAreaHeights[len(footnoteAreaHeights)-1]
				footnoteAreaHeights = append(footnoteAreaHeights, lastFootnotesHeight)
				continue
			}

			everythingFits := columnSkipStack == nil && slices.Max(consumedHeights) <= maxHeight
			if !everythingFits {
				// The content overflows even at the maximum height: keep
				// these columns and continue on the next page.
				stopRendering = true
				break
			}
			// Everything fits: balance the columns, starting from the
			// average height.
			if style.ColumnFill() != "balance" && index >= groups[len(groups)-1].index {
				break
			}
			balancing = true
			sum := 0.0
			for _, h := range consumedHeights {
				sum += h
			}
			height = sum / float64(count)
		}

		bottomSpace = max(bottomSpace, ctx.PageBottom-currentPositionY-height)

		// Replace the children of the container with the columns.
		maxColumnHeight := 0.0
		var columns []boxes.Box
		for i := 0; ; {
			columnBox := createColumnBox(box, cb, columnChildren, width, currentPositionY)
			if style.Direction() == "rtl" {
				columnBox.Base().PositionX += b.Width.V - float64(i+1)*width - float64(i)*gap
			} else {
				columnBox.Base().PositionX += float64(i) * (width + gap)
			}
			result := blockBoxLayout(ctx, columnBox, containing, blockOptions{
				BottomSpace:      bottomSpace,
				SkipStack:        skipStack,
				PageIsEmpty:      originalPageIsEmpty,
				Positioned:       positioned,
				FirstLetterStyle: opts.FirstLetterStyle,
				FirstLineStyle:   opts.FirstLineStyle,
			}.withDefaults())
			columnSkipStack = result.ResumeAt
			if result.Box == nil {
				columns = nil
				breakPage = true
				break
			}
			if i > 0 && columnSkipStack != nil && columnSkipStack.Equal(skipStack) {
				// The column ends where it starts: the content left, such
				// as a float taller than the column, does not fit in a
				// column of this height, and each new column would be the
				// same. With a constrained height, columns are only limited
				// by the content, so they would be created without end.
				// The content goes on with the next page instead, as when
				// the columns run out.
				ctx.removePlaceholders([]boxes.Box{result.Box}, positioned)
				break
			}
			nextPage = result.NextPage
			skipStack = columnSkipStack
			columns = append(columns, result.Box)
			maxColumnHeight = max(maxColumnHeight, result.Box.MarginHeight())
			if skipStack == nil {
				bottomSpace = originalBottomSpace
				break
			}
			i++
			if i == count && !heightDefined {
				// Without a declaration that constrains the column height,
				// no more columns are created in the inline direction.
				break
			}
		}

		// Set the height of the columns and move down.
		currentPositionY += min(maxHeight, maxColumnHeight)
		for _, column := range columns {
			column.Base().Height = units.F(maxColumnHeight)
			newChildren = append(newChildren, column)
		}

		skipStack = nil
		pageIsEmpty = false

		if stopRendering {
			break
		}
	}

	// Move the footnotes above the defined height to the next page.
	ctx.reportColumnFootnotes(footnoteAreaHeights[len(footnoteAreaHeights)-1])

	if len(children) != 0 && len(newChildren) == 0 {
		// None of the children can be drawn, skip the whole box.
		ctx.InColumn = false
		return BlockResult{ResumeAt: ResumeAt{0: nil}, NextPage: PageBreak{Break: "any"}, AdjoiningMargins: &marginList{}}
	}

	// The height of the container.
	box.(boxes.Parent).ParentBase().Children = newChildren
	currentPositionY += adjoining.collapse()
	height := currentPositionY - b.ContentBoxY()
	heightDifference := 0.0
	if b.Height.Auto {
		b.Height = units.F(height)
	} else {
		heightDifference = b.Height.V - height
	}

	// Make the last columns higher to respect min-height.
	if !b.MinHeight.Auto && b.MinHeight.V > b.Height.V {
		heightDifference += b.MinHeight.V - b.Height.V
		b.Height = b.MinHeight
	}
	for _, child := range slices.Backward(newChildren) {
		if !child.Base().IsColumn {
			break
		}
		child.Base().Height = units.F(child.Base().Height.V + heightDifference)
	}

	if style.Position().Keyword == "relative" {
		// The container is a new containing block: lay out its absolute
		// descendants.
		for _, placeholder := range positioned.Absolute {
			absoluteLayout(ctx, placeholder, box, &positioned.Fixed, bottomSpace, nil)
		}
	}

	// Where the rest of the container resumes.
	if columnSkipStack != nil {
		skip, inner, ok := onlyResume(columnSkipStack)
		if !ok {
			ctx.fail(fmt.Errorf("multi-column continuation with %d entries", len(columnSkipStack)))
			return BlockResult{}
		}
		skipStack = ResumeAt{index + skip: inner}
	} else if breakPage {
		skipStack = ResumeAt{index: nil}
	}

	// Update the bottom of the page for the new footnotes.
	if area := ctx.FootnoteArea; area != nil && !area.Height.Auto {
		ctx.PageBottom += footnoteAreaHeights[0]
		ctx.PageBottom -= area.MarginHeight()
	}

	ctx.InColumn = false
	return BlockResult{Box: box, ResumeAt: skipStack, NextPage: nextPage, AdjoiningMargins: &marginList{}}
}

// footnoteAreaHeight returns the margin height of the footnote area, or 0
// when its height is not known yet.
func (ctx *Context) footnoteAreaHeight() float64 {
	area := ctx.FootnoteArea
	if area == nil || area.Height.Auto {
		return 0
	}
	return area.MarginHeight()
}

// reportColumnFootnotes moves the footnotes of the current page that do not
// fit in height to the next page, keeping their order. The empty footnote
// area can be higher than height, which may have been measured before the
// area got its height: then every footnote goes.
func (ctx *Context) reportColumnFootnotes(height float64) {
	if len(ctx.CurrentPageFootnotes) == 0 {
		return
	}
	reported := 0
	for len(ctx.CurrentPageFootnotes) != 0 && ctx.FootnoteArea.MarginHeight() > height {
		ctx.reportFootnote(ctx.CurrentPageFootnotes[len(ctx.CurrentPageFootnotes)-1])
		reported++
	}
	// The last footnote is moved first: restore their order.
	if reported >= 2 {
		slices.Reverse(ctx.ReportedFootnotes[max(0, len(ctx.ReportedFootnotes)-reported):])
	}
}

// createColumnBox returns an anonymous column box holding children.
func createColumnBox(box boxes.Box, cb containingBlock, children []boxes.Box, width, positionY float64) boxes.Box {
	column := boxes.AnonymousFrom(box.Kind(), box, children)
	resolvePercentages(column, cb)
	c := column.Base()
	c.IsColumn = true
	c.Width = units.F(width)
	c.PositionX = box.Base().ContentBoxX()
	c.PositionY = positionY
	return column
}
