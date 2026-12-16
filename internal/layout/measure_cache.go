package layout

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// Flex and grid containers lay their items out several times to measure
// them before the layout that is kept: the rows of a grid lay out each item,
// a flex container lays out each item for its minimum size, its base size
// and its hypothetical cross size, and the items that are flex or grid
// containers do the same to theirs. Nested containers repeat the same
// measures many times. The measure cache keeps, for the current pass of the
// layout, the numbers that these measures return, so that a measure made
// again with the same inputs is not laid out again.
//
// Only measures that cannot be split across pages are kept: they have an
// infinite space below them and start from the beginning of their box. The
// boxes measured must not depend on, or change, anything outside of them
// (see measureSafe), and the key holds everything else that a layout reads:
// the used values of the box, its containing block, the options of the
// layout and the state of the context.
//
// The deep copies that grids measure keep the box they were copied from as
// their identity (see deepCopyMeasured), so that the measures of the copies
// of an item are shared with the item itself.
//
// A measure reused counts the work of the flex and grid containers that it
// made against the limit of that work again, so that the limit is reached
// where it would be without the cache. The measures stay for the whole pass,
// since a container is laid out again for each page it is on; the copies and
// the content widths, which may hold boxes that layout made, are dropped at
// the end of each outermost container (see endContainer).

// maxMeasureEntries bounds each map of the measure cache. The keys keep the
// boxes measured alive, so a document measuring more than that starts over.
// It is a variable only so that tests can lower it.
var maxMeasureEntries = 1 << 14

// measureKind is the measure that a cache entry holds.
type measureKind uint8

const (
	// measureFlexMinHeight is the content height of a flex item for its
	// automatic minimum height.
	measureFlexMinHeight measureKind = iota
	// measureFlexBasis is the content-based flex base size of an item of a
	// column flex container.
	measureFlexBasis
	// measureFlexCross is the hypothetical cross size of a flex item.
	measureFlexCross
	// measureGridRow is the height of a grid item in a row being sized.
	measureGridRow
)

// The numbers of a measure key are kept as the bits of their values, and
// its flags in a few bits, to keep the keys small: they are compared
// exactly, and a document keeps thousands of them.
const (
	// The numbers of a key: the used values of the box measured, then the
	// size of its containing block. Auto lengths have their bit in autos.
	keyPositionX = iota
	keyPositionY
	keyWidth
	keyHeight
	keyMinWidth
	keyMaxWidth
	keyMinHeight
	keyMaxHeight
	keyMarginTop
	keyMarginRight
	keyMarginBottom
	keyMarginLeft
	keyPaddingTop
	keyPaddingRight
	keyPaddingBottom
	keyPaddingLeft
	keyBorderTop
	keyBorderRight
	keyBorderBottom
	keyBorderLeft
	keyContainingWidth
	keyContainingHeight
	keyNumbers
)

// The flags of a key.
const (
	keyFlexItem uint16 = 1 << iota
	keyGridItem
	keyNotFloated
	keyContainingRTL
	keyContainingRoot
	keyPageIsEmpty
	keyLaterPage
	keyForcedBreak
	keyInColumn
	keyDiscard
)

// measureKey is what a measure depends on: the box, the used values that
// its layout may read, its containing block, the options of the layout and
// the state of the context.
type measureKey struct {
	origin  boxes.Box
	style   *computed.Style
	numbers [keyNumbers]uint64
	// autos has a bit for each number that is an auto length.
	autos uint32
	flags uint16
	kind  measureKind
	// depth is the number of flex and grid containers around the measure and
	// levels the number of them laid out as such.
	depth, levels int32
}

// setLength sets a number of the key to a length that may be auto.
func (k *measureKey) setLength(i int, length units.MaybeFloat) {
	k.numbers[i] = math.Float64bits(length.V)
	if length.Auto {
		k.autos |= 1 << i
	}
}

// setFlag sets a flag of the key when set is true.
func (k *measureKey) setFlag(flag uint16, set bool) {
	if set {
		k.flags |= flag
	}
}

// measureResult is what a measure returns: whether it made a box, and up to
// four numbers whose meaning depends on its kind. made is the work that the
// measure counted against its outermost flex or grid container, counted
// again when it is reused.
type measureResult struct {
	laid       bool
	hasBase    bool
	a, b, c, d float64
	made       int
}

// measureCache holds the measures of the current pass of the layout.
type measureCache struct {
	// disabled turns the cache off, for tests that compare the layouts made
	// with and without it.
	disabled bool
	results  map[measureKey]measureResult
	// origins are the boxes that deep copies were made from.
	origins map[boxes.Box]boxes.Box
	// safe tells, for the boxes checked, whether measures of them can be
	// kept (see measureSafe).
	safe map[boxes.Box]bool
	// widths are the content widths of block and flex containers.
	widths map[widthKey]float64
	// watch, when set by tests, is called each time an entry is added.
	watch func(m *measureCache)
}

// widthKey identifies a content width of a box.
type widthKey struct {
	origin         boxes.Box
	style          *computed.Style
	outer, minimum bool
}

// forget empties the cache.
func (m *measureCache) forget() {
	clear(m.results)
	clear(m.origins)
	clear(m.safe)
	clear(m.widths)
}

// endContainer empties the parts of the cache that hold the boxes that
// layout makes, at the end of the layout of an outermost flex or grid
// container: the copies of its items, and the laid out boxes whose content
// widths are asked for too. Keeping them would keep these boxes for the
// whole document. The measures stay: they are keyed by the boxes of the
// document, which the next layouts of the container copy again.
func (m *measureCache) endContainer() {
	clear(m.origins)
	clear(m.safe)
	clear(m.widths)
}

// originOf returns the box that box was deep copied from for a measure, or
// box itself.
func (m *measureCache) originOf(box boxes.Box) boxes.Box {
	if origin, ok := m.origins[box]; ok {
		return origin
	}
	return box
}

// deepCopyMeasured returns a deep copy of box, remembering the boxes that
// each of its boxes was copied from.
func deepCopyMeasured(ctx *Context, box boxes.Box) boxes.Box {
	c := box.DeepCopy()
	m := &ctx.measures
	if m.disabled {
		return c
	}
	if m.origins == nil {
		m.origins = make(map[boxes.Box]boxes.Box)
	}
	var remember func(copied, original boxes.Box)
	remember = func(copied, original boxes.Box) {
		if len(m.origins) >= maxMeasureEntries {
			// The keys of the other maps may hold copies whose origin is
			// forgotten: start over with all of them.
			m.forget()
		}
		m.origins[copied] = m.originOf(original)
		if m.watch != nil {
			m.watch(m)
		}
		originals := boxes.ChildrenOf(original)
		for i, child := range boxes.ChildrenOf(copied) {
			if i < len(originals) {
				remember(child, originals[i])
			}
		}
	}
	remember(c, box)
	return c
}

// measureSafe tells whether the measures of box can be kept: nothing in it
// depends on the page it is laid out on or on the floats around it, nor
// leaves something outside the box when it is laid out.
func measureSafe(ctx *Context, box boxes.Box) bool {
	m := &ctx.measures
	origin := m.originOf(box)
	if safe, ok := m.safe[origin]; ok {
		return safe
	}
	safe := true
	b := box.Base()
	switch {
	case b.IsFloated(), b.IsAbsolutelyPositioned(), b.IsRunning(), b.IsNote(), b.IsFootnote(),
		b.Footnote() != nil, b.MissingLinkBox() != nil, b.IsLeader, b.ForceFragmentation,
		b.CollapsedBordersResolved, b.FirstLetterStyle() != nil, b.FirstLineStyle() != nil:
		safe = false
	case b.Style != nil && isMultiColumn(b):
		safe = false
	default:
		for _, child := range boxes.ChildrenOf(box) {
			if !measureSafe(ctx, child) {
				safe = false
				break
			}
		}
	}
	if m.safe == nil {
		m.safe = make(map[boxes.Box]bool)
	} else if len(m.safe) >= maxMeasureEntries {
		clear(m.safe)
	}
	m.safe[origin] = safe
	if m.watch != nil {
		m.watch(m)
	}
	return safe
}

// measureKeyOf returns the key of a measure of box laid out in containing,
// and false when the measure cannot be kept. skip is where the layout
// resumes in the box and bottomSpace the space it keeps below it.
func measureKeyOf(ctx *Context, kind measureKind, box, containing boxes.Box, skip ResumeAt, bottomSpace float64, opts blockOptions) (measureKey, bool) {
	m := &ctx.measures
	if m.disabled || ctx.err != nil || len(skip) != 0 || !math.IsInf(bottomSpace, -1) ||
		ctx.flexGridWork == nil || len(excludedShapes(ctx)) != 0 || !measureSafe(ctx, box) {
		return measureKey{}, false
	}
	b, cb := box.Base(), containing.Base()
	direction := cb.Style.Direction()
	if direction != "ltr" && direction != "rtl" {
		return measureKey{}, false
	}
	cbHeight := cb.Height
	if !heightOfContainingBlockRead(ctx, box) {
		// Any height stands for all of them.
		cbHeight = units.F(0)
	}
	cbWidth := cb.Width
	if !widthOfContainingBlockRead(ctx, box, direction, kind == measureFlexMinHeight) {
		cbWidth = units.F(0)
	}
	key := measureKey{
		origin: m.originOf(box),
		style:  b.Style,
		kind:   kind,
		depth:  int32(flexGridDepth(ctx)),
		levels: int32(ctx.flexGridWork.levels),
	}
	for i, value := range [...]float64{
		keyPositionX: b.PositionX, keyPositionY: b.PositionY,
		keyPaddingTop: b.PaddingTop, keyPaddingRight: b.PaddingRight,
		keyPaddingBottom: b.PaddingBottom, keyPaddingLeft: b.PaddingLeft,
		keyBorderTop: b.BorderTopWidth, keyBorderRight: b.BorderRightWidth,
		keyBorderBottom: b.BorderBottomWidth, keyBorderLeft: b.BorderLeftWidth,
	} {
		key.numbers[i] = math.Float64bits(value)
	}
	key.setLength(keyWidth, b.Width)
	key.setLength(keyHeight, b.Height)
	key.setLength(keyMinWidth, b.MinWidth)
	key.setLength(keyMaxWidth, b.MaxWidth)
	key.setLength(keyMinHeight, b.MinHeight)
	key.setLength(keyMaxHeight, b.MaxHeight)
	key.setLength(keyMarginTop, b.MarginTop)
	key.setLength(keyMarginRight, b.MarginRight)
	key.setLength(keyMarginBottom, b.MarginBottom)
	key.setLength(keyMarginLeft, b.MarginLeft)
	key.setLength(keyContainingWidth, cbWidth)
	key.setLength(keyContainingHeight, cbHeight)
	key.setFlag(keyFlexItem, b.IsFlexItem)
	key.setFlag(keyGridItem, b.IsGridItem)
	key.setFlag(keyNotFloated, b.NotFloated)
	key.setFlag(keyContainingRTL, direction == "rtl")
	key.setFlag(keyContainingRoot, cb.IsForRootElement)
	key.setFlag(keyPageIsEmpty, opts.PageIsEmpty)
	key.setFlag(keyLaterPage, ctx.CurrentPage > 1)
	key.setFlag(keyForcedBreak, ctx.ForcedBreak)
	key.setFlag(keyInColumn, ctx.InColumn)
	key.setFlag(keyDiscard, opts.Discard)
	return key, true
}

// heightOfContainingBlockRead tells whether the layout of box may read the
// height of its containing block. A block or flex container of horizontal
// text reads it only for the percentages of its height, its minimum and
// maximum heights and its top and bottom offsets: its margins and paddings
// refer to the width, and its content refers to the box itself.
func heightOfContainingBlockRead(ctx *Context, box boxes.Box) bool {
	b := box.Base()
	if ctx.frame.Vertical() || b.IsTableWrapper || (box.Kind() != boxes.KindBlock && box.Kind() != boxes.KindFlex) {
		return true
	}
	for _, id := range [...]props.PropID{props.PropHeight, props.PropMinHeight, props.PropMaxHeight, props.PropTop, props.PropBottom} {
		if length := lengthOf(b.Style, id); length.Calc != nil || (!length.IsKeyword() && length.Dimension.Unit == "%") {
			return true
		}
	}
	return false
}

// widthOfContainingBlockRead tells whether the layout of box may read the
// width of its containing block. A block or flex container of horizontal
// left-to-right text whose width is a length, and whose minimum and maximum
// widths, horizontal margins, paddings and offsets are lengths too, has the
// same used values in any containing block: an over-constrained width keeps
// its margins, and its content refers to the box itself. maxContent tells
// that the measure gives an automatic width the max-content width.
func widthOfContainingBlockRead(ctx *Context, box boxes.Box, direction props.Keyword, maxContent bool) bool {
	b := box.Base()
	if ctx.frame.Vertical() || direction != "ltr" || b.IsTableWrapper || (box.Kind() != boxes.KindBlock && box.Kind() != boxes.KindFlex) {
		return true
	}
	length := func(id props.PropID) props.Length { return lengthOf(b.Style, id) }
	plain := func(l props.Length) bool { return !l.IsKeyword() && l.Calc == nil && l.Dimension.Unit != "%" }
	if width := length(props.PropWidth); !plain(width) && !(maxContent && width.IsAuto()) {
		return true
	}
	if minimum := length(props.PropMinWidth); !plain(minimum) && !minimum.IsAuto() {
		return true
	}
	if maximum := length(props.PropMaxWidth); !plain(maximum) && maximum.Keyword != "none" {
		return true
	}
	for _, id := range [...]props.PropID{props.PropMarginLeft, props.PropMarginRight, props.PropPaddingLeft, props.PropPaddingRight} {
		if !plain(length(id)) {
			return true
		}
	}
	if b.Style.Position().Keyword != "static" {
		for _, id := range [...]props.PropID{props.PropLeft, props.PropRight} {
			if l := length(id); !plain(l) && !l.IsAuto() {
				return true
			}
		}
	}
	return false
}

// cachedMeasure returns the result of measure for key, measuring it once.
// The work it counts against its outermost flex or grid container is
// counted again each time it is reused, so that the limit of this work is
// reached as it would be without the cache.
func cachedMeasure(ctx *Context, key measureKey, ok bool, measure func() measureResult) measureResult {
	if !ok {
		return measure()
	}
	m := &ctx.measures
	count := ctx.flexGridWork
	if result, found := m.results[key]; found && count.made+result.made <= count.limit {
		count.made += result.made
		return result
	}
	before := count.made
	result := measure()
	if ctx.err != nil || ctx.flexGridWork != count || count.made > count.limit {
		return result
	}
	result.made = count.made - before
	if m.results == nil {
		m.results = make(map[measureKey]measureResult)
	} else if len(m.results) >= maxMeasureEntries {
		clear(m.results)
	}
	m.results[key] = result
	if m.watch != nil {
		m.watch(m)
	}
	return result
}

// cachedContentWidth returns the content width of a block or flex container
// computed by measure, measuring it once per pass of the layout.
func cachedContentWidth(ctx *Context, box boxes.Box, outer, minimum bool, measure func() float64) float64 {
	m := &ctx.measures
	if m.disabled || ctx.flexGridWork == nil || !measureSafe(ctx, box) {
		return measure()
	}
	key := widthKey{m.originOf(box), box.Base().Style, outer, minimum}
	if width, ok := m.widths[key]; ok {
		return width
	}
	width := measure()
	if m.widths == nil {
		m.widths = make(map[widthKey]float64)
	} else if len(m.widths) >= maxMeasureEntries {
		clear(m.widths)
	}
	m.widths[key] = width
	if m.watch != nil {
		m.watch(m)
	}
	return width
}
