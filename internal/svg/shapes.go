package svg

import "math"

func init() {
	tags["rect"] = drawRect
}

// drawRect draws a rect element, with rounded corners when rx or ry is set.
func drawRect(s *SVG, node *Node, fontSize float64) {
	width, height := s.point(node.Get("width", ""), node.Get("height", ""), fontSize)
	if width <= 0 || height <= 0 {
		return
	}
	x, y := s.point(node.Get("x", ""), node.Get("y", ""), fontSize)

	rxAttr, hasRx := node.Attrib["rx"]
	ryAttr, hasRy := node.Attrib["ry"]
	if rxAttr != "" && !hasRy {
		ryAttr = rxAttr
	} else if ryAttr != "" && !hasRx {
		rxAttr = ryAttr
	}
	rx, ry := s.point(rxAttr, ryAttr, fontSize)

	if rx == 0 || ry == 0 {
		s.stream.Rectangle(x, y, width, height)
		return
	}

	if rx > width/2 {
		rx = width / 2
	}
	if ry > height/2 {
		ry = height / 2
	}

	// Quarter ellipses approximated by cubic Bézier curves.
	arcToBezier := 4 * (math.Pow(2, .5) - 1) / 3
	c1, c2 := arcToBezier*rx, arcToBezier*ry

	st := s.stream
	st.MoveTo(x+rx, y)
	st.LineTo(x+width-rx, y)
	st.CurveTo(x+width-rx+c1, y, x+width, y+c2, x+width, y+ry)
	st.LineTo(x+width, y+height-ry)
	st.CurveTo(x+width, y+height-ry+c2, x+width+c1-rx, y+height, x+width-rx, y+height)
	st.LineTo(x+rx, y+height)
	st.CurveTo(x+rx-c1, y+height, x, y+height-c2, x, y+height-ry)
	st.LineTo(x, y+ry)
	st.CurveTo(x, y+ry-c2, x+rx-c1, y, x+rx, y)
	st.ClosePath()
}
