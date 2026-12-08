package svg

import (
	"math"
	"regexp"
	"strings"
)

// maxDashArrayLength is the number of lengths of a stroke-dasharray beyond
// which the drawing of the document stops. Every shape that inherits the
// array writes it to the content stream, so a long one would multiply the
// size of the stream by the number of shapes; real dash patterns have a few
// lengths.
const maxDashArrayLength = 1024

var paintURLPattern = regexp.MustCompile(`(url\(.+\)) *(.*)`)

// Paint returns the paint server id and the color of the fill or stroke
// attribute. Both are empty when nothing is painted. context is the use
// element that provides context-fill and context-stroke, or nil.
func (n *Node) Paint(attribute string, context *Node) (source, color string) {
	def := ""
	if attribute == "fill" {
		def = "black"
	}
	value := strings.TrimFunc(n.Get(attribute, def), isSpace)

	if value == "" || value == "none" {
		return "", ""
	}
	if value == "context-fill" || value == "context-stroke" {
		if context == nil {
			return "", ""
		}
		return context.Paint(strings.TrimPrefix(value, "context-"), nil)
	}
	if m := paintURLPattern.FindStringSubmatch(value); m != nil {
		return fragment(m[1]), m[2]
	}
	return "", value
}

// setGraphicalState sets the fill and stroke paints and the line options
// of a shape, and reports whether it is filled and stroked.
func (s *SVG) setGraphicalState(node *Node, fontSize float64, context *Node) (fill, stroke bool) {
	source, fillColor := node.Paint("fill", context)
	opacity := alphaValue(node.Get("fill-opacity", "1"))
	if gradient := s.gradients.get(source); gradient != nil {
		fill = drawGradient != nil && drawGradient(s, node, gradient, fontSize, opacity, false)
	} else if pattern := s.patterns.get(source); pattern != nil {
		fill = drawPattern != nil && drawPattern(s, node, pattern, fontSize, opacity, false)
	} else if fillColor != "" {
		c := color(fillColor)
		c.Alpha *= opacity
		s.stream.SetColor(c, false)
		fill = true
	}

	if strokeWidth := s.length(node.Get("stroke-width", "1px"), fontSize); strokeWidth != 0 {
		source, strokeColor := node.Paint("stroke", context)
		opacity := alphaValue(node.Get("stroke-opacity", "1"))
		if gradient := s.gradients.get(source); gradient != nil {
			stroke = drawGradient != nil && drawGradient(s, node, gradient, fontSize, opacity, true)
		} else if pattern := s.patterns.get(source); pattern != nil {
			stroke = drawPattern != nil && drawPattern(s, node, pattern, fontSize, opacity, true)
		} else if strokeColor != "" {
			c := color(strokeColor)
			c.Alpha *= opacity
			s.stream.SetColor(c, true)
			stroke = true
		}
		if stroke {
			s.stream.SetLineWidth(strokeWidth)
		}
	}

	var dashArray []float64
	for _, value := range strings.Fields(normalize(node.Get("stroke-dasharray", ""))) {
		if value != "none" {
			if len(dashArray) == maxDashArrayLength {
				fail("stroke-dasharray with more than %d lengths", maxDashArrayLength)
			}
			dashArray = append(dashArray, s.length(value, fontSize))
		}
	}
	allZero, anyNegative := true, false
	for _, v := range dashArray {
		allZero = allZero && v == 0
		anyNegative = anyNegative || v < 0
	}
	if len(dashArray) > 0 && !allZero && !anyNegative {
		offset := s.length(node.Get("stroke-dashoffset", ""), fontSize)
		if offset < 0 {
			sum := 0.0
			for _, v := range dashArray {
				sum += v
			}
			offset = sum - math.Mod(math.Abs(offset), sum)
		}
		s.stream.SetDash(dashArray, offset)
	} else {
		s.stream.SetDash(nil, 0)
	}

	lineCap := 0
	switch node.Get("stroke-linecap", "butt") {
	case "round":
		lineCap = 1
	case "square":
		lineCap = 2
	}
	s.stream.SetLineCap(lineCap)

	lineJoin := 0
	switch node.Get("stroke-linejoin", "miter") {
	case "round":
		lineJoin = 1
	case "bevel":
		lineJoin = 2
	}
	s.stream.SetLineJoin(lineJoin)

	miterLimit := mustFloat(node.Get("stroke-miterlimit", "4"))
	if miterLimit < 0 {
		miterLimit = 4
	}
	s.stream.SetMiterLimit(miterLimit)

	return fill, stroke
}
