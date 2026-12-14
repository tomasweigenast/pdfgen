package draw

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// maxPDFReal is the largest magnitude of a real that PDF readers accept (ISO
// 32000-2 Annex C).
const maxPDFReal = 3.4e38

var noEllipsis = props.KeywordOrString{Keyword: "none"}

// DrawPage paints a laid-out page on s, whose origin is the top-left corner
// of the page and whose unit is the CSS pixel.
func DrawPage(s *stream.Stream, page *boxes.PageBox) {
	ctx := FromPage(page)
	// Groups find the page from the space it is drawn in.
	s.SetPageSpace()

	drawBackground(s, ctx.Box.Base().Background, false)
	setMaskBorder(s, page)
	drawBackground(s, page.CanvasBackground, false)
	drawBorder(s, page)
	drawStackingContext(s, ctx)
	// Marks are last so that overflowing content cannot hide them.
	if bleed := page.Bleed(); bleed != (boxes.Sides{}) {
		if marks := page.Style.Marks(); len(marks) > 0 {
			drawPageMarks(s, page.BleedArea(), bleed, marks)
		}
	}
}

// drawStackingContext paints a stacking context in the order of CSS 2.1
// Appendix E. Step 1 is done by DrawPage.
func drawStackingContext(s *stream.Stream, ctx *StackingContext) {
	s.PushState()
	defer s.PopState()

	box := ctx.Box
	base := box.Base()
	style := base.Style

	// The overflow of the root element applies to the viewport.
	if base.IsForRootElement {
		clipOverflow(s, ctx.Page.Style, ctx.Page.RoundedPaddingBox())
	}
	if box.IsAbsolutelyPositioned() {
		clipToClipProperty(s, box)
	}

	// A transform that cannot be applied hides the box, like one without an
	// inverse (CSS Transforms 1 §2).
	if m := base.TransformationMatrix(); m != nil && !usableTransform(*m, s.CTM()) {
		return
	}

	out := s
	opacity := float64(style.Opacity())
	filterOpacity, filters, repeats, mask := effects(s, ctx)
	opacity *= filterOpacity
	effect := filterOpacity < 1 || len(filters) > 0 || mask != nil
	var x, y, width, height float64
	// local holds the filtered element in its own space, where the filter
	// applies before the transform (CSS Transforms 1 §6); nil when the
	// filter applies in the space of s.
	var local *stream.Stream
	var lx, ly, lwidth, lheight float64
	m := base.TransformationMatrix()
	if effect {
		x, y, width, height = s.PageBounds()
		if len(filters) > 0 && m != nil {
			local = s.AddGroup(x, y, width, height)
			local.Transform(m.Values())
			lx, ly, lwidth, lheight = local.PageBounds()
			if !(max(math.Abs(lx), math.Abs(ly), math.Abs(lx+lwidth), math.Abs(ly+lheight)) <= maxLocalBounds) {
				// The page is too large in the space of the element, for
				// a transform that shrinks it a lot: the filter applies in
				// the space of s.
				local = nil
			}
		}
		if local != nil {
			out = local.AddGroup(lx, ly, lwidth, lheight)
		} else {
			out = s.AddGroup(x, y, width, height)
		}
		out.Repeat(repeats)
	} else if opacity < 1 {
		r := s.PageRectangle
		out = s.AddGroup(r[0], r[1], r[2], r[3])
	}

	if m != nil && local == nil {
		out.Transform(m.Values())
	}

	// Step 2.
	switch box.Kind() {
	case boxes.KindBlock, boxes.KindTableCaption, boxes.KindFootnoteArea,
		boxes.KindMargin, boxes.KindInlineBlock, boxes.KindTableCell,
		boxes.KindFlex, boxes.KindInlineFlex, boxes.KindGrid, boxes.KindInlineGrid,
		boxes.KindBlockReplaced, boxes.KindInlineReplaced:
		setMaskBorder(out, box)
		drawBackground(out, base.Background, true)
		drawBorder(out, box)
	}

	out.PushState()
	// The page box is not clipped, its overflow applies to the viewport. The
	// border and the background are painted outside of the clip.
	if box.Kind() != boxes.KindPage {
		clipOverflow(out, style, box.RoundedPaddingBox())
	}

	for _, c := range ctx.NegativeZ { // Step 3.
		drawStackingContext(out, c)
	}
	for _, block := range ctx.BlockLevelBoxes { // Step 4.
		setMaskBorder(out, block)
		if _, ok := block.(boxes.TableLike); ok {
			drawTable(out, block)
		} else {
			drawBackground(out, block.Base().Background, true)
			drawBorder(out, block)
		}
	}
	for _, c := range ctx.FloatContexts { // Step 5.
		drawStackingContext(out, c)
	}
	if box.Kind() == boxes.KindInline { // Step 6.
		drawInlineLevel(out, box, 0, "clip", noEllipsis)
	}
	// Step 7.
	drawBlockLevel(out, []BlockEntry{{Box: box, Children: ctx.BlocksAndCells}})
	for _, c := range ctx.ZeroZ { // Step 8.
		drawStackingContext(out, c)
	}
	for _, c := range ctx.PositiveZ { // Step 9.
		drawStackingContext(out, c)
	}
	out.PopState()

	drawOutline(out, box) // Step 10.

	if out != s {
		painted := out
		if local != nil {
			painted = drawFilters(local, out, filters, style, lx, ly, lwidth, lheight)
			local.DrawXObject(painted.ID())
			painted = local
		} else if len(filters) > 0 {
			painted = drawFilters(s, out, filters, style, x, y, width, height)
		}
		s.PushState()
		if mask != nil {
			applyMask(s, mask, base.TransformationMatrix(), x, y, width, height)
			if opacity < 1 {
				setGroupAlpha(s, opacity)
			}
		} else {
			both := true
			s.SetAlpha(opacity, true, &both)
		}
		s.DrawXObject(painted.ID())
		s.PopState()
	}
}

// maxLocalBounds bounds the coordinates of the page in the space of a
// transformed element where its filter applies; readers reject larger
// bounding boxes.
const maxLocalBounds = 1 << 24

// usableTransform reports whether m can be concatenated to ctm: it has an
// inverse, and neither it nor the result has a coefficient that is not a
// number or that PDF readers cannot read. Nested scales that are fine one by
// one can overflow together.
func usableTransform(m, ctm matrix.Matrix) bool {
	if det := m.Determinant(); det == 0 || !finite(det) {
		return false
	}
	for _, mm := range [...]matrix.Matrix{m, m.Mul(ctm)} {
		a, b, c, d, e, f := mm.Values()
		for _, v := range [...]float64{a, b, c, d, e, f} {
			// The negation also rejects a NaN.
			if !(math.Abs(v) <= maxPDFReal) {
				return false
			}
		}
	}
	return true
}

// clipToClipProperty restricts the painting of an absolutely positioned box
// to the rectangle of its clip property. The second and fourth values are the
// left and right edges, and auto stands for the border box edge.
func clipToClipProperty(s *stream.Stream, box boxes.Box) {
	clip := box.Base().Style.Clip()
	if len(clip) != 4 {
		return
	}
	edge := func(i int, auto float64) float64 {
		if clip[i].Keyword == "auto" {
			return auto
		}
		return clip[i].Dimension.Value
	}
	top := edge(0, 0)
	left := edge(1, 0)
	bottom := edge(2, box.BorderHeight())
	right := edge(3, box.BorderWidth())
	if !finite(top, left, bottom, right) {
		return
	}
	s.Rectangle(box.BorderBoxX()+left, box.BorderBoxY()+top, right-left, bottom-top)
	s.Clip(false)
	s.EndPath()
}

// drawInlineLevel paints an inline-level box and its descendants. offsetX
// moves the text of the line, when it is aligned by the line box.
func drawInlineLevel(s *stream.Stream, box boxes.Box, offsetX float64,
	textOverflow props.Keyword, blockEllipsis props.KeywordOrString) {
	if cb, ok := box.(*contextBox); ok {
		drawStackingContext(s, cb.context)
		return
	}

	base := box.Base()
	setMaskBorder(s, box)
	drawBackground(s, base.Background, true)
	drawBorder(s, box)

	switch box.Kind() {
	case boxes.KindInline, boxes.KindLine:
		if line, ok := box.(*boxes.LineBox); ok {
			textOverflow = line.TextOverflow
			blockEllipsis = line.BlockEllipsis
			if blockEllipsis == (props.KeywordOrString{}) {
				blockEllipsis = noEllipsis
			}
		}
		children := boxes.ChildrenOf(box)
		// The shadows of the text of the box are all painted under its
		// text (CSS Text Decoration 3 §4): the shadow of a text box does
		// not cover the text of the one before it.
		painters := make([]*textPainter, len(children))
		for i, child := range children {
			if text, ok := child.(*boxes.TextBox); ok {
				ellipsis := noEllipsis
				if i == len(children)-1 {
					ellipsis = blockEllipsis
				}
				childOffset := offsetX + child.Base().PositionX - base.PositionX
				painters[i] = newTextPainter(s, text, childOffset, textOverflow, ellipsis)
				if painters[i] != nil {
					painters[i].drawShadows()
				}
			}
		}
		for i, child := range children {
			ellipsis := noEllipsis
			if i == len(children)-1 {
				ellipsis = blockEllipsis
			}
			childOffset := offsetX
			if _, ok := child.(*contextBox); !ok {
				childOffset += child.Base().PositionX - base.PositionX
			}
			if text, ok := child.(*boxes.TextBox); ok {
				emphasis := painters[i].drawText(func(fn func()) {
					s.Marked(text, "Span", fn)
				})
				if emphasis != nil {
					// The marks are artifacts, which cannot be inside the
					// marked content of the text.
					emphasis()
				}
			} else {
				drawInlineLevel(s, child, childOffset, textOverflow, ellipsis)
			}
		}
	case boxes.KindInlineReplaced:
		s.Marked(box, "Figure", func() { drawReplaced(s, box.(boxes.Replaced)) })
	case boxes.KindText:
		// List markers are text boxes outside of a line.
		if emphasis := drawText(s, box.(*boxes.TextBox), offsetX, textOverflow, noEllipsis, nil); emphasis != nil {
			emphasis()
		}
	}
}

// drawBlockLevel paints the inline content and the replaced content of the
// blocks and cells of a stacking context, in tree order.
func drawBlockLevel(s *stream.Stream, entries []BlockEntry) {
	for _, e := range entries {
		if r, ok := e.Box.(boxes.Replaced); ok {
			s.Marked(e.Box, "Figure", func() { drawReplaced(s, r) })
		} else if children := boxes.ChildrenOf(e.Box); len(children) > 0 {
			if _, ok := children[len(children)-1].(*boxes.LineBox); ok {
				for _, child := range children {
					drawInlineLevel(s, child, 0, "clip", noEllipsis)
				}
			}
		}
		drawBlockLevel(s, e.Children)
	}
}
