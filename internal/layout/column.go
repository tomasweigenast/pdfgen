package layout

import (
	"fmt"
	"math"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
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
		count = max(1, int(math.Floor((b.Width.V+gap)/(columnWidth.Dimension.Value+gap))))
		width = (b.Width.V+gap)/float64(count) - gap
	default:
		count = max(1, min(columnCount.N, int(math.Floor((b.Width.V+gap)/(columnWidth.Dimension.Value+gap)))))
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
				columnSkipStack = result.ResumeAt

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

			if balancing {
				if columnSkipStack == nil {
					// The whole content is rendered.
					break
				}
				// Make the columns higher and render them again.
				addHeight := lostSpace
				if math.IsInf(lostSpace, 1) {
					addHeight = 1
				}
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
		slices.Reverse(ctx.ReportedFootnotes[len(ctx.ReportedFootnotes)-reported:])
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
