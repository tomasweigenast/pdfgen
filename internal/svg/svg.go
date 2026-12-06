package svg

import (
	"math"
	"strings"

	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/text/linebreak"
)

// tagFunc draws the content of an element. The graphics state, the
// transform, opacity and clipping of the element are already set, and its
// children are drawn after it returns. A tagFunc may panic with a
// pointError to stop drawing the element.
type tagFunc func(s *SVG, node *Node, fontSize float64)

// tags maps tag names to the functions that draw them. Each part of the
// renderer registers its tags from an init function.
var tags = map[string]tagFunc{}

// textTags are the tags drawn as text, which take part in the text anchor
// and the text bounding box of their parent.
var textTags = map[string]bool{"a": true, "text": true, "textPath": true, "tspan": true}

// shapeTags are the tags filled and stroked once their path is drawn.
var shapeTags = map[string]bool{
	"circle": true, "ellipse": true, "line": true, "path": true,
	"polyline": true, "polygon": true, "rect": true,
}

// defTypes are the tags whose children are only drawn when referenced.
var defTypes = map[string]bool{
	"clipPath": true, "filter": true, "gradient": true, "image": true,
	"marker": true, "mask": true, "path": true, "pattern": true, "symbol": true,
}

// Hooks filled by the parts of the renderer that draw definitions, markers
// and text. A nil hook does nothing.
var (
	// applyFilters applies the filter element to node before it is drawn.
	applyFilters func(s *SVG, node, filter *Node, fontSize float64)
	// paintMask applies the mask element to node after it is drawn.
	paintMask func(s *SVG, node, mask *Node, opacity float64)
	// drawGradient and drawPattern set the fill, or the stroke, to a paint
	// server and report whether something will be painted.
	drawGradient func(s *SVG, node, gradient *Node, fontSize, opacity float64, stroke bool) bool
	drawPattern  func(s *SVG, node, pattern *Node, fontSize, opacity float64, stroke bool) bool
	// drawMarkers draws the markers of node along its Vertices.
	drawMarkers func(s *SVG, node *Node, fontSize float64, fillStroke bool)
	// boundingBox returns the bounding box of a node, including its
	// stroke when stroke is set, or emptyBoundingBox.
	boundingBox func(s *SVG, node *Node, fontSize float64, stroke bool) BoundingBox
)

// BoundingBox is x, y, width and height. A box whose x or y is infinite is
// not valid.
type BoundingBox [4]float64

// emptyBoundingBox is the bounding box of nothing.
var emptyBoundingBox = BoundingBox{math.Inf(1), math.Inf(1), 0, 0}

// Valid reports whether the box has finite boundaries.
func (b BoundingBox) Valid() bool { return !math.IsInf(b[0]+b[1], 0) && !math.IsNaN(b[0]+b[1]) }

// Extend returns the box extended to include the given points.
func (b BoundingBox) Extend(points ...[2]float64) BoundingBox {
	minX, minY := b[0], b[1]
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	if !math.IsInf(minX, 0) {
		maxX = minX + b[2]
	}
	if !math.IsInf(minY, 0) {
		maxY = minY + b[3]
	}
	for _, p := range points {
		minX, minY = nanMin(minX, p[0]), nanMin(minY, p[1])
		maxX, maxY = nanMax(maxX, p[0]), nanMax(maxY, p[1])
	}
	return BoundingBox{minX, minY, maxX - minX, maxY - minY}
}

// nanMin and nanMax keep the first value unless the second is strictly
// smaller, or larger.
func nanMin(a, b float64) float64 {
	if b < a {
		return b
	}
	return a
}

func nanMax(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

// lazyDefs finds definitions by id on first use and remembers them.
type lazyDefs struct {
	name string
	svg  *SVG
	data map[string]*Node
}

// get returns the element with the given id when its tag contains the
// name of the definitions, or nil.
func (d *lazyDefs) get(id string) *Node {
	if id == "" {
		return nil
	}
	if node, ok := d.data[id]; ok {
		return node
	}
	node := d.svg.tree.Child(id)
	if node != nil && strings.Contains(strings.ToLower(node.Tag()), d.name) {
		d.data[id] = node
		if d.name == "gradient" || d.name == "pattern" {
			d.svg.inheritElement(node, d)
		}
	} else {
		d.data[id] = nil
	}
	return d.data[id]
}

// Env is what an SVG document needs from the document that embeds it.
type Env = images.SVGEnv

// SVG is an SVG document, with the state used while drawing it.
type SVG struct {
	tree *Node
	url  string
	env  Env

	filters, gradients, images, markers, masks, patterns, paths, symbols *lazyDefs

	useCache map[string]*Node

	// Drawing state.
	stream  *stream.Stream
	baseURL string

	concreteWidth, concreteHeight float64
	normalizedDiagonal            float64
	innerWidth, innerHeight       float64
	innerDiagonal                 float64

	// Text state.
	cursorPosition  [2]float64
	cursorDPosition [2]float64
	textPathWidth   float64
	// text lays out the text, see textContext.
	text *linebreak.Context

	// beforeDrawNode, when set, is called before each node is drawn.
	beforeDrawNode func(node *Node)

	// depth is the number of nodes being drawn, and boxDepth the number of
	// nodes whose bounding box is being computed.
	depth, boxDepth int

	// visited counts the nodes drawn or measured by the current drawing,
	// shared with the documents of its patterns.
	visited *int

	// elements is the number of elements of the document.
	elements int
}

// visit counts a node drawn or measured, and stops the drawing when the
// document has expanded too many nodes.
func (s *SVG) visit() {
	if s.visited == nil {
		s.visited = new(int)
	}
	*s.visited++
	if *s.visited > s.elements+maxExpandedNodes {
		fail("too many nodes drawn")
	}
}

// Parse parses an SVG document. url is the address of the document, used to
// resolve its references.
func Parse(data []byte, url string, env Env) (doc *SVG, err error) {
	defer recoverError(&err)
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	return newSVG(root, url, env)
}

func newSVG(root *element, url string, env Env) (*SVG, error) {
	style, err := parseStylesheets(root, url, env)
	if err != nil {
		return nil, err
	}
	s := &SVG{tree: newNode(root, style), url: url, env: env, useCache: map[string]*Node{}}
	root.iter(func(*element) bool { s.elements++; return true })
	s.initDefs()
	s.tree.cascade(s.tree)
	return s, nil
}

// initDefs creates the lazy definitions of the document.
func (s *SVG) initDefs() {
	for _, d := range []struct {
		field **lazyDefs
		name  string
	}{
		{&s.filters, "filter"}, {&s.gradients, "gradient"}, {&s.images, "image"},
		{&s.markers, "marker"}, {&s.masks, "mask"}, {&s.patterns, "pattern"},
		{&s.paths, "path"}, {&s.symbols, "symbol"},
	} {
		*d.field = &lazyDefs{name: d.name, svg: s, data: map[string]*Node{}}
	}
}

// recoverError turns a renderError panic into an error.
func recoverError(err *error) {
	if r := recover(); r != nil {
		e, ok := r.(renderError)
		if !ok {
			panic(r)
		}
		*err = e
	}
}

// intrinsicSize returns the width and height attributes of the root, nil
// when missing or given as percentages.
func (s *SVG) intrinsicSize(fontSize float64) (width, height *float64) {
	get := func(key string) *float64 {
		v := s.tree.Get(key, "100%")
		if strings.Contains(v, "%") {
			return nil
		}
		f := size(v, fontSize, none)
		return &f
	}
	return get("width"), get("height")
}

// point computes an x, y or width, height couple.
func (s *SVG) point(x, y string, fontSize float64) (float64, float64) {
	return size(x, fontSize, s.innerWidth), size(y, fontSize, s.innerHeight)
}

// length computes a length that is neither horizontal nor vertical.
func (s *SVG) length(length string, fontSize float64) float64 {
	return size(length, fontSize, s.innerDiagonal)
}

// setSVGSize sets the concrete and inner sizes from the svg element node.
func (s *SVG) setSVGSize(node *Node, concreteWidth, concreteHeight float64) {
	s.concreteWidth, s.concreteHeight = concreteWidth, concreteHeight
	s.normalizedDiagonal = math.Hypot(concreteWidth, concreteHeight) / math.Sqrt2
	if viewbox := node.Viewbox(); len(viewbox) > 0 {
		if len(viewbox) < 4 {
			fail("viewBox must have 4 values, not %d", len(viewbox))
		}
		s.innerWidth, s.innerHeight = viewbox[2], viewbox[3]
	} else {
		s.innerWidth, s.innerHeight = s.concreteWidth, s.concreteHeight
	}
	s.innerDiagonal = math.Hypot(s.innerWidth, s.innerHeight) / math.Sqrt2
}

// Draw draws the document into a concreteWidth×concreteHeight box at the
// origin of the stream.
func (s *SVG) Draw(st *stream.Stream, concreteWidth, concreteHeight float64, baseURL string) {
	s.draw(st, concreteWidth, concreteHeight, baseURL, new(int))
}

// draw draws the document, counting the drawn nodes in visited, shared
// with the drawing of the document that embeds it as an image.
func (s *SVG) draw(st *stream.Stream, concreteWidth, concreteHeight float64, baseURL string, visited *int) {
	s.stream = st
	s.setSVGSize(s.tree, concreteWidth, concreteHeight)
	s.baseURL = baseURL
	s.visited = visited
	s.drawNode(s.tree, size("12pt", none, none), true, nil)
}

// drawNode draws a node and its children.
func (s *SVG) drawNode(node *Node, fontSize float64, fillStroke bool, context *Node) {
	if s.beforeDrawNode != nil {
		s.beforeDrawNode(node)
	}
	if node.Tag() == "defs" {
		return
	}
	s.depth++
	defer func() { s.depth-- }()
	if s.depth > maxDrawDepth {
		fail("nodes nested too deeply")
	}
	s.visit()

	fontSize = size(node.Get("font-size", "1em"), fontSize, fontSize)

	var originalStreams []*stream.Stream

	callFillStroke := fillStroke && shapeTags[node.Tag()]

	if fillStroke {
		s.stream.PushState()
	}

	if filter := s.filters.get(fragment(node.Get("filter", ""))); filter != nil && applyFilters != nil {
		applyFilters(s, node, filter, fontSize)
	}

	s.transform(node, fontSize)

	opacity := alphaValue(node.Get("opacity", "1"))
	grouped := fillStroke && 0 <= opacity && opacity < 1
	if grouped {
		originalStreams = append(originalStreams, s.stream)
		s.stream = s.stream.AddGroup(0, 0, 0, 0) // BBox set after drawing
	}

	var fill, stroke bool
	if callFillStroke {
		fill, stroke = s.setGraphicalState(node, fontSize, context)
	}

	if id := fragment(node.Get("clip-path", "")); id != "" {
		if clipPath := s.paths.get(id); clipPath != nil {
			s.clip(node, clipPath, fontSize)
		}
	}

	// Handle text anchor and set text bounding box.
	textAnchorShift := false
	var textAnchor string
	var group *stream.Stream
	if node.Display() && textTags[node.Tag()] {
		textAnchor = node.Get("text-anchor", "start")
		direction := node.Get("direction", "ltr")
		textAnchorShift = !(textAnchor == "start" && direction == "ltr") && !(textAnchor == "end" && direction == "rtl")
		if textAnchorShift {
			group = s.stream.AddGroup(0, 0, 0, 0) // BBox set after drawing
			originalStreams = append(originalStreams, s.stream)
			s.stream = group
		}
		node.TextBoundingBox = emptyBoundingBox
	}

	// Save the concrete size of the root svg element.
	var concreteWidth, concreteHeight float64
	if node.Tag() == "svg" {
		concreteWidth, concreteHeight = s.concreteWidth, s.concreteHeight
	}

	if node.Visible() {
		if draw := tags[node.Tag()]; draw != nil {
			s.drawTag(draw, node, fontSize)
		}
	}

	if node.Display() && !defTypes[node.Tag()] {
		for _, child := range node.Children() {
			newChunk := textAnchorShift && (child.Tag() == "text" || child.Has("x") || child.Has("y"))
			var newStream *stream.Stream
			if newChunk {
				newStream = s.stream
				s.stream = originalStreams[len(originalStreams)-1]
			}
			if node.Tag() == "use" {
				context = node
			}
			s.drawNode(child, fontSize, fillStroke, context)
			if newChunk {
				s.stream = newStream
			}
			if textTags[node.Tag()] && textTags[child.Tag()] && child.Visible() {
				box := child.TextBoundingBox
				if !box.Valid() {
					continue
				}
				x1, y1 := box[0], box[1]
				node.TextBoundingBox = node.TextBoundingBox.Extend(
					[2]float64{x1, y1}, [2]float64{x1 + box[2], y1 + box[3]})
			}
		}
	}

	// Restore the concrete and inner size of the root svg element.
	if node.Tag() == "svg" {
		s.setSVGSize(s.tree, concreteWidth, concreteHeight)
	}

	if textAnchorShift {
		groupID := s.stream.ID()
		s.stream = originalStreams[len(originalStreams)-1]
		originalStreams = originalStreams[:len(originalStreams)-1]
		s.stream.PushState()
		if box := node.TextBoundingBox; box.Valid() {
			x, y, width, height := box[0], box[1], box[2], box[3]
			// Add extra space to include ink extents.
			group.SetBBox(x-fontSize, y-fontSize, x+width+fontSize, y+height+fontSize)
			xAlign := width
			if textAnchor == "middle" {
				xAlign = width / 2
			}
			if node.Tag() == "text" || node.Has("x") || node.Has("y") {
				s.stream.Transform(1, 0, 0, 1, -xAlign, 0)
			}
		}
		s.stream.DrawXObject(groupID)
		s.stream.PopState()
	}

	if mask := s.masks.get(fragment(node.Get("mask", ""))); mask != nil && paintMask != nil {
		paintMask(s, node, mask, opacity)
	}

	if callFillStroke {
		s.fillStroke(fill, stroke, node.Get("fill-rule", "") == "evenodd", false)
	}

	if drawMarkers != nil {
		drawMarkers(s, node, fontSize, fillStroke)
	}

	if grouped {
		box, ok := s.calculateBoundingBox(node, fontSize, true)
		if !ok {
			box = BoundingBox{0, 0, s.innerWidth, s.innerHeight}
		}
		x, y, width, height := box[0], box[1], box[2], box[3]
		s.stream.SetBBox(x, y, x+width, y+height)

		groupID := s.stream.ID()
		s.stream = originalStreams[len(originalStreams)-1]
		fillToo := true
		s.stream.SetAlpha(opacity, true, &fillToo)
		s.stream.DrawXObject(groupID)
	}

	if node.Tag() == "text" {
		s.cursorPosition = [2]float64{}
		s.cursorDPosition = [2]float64{}
		s.textPathWidth = 0
	}

	if fillStroke {
		s.stream.PopState()
	}
}

// drawTag calls a tag function, stopping silently at a pointError.
func (s *SVG) drawTag(draw tagFunc, node *Node, fontSize float64) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(pointError); !ok {
				panic(r)
			}
		}
	}()
	draw(s, node, fontSize)
}

// clip draws a clipPath element as the clipping path of node.
func (s *SVG) clip(node, clipPath *Node, fontSize float64) {
	oldCTM := s.stream.CTM()
	if clipPath.Get("clipPathUnits", "") == "objectBoundingBox" {
		x, y := s.point(node.Get("x", ""), node.Get("y", ""), fontSize)
		width, height := s.point(node.Get("width", ""), node.Get("height", ""), fontSize)
		s.stream.Transform(width, 0, 0, height, x, y)
	}
	originalTag := clipPath.FullTag()
	clipPath.SetTag("g")
	s.drawNode(clipPath, fontSize, false, nil)
	clipPath.SetTag(originalTag)
	// At least set the clipping area to an empty path, so that it's totally
	// clipped when the clipping path is empty.
	s.stream.Rectangle(0, 0, 0, 0)
	s.stream.Clip(false)
	s.stream.EndPath()
	newCTM := s.stream.CTM()
	if newCTM.Determinant() != 0 {
		inverse, _ := newCTM.Invert()
		s.stream.Transform(oldCTM.Mul(inverse).Values())
	}
}

// fillStroke paints the current path, or sets the text rendering mode.
func (s *SVG) fillStroke(fill, stroke, evenOdd, text bool) {
	if text {
		mode := 3
		switch {
		case fill && stroke:
			mode = 2
		case stroke:
			mode = 1
		case fill:
			mode = 0
		}
		s.stream.SetTextRendering(mode)
		return
	}
	switch {
	case fill && stroke:
		s.stream.FillAndStroke(evenOdd)
	case stroke:
		s.stream.Stroke()
	case fill:
		s.stream.Fill(evenOdd)
	default:
		s.stream.EndPath()
	}
}

// nodeTransform returns the matrix of the transform attribute of a node,
// or false when it has none or when it is not invertible.
func (s *SVG) nodeTransform(node *Node, fontSize float64) ([6]float64, bool) {
	transformString := node.Get("transform", "")
	if transformString == "" {
		return [6]float64{}, false
	}
	m := transform(transformString, node.Get("transform-origin", ""), fontSize, s.innerDiagonal)
	if m.Determinant() == 0 {
		return [6]float64{}, false
	}
	a, b, c, d, e, f := m.Values()
	return [6]float64{a, b, c, d, e, f}, true
}

// transform applies the transform attribute of a node to the stream.
func (s *SVG) transform(node *Node, fontSize float64) {
	if m, ok := s.nodeTransform(node, fontSize); ok {
		s.stream.Transform(m[0], m[1], m[2], m[3], m[4], m[5])
	}
}

// inheritElement makes a definition inherit the attributes, and the
// children when it has none, of the definition its href refers to.
func (s *SVG) inheritElement(el *Node, defs *lazyDefs) {
	href := el.Href(s.url)
	if href == "" {
		return
	}
	el.DeleteHref()
	parent := defs.get(fragment(href))
	if parent == nil {
		return
	}
	s.inheritElement(parent, defs)
	for key, value := range parent.Attrib {
		if _, ok := el.Attrib[key]; !ok {
			el.Attrib[key] = value
		}
	}
	if len(el.Children()) == 0 {
		// The children are given once, as an iterator would.
		consumed := false
		el.OverrideChildren(func() []*Node {
			if consumed {
				return nil
			}
			consumed = true
			return parent.Children()
		})
	}
}

// calculateBoundingBox returns the bounding box of a node. Without stroke,
// the box is remembered by the node.
func (s *SVG) calculateBoundingBox(node *Node, fontSize float64, stroke bool) (BoundingBox, bool) {
	if stroke || node.BoundingBox == nil {
		box := emptyBoundingBox
		if boundingBox != nil {
			box = boundingBox(s, node, fontSize, stroke)
		}
		if box.Valid() && box[2] != 0 && box[3] != 0 {
			if stroke {
				return box, true
			}
			node.BoundingBox = &box
		}
	}
	if node.BoundingBox == nil {
		return BoundingBox{}, false
	}
	return *node.BoundingBox, true
}
