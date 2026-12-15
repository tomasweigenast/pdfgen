package svg

import (
	"maps"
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

// textTags are the text content elements, laid out in text chunks. An a
// element is not one: its text is drawn by its tspan children.
var textTags = map[string]bool{"text": true, "textPath": true, "tspan": true}

// textChunk is a run of text aligned as a whole by text-anchor, started by
// each text content element with an absolute x or y position.
// SVG 1.1 §10.5.
type textChunk struct {
	stream    *stream.Stream
	box       BoundingBox
	anchor    string
	direction string
}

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
	// textChunks are the chunks of the text element being drawn, nil
	// outside text, and textStream the stream they are drawn on.
	textChunks []*textChunk
	textStream *stream.Stream
	// text lays out the text, see textContext, and letters are the shapes
	// of the letters laid out by the drawing in course, see letterLine.
	text    *linebreak.Context
	letters map[letterKey]linebreak.SplitResult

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

	// restores undo the changes made to the elements of the document while
	// a node is drawn, once the node and its children are drawn.
	restores []func()

	// rewrites undoes, once the document is drawn, the elements that the
	// drawing turned into other ones (masks and patterns). It is shared with
	// the documents of the patterns.
	rewrites *rewriteLog
}

// rewriteLog remembers the original tag and attributes of the elements that
// a drawing rewrites in place, so that drawing the same parsed document
// again, as a cached image is, starts from the elements it was given.
type rewriteLog struct {
	seen map[*Node]bool
	undo []func()
}

// remember records the state of node before it is rewritten, the first time
// the drawing in course does so. Within one drawing the rewrites accumulate,
// as they do for the shapes of one image that use the same pattern.
func (s *SVG) remember(node *Node) {
	log := s.rewrites
	if log == nil || log.seen[node] {
		return
	}
	if log.seen == nil {
		log.seen = map[*Node]bool{}
	}
	log.seen[node] = true
	tag, attrib := node.FullTag(), maps.Clone(node.Attrib)
	log.undo = append(log.undo, func() {
		node.SetTag(tag)
		clear(node.Attrib)
		maps.Copy(node.Attrib, attrib)
	})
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
	s.chargeDocument(1)
}

// visitGroup counts a group that costs as much as nodes drawn nodes, like
// visit.
func (s *SVG) visitGroup(nodes int) {
	if s.visited == nil {
		s.visited = new(int)
	}
	*s.visited += nodes
	if *s.visited > s.elements+maxExpandedNodes {
		fail("too many nodes drawn")
	}
	s.chargeDocument(nodes)
}

// chargeDocument counts nodes drawn or measured against the budget shared
// by every vector image of the page's document, and stops the drawing when
// it is exhausted: the limit of each document does not bound how often it
// is drawn.
func (s *SVG) chargeDocument(nodes int) {
	if s.stream != nil && !s.stream.ChargeNodes(nodes) {
		fail("too much drawn in the document")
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
	s.draw(st, concreteWidth, concreteHeight, baseURL, new(int), 0)
}

// draw draws the document, counting the drawn nodes in visited, shared
// with the drawing of the document that embeds it as an image, and starting
// at the nesting depth of the image element that draws it.
func (s *SVG) draw(st *stream.Stream, concreteWidth, concreteHeight float64, baseURL string, visited *int, depth int) {
	// The drawing state is given back once the document is drawn: a
	// document kept in a cache shared by renderings would otherwise keep
	// the stream it was drawn on, and a document drawing itself as an
	// image would change the state of the drawing that is going on.
	saved := *s
	defer func() { *s = saved }()
	if s.rewrites == nil {
		s.rewrites = &rewriteLog{}
		defer func(log *rewriteLog) {
			for i := len(log.undo) - 1; i >= 0; i-- {
				log.undo[i]()
			}
		}(s.rewrites)
	}
	s.stream = st
	// A previous drawing stopped by an error may have left text chunks.
	s.textChunks, s.textStream = nil, nil
	// Letters are shaped again by each drawing, with its fonts.
	s.letters = nil
	s.setSVGSize(s.tree, concreteWidth, concreteHeight)
	s.baseURL = baseURL
	s.visited = visited
	s.depth = depth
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
	// The stream may be a new text chunk when the node is drawn, the state
	// is restored on the stream it was saved on. When the drawing stops
	// half way, the state is restored all the same and the node's stream
	// is current again, so that what is drawn after the document is not
	// drawn with the transforms and clipping paths of its unfinished nodes.
	pushed := s.stream
	saved, done := false, false
	restores := len(s.restores)
	defer func() {
		for len(s.restores) > restores {
			last := len(s.restores) - 1
			s.restores[last]()
			s.restores = s.restores[:last]
		}
		s.depth--
		if !done {
			s.stream = pushed
		}
		if saved {
			pushed.PopState()
		}
	}()
	if s.depth > maxDrawDepth {
		fail("nodes nested too deeply")
	}
	s.visit()

	fontSize = size(node.Get("font-size", "1em"), fontSize, fontSize)

	var originalStream *stream.Stream

	callFillStroke := fillStroke && shapeTags[node.Tag()]

	if fillStroke {
		pushed.PushState()
		saved = true
	}

	if filter := s.filters.get(fragment(node.Get("filter", ""))); filter != nil && applyFilters != nil {
		applyFilters(s, node, filter, fontSize)
	}

	s.transform(node, fontSize)

	opacity := alphaValue(node.Get("opacity", "1"))
	grouped := fillStroke && 0 <= opacity && opacity < 1
	if grouped {
		originalStream = s.stream
		s.stream = s.stream.AddGroup(0, 0, 0, 0) // BBox set after drawing
	}

	isText := textTags[node.Tag()]
	firstChunk := false
	if isText {
		firstChunk = s.textChunks == nil
		if firstChunk || node.Has("x") || node.Has("y") {
			s.startTextChunk(node)
		}
		node.TextBoundingBox = emptyBoundingBox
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
			if node.Tag() == "use" {
				context = node
			}
			s.drawNode(child, fontSize, fillStroke, context)
		}
	}

	// Restore the concrete and inner size of the root svg element.
	if node.Tag() == "svg" {
		s.setSVGSize(s.tree, concreteWidth, concreteHeight)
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

	if isText {
		if chunk := s.currentTextChunk(); chunk != nil {
			chunk.box = mergeBoundingBoxes(chunk.box, node.TextBoundingBox)
		}
		if firstChunk {
			node.TextBoundingBox = s.drawTextChunks(fontSize)
		}
	}

	if grouped {
		box, ok := s.calculateBoundingBox(node, fontSize, true)
		if !ok {
			box = BoundingBox{0, 0, s.innerWidth, s.innerHeight}
		}
		x, y, width, height := box[0], box[1], box[2], box[3]
		s.stream.SetBBox(x, y, x+width, y+height)

		groupID := s.stream.ID()
		s.stream = originalStream
		fillToo := true
		s.stream.SetAlpha(opacity, true, &fillToo)
		s.stream.DrawXObject(groupID)
	}

	if node.Tag() == "text" {
		s.cursorPosition = [2]float64{}
		s.cursorDPosition = [2]float64{}
		s.textPathWidth = 0
	}
	done = true
}

// startTextChunk starts a text chunk drawn in its own group, aligned once
// the whole text element is drawn.
func (s *SVG) startTextChunk(node *Node) {
	if s.textChunks == nil {
		s.textChunks = []*textChunk{}
		s.textStream = s.stream
	}
	s.stream = s.textStream.AddGroup(0, 0, 0, 0) // BBox set after drawing
	s.textChunks = append(s.textChunks, &textChunk{
		stream:    s.stream,
		box:       emptyBoundingBox,
		anchor:    node.Get("text-anchor", "start"),
		direction: node.Get("direction", "ltr"),
	})
}

// currentTextChunk returns the text chunk drawn on the current stream, if
// any.
func (s *SVG) currentTextChunk() *textChunk {
	for i := len(s.textChunks) - 1; i >= 0; i-- {
		if s.textChunks[i].stream == s.stream {
			return s.textChunks[i]
		}
	}
	return nil
}

// drawTextChunks shifts each text chunk according to its text-anchor, draws
// it, and returns the bounding box of the aligned chunks.
func (s *SVG) drawTextChunks(fontSize float64) BoundingBox {
	box := emptyBoundingBox
	for _, chunk := range s.textChunks {
		if !chunk.box.Valid() {
			continue
		}
		x, y, width, height := chunk.box[0], chunk.box[1], chunk.box[2], chunk.box[3]
		// Only the known values shift the chunk. SVG 2 §11.10.1.
		shift := 0.0
		switch {
		case chunk.anchor == "end" && chunk.direction == "ltr",
			chunk.anchor == "start" && chunk.direction == "rtl":
			shift = width
		case chunk.anchor == "middle":
			shift = width / 2
		}
		s.textStream.PushState()
		s.textStream.Transform(1, 0, 0, 1, -shift, 0)
		// Add extra space to include ink extents.
		x, y = x-fontSize, y-fontSize
		width, height = width+2*fontSize, height+2*fontSize
		chunk.stream.SetBBox(x, y, x+width, y+height)
		s.textStream.DrawXObject(chunk.stream.ID())
		s.textStream.PopState()
		box = mergeBoundingBoxes(box, BoundingBox{x - shift, y, width, height})
	}
	s.textChunks = nil
	s.stream = s.textStream
	s.textStream = nil
	return box
}

// mergeBoundingBoxes returns the bounding box including the valid boxes.
func mergeBoundingBoxes(boxes ...BoundingBox) BoundingBox {
	merged := emptyBoundingBox
	for _, b := range boxes {
		if b.Valid() {
			merged = merged.Extend([2]float64{b[0], b[1]}, [2]float64{b[0] + b[2], b[1] + b[3]})
		}
	}
	return merged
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
	drawAsGroup(clipPath, func() { s.drawNode(clipPath, fontSize, false, nil) })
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

// drawAsGroup calls f with the element of node changed into a g element,
// and gives the element its tag back afterwards, even when f fails: the
// element is shared by the drawings of the document.
func drawAsGroup(node *Node, f func()) {
	tag := node.FullTag()
	defer node.SetTag(tag)
	node.SetTag("g")
	f()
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
