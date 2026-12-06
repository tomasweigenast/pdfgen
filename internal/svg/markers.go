package svg

import (
	"math"
	"strings"
)

func init() {
	drawMarkers = drawNodeMarkers
}

// drawNodeMarkers draws the markers of a node at its vertices, which it
// consumes.
func drawNodeMarkers(s *SVG, node *Node, fontSize float64, fillStroke bool) {
	vertices := node.Vertices
	node.Vertices = nil
	if len(vertices) == 0 {
		return
	}

	common := fragment(node.Get("marker", ""))
	markers := map[string]string{}
	for _, position := range []string{"start", "mid", "end"} {
		if value, ok := node.Attrib["marker-"+position]; ok {
			markers[position] = fragment(value)
		} else {
			markers[position] = common
		}
	}

	var angle, angle2 float64
	angleSet, angle2Set := false, false
	position := "start"

	for len(vertices) > 0 {
		// Calculate position and angle.
		point := vertices[0]
		vertices = vertices[1:]
		var angles *[2]float64
		if len(vertices) > 0 {
			if v := vertices[0]; !isNoVertex(v) {
				angles = &v
			}
			vertices = vertices[1:]
		}
		if angles != nil {
			if position == "start" {
				angle = math.Pi - angles[0]
			} else {
				if !angle2Set {
					fail("unsupported operand type(s) for +: 'NoneType' and 'float'")
				}
				angle = (angle2 + math.Pi - angles[0]) / 2
			}
			angleSet = true
			angle2, angle2Set = angles[1], true
		} else {
			angle, angleSet = angle2, angle2Set
			position = "end"
		}

		next := "start"
		if angles != nil {
			next = "mid"
		}

		// Draw marker.
		marker := s.markers.get(markers[position])
		if marker == nil {
			position = next
			continue
		}

		// Calculate position, scale and clipping.
		translateX, translateY := s.point(marker.Get("refX", ""), marker.Get("refY", ""), fontSize)
		markerWidth, markerHeight := s.point(marker.Get("markerWidth", "3"), marker.Get("markerHeight", "3"), fontSize)
		var scaleX, scaleY float64
		var clipBox [4]float64
		if marker.Has("viewBox") {
			scaleX, scaleY, _, _ = preserveRatio(s, marker, fontSize, markerWidth, markerHeight, nil)

			viewbox := marker.Viewbox()
			if len(viewbox) != 4 {
				fail("viewBox must have 4 values, not %d", len(viewbox))
			}
			clipX, clipY, viewboxWidth, viewboxHeight := viewbox[0], viewbox[1], viewbox[2], viewbox[3]

			align, _, _ := strings.Cut(marker.Get("preserveAspectRatio", "xMidYMid"), " ")
			var xPosition, yPosition string
			if align == "none" {
				xPosition, yPosition = "min", "min"
			} else {
				xPosition = strings.ToLower(pySlice(align, 1, 4))
				yPosition = strings.ToLower(pySlice(align, 5, len(align)))
			}

			switch xPosition {
			case "mid":
				clipX += (viewboxWidth - markerWidth/scaleX) / 2
			case "max":
				clipX += viewboxWidth - markerWidth/scaleX
			}
			switch yPosition {
			case "mid":
				clipY += (viewboxHeight - markerHeight/scaleY) / 2
			case "max":
				clipY += viewboxHeight - markerHeight/scaleY
			}

			clipBox = [4]float64{clipX, clipY, markerWidth / scaleX, markerHeight / scaleY}
		} else {
			scaleX, scaleY = 1, 1
			clipBox = [4]float64{0, 0, markerWidth, markerHeight}
		}

		// Scale.
		if marker.Get("markerUnits", "") != "userSpaceOnUse" {
			scale := s.length(node.Get("stroke-width", "1"), fontSize)
			scaleX *= scale
			scaleY *= scale
		}

		// Override angle.
		switch orient := marker.Get("orient", "0"); {
		case orient != "auto" && orient != "auto-start-reverse":
			angle, angleSet = radians(mustFloat(orient)), true
		case orient == "auto-start-reverse" && position == "start":
			if !angleSet {
				fail("unsupported operand type(s) for +=: 'NoneType' and 'float'")
			}
			angle += radians(180)
		}

		// Draw marker path.
		for _, child := range marker.Children() {
			if !angleSet {
				fail("must be real number, not NoneType")
			}
			if isNoVertex(point) {
				fail("Value after * must be an iterable, not NoneType")
			}
			st := s.stream
			st.PushState()
			st.Transform(
				scaleX*math.Cos(angle), scaleX*math.Sin(angle),
				-scaleY*math.Sin(angle), scaleY*math.Cos(angle),
				point[0], point[1])
			st.Transform(1, 0, 0, 1, -translateX, -translateY)

			if overflow := marker.Get("overflow", "hidden"); overflow == "hidden" || overflow == "scroll" {
				st.Rectangle(clipBox[0], clipBox[1], clipBox[2], clipBox[3])
				st.Clip(false)
				st.EndPath()
			}

			s.drawNode(child, fontSize, fillStroke, node)
			st.PopState()
		}

		position = next
	}
}
