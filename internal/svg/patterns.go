package svg

import (
	"fmt"

	"github.com/tomasweigenast/pdfgen/internal/matrix"
)

func init() {
	drawPattern = drawPatternNode
}

// drawPatternNode sets the fill, or the stroke, to the pattern element, as
// a tiling pattern whose cell draws the children of the pattern.
//
// The pattern element is changed in place: it becomes an svg element, so
// that it is drawn as a viewport and so that it can't be found again as a
// pattern while it is drawn, and in objectBoundingBox units its size is
// replaced by the computed one.
func drawPatternNode(s *SVG, node, pattern *Node, fontSize, opacity float64, stroke bool) bool {
	s.remember(pattern)
	pattern.SetTag("svg")

	boundingBox, ok := s.calculateBoundingBox(node, fontSize, stroke)
	if !ok || !boundingBox.Valid() {
		return false
	}
	x, y := boundingBox[0], boundingBox[1]
	m := matrix.New(1, 0, 0, 1, x, y)
	var patternWidth, patternHeight float64
	if pattern.Get("patternUnits", "") == "userSpaceOnUse" {
		patternWidth = size(pattern.Get("width", "0"), fontSize, 1)
		patternHeight = size(pattern.Get("height", "0"), fontSize, 1)
	} else {
		width, height := boundingBox[2], boundingBox[3]
		patternWidth = size(popAttribute(pattern, "width", "1"), fontSize, 1) * width
		patternHeight = size(popAttribute(pattern, "height", "1"), fontSize, 1) * height
		// The size is set even with a viewBox: the attribute is looked for
		// in the children of the element, where it is never found.
		pattern.Children()
		pattern.Attrib["width"] = formatFloat(patternWidth)
		pattern.Attrib["height"] = formatFloat(patternHeight)
		if pattern.Get("patternContentUnits", "") == "objectBoundingBox" {
			pattern.Attrib["transform"] = fmt.Sprintf("scale(%s, %s)", formatFloat(width), formatFloat(height))
		}
	}

	// Fail if pattern has an invalid size.
	if patternWidth == 0 || patternHeight == 0 {
		return false
	}

	if _, ok := pattern.Attrib["patternTransform"]; ok {
		transformMatrix := transform(pattern.Get("patternTransform", ""), "0 0", fontSize, s.innerDiagonal)
		m = transformMatrix.Mul(m)
	}

	m = m.Mul(s.stream.CTM())
	streamPattern := s.stream.AddPattern(0, 0, patternWidth, patternHeight, patternWidth, patternHeight, m)
	streamPattern.SetAlpha(opacity, false, nil)

	group := streamPattern.AddGroup(0, 0, patternWidth, patternHeight)
	newPatternSVG(s, pattern).Draw(group, patternWidth, patternHeight, s.baseURL)
	streamPattern.DrawXObject(group.ID())
	s.stream.SetColorSpace("Pattern", stroke)
	s.stream.SetColorSpecial(streamPattern.ID(), stroke)
	return true
}

// popAttribute removes an attribute and returns its value, or def.
func popAttribute(node *Node, key, def string) string {
	value, ok := node.Attrib[key]
	if !ok {
		return def
	}
	delete(node.Attrib, key)
	return value
}

// newPatternSVG returns a document drawing the pattern element as its root,
// with its own definitions and use caches. Once drawing starts, its tree is
// the tree of the outer document, so that definitions outside the pattern
// can be found.
func newPatternSVG(outer *SVG, pattern *Node) *SVG {
	p := &SVG{tree: pattern, url: outer.url, env: outer.env, useCache: map[string]*Node{}, depth: outer.depth, boxDepth: outer.boxDepth, visited: outer.visited, elements: outer.elements, rewrites: outer.rewrites}
	p.initDefs()
	outerTree := outer.tree
	p.beforeDrawNode = func(node *Node) {
		if node == p.tree {
			p.tree = outerTree
		}
	}
	return p
}
