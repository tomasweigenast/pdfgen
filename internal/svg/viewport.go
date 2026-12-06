package svg

func init() {
	tags["svg"] = drawSVG
}

// drawSVG sets the viewport of an svg element: its position, its size,
// the clipping of nested elements and the viewBox transform.
func drawSVG(s *SVG, node *Node, fontSize float64) {
	x, y := s.point(node.Get("x", ""), node.Get("y", ""), fontSize)
	s.stream.Transform(1, 0, 0, 1, x, y)
	var width, height float64
	switch {
	case s.tree == node:
		width, height = s.concreteWidth, s.concreteHeight
	case !node.Has("width") || !node.Has("height"):
		node.SetTag("g")
		box := emptyBoundingBox
		if boundingBox != nil {
			box = boundingBox(s, node, fontSize, true)
		}
		if box.Valid() {
			width = box[0] + box[2]
			height = box[1] + box[3]
		}
		node.SetTag("svg")
	default:
		width, height = s.point(node.Get("width", ""), node.Get("height", ""), fontSize)
	}
	s.setSVGSize(node, width, height)
	scaleX, scaleY, translateX, translateY := preserveRatio(s, node, fontSize, width, height, nil)
	if s.tree != node && node.Get("overflow", "hidden") == "hidden" {
		s.stream.Rectangle(0, 0, width, height)
		s.stream.Clip(false)
		s.stream.EndPath()
	}
	s.stream.Transform(scaleX, 0, 0, scaleY, translateX, translateY)
}
