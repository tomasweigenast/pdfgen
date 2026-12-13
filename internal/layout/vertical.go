package layout

import (
	"math"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/units"
)

// A document whose root element has a vertical writing mode (CSS Writing
// Modes 4 §3.1) is laid out in a frame: the page turned so that its lines
// are horizontal. The x axis of the frame is the inline axis, down the page,
// and its y axis the block axis, to the left of the page in vertical-rl and
// to its right in vertical-lr. The styles of the boxes give the values of
// the sides of the frame while it is in use (see computed.SetLayoutFrame),
// and text is shaped in vertical lines whose widths are lengths along the
// line, so the layout is the one of horizontal text. Once a page is laid
// out, physicalizePage moves its boxes to the page.
//
// Tables, flex and grid containers, multi-column containers, floats and
// running elements keep the horizontal layout: each of them is laid out
// apart, at the width of the page, and placed as an image (see
// islandImage).

// DrawIsland draws a box laid out apart, at the origin of s. page holds the
// masks of its boxes. The draw package sets it.
var DrawIsland func(s *stream.Stream, box boxes.Box, page *boxes.PageBox)

// documentFrame returns the writing mode of the frame that lays out root.
func documentFrame(root boxes.Box) computed.WritingMode {
	style := root.Base().Style
	if style == nil {
		return computed.HorizontalTB
	}
	return style.VerticalFlow()
}

// framizePage turns a page laid out on its own into the frame of mode.
func framizePage(page *boxes.PageBox, mode computed.WritingMode) {
	b := &page.BoxFields
	b.Width, b.Height = b.Height, b.Width
	b.MinWidth, b.MinHeight = b.MinHeight, b.MinWidth
	b.MaxWidth, b.MaxHeight = b.MaxHeight, b.MaxWidth
	// The inverse of the turn of physicalizeSides.
	f := sides{b.MarginTop, b.MarginRight, b.MarginBottom, b.MarginLeft}
	b.MarginTop, b.MarginRight, b.MarginBottom, b.MarginLeft = f.toFrame(mode)
	p := floatSides(b.PaddingTop, b.PaddingRight, b.PaddingBottom, b.PaddingLeft)
	p = sidesFrom(p.toFrame(mode))
	b.PaddingTop, b.PaddingRight, b.PaddingBottom, b.PaddingLeft = p.floats()
	w := floatSides(b.BorderTopWidth, b.BorderRightWidth, b.BorderBottomWidth, b.BorderLeftWidth)
	w = sidesFrom(w.toFrame(mode))
	b.BorderTopWidth, b.BorderRightWidth, b.BorderBottomWidth, b.BorderLeftWidth = w.floats()
}

// physicalizePage moves the boxes of a page laid out in the frame of mode to
// the page, the page included.
func physicalizePage(page *boxes.PageBox, mode computed.WritingMode) {
	// The page is at the origin, so its margin box spans the width of the
	// page in the block axis of the frame.
	width := page.MarginHeight()
	seen := make(map[*boxes.BoxFields]bool)
	for box := range boxes.Descendants(page, true) {
		b := box.Base()
		if seen[b] {
			continue
		}
		seen[b] = true
		physicalizeBox(b, mode, width)
	}
}

// physicalizeBox moves a box from the frame of mode to a page of the given
// width.
func physicalizeBox(b *boxes.BoxFields, mode computed.WritingMode, pageWidth float64) {
	x, y := b.PositionX, b.PositionY
	blockSize := b.MarginHeight()

	b.Width, b.Height = b.Height, b.Width
	b.MinWidth, b.MinHeight = b.MinHeight, b.MinWidth
	b.MaxWidth, b.MaxHeight = b.MaxHeight, b.MaxWidth
	m := sides{b.MarginTop, b.MarginRight, b.MarginBottom, b.MarginLeft}
	b.MarginTop, b.MarginRight, b.MarginBottom, b.MarginLeft = m.toPage(mode)
	o := sides{b.Top, b.Right, b.Bottom, b.Left}
	b.Top, b.Right, b.Bottom, b.Left = o.toPage(mode)
	p := floatSides(b.PaddingTop, b.PaddingRight, b.PaddingBottom, b.PaddingLeft)
	p = sidesFrom(p.toPage(mode))
	b.PaddingTop, b.PaddingRight, b.PaddingBottom, b.PaddingLeft = p.floats()
	w := floatSides(b.BorderTopWidth, b.BorderRightWidth, b.BorderBottomWidth, b.BorderLeftWidth)
	w = sidesFrom(w.toPage(mode))
	b.BorderTopWidth, b.BorderRightWidth, b.BorderBottomWidth, b.BorderLeftWidth = w.floats()

	removed := b.RemoveDecorationSides
	has := func(s boxes.DecorationSides) units.MaybeFloat {
		if removed.Has(s) {
			return units.F(1)
		}
		return units.F(0)
	}
	r := sides{has(boxes.SideTop), has(boxes.SideRight), has(boxes.SideBottom), has(boxes.SideLeft)}
	top, right, bottom, left := r.toPage(mode)
	b.RemoveDecorationSides = 0
	for i, v := range []units.MaybeFloat{top, right, bottom, left} {
		if v.V != 0 {
			b.RemoveDecorationSides |= boxes.SideTop << i
		}
	}

	b.PositionY = x
	if mode == computed.VerticalRL {
		b.PositionX = pageWidth - y - blockSize
	} else {
		b.PositionX = y
	}
	// The baselines of the frame mean nothing on the page.
	b.Baseline = nil
}

// sides holds the values of the top, right, bottom and left sides of a box.
type sides [4]units.MaybeFloat

func floatSides(top, right, bottom, left float64) sides {
	return sides{units.F(top), units.F(right), units.F(bottom), units.F(left)}
}

func sidesFrom(top, right, bottom, left units.MaybeFloat) sides {
	return sides{top, right, bottom, left}
}

func (s sides) floats() (top, right, bottom, left float64) {
	return s[0].V, s[1].V, s[2].V, s[3].V
}

// toPage turns the sides of the frame to the sides of the page: the left of
// the frame, its inline start, is the top of the page, and its top, the
// block start, is the right of the page in vertical-rl and its left in
// vertical-lr.
func (s sides) toPage(mode computed.WritingMode) (top, right, bottom, left units.MaybeFloat) {
	if mode == computed.VerticalRL {
		return s[3], s[0], s[1], s[2]
	}
	return s[3], s[2], s[1], s[0]
}

// toFrame is the inverse of toPage.
func (s sides) toFrame(mode computed.WritingMode) (top, right, bottom, left units.MaybeFloat) {
	if mode == computed.VerticalRL {
		return s[1], s[2], s[3], s[0]
	}
	return s[3], s[2], s[1], s[0]
}

// substituteIslands replaces the boxes laid out horizontally in a vertical
// document by replaced boxes showing them (see islandImage).
func substituteIslands(ctx *Context, box boxes.Box) {
	parent, ok := box.(boxes.Parent)
	if !ok {
		return
	}
	inline := false
	switch box.(type) {
	case *boxes.LineBox, *boxes.InlineBox:
		inline = true
	}
	children := parent.ParentBase().Children
	for i, child := range children {
		style := child.Base().Style
		if style == nil || style.VerticalFlow().Vertical() {
			substituteIslands(ctx, child)
			continue
		}
		if child.IsRunning() {
			// Running elements are laid out in the margin boxes, which
			// are horizontal.
			continue
		}
		if !ctx.islandWarned {
			ctx.islandWarned = true
			logging.Warnf(ctx.logger(), "%s laid out horizontally in a vertical document, as an image", child)
		}
		image := &islandImage{ctx: ctx, box: child}
		anonymous := box.Base().Style.Anonymous()
		tag := child.Base().ElementTag
		element := child.Base().Element
		if inline {
			children[i] = boxes.NewInlineReplacedBox(tag, anonymous, element, image)
		} else {
			children[i] = boxes.NewBlockReplacedBox(tag, anonymous, element, image)
		}
	}
}

// islandImage is a box of a vertical document laid out horizontally, apart
// from the document, and shown as an image of its border box widened by its
// margins that are not auto. It is laid out once, at the width of the
// content of the first page that needs it, and never split between pages.
type islandImage struct {
	ctx           *Context
	box           boxes.Box
	laid          boxes.Box
	page          *boxes.PageBox
	width, height float64
	done          bool
}

// AlternateText returns the text of the laid out box, the alternate
// description of the image in tagged documents.
func (i *islandImage) AlternateText() string {
	i.layout()
	if i.laid == nil {
		return ""
	}
	var words []string
	for b := range boxes.Descendants(i.laid, true) {
		if t, ok := b.(*boxes.TextBox); ok {
			words = append(words, strings.Fields(t.Text)...)
		}
	}
	return strings.Join(words, " ")
}

// IntrinsicSize returns the size of the laid out box.
func (i *islandImage) IntrinsicSize(_, _ float64) (w, h, ratio units.MaybeFloat) {
	i.layout()
	if i.laid == nil {
		return units.F(0), units.F(0), units.Auto
	}
	ratio = units.Auto
	if i.height > 0 {
		ratio = units.F(i.width / i.height)
	}
	return units.F(i.width), units.F(i.height), ratio
}

// Draw draws the laid out box scaled to w×h.
func (i *islandImage) Draw(s *stream.Stream, w, h float64, _ string) {
	if i.laid == nil || DrawIsland == nil || i.width <= 0 || i.height <= 0 {
		return
	}
	s.Transform(w/i.width, 0, 0, h/i.height, 0, 0)
	DrawIsland(s, i.laid, i.page)
}

// layout lays the box out at the width of the content of the current page.
func (i *islandImage) layout() {
	if i.done {
		return
	}
	i.done = true
	ctx := i.ctx
	available := ctx.islandWidth
	if !(available > 0) || math.IsInf(available, 0) {
		return
	}

	box := i.box.DeepCopy()
	b := box.Base()
	b.NotFloated = true
	// The box is as wide as its content, up to the width of the page.
	// Tables already are.
	width := available
	if !b.IsTableWrapper {
		width = shrinkToFit(ctx, box, available)
	}
	containing := boxes.NewBlockBox("", b.Style.Parent(), nil, nil)
	containing.Width, containing.Height = units.F(width), units.Auto
	if containing.Style == nil {
		containing.Style = b.Style
	}

	pageBottom, inColumn := ctx.PageBottom, ctx.InColumn
	ctx.PageBottom, ctx.InColumn = math.Inf(1), false
	ctx.CreateBFC(box, nil)
	positioned := &positionedBoxes{}
	var laid boxes.Box
	if _, block := box.(boxes.BlockLevel); block {
		result := blockLevelLayout(ctx, box, containing, blockOptions{
			BottomSpace: math.Inf(-1),
			PageIsEmpty: true,
			Positioned:  positioned,
		})
		laid = result.Box
	} else {
		result := splitInlineLevel(ctx, box, containing, inlineOptions{
			MaxX:        math.Inf(1),
			BottomSpace: math.Inf(-1),
			Positioned:  positioned,
		})
		laid = result.Box
	}
	if laid != nil {
		for _, placeholder := range positioned.Absolute {
			absoluteLayout(ctx, placeholder, laid, &positioned.Fixed, 0, nil)
		}
	}
	ctx.FinishBFC(box)
	ctx.PageBottom, ctx.InColumn = pageBottom, inColumn
	if laid == nil {
		return
	}

	// The margins that are auto only center the box in the page.
	lb := laid.Base()
	style := lb.Style
	left, top := lb.BorderBoxX(), lb.BorderBoxY()
	right, bottom := left+laid.BorderWidth(), top+laid.BorderHeight()
	if !style.MarginLeft().IsAuto() {
		left -= lb.MarginLeft.V
	}
	if !style.MarginRight().IsAuto() {
		right += lb.MarginRight.V
	}
	if !style.MarginTop().IsAuto() {
		top -= lb.MarginTop.V
	}
	if !style.MarginBottom().IsAuto() {
		bottom += lb.MarginBottom.V
	}
	laid.Translate(-left, -top, false)
	i.laid, i.width, i.height = laid, max(0, right-left), max(0, bottom-top)
	// The page of the island holds the masks of its boxes.
	i.page = boxes.NewPageBox(cascade.PageType{}, style)
	i.page.Width, i.page.Height = units.F(i.width), units.F(i.height)
	i.page.Masks = map[boxes.Box]*boxes.Mask{}
	if err := layoutBoxBackgrounds(i.page, laid, ctx.GetImage, ctx.maskElement, backgroundOptions{Children: true}); err != nil {
		ctx.fail(err)
	}
}
