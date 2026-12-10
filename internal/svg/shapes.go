package svg

import "math"

func init() {
	tags["circle"] = drawCircle
	tags["ellipse"] = drawEllipse
	tags["line"] = drawLine
	tags["polygon"] = drawPolygon
	tags["polyline"] = drawPolyline
	tags["rect"] = drawRect
}

// noVertex stands for the gap between two subpaths in Node.Vertices.
var noVertex = [2]float64{math.NaN(), math.NaN()}

func isNoVertex(v [2]float64) bool { return math.IsNaN(v[0]) && math.IsNaN(v[1]) }

// drawCircle draws a circle element.
func drawCircle(s *SVG, node *Node, fontSize float64) {
	r := s.length(node.Get("r", ""), fontSize)
	if r == 0 {
		return
	}
	ratio := r / math.Sqrt(math.Pi)
	cx, cy := s.point(node.Get("cx", ""), node.Get("cy", ""), fontSize)

	st := s.stream
	st.MoveTo(cx+r, cy)
	st.CurveTo(cx+r, cy+ratio, cx+ratio, cy+r, cx, cy+r)
	st.CurveTo(cx-ratio, cy+r, cx-r, cy+ratio, cx-r, cy)
	st.CurveTo(cx-r, cy-ratio, cx-ratio, cy-r, cx, cy-r)
	st.CurveTo(cx+ratio, cy-r, cx+r, cy-ratio, cx+r, cy)
	st.ClosePath()
}

// drawEllipse draws an ellipse element.
func drawEllipse(s *SVG, node *Node, fontSize float64) {
	rx, ry := s.point(node.Get("rx", ""), node.Get("ry", ""), fontSize)
	if rx == 0 || ry == 0 {
		return
	}
	ratioX := rx / math.Sqrt(math.Pi)
	ratioY := ry / math.Sqrt(math.Pi)
	cx, cy := s.point(node.Get("cx", ""), node.Get("cy", ""), fontSize)

	st := s.stream
	st.MoveTo(cx+rx, cy)
	st.CurveTo(cx+rx, cy+ratioY, cx+ratioX, cy+ry, cx, cy+ry)
	st.CurveTo(cx-ratioX, cy+ry, cx-rx, cy+ratioY, cx-rx, cy)
	st.CurveTo(cx-rx, cy-ratioY, cx-ratioX, cy-ry, cx, cy-ry)
	st.CurveTo(cx+ratioX, cy-ry, cx+rx, cy-ratioY, cx+rx, cy)
	st.ClosePath()
}

// drawLine draws a line element.
func drawLine(s *SVG, node *Node, fontSize float64) {
	x1, y1 := s.point(node.Get("x1", ""), node.Get("y1", ""), fontSize)
	x2, y2 := s.point(node.Get("x2", ""), node.Get("y2", ""), fontSize)
	s.stream.MoveTo(x1, y1)
	s.stream.LineTo(x2, y2)
	angle := math.Atan2(y2-y1, x2-x1)
	node.Vertices = append(node.Vertices,
		[2]float64{x1, y1}, [2]float64{math.Pi - angle, angle}, [2]float64{x2, y2})
}

// drawPolygon draws a polygon element.
func drawPolygon(s *SVG, node *Node, fontSize float64) {
	drawPolyline(s, node, fontSize)
	s.stream.ClosePath()
}

// drawPolyline draws a polyline element.
func drawPolyline(s *SVG, node *Node, fontSize float64) {
	points := normalize(node.Get("points", ""))
	if points == "" {
		return
	}
	// Each point takes at least two characters of the attribute.
	s.charge(len(points)/2, segmentsPerUnit, segmentWeight)
	x, y, points := point(s, points, fontSize)
	s.stream.MoveTo(x, y)
	node.Vertices = append(node.Vertices, [2]float64{x, y})
	for points != "" {
		xOld, yOld := x, y
		x, y, points = point(s, points, fontSize)
		// The marker angle is computed from swapped coordinates.
		angle := math.Atan2(y-yOld, x-xOld)
		node.Vertices = append(node.Vertices, [2]float64{math.Pi - angle, angle})
		s.stream.LineTo(x, y)
		node.Vertices = append(node.Vertices, [2]float64{x, y})
	}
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
