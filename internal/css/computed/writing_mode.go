package computed

import (
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// WritingMode is a block flow direction that layout follows (CSS Writing
// Modes 4 §3.1). The zero value is horizontal-tb.
type WritingMode uint8

// The writing modes.
const (
	HorizontalTB WritingMode = iota
	VerticalRL
	VerticalLR
)

// writingModeOf returns the writing mode a keyword of writing-mode names.
func writingModeOf(k props.Keyword) WritingMode {
	switch k {
	case "vertical-rl":
		return VerticalRL
	case "vertical-lr":
		return VerticalLR
	}
	return HorizontalTB
}

// Vertical reports whether lines are vertical.
func (m WritingMode) Vertical() bool { return m != HorizontalTB }

// Only the writing mode of the root element is supported: it is the
// writing mode of the whole document, and of its pages (CSS Writing Modes 4
// §8). Layout lays a vertical document out in a frame turned so that its
// lines are horizontal: the inline axis of the frame is the vertical axis of
// the page, and its block axis the horizontal one. While the frame is in
// use, set with SetLayoutFrame, the getters of the physical properties of
// the boxes model (margins, paddings, borders, offsets, sizes and overflow)
// of the styles that flow vertically return the values of the physical
// property that lies on that side of the frame: margin-top is the margin of
// the block start side, the right margin in vertical-rl. Get, used to
// compute values, always reads the physical property it is given.
//
// Content laid out horizontally inside a vertical document (tables, flex
// and grid containers, multi-column containers, floats and running
// elements, see IsHorizontalIsland) and the pages themselves keep their
// physical values.

// frameMaps maps, for vertical-rl and vertical-lr, each physical property of
// the frame to the physical property of the page on the same side.
var frameMaps = [3][]props.PropID{}

func init() {
	n := props.NumProps()
	for mode := VerticalRL; mode <= VerticalLR; mode++ {
		m := make([]props.PropID, n)
		for id := range m {
			m[id] = props.PropID(id)
		}
		// The sides of the frame and the sides of the page they lie on:
		// the block start is the top of the frame, the inline start its
		// left.
		sides := map[string]string{"top": "right", "right": "bottom", "bottom": "left", "left": "top"}
		if mode == VerticalLR {
			sides = map[string]string{"top": "left", "right": "bottom", "bottom": "right", "left": "top"}
		}
		for id := range m {
			name := props.PropID(id).Name()
			if mapped, ok := frameName(name, sides); ok {
				if target, ok := props.ID(mapped); ok {
					m[id] = target
				}
			}
		}
		frameMaps[mode] = m
	}
}

// frameName returns the physical property of the page that a physical
// property of the frame stands for, given the sides of the page that the
// sides of the frame lie on.
func frameName(name string, sides map[string]string) (string, bool) {
	switch name {
	case "overflow-x":
		return "overflow-y", true
	case "overflow-y":
		return "overflow-x", true
	}
	for _, prefix := range []string{"", "min-", "max-"} {
		switch name {
		case prefix + "width":
			return prefix + "height", true
		case prefix + "height":
			return prefix + "width", true
		}
	}
	for side, target := range sides {
		for _, p := range []string{"margin-", "padding-", "border-", ""} {
			for _, s := range []string{"", "-width", "-style", "-color"} {
				if (p == "border-") != (s != "") {
					continue
				}
				if name == p+side+s {
					return p + target + s, true
				}
			}
		}
	}
	return "", false
}

// SetLayoutFrame sets the writing mode of the frame that layout uses. While
// it is vertical, the getters of the physical properties of the styles that
// flow vertically are turned with the frame; HorizontalTB turns them back.
func (c *Context) SetLayoutFrame(m WritingMode) { c.frame = m }

// LayoutFrame returns the writing mode of the frame that layout uses.
func (c *Context) LayoutFrame() WritingMode { return c.frame }

// frameID returns the property that the getter of id reads.
func (s *Style) frameID(id props.PropID) props.PropID {
	m := frameMaps[s.ctx.frame]
	if target := m[id]; target != id && s.VerticalFlow().Vertical() {
		return target
	}
	return id
}

// FrameValue returns the computed value of the property that the getter of
// id reads: the one of id, or of the property on the same side of the page
// while the frame of a vertical document is in use.
func (s *Style) FrameValue(id props.PropID) props.Value {
	if s.ctx != nil && s.ctx.frame.Vertical() {
		id = s.frameID(id)
	}
	return s.Get(id)
}

// InFrame reports whether the getters of the physical properties of s are
// turned with the vertical frame of layout.
func (s *Style) InFrame() bool {
	return s.ctx != nil && s.ctx.frame.Vertical() && s.VerticalFlow().Vertical()
}

// MarkPageContext marks a page style, whose properties are always physical:
// pages are laid out in the writing mode of the page, whatever the writing
// mode of the document.
func (s *Style) MarkPageContext() { s.pageContext = true }

// WritingModeOf returns the writing mode that s computes.
func (s *Style) WritingModeOf() WritingMode { return writingModeOf(s.WritingMode()) }

// VerticalFlow returns the writing mode of the content of s: the writing mode
// of the document, or HorizontalTB for page styles and for the content laid
// out horizontally in a vertical document (see IsHorizontalIsland).
func (s *Style) VerticalFlow() WritingMode {
	if s.flow == 0 {
		s.flow = 1 + uint8(s.computeVerticalFlow())
	}
	return WritingMode(s.flow - 1)
}

func (s *Style) computeVerticalFlow() WritingMode {
	if s.kind == initialStyle || s.pageContext {
		return HorizontalTB
	}
	mode := writingModeOf(get[props.Keyword](s.root, props.PropWritingMode))
	if s.parent == nil {
		mode = writingModeOf(s.Get(props.PropWritingMode).(props.Keyword))
	}
	if !mode.Vertical() {
		return HorizontalTB
	}
	if s.parent != nil && s.kind == elementStyle {
		// Warn about a writing mode that is ignored.
		s.Get(props.PropWritingMode)
	}
	if s.parent != nil && s.parent.pageContext {
		// The footnote area flows like the document, the margin boxes
		// like the page.
		if s.pseudoType != "@footnote" {
			return HorizontalTB
		}
	} else if s.parent != nil && !s.parent.VerticalFlow().Vertical() {
		return HorizontalTB
	}
	if s.parent != nil && s.IsHorizontalIsland() {
		return HorizontalTB
	}
	return mode
}

// IsHorizontalIsland reports whether the box of s, in a vertical document,
// is laid out horizontally: tables, flex and grid containers, multi-column
// containers, floats and running elements. Their content is too. The root
// element is never one.
func (s *Style) IsHorizontalIsland() bool {
	if s.kind == initialStyle {
		return false
	}
	for _, k := range s.Get(props.PropDisplay).(props.Display) {
		if k == "table" || k == "flex" || k == "grid" || strings.HasPrefix(string(k), "table-") {
			return true
		}
	}
	if f := s.Get(props.PropFloat).(props.Keyword); f != "none" && f != "footnote" {
		return true
	}
	if s.Get(props.PropPosition).(props.Positioning).Keyword == "running()" {
		return true
	}
	width, _ := s.Get(props.PropColumnWidth).(props.Length)
	count, _ := s.Get(props.PropColumnCount).(props.IntOrKeyword)
	return !width.IsAuto() || count.Keyword != "auto"
}

// ownWritingMode computes writing-mode for a style that is not the root
// element's: only the root element sets it, the others inherit it. A
// different value is ignored with a warning.
func (s *Style) ownWritingMode(value props.Value, cascaded bool) props.Value {
	inherited := s.parent.Get(props.PropWritingMode)
	if cascaded && value != inherited && s.kind == elementStyle && !s.pageContext {
		if k, ok := value.(props.Keyword); ok {
			logging.Warnf(s.Logger(), "Ignored writing-mode: %s, only the writing mode of the root element is supported", k)
		}
	}
	return inherited
}

// logicalMode returns the writing mode that maps the logical properties of
// s to the physical property id: the writing mode its content flows in.
// Properties that have no logical counterpart, like the ones VerticalFlow
// reads, do not need it.
func (s *Style) logicalMode(id props.PropID) WritingMode {
	if s.kind == initialStyle || frameMaps[VerticalRL][id] == id && !isRadius(id) {
		return HorizontalTB
	}
	return s.VerticalFlow()
}

func isRadius(id props.PropID) bool {
	switch id {
	case props.PropBorderTopLeftRadius, props.PropBorderTopRightRadius,
		props.PropBorderBottomLeftRadius, props.PropBorderBottomRightRadius:
		return true
	}
	return false
}
