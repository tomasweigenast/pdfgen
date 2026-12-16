package layout

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// flexItem is a child of a flex container, with the values that its
// container computes for it while it lays the items out (CSS Flexbox 1
// §9.2 and §9.7).
type flexItem struct {
	// index is the position of the item in the children of the container,
	// counted from the start of the fragment, as resume points use it.
	index int
	box   boxes.Box

	// baseSize is the flex base size and outerExtra the margin, border and
	// padding along the main axis; hypothetical is the hypothetical main size.
	baseSize, outerExtra, hypothetical float64

	flexFactor, scaledShrink, target, adjustment float64
	frozen                                       bool

	// baseline is the absolute position of the first baseline of the item,
	// and alignBaseline its offset from the cross start of its line.
	baseline, alignBaseline float64
}

// flexLine is a line of flex items (CSS Flexbox 1 §9.3).
type flexLine struct {
	items         []*flexItem
	crossSize     float64
	lowerBaseline float64
}

// flexGridWorkBase, flexGridWorkPerItem and flexGridLevelFactor bound the
// work of nested flex and grid containers. Each container lays its items out
// several times, so nested containers multiply the work: a chain of them
// costs about flexGridLevelFactor times as much for each level, and nine
// levels of one item each took a gigabyte. Before an outermost container is
// laid out, the number of its levels laid out as flex and grid containers is
// chosen so that its boxes times the factor to the power of the levels stay
// within a share for each of its containers and items plus what is left of
// the base, which the outermost containers of a pass of the layout share: a
// few deeply nested containers are laid out in full, and a document that
// repeats them does not repeat their cost. Deeper block-level containers are
// laid out as blocks, their items one after the other, and deeper
// inline-level ones keep their box and lose their items. The base is a
// variable only so that tests can lower it.
var flexGridWorkBase = 5_000_000

const (
	flexGridWorkPerItem = 16
	flexGridLevelFactor = 4
)

// flexGridCount is the work that the outermost flex or grid container being
// laid out has caused and may cause. The context holds it while the container
// is laid out.
type flexGridCount struct {
	// made counts a unit for each container laid out and one for each of its
	// items, up to limit, a safety net past which containers lose their
	// items.
	made, limit int
	// levels is the number of levels of containers, the outermost one
	// included, laid out as flex and grid containers.
	levels int
	warned bool
}

// flexGridShape returns the number of flex and grid containers in a box plus
// the number of their items, and the length of the longest chain of nested
// containers.
func flexGridShape(box boxes.Box) (cost, depth int) {
	children := boxes.ChildrenOf(box)
	for _, child := range children {
		c, d := flexGridShape(child)
		cost += c
		depth = max(depth, d)
	}
	switch box.Kind() {
	case boxes.KindFlex, boxes.KindInlineFlex, boxes.KindGrid, boxes.KindInlineGrid:
		cost += 1 + len(children)
		depth++
	}
	return cost, depth
}

// flexGridDepth returns the number of flex and grid containers that are being
// laid out.
func flexGridDepth(ctx *Context) int {
	n := 0
	for _, frame := range ctx.bfcStack {
		if frame.SuppressFloats {
			n++
		}
	}
	return n
}

// flexGridMode is how a flex or grid container is laid out.
type flexGridMode int

const (
	// asFlexGrid lays the container out as a flex or grid container.
	asFlexGrid flexGridMode = iota
	// asBlockOrEmpty lays a block-level container out as a block, and an
	// inline-level one without its items.
	asBlockOrEmpty
	// withoutItems lays the container out without its items.
	withoutItems
)

// chargeFlexGrid counts the layout of a flex or grid container against the
// work of its outermost container, and tells how to lay it out. It returns
// the function to defer for it to end the count, and warns once for each
// outermost container whose deepest containers are not laid out as flex and
// grid containers.
func chargeFlexGrid(ctx *Context, box boxes.Box) (mode flexGridMode, done func()) {
	level := flexGridDepth(ctx) + 1
	if level == 1 {
		cost, depth := flexGridShape(box)
		share := flexGridWorkPerItem * cost
		allowance := share + max(0, flexGridWorkBase-ctx.flexGridBaseUsed)
		levels, work := 1, cost*flexGridLevelFactor
		for levels < depth && work*flexGridLevelFactor <= allowance {
			levels++
			work *= flexGridLevelFactor
		}
		count := &flexGridCount{limit: flexGridLevelFactor * allowance, levels: levels}
		if levels < depth {
			count.warned = true
			logging.Warnf(box.Base().Style.Logger(), "Too many nested flex and grid containers: the deepest are laid out as blocks")
		}
		ctx.flexGridWork = count
		return asFlexGrid, func() {
			ctx.flexGridBaseUsed += max(0, work-share)
			ctx.flexGridWork = nil
			ctx.measures.endContainer()
		}
	}
	count := ctx.flexGridWork
	if count == nil {
		return asFlexGrid, func() {}
	}
	if level > count.levels {
		return asBlockOrEmpty, func() {}
	}
	count.made += 1 + len(boxes.ChildrenOf(box))
	if count.made <= count.limit {
		return asFlexGrid, func() {}
	}
	if !count.warned {
		count.warned = true
		logging.Warnf(box.Base().Style.Logger(), "Too many nested flex and grid containers: some have no items")
	}
	return withoutItems, func() {}
}

// asBlock returns a block box with the fields of a block-level flex or grid
// container, laid out in its place when it is nested too deep, and false for
// other boxes.
func asBlock(box boxes.Box) (*boxes.BlockBox, bool) {
	switch b := box.(type) {
	case *boxes.FlexBox:
		return &boxes.BlockBox{BlockContainerBox: boxes.BlockContainerBox{ParentFields: b.ParentFields}, BlockLevelBox: b.BlockLevelBox}, true
	case *boxes.GridBox:
		return &boxes.BlockBox{BlockContainerBox: boxes.BlockContainerBox{ParentFields: b.ParentFields}, BlockLevelBox: b.BlockLevelBox}, true
	}
	return nil, false
}

// flexLayout lays out a flex container and its items in fragments, as
// described in CSS Flexbox 1 §9. Its items are laid out in the lines that
// the main size of the container allows.
func flexLayout(ctx *Context, box, containing boxes.Box, opts blockOptions) BlockResult {
	opts = opts.withDefaults()
	container, ok := box.(boxes.FlexContainer)
	if !ok {
		ctx.fail(fmt.Errorf("flex layout of a %s box", box.Kind()))
		return BlockResult{}
	}
	if result, ok := flexBlockFragment(ctx, box, containing, opts); ok {
		return result
	}
	mode, endCount := chargeFlexGrid(ctx, box)
	defer endCount()
	if block, ok := asBlock(box); ok && mode == asBlockOrEmpty {
		return blockBoxLayout(ctx, block, containing, opts)
	}
	tooDeep := mode != asFlexGrid
	ctx.CreateFlexBFC(box)
	b := box.Base()
	style := b.Style
	isStart := opts.SkipStack == nil
	b.RemoveDecoration(!isStart, false)

	discard := opts.Discard || style.Continue() == "discard"
	drawBottomDecoration := discard || style.BoxDecorationBreak() == "clone"
	bottomSpace := opts.BottomSpace
	if drawBottomDecoration {
		bottomSpace += b.PaddingBottom + b.BorderBottomWidth + b.MarginBottom.V
	}

	positioned := opts.Positioned
	if style.Position().Keyword == "relative" {
		// The container is a new containing block for its absolute items.
		outer := positioned
		positioned = &positionedBoxes{Fixed: outer.Fixed}
		defer func() { outer.Fixed = positioned.Fixed }()
	}

	// Steps 1 and 2: the initial setup and the available space (CSS Flexbox 1
	// §9.2). Percentages refer to the containing block.
	cb := containingBlockOf(containing)
	direction := containing.Base().Style.Direction()
	row := strings.HasPrefix(string(style.FlexDirection()), "row")
	reverse := strings.HasSuffix(string(style.FlexDirection()), "-reverse")
	marginLeft, marginRight := b.MarginLeft.Or(0), b.MarginRight.Or(0)
	paddingBorderX := b.PaddingLeft + b.PaddingRight + b.BorderLeftWidth + b.BorderRightWidth
	availableMain := flexAvailableSpace(b, cb, row, marginLeft, marginRight, paddingBorderX)
	availableCross := flexAvailableSpace(b, cb, !row, marginLeft, marginRight, paddingBorderX)

	// Step 3: the flex base size and the hypothetical main size of each item.
	parentBox := box.Copy()
	parentBase := parentBox.Base()
	resolveSizes(ctx, parentBox, cb)
	parentBase.RemoveDecoration(!isStart, false)
	blockLevelWidth(parentBase, cb, direction)

	children := slices.Clone(container.ParentBase().Children)
	if tooDeep {
		children = nil
	}
	slices.SortStableFunc(children, func(a, b boxes.Box) int {
		return cmp.Compare(int(a.Base().Style.Order()), int(b.Base().Style.Order()))
	})
	// The items of a reversed column are stacked from the last one: what is
	// left for the next page are the children up to the one that did not
	// fit. The lines of a reversed row are stacked from the first one, each
	// with its items from the last, so the next page starts with a line, as
	// in a row that is not reversed.
	reverseStack := reverse && !row
	skip := 0
	var skipStack ResumeAt
	if opts.SkipStack != nil {
		index, inner, ok := onlyResume(opts.SkipStack)
		if !ok {
			ctx.fail(fmt.Errorf("invalid continuation of a flex container"))
			ctx.FinishBFC(nil)
			return BlockResult{}
		}
		skip, skipStack = index, inner
		if reverseStack {
			children = children[:min(skip+1, len(children))]
		} else {
			children = children[min(skip, len(children)):]
		}
	}
	childSkipStack := skipStack

	rowGap := flexGap(style.RowGap(), b.Height)
	columnGap := flexGap(style.ColumnGap(), b.Width)
	mainGap, crossGap := columnGap, rowGap
	if !row {
		mainGap, crossGap = rowGap, columnGap
	}

	positionX := parentBase.PositionX + parentBase.BorderLeftWidth + parentBase.PaddingLeft
	if !parentBase.MarginLeft.Auto {
		positionX += parentBase.MarginLeft.V
	}
	positionY := parentBase.PositionY + parentBase.BorderTopWidth + parentBase.PaddingTop
	if !parentBase.MarginTop.Auto {
		positionY += parentBase.MarginTop.V
	}

	items := make([]*flexItem, len(children))
	for pos, child := range children {
		cbase := child.Base()
		if !cbase.IsFlexItem {
			// Absolute children are laid out with the container, and running
			// elements are kept for the margin boxes.
			if child.IsAbsolutelyPositioned() {
				cbase.PositionX, cbase.PositionY = positionX, positionY
				placeholder := boxes.NewAbsolutePlaceholder(child)
				placeholder.Base().Index = pos
				children[pos] = placeholder
				if child.Base().Style.Position().Keyword == "absolute" {
					positioned.Absolute = append(positioned.Absolute, placeholder)
				} else {
					positioned.Fixed = append(positioned.Fixed, placeholder)
				}
			} else if child.IsRunning() || child.IsNote() {
				ctx.addRunningElement(child)
			}
			continue
		}

		// The index of the item among all the children: a reversed column
		// that resumes keeps its children from the first one.
		index := skip + pos
		if reverseStack {
			index = pos
		}
		item := &flexItem{index: index, box: child}
		items[pos] = item
		childContaining := containingBlock{Width: parentBase.Width, Height: units.F(availableMain)}
		if row {
			childContaining = containingBlock{Width: units.F(availableMain), Height: parentBase.Height}
		}
		resolveSizes(ctx, child, childContaining)
		if cbase.IsTableWrapper && !tableWrapperWidth(ctx, child, childContaining) {
			return BlockResult{}
		}
		cbase.PositionX, cbase.PositionY = positionX, positionY

		// Minimum sizes that are auto are the min-content sizes of the item
		// (CSS Flexbox 1 §4.5).
		childStyle := cbase.Style
		if childStyle.MinWidth().IsAuto() {
			specified := cbase.Width
			probe := styledCopy(child, styleOverride{props.PropWidth, props.LengthKeyword("auto")}, styleOverride{props.PropMinWidth, props.Px(0)}, styleOverride{props.PropMaxWidth, props.Px(math.Inf(1))})
			contentSize := minContentWidth(ctx, probe, false)
			transferred := math.NaN()
			if replaced, ok := child.(boxes.Replaced); ok {
				_, height, ratio := intrinsicSize(replaced.ReplacedBase())
				if nonZero(ratio) && nonZero(height) {
					transferred = height.V * ratio.V
					contentSize = firstMax(cbase.MinWidth.Or(0), firstMin(cbase.MaxWidth.Or(math.Inf(1)), contentSize))
				}
			}
			switch {
			case !specified.Auto:
				cbase.MinWidth = units.F(firstMin(specified.V, contentSize))
			case !math.IsNaN(transferred):
				cbase.MinWidth = units.F(firstMin(transferred, contentSize))
			default:
				cbase.MinWidth = units.F(contentSize)
			}
		}
		if childStyle.MinHeight().IsAuto() {
			specified := cbase.Height
			key, cacheable := measureKeyOf(ctx, measureFlexMinHeight, child, parentBox, childSkipStack, bottomSpace, blockOptions{PageIsEmpty: opts.PageIsEmpty})
			measured := cachedMeasure(ctx, key, cacheable, func() measureResult {
				probe := styledCopy(child, styleOverride{props.PropHeight, props.LengthKeyword("auto")}, styleOverride{props.PropMinHeight, props.Px(0)}, styleOverride{props.PropMaxHeight, props.Px(math.Inf(1))})
				if probe.Base().Style.Width().IsAuto() {
					width := maxContentWidth(ctx, probe, true)
					probe.Base().Style.Set(props.PropWidth, props.Px(width))
				}
				laid := blockLevelLayout(ctx, probe, parentBox, blockOptions{
					BottomSpace: bottomSpace,
					SkipStack:   childSkipStack,
					PageIsEmpty: opts.PageIsEmpty,
				})
				if laid.Box == nil {
					return measureResult{}
				}
				ctx.removePlaceholders(boxes.ChildrenOf(laid.Box), positioned)
				return measureResult{laid: true, a: laid.Box.Base().Height.V}
			})
			contentSize := measured.a
			transferred := math.NaN()
			if replaced, ok := child.(boxes.Replaced); ok {
				width, _, ratio := intrinsicSize(replaced.ReplacedBase())
				if nonZero(ratio) && nonZero(width) {
					transferred = width.V / ratio.V
					contentSize = firstMax(cbase.MinHeight.Or(0), firstMin(cbase.MaxHeight.Or(math.Inf(1)), contentSize))
				} else if width.Auto || width.V == 0 {
					contentSize = 0
				}
			}
			switch {
			case !specified.Auto:
				cbase.MinHeight = units.F(firstMin(specified.V, contentSize))
			case !math.IsNaN(transferred):
				cbase.MinHeight = units.F(firstMin(transferred, contentSize))
			default:
				cbase.MinHeight = units.F(contentSize)
			}
		}

		// 3.A and 3.E: the flex base size (CSS Flexbox 1 §9.2 step 3).
		basis := childStyle.FlexBasis()
		var flexBasis units.MaybeFloat
		content := basis.Keyword == "content"
		if !content {
			flexBasis = percentage(basis, childStyle, units.F(availableMain))
			if flexBasis.Auto {
				flexBasis = *axisSize(cbase, row)
			}
			// A percentage of an indefinite main size is content
			// (CSS Flexbox 1 §7.2.3).
			content = flexBasis.Auto || math.IsInf(flexBasis.V, 0) || math.IsNaN(flexBasis.V)
		}
		if !content {
			item.baseSize = flexBasis.V
			item.outerExtra = axisPaddingBorder(cbase, row)
			start, end := axisMargins(cbase, row)
			if !start.Auto {
				item.outerExtra += start.V
			}
			if !end.Auto {
				item.outerExtra += end.V
			}
		} else if row {
			probe := styledCopy(child, styleOverride{props.PropMinWidth, props.Px(0)}, styleOverride{props.PropMaxWidth, props.Px(math.Inf(1))})
			item.baseSize = maxContentWidth(ctx, probe, false)
			item.outerExtra = maxContentWidth(ctx, child, true) - item.baseSize
		} else {
			key, cacheable := measureKeyOf(ctx, measureFlexBasis, child, parentBox, childSkipStack, bottomSpace, blockOptions{PageIsEmpty: opts.PageIsEmpty})
			measured := cachedMeasure(ctx, key, cacheable, func() measureResult {
				probe := styledCopy(child, styleOverride{props.PropMinHeight, props.Px(0)}, styleOverride{props.PropMaxHeight, props.Px(math.Inf(1))})
				probe.Base().Width = units.F(math.Inf(1))
				laid := blockLevelLayout(ctx, probe, parentBox, blockOptions{
					BottomSpace: bottomSpace,
					SkipStack:   childSkipStack,
					PageIsEmpty: opts.PageIsEmpty,
					Positioned:  positioned,
				})
				if laid.Box == nil {
					return measureResult{}
				}
				nb := laid.Box.Base()
				nb.Height = units.F(nb.Height.V + laid.AdjoiningMargins.collapse())
				return measureResult{laid: true, a: nb.Height.V, b: nb.MarginHeight() - nb.Height.V}
			})
			if measured.laid {
				item.baseSize = measured.a
				item.outerExtra = measured.b
			}
		}

		if row {
			positionX += item.baseSize + item.outerExtra
		} else {
			positionY += item.baseSize + item.outerExtra
		}

		minSize := axisMin(cbase, row).Or(0)
		maxSize := axisMax(cbase, row).Or(math.Inf(1))
		item.hypothetical = firstMax(minSize, firstMin(item.baseSize, maxSize))
		items[pos] = item

		// The skip stack only applies to the first item laid out.
		childSkipStack = nil
	}

	// Step 4: the main size of the container (CSS Flexbox 1 §9.2 step 4).
	originalHeight := b.Height
	if row {
		blockLevelWidth(b, cb, direction)
	} else {
		if b.Height.Auto {
			b.Height = units.F(0)
			first := true
			for _, item := range items {
				if item == nil {
					continue
				}
				b.Height.V += item.hypothetical + item.outerExtra
				if !first {
					b.Height.V += mainGap
				}
				first = false
			}
		}
		b.Height = units.F(firstMax(b.MinHeight.Or(0), firstMin(b.Height.V, b.MaxHeight.Or(math.Inf(1)))))
	}

	// Step 5: collect the items into lines (CSS Flexbox 1 §9.3).
	var lines []*flexLine
	var line []*flexItem
	lineSize := 0.0
	mainSize := axisSize(b, row).V
	for _, item := range items {
		if item == nil {
			continue
		}
		lineSize += item.hypothetical + item.outerExtra
		if item.index > skip {
			lineSize += mainGap
		}
		if style.FlexWrap() != "nowrap" && lineSize > mainSize {
			if len(line) != 0 {
				lines = append(lines, &flexLine{items: line})
				line = []*flexItem{item}
				lineSize = item.hypothetical + item.outerExtra
			} else {
				lines = append(lines, &flexLine{items: []*flexItem{item}})
				line = nil
				lineSize = 0
			}
		} else {
			line = append(line, item)
		}
	}
	if len(line) != 0 {
		lines = append(lines, &flexLine{items: line})
	}
	if style.FlexWrap() == "wrap-reverse" {
		slices.Reverse(lines)
	}
	if reverse {
		for _, l := range lines {
			slices.Reverse(l.items)
		}
	}

	// Step 6: resolve the flexible lengths of the items (CSS Flexbox 1 §9.7).
	availableMain = axisSize(b, row).V
	for _, l := range lines {
		resolveFlexibleLengths(l, row, availableMain, mainGap)
	}

	// Step 7: the hypothetical cross size of each item (CSS Flexbox 1 §9.4).
	var newLines []*flexLine
	childSkipStack = skipStack
	for _, l := range lines {
		var kept []*flexItem
		for _, item := range l.items {
			child := item.box
			cbase := child.Base()
			if cbase.MarginTop.Auto {
				cbase.MarginTop = units.F(0)
			}
			if cbase.MarginBottom.Auto {
				cbase.MarginBottom = units.F(0)
			}
			key, cacheable := measureKeyOf(ctx, measureFlexCross, child, parentBox, childSkipStack, math.Inf(-1), blockOptions{PageIsEmpty: opts.PageIsEmpty, Discard: discard})
			measured := cachedMeasure(ctx, key, cacheable, func() measureResult {
				newChild := child.Copy()
				laid := blockLevelLayoutSwitch(ctx, newChild, parentBox, blockOptions{
					BottomSpace:      math.Inf(-1),
					SkipStack:        childSkipStack,
					PageIsEmpty:      opts.PageIsEmpty,
					Positioned:       positioned,
					Discard:          discard,
					AdjoiningMargins: &marginList{},
				})
				result := measureResult{d: laid.AdjoiningMargins.collapse()}
				if laid.Box != nil {
					result.laid = true
					if baseline := findInFlowBaseline(laid.Box, false); baseline != nil {
						result.hasBase, result.a = true, *baseline
					}
					result.b, result.c = laid.Box.Base().Width.V, laid.Box.Base().Height.V
					ctx.removePlaceholders(boxes.ChildrenOf(laid.Box), positioned)
				}
				return result
			})
			if measured.hasBase {
				item.baseline = measured.a
			}
			adjoining := measured.d
			newWidth, newHeight := measured.b, measured.c
			if row {
				cbase.Height = units.F(newHeight + adjoining)
			} else if cbase.Width.Auto {
				minWidth := minContentWidth(ctx, child, false)
				maxWidth := maxContentWidth(ctx, child, false)
				cbase.Width = units.F(firstMin(firstMax(minWidth, newWidth), maxWidth))
			} else {
				cbase.Width = units.F(newWidth)
			}
			kept = append(kept, item)
			childSkipStack = nil
		}
		if len(kept) != 0 {
			newLines = append(newLines, &flexLine{items: kept})
		}
	}
	lines = newLines

	// Step 8: the cross size of each line (CSS Flexbox 1 §9.4 step 8).
	crossSize := axisSize(b, !row)
	if len(lines) == 1 && !crossSize.Auto {
		lines[0].crossSize = crossSize.V
	} else {
		for _, l := range lines {
			var collected, notCollected []*flexItem
			for _, item := range l.items {
				cbase := item.box.Base()
				top, bottom := cbase.MarginTop, cbase.MarginBottom
				collect := row && anyKeyword(cbase.Style.AlignSelf(), "baseline") && !top.Auto && !bottom.Auto
				if collect {
					collected = append(collected, item)
				} else {
					notCollected = append(notCollected, item)
				}
			}
			crossStart, crossEnd := 0.0, 0.0
			for _, item := range collected {
				cbase := item.box.Base()
				baseline := item.baseline - cbase.PositionY
				crossStart = firstMax(crossStart, baseline)
				crossEnd = firstMax(crossEnd, cbase.MarginHeight()-baseline)
			}
			collectedSize := crossStart + crossEnd
			nonCollectedSize := 0.0
			if len(notCollected) != 0 {
				nonCollectedSize = math.Inf(-1)
				for _, item := range notCollected {
					cbase := item.box.Base()
					size := axisBorderBox(cbase, !row)
					start, end := axisMargins(cbase, !row)
					if !start.Auto {
						size += start.V
					}
					if !end.Auto {
						size += end.V
					}
					nonCollectedSize = firstMax(size, nonCollectedSize)
				}
			}
			l.crossSize = firstMax(collectedSize, nonCollectedSize)
		}
	}

	// Step 8.3: a single line takes the limits of the cross size.
	if len(lines) == 1 {
		l := lines[0]
		minCross := axisMin(b, !row).Or(math.Inf(-1))
		maxCross := axisMax(b, !row).Or(math.Inf(1))
		l.crossSize = firstMax(minCross, firstMin(l.crossSize, maxCross))
	}

	// Step 9: align-content: stretch (CSS Flexbox 1 §9.4 step 9).
	alignContent := replaceNormal(style.AlignContent(), "stretch")
	if anyKeyword(alignContent, "stretch") {
		var definite float64
		hasDefinite := false
		if row && !b.Height.Auto {
			definite, hasDefinite = b.Height.V, true
		} else if _, isFlex := box.(*boxes.FlexBox); isFlex && !row {
			definite, hasDefinite = b.Width.V, true
			if b.Width.Auto {
				definite = availableCross
			}
		}
		if hasDefinite {
			extra := definite
			for _, l := range lines {
				extra -= l.crossSize
			}
			extra -= float64(len(lines)-1) * crossGap
			if extra != 0 {
				for _, l := range lines {
					l.crossSize += extra / float64(len(lines))
				}
			}
		}
	}

	// Step 11: the used cross size of each item (CSS Flexbox 1 §9.4 step 11).
	alignItems := replaceNormal(style.AlignItems(), "stretch")
	for _, l := range lines {
		for _, item := range l.items {
			cbase := item.box.Base()
			alignSelf := resolveSelf(cbase.Style.AlignSelf(), alignItems)
			if !anyKeyword(alignSelf, "stretch") || !styleAxisSize(cbase.Style, !row).IsAuto() {
				continue
			}
			styleStart, styleEnd := styleAxisMargins(cbase.Style, !row)
			if styleStart.IsAuto() || styleEnd.IsAuto() {
				continue
			}
			start, end := axisMargins(cbase, !row)
			size := l.crossSize - (start.V + end.V + axisPaddingBorder(cbase, !row))
			*axisSize(cbase, !row) = units.F(size)
		}
	}

	// Step 12: distribute the free space along the main axis (CSS Flexbox 1
	// §9.5).
	originalPositionMain := b.ContentBoxY()
	if row {
		originalPositionMain = b.ContentBoxX()
	}
	justifyContent := replaceNormal(style.JustifyContent(), "flex-start")
	if reverse {
		switch {
		case anyKeyword(justifyContent, "flex-start"):
			justifyContent = props.Keywords{"flex-end"}
		case anyKeyword(justifyContent, "flex-end"):
			justifyContent = props.Keywords{"flex-start"}
		case anyKeyword(justifyContent, "start"):
			justifyContent = props.Keywords{"end"}
		case anyKeyword(justifyContent, "end"):
			justifyContent = props.Keywords{"start"}
		}
	}
	rtl := b.Style.Direction() == "rtl"
	growths := 0.0
	for _, child := range children {
		growths += float64(child.Base().Style.FlexGrow())
	}

	for _, l := range lines {
		positionMain := originalPositionMain
		freeSpace := b.Height.V
		if row {
			freeSpace = b.Width.V
		}
		for _, item := range l.items {
			freeSpace -= axisBorderBox(item.box.Base(), row)
			start, end := axisMargins(item.box.Base(), row)
			if !start.Auto {
				freeSpace -= start.V
			}
			if !end.Auto {
				freeSpace -= end.V
			}
		}
		freeSpace -= float64(len(l.items)-1) * mainGap

		// 12.1 Auto margins take the free space when there is any.
		autoMargins := 0
		for _, item := range l.items {
			start, end := axisMargins(item.box.Base(), row)
			if start.Auto {
				autoMargins++
			}
			if end.Auto {
				autoMargins++
			}
		}
		if autoMargins != 0 {
			freeSpace /= float64(autoMargins)
			for _, item := range l.items {
				start, end := axisMargins(item.box.Base(), row)
				if start.Auto {
					*start = units.F(freeSpace)
				}
				if end.Auto {
					*end = units.F(freeSpace)
				}
			}
			freeSpace = 0
		}

		if rtl && row {
			freeSpace *= -1
		}

		// 12.2 Align the items along the main axis (justify-content).
		count := float64(len(l.items))
		switch {
		case anyKeyword(justifyContent, "end", "flex-end", "right"):
			positionMain += freeSpace
		case anyKeyword(justifyContent, "center"):
			positionMain += freeSpace / 2
		case anyKeyword(justifyContent, "space-around"):
			positionMain += freeSpace / count / 2
		case anyKeyword(justifyContent, "space-evenly"):
			positionMain += freeSpace / (count + 1)
		}

		// Items advance leftwards in a right-to-left row; the gap is
		// flipped per use so it does not flip back on every other line.
		gap := mainGap
		if rtl && row {
			gap = -gap
		}
		for i, item := range l.items {
			cbase := item.box.Base()
			if i > 0 {
				positionMain += gap
			}
			if row {
				cbase.PositionX = positionMain
				if anyKeyword(justifyContent, "stretch") && growths != 0 {
					cbase.Width = units.F(cbase.Width.V + freeSpace*float64(cbase.Style.FlexGrow())/growths)
				}
			} else {
				cbase.PositionY = positionMain
			}
			marginMain := axisMarginBox(cbase, row)
			if rtl && row {
				marginMain *= -1
			}
			positionMain += marginMain
			switch {
			case anyKeyword(justifyContent, "space-around"):
				positionMain += freeSpace / count
			case anyKeyword(justifyContent, "space-between"):
				if count > 1 {
					positionMain += freeSpace / (count - 1)
				}
			case anyKeyword(justifyContent, "space-evenly"):
				positionMain += freeSpace / (count + 1)
			}
		}
	}

	// Step 13: the cross auto margins (CSS Flexbox 1 §9.4 step 13).
	if !row {
		blockLevelWidth(b, cb, direction)
	}
	positionCross := b.ContentBoxX()
	if row {
		positionCross = b.ContentBoxY()
	}
	for _, l := range lines {
		l.lowerBaseline = math.Inf(-1)
		for _, item := range l.items {
			cbase := item.box.Base()
			alignSelf := resolveSelf(cbase.Style.AlignSelf(), alignItems)
			if anyKeyword(alignSelf, "baseline") && row {
				item.alignBaseline = item.baseline - positionCross
				l.lowerBaseline = firstMax(l.lowerBaseline, item.alignBaseline)
			}
		}
		if math.IsInf(l.lowerBaseline, -1) {
			l.lowerBaseline = 0
			if len(l.items) != 0 {
				l.lowerBaseline = l.items[0].baseline
			}
		}
		for _, item := range l.items {
			cbase := item.box.Base()
			styleStart, styleEnd := styleAxisMargins(cbase.Style, !row)
			autoMargins := 0
			if styleStart.IsAuto() {
				autoMargins++
			}
			if styleEnd.IsAuto() {
				autoMargins++
			}
			if autoMargins != 0 {
				extra := l.crossSize - axisBorderBox(cbase, !row)
				start, end := axisMargins(cbase, !row)
				if !start.Auto {
					extra -= start.V
				}
				if !end.Auto {
					extra -= end.V
				}
				startPtr, endPtr := axisMargins(cbase, !row)
				if extra > 0 {
					extra /= float64(autoMargins)
					if styleStart.IsAuto() {
						*startPtr = units.F(extra)
					}
					if styleEnd.IsAuto() {
						*endPtr = units.F(extra)
					}
				} else {
					if startPtr.Auto {
						*startPtr = units.F(0)
					}
					*endPtr = units.F(extra)
				}
				continue
			}

			// 14: align the items along the cross axis.
			alignSelf := resolveSelf(cbase.Style.AlignSelf(), alignItems)
			position := axisPosition(cbase, !row)
			*position = positionCross
			switch {
			case anyKeyword(alignSelf, "end", "self-end", "flex-end"):
				*position += l.crossSize - axisMarginBox(cbase, !row)
			case anyKeyword(alignSelf, "center"):
				*position += (l.crossSize - axisMarginBox(cbase, !row)) / 2
			case anyKeyword(alignSelf, "baseline"):
				if row {
					cbase.PositionY += l.lowerBaseline - item.alignBaseline
				}
			}
		}
		positionCross += l.crossSize
	}

	// Step 15: the used cross size of the container and the alignment of
	// its lines (CSS Flexbox 1 §9.4 steps 15 and 16).
	if axisSize(b, !row).Auto {
		total := 0.0
		for _, l := range lines {
			total += l.crossSize
		}
		total += float64(len(lines)-1) * crossGap
		*axisSize(b, !row) = units.F(total)
	}
	if len(lines) > 1 {
		extra := axisSize(b, !row).V
		for _, l := range lines {
			extra -= l.crossSize
		}
		extra -= float64(len(lines)-1) * crossGap
		crossTranslate := 0.0
		count := float64(len(lines))
		for i, l := range lines {
			if i > 0 {
				crossTranslate += crossGap
			}
			currentValue := 0.0
			for _, item := range l.items {
				position := axisPosition(item.box.Base(), !row)
				currentValue = *position + crossTranslate
				*position = currentValue
			}
			if extra == 0 {
				continue
			}
			for _, item := range l.items {
				position := axisPosition(item.box.Base(), !row)
				switch {
				case anyKeyword(alignContent, "flex-end", "end"):
					*position = currentValue + extra
				case anyKeyword(alignContent, "center"):
					*position = currentValue + extra/2
				case anyKeyword(alignContent, "space-around"):
					*position = currentValue + extra/count/2
				case anyKeyword(alignContent, "space-evenly"):
					*position = currentValue + extra/(count+1)
				}
			}
			switch {
			case anyKeyword(alignContent, "space-between"):
				crossTranslate += extra / (count - 1)
			case anyKeyword(alignContent, "space-around"):
				crossTranslate += extra / count
			case anyKeyword(alignContent, "space-evenly"):
				crossTranslate += extra / (count + 1)
			}
		}
	}

	// The fragment is laid out with the absolute children it keeps, and the
	// items that fit on the page are added to it.
	var absolutes []boxes.Box
	for _, child := range children {
		if child.IsAbsolutelyPositioned() {
			absolutes = append(absolutes, child)
		}
	}
	newBox := container.CopyWithChildren(absolutes)
	newBase := newBox.Base()
	newParent := newBox.(boxes.Parent).ParentBase()
	var resumeAt ResumeAt
	nextPage := PageBreak{Break: "any"}
	pageIsEmpty := opts.PageIsEmpty
	childSkip := skipStack
	done := false
	for lineIndex, l := range lines {
		for _, item := range l.items {
			child := item.box
			// Where the next page resumes when the item does not fit.
			resumeIndex := item.index
			if reverse && row && lineIndex > 0 {
				// The items of the line that come next have lower
				// indexes: the next page starts with the whole line.
				for _, other := range l.items {
					resumeIndex = min(resumeIndex, other.index)
				}
			}
			laid := blockLevelLayoutSwitch(ctx, child, newBox, blockOptions{
				BottomSpace: bottomSpace,
				SkipStack:   childSkip,
				PageIsEmpty: pageIsEmpty,
				Positioned:  positioned,
				Discard:     discard,
			})
			nextPage = laid.NextPage
			if laid.Box == nil {
				previous := 0
				if key, ok := singleKey(resumeAt); ok {
					previous = key - 1
				}
				resumeAt = ResumeAt{previous + resumeIndex: nil}
			} else {
				pageIsEmpty = false
				newParent.Children = append(newParent.Children, laid.Box)
				positionY = laid.Box.Base().PositionY + laid.Box.Base().BorderHeight()
				if laid.ResumeAt != nil {
					firstLevelSkip := 0
					if key, ok := singleKey(resumeAt); ok {
						firstLevelSkip = key
					}
					resumeAt = ResumeAt{firstLevelSkip + item.index: laid.ResumeAt}
				}
			}
			if len(resumeAt) != 0 {
				done = true
				break
			}
			childSkip = nil
		}
		if done {
			break
		}
	}

	if !originalHeight.Auto {
		// The items that overflow the bottom of a container with a fixed
		// height do not resume on the next page.
		boxBottom := newBase.PositionY + newBase.BorderHeight()
		if overflows(boxBottom, positionY) {
			resumeAt = nil
		}
	}

	if style.Position().Keyword == "relative" {
		for _, placeholder := range positioned.Absolute {
			absoluteLayout(ctx, placeholder, newBox, &positioned.Fixed, bottomSpace, nil)
		}
	}
	cbNew := containingBlock{Width: newBase.Width, Height: newBase.Height}
	for _, child := range newParent.Children {
		relativePositioning(child, cbNew)
	}

	if _, inline := box.(*boxes.InlineFlexBox); inline {
		newBase.Baseline = flexInlineBaseline(newBox, row, lines)
	}

	newBase.RemoveDecoration(false, resumeAt != nil && !discard)
	ctx.FinishBFC(newBox)
	return BlockResult{
		Box:              newBox,
		ResumeAt:         resumeAt,
		NextPage:         nextPage,
		AdjoiningMargins: &marginList{},
	}
}

// resolveFlexibleLengths sets the target main size of the items of a line
// (CSS Flexbox 1 §9.7).
func resolveFlexibleLengths(l *flexLine, row bool, availableMain, mainGap float64) {
	hypothetical := 0.0
	for _, item := range l.items {
		hypothetical += item.hypothetical + item.outerExtra
	}
	grow := hypothetical < availableMain

	// 9.7.3: inflexible items are frozen at their hypothetical size.
	for _, item := range l.items {
		cbase := item.box.Base()
		var inflexible bool
		if grow {
			item.flexFactor = float64(cbase.Style.FlexGrow())
			inflexible = item.baseSize > item.hypothetical
		} else {
			item.flexFactor = float64(cbase.Style.FlexShrink())
			inflexible = item.baseSize < item.hypothetical
		}
		if item.flexFactor == 0 || inflexible {
			item.target = item.hypothetical
			item.frozen = true
		} else {
			item.frozen = false
		}
	}

	// 9.7.4: the initial free space.
	initialFree := availableMain
	for i, item := range l.items {
		if item.frozen {
			initialFree -= item.target + item.outerExtra
		} else {
			initialFree -= item.baseSize + item.outerExtra
		}
		if i > 0 {
			initialFree -= mainGap
		}
	}

	// 9.7.5: distribute the free space until every item is frozen.
	for !allFrozen(l.items) {
		unfrozenFactors := 0.0
		remaining := availableMain
		for i, item := range l.items {
			if item.frozen {
				remaining -= item.target + item.outerExtra
			} else {
				remaining -= item.baseSize + item.outerExtra
				unfrozenFactors += item.flexFactor
			}
			if i > 0 {
				remaining -= mainGap
			}
		}
		if unfrozenFactors < 1 {
			initialFree *= unfrozenFactors
		}
		if math.IsInf(initialFree, 1) {
			initialFree = maxSizeFloat
		}
		if math.IsInf(remaining, 1) {
			remaining = maxSizeFloat
		}
		if magnitude(initialFree) < magnitude(remaining) {
			remaining = initialFree
		}

		// 9.7.5.c: distribute the free space in proportion to the factors.
		if remaining == 0 {
			for _, item := range l.items {
				if !item.frozen {
					item.target = item.baseSize
				}
			}
		} else {
			scaledShrinkSum, growSum := 0.0, 0.0
			for _, item := range l.items {
				if item.frozen {
					continue
				}
				item.scaledShrink = item.baseSize * float64(item.box.Base().Style.FlexShrink())
				scaledShrinkSum += item.scaledShrink
				growSum += float64(item.box.Base().Style.FlexGrow())
			}
			for _, item := range l.items {
				if item.frozen {
					continue
				}
				if grow {
					ratio := float64(item.box.Base().Style.FlexGrow()) / growSum
					item.target = item.baseSize + remaining*ratio
				} else if scaledShrinkSum == 0 {
					item.target = item.baseSize
				} else {
					item.target = item.baseSize + remaining*item.scaledShrink/scaledShrinkSum
				}
				// The width limits apply whatever the direction of the
				// container.
				item.target = preferredMinMax(item.box, item.target)
			}
		}

		// 9.7.5.d: fix the min and max violations.
		for _, item := range l.items {
			item.adjustment = 0
			if item.frozen {
				continue
			}
			cbase := item.box.Base()
			minSize := axisMin(cbase, row).Or(0)
			maxSize := axisMax(cbase, row).Or(math.Inf(1))
			minSize = firstMax(minSize, firstMin(item.target, maxSize))
			if item.target < minSize {
				item.adjustment = minSize - item.target
				item.target = minSize
			}
		}

		// 9.7.5.e: freeze the over-flexed items.
		adjustments := 0.0
		for _, item := range l.items {
			adjustments += item.adjustment
		}
		for _, item := range l.items {
			switch {
			case adjustments == 0:
				item.frozen = true
			case adjustments > 0 && item.adjustment > 0:
				item.frozen = true
			case adjustments < 0 && item.adjustment < 0:
				item.frozen = true
			}
		}
	}

	// 9.7.6: the used main size is the target main size.
	for _, item := range l.items {
		*axisSize(item.box.Base(), row) = units.F(item.target)
	}
}

// maxSizeFloat stands for an infinite free space in the magnitude checks of
// CSS Flexbox 1 §9.7 when the free space is unbounded.
const maxSizeFloat = math.MaxInt64

// magnitude returns the order of magnitude of a free space, as the integer
// part of its base-10 logarithm; a space that is not positive has none.
func magnitude(space float64) float64 {
	if space > 0 {
		return math.Trunc(math.Log10(space))
	}
	return math.Inf(-1)
}

func allFrozen(items []*flexItem) bool {
	for _, item := range items {
		if !item.frozen {
			return false
		}
	}
	return true
}

// flexInlineBaseline returns the baseline of an inline flex container, from
// its first line for a row and from its first in-flow child for a column.
func flexInlineBaseline(box boxes.Box, row bool, lines []*flexLine) *float64 {
	var baseline float64
	if row {
		if len(lines) != 0 {
			baseline = lines[0].lowerBaseline
		}
		return &baseline
	}
	for _, child := range boxes.ChildrenOf(box) {
		if child.IsInNormalFlow() {
			if found := findInFlowBaseline(child, false); found != nil {
				baseline = *found
			}
			break
		}
	}
	return &baseline
}

// flexAvailableSpace returns the space that the items of a container have
// along an axis: the size of the container when it is definite, or the size
// of its containing block less the margins, padding and borders otherwise
// (CSS Flexbox 1 §9.2 step 2).
func flexAvailableSpace(b *boxes.BoxFields, cb containingBlock, horizontal bool, marginLeft, marginRight, paddingBorderX float64) float64 {
	if size := axisSize(b, horizontal); !size.Auto {
		return size.V
	}
	if !horizontal {
		return math.Inf(1)
	}
	return cb.Width.V - marginLeft - marginRight - paddingBorderX
}

// flexGap resolves a row-gap or column-gap along an axis of the container,
// whose size resolves percentages (CSS Box Alignment 3 §8).
func flexGap(gap props.Length, size units.MaybeFloat) float64 {
	switch {
	case gap.IsKeyword():
		return 0
	case gap.Dimension.Unit == "%":
		if size.Auto {
			return 0
		}
		return gap.Dimension.Value / 100 * size.V
	}
	return gap.Dimension.Value
}

// intrinsicGap is the gap that counts in the intrinsic sizes of a flex
// container, where percentages and math functions count as zero (CSS
// Flexbox 1 §9.9).
func intrinsicGap(gap props.Length) float64 {
	if gap.IsKeyword() || gap.Calc != nil || gap.Dimension.Unit == "%" {
		return 0
	}
	return gap.Dimension.Value
}

// flexMinContentWidth is the min-content width of a flex container: the sum
// of the min-content widths of a single row, or the widest item otherwise
// (CSS Flexbox 1 §9.9).
func flexMinContentWidth(ctx *Context, box boxes.Box, outer bool) float64 {
	var widths []float64
	for _, child := range boxes.ChildrenOf(box) {
		if child.Base().IsFlexItem {
			widths = append(widths, minContentWidth(ctx, child, true))
		}
	}
	if len(widths) == 0 {
		return adjustIntrinsicWidth(box, outer, 0, true, true)
	}
	style := box.Base().Style
	if strings.HasPrefix(string(style.FlexDirection()), "row") && style.FlexWrap() == "nowrap" {
		gaps := float64(len(widths)-1) * intrinsicGap(style.ColumnGap())
		return adjustIntrinsicWidth(box, outer, sumOf(widths), true, true) + gaps
	}
	return adjustIntrinsicWidth(box, outer, maxOf(widths), true, true)
}

// flexMaxContentWidth is the max-content width of a flex container: the sum
// of the max-content widths of a row, or the widest item otherwise (CSS
// Flexbox 1 §9.9).
func flexMaxContentWidth(ctx *Context, box boxes.Box, outer bool) float64 {
	var widths []float64
	for _, child := range boxes.ChildrenOf(box) {
		if child.Base().IsFlexItem {
			widths = append(widths, maxContentWidth(ctx, child, true))
		}
	}
	if len(widths) == 0 {
		return adjustIntrinsicWidth(box, outer, 0, true, true)
	}
	style := box.Base().Style
	if strings.HasPrefix(string(style.FlexDirection()), "row") {
		gaps := float64(len(widths)-1) * intrinsicGap(style.ColumnGap())
		return adjustIntrinsicWidth(box, outer, sumOf(widths), true, true) + gaps
	}
	return adjustIntrinsicWidth(box, outer, maxOf(widths), true, true)
}

func sumOf(values []float64) float64 {
	total := 0.0
	for _, v := range values {
		total += v
	}
	return total
}

func maxOf(values []float64) float64 {
	result := math.Inf(-1)
	for _, v := range values {
		result = firstMax(result, v)
	}
	return result
}

// styleOverride is a computed value that a probe sees in place of the one of
// the box.
type styleOverride struct {
	id    props.PropID
	value props.Value
}

// styledCopy returns a copy of box whose style has the given computed values,
// so that a probe can be measured without changing the box.
func styledCopy(box boxes.Box, overrides ...styleOverride) boxes.Box {
	probe := box.Copy()
	style := box.Base().Style.Copy()
	for _, o := range overrides {
		style.Set(o.id, o.value)
	}
	probe.Base().Style = style
	return probe
}

// replaceNormal returns the keywords of an alignment property, where normal
// stands for value.
func replaceNormal(keywords props.Keywords, value string) props.Keywords {
	if anyKeyword(keywords, "normal") {
		return props.Keywords{props.Keyword(value)}
	}
	return keywords
}

// resolveSelf returns the alignment of an item along the cross axis, where
// normal is stretch and auto is the align-items of the container.
func resolveSelf(alignSelf, alignItems props.Keywords) props.Keywords {
	switch {
	case anyKeyword(alignSelf, "normal"):
		return props.Keywords{"stretch"}
	case anyKeyword(alignSelf, "auto"):
		return alignItems
	}
	return alignSelf
}

func anyKeyword(keywords props.Keywords, names ...string) bool {
	for _, kw := range keywords {
		if slices.Contains(names, string(kw)) {
			return true
		}
	}
	return false
}

// nonZero reports whether a dimension is a number other than zero.
func nonZero(m units.MaybeFloat) bool { return !m.Auto && m.V != 0 }

// singleKey returns the only child index of a resume point.
func singleKey(resume ResumeAt) (int, bool) {
	index, _, ok := onlyResume(resume)
	return index, ok
}

// axisSize returns the width or the height of a box.
func axisSize(b *boxes.BoxFields, horizontal bool) *units.MaybeFloat {
	if horizontal {
		return &b.Width
	}
	return &b.Height
}

func axisMin(b *boxes.BoxFields, horizontal bool) *units.MaybeFloat {
	if horizontal {
		return &b.MinWidth
	}
	return &b.MinHeight
}

func axisMax(b *boxes.BoxFields, horizontal bool) *units.MaybeFloat {
	if horizontal {
		return &b.MaxWidth
	}
	return &b.MaxHeight
}

// axisMargins returns the start and end margins of a box along an axis.
func axisMargins(b *boxes.BoxFields, horizontal bool) (start, end *units.MaybeFloat) {
	if horizontal {
		return &b.MarginLeft, &b.MarginRight
	}
	return &b.MarginTop, &b.MarginBottom
}

func axisPosition(b *boxes.BoxFields, horizontal bool) *float64 {
	if horizontal {
		return &b.PositionX
	}
	return &b.PositionY
}

// axisBorderBox returns the size of the border box of a box along an axis.
func axisBorderBox(b *boxes.BoxFields, horizontal bool) float64 {
	if horizontal {
		return b.BorderWidth()
	}
	return b.BorderHeight()
}

// axisMarginBox returns the size of the margin box of a box along an axis.
func axisMarginBox(b *boxes.BoxFields, horizontal bool) float64 {
	if horizontal {
		return b.MarginWidth()
	}
	return b.MarginHeight()
}

// axisPaddingBorder returns the padding and border of a box along an axis.
func axisPaddingBorder(b *boxes.BoxFields, horizontal bool) float64 {
	if horizontal {
		return b.PaddingLeft + b.PaddingRight + b.BorderLeftWidth + b.BorderRightWidth
	}
	return b.PaddingTop + b.PaddingBottom + b.BorderTopWidth + b.BorderBottomWidth
}

// styleAxisSize returns the specified width or height of a style.
func styleAxisSize(style *computed.Style, horizontal bool) props.Length {
	if horizontal {
		return style.Width()
	}
	return style.Height()
}

// styleAxisMargins returns the specified start and end margins of a style
// along an axis.
func styleAxisMargins(style *computed.Style, horizontal bool) (start, end props.Length) {
	if horizontal {
		return style.MarginLeft(), style.MarginRight()
	}
	return style.MarginTop(), style.MarginBottom()
}

// flexBlockFragment lays out the fragment of a flex container that
// continues on a new page as a block, see blockFragment. The continuation
// of a flex container is the one of a block when its items are in the
// order of its children, which a reversed column or the order property
// change; such a container is always laid out as a flex container.
func flexBlockFragment(ctx *Context, box, containing boxes.Box, opts blockOptions) (BlockResult, bool) {
	if opts.SkipStack == nil {
		return BlockResult{}, false
	}
	block, ok := asBlock(box)
	if !ok {
		return BlockResult{}, false
	}
	children := boxes.ChildrenOf(box)
	skip := func() (ResumeAt, bool) {
		style := box.Base().Style
		if style.FlexDirection() == "column-reverse" {
			return nil, false
		}
		for _, child := range children {
			if child.Base().Style.Order() != children[0].Base().Style.Order() {
				return nil, false
			}
		}
		return opts.SkipStack, true
	}
	remaining := len(children)
	if index, _, ok := onlyResume(opts.SkipStack); ok && index >= 0 {
		remaining = max(0, len(children)-index)
	}
	return blockFragment(ctx, block, containing, opts, remaining, skip)
}
