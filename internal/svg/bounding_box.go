package svg

import (
	"math"
	"strings"
	"unicode/utf8"
)

func init() {
	boundingBox = nodeBoundingBox
}

// boundingBoxMethods computes the bounding box of each tag, without its
// stroke.
var boundingBoxMethods map[string]func(s *SVG, node *Node, fontSize float64) BoundingBox

func init() {
	boundingBoxMethods = map[string]func(s *SVG, node *Node, fontSize float64) BoundingBox{
		"rect":     boundingBoxRect,
		"circle":   boundingBoxCircle,
		"ellipse":  boundingBoxEllipse,
		"line":     boundingBoxLine,
		"polyline": boundingBoxPolyline,
		"polygon":  boundingBoxPolyline,
		"path":     boundingBoxPath,
		"g":        boundingBoxG,
		"use":      boundingBoxUse,
		"marker":   boundingBoxG,
		"text":     boundingBoxText,
		"tspan":    boundingBoxText,
		"textPath": boundingBoxText,
	}
}

// nodeBoundingBox returns the bounding box of any node, or
// emptyBoundingBox.
func nodeBoundingBox(s *SVG, node *Node, fontSize float64, stroke bool) BoundingBox {
	// Use elements can reference their own ancestors.
	s.boxDepth++
	defer func() { s.boxDepth-- }()
	if s.boxDepth > maxDrawDepth {
		fail("bounding boxes nested too deeply")
	}
	s.visit()
	method := boundingBoxMethods[node.Tag()]
	if method == nil {
		return emptyBoundingBox
	}
	box := method(s, node, fontSize)
	if !box.Valid() {
		return emptyBoundingBox
	}
	if stroke && node.Tag() != "g" {
		if source, color := node.Paint("stroke", nil); source != "" || color != "" {
			strokeWidth := s.length(node.Get("stroke-width", "1px"), fontSize)
			box = BoundingBox{
				box[0] - strokeWidth/2, box[1] - strokeWidth/2,
				box[2] + strokeWidth, box[3] + strokeWidth,
			}
		}
	}
	return box
}

func boundingBoxRect(s *SVG, node *Node, fontSize float64) BoundingBox {
	x, y := s.point(node.Get("x", ""), node.Get("y", ""), fontSize)
	width, height := s.point(node.Get("width", ""), node.Get("height", ""), fontSize)
	return BoundingBox{x, y, width, height}
}

func boundingBoxCircle(s *SVG, node *Node, fontSize float64) BoundingBox {
	cx, cy := s.point(node.Get("cx", ""), node.Get("cy", ""), fontSize)
	r := s.length(node.Get("r", ""), fontSize)
	return BoundingBox{cx - r, cy - r, 2 * r, 2 * r}
}

func boundingBoxEllipse(s *SVG, node *Node, fontSize float64) BoundingBox {
	rx, ry := s.point(node.Get("rx", ""), node.Get("ry", ""), fontSize)
	cx, cy := s.point(node.Get("cx", ""), node.Get("cy", ""), fontSize)
	return BoundingBox{cx - rx, cy - ry, 2 * rx, 2 * ry}
}

func boundingBoxLine(s *SVG, node *Node, fontSize float64) BoundingBox {
	x1, y1 := s.point(node.Get("x1", ""), node.Get("y1", ""), fontSize)
	x2, y2 := s.point(node.Get("x2", ""), node.Get("y2", ""), fontSize)
	x, y := nanMin(x1, x2), nanMin(y1, y2)
	return BoundingBox{x, y, nanMax(x1, x2) - x, nanMax(y1, y2) - y}
}

// extendPoints extends a box to include points, which must not be empty.
func extendPoints(box BoundingBox, points [][2]float64) BoundingBox {
	if len(points) == 0 {
		fail("not enough values to unpack")
	}
	return box.Extend(points...)
}

func boundingBoxPolyline(s *SVG, node *Node, fontSize float64) BoundingBox {
	var points [][2]float64
	normalized := normalize(node.Get("points", ""))
	s.charge(len(normalized)/2, segmentsPerUnit, segmentWeight)
	for normalized != "" {
		var x, y float64
		x, y, normalized = point(s, normalized, fontSize)
		points = append(points, [2]float64{x, y})
	}
	return extendPoints(emptyBoundingBox, points)
}

// isPathLetter reports whether a token is made of path letters, as a
// substring of them, like the empty string.
func isPathLetter(token string) bool { return strings.Contains(pathLetters, token) }

// pathFlag reads a flag of an arc, which may not be separated from what
// follows, and returns whether it is set.
func pathFlag(data string) (set bool, rest string) {
	// Runes are read from the front of the string: converting the whole of
	// the remaining data for each flag would make a path of arcs quadratic.
	if data == "" {
		fail("string index out of range in an arc")
	}
	r, n := utf8.DecodeRuneInString(data)
	flag := string(r)
	rest = trimSpace(data[n:])
	for {
		last := flag[len(flag)-1]
		if isDigit(last) {
			break
		}
		if rest == "" {
			fail("string index out of range in an arc")
		}
		r, n = utf8.DecodeRuneInString(rest)
		flag += string(r)
		rest = trimSpace(rest[n:])
	}
	n2, ok := parseInt(flag)
	if !ok {
		fail("invalid literal for int(): %q", flag)
	}
	return n2 != 0, rest
}

// parseInt parses an integer: white space around it
// and a sign are allowed.
func parseInt(s string) (int, bool) {
	s = trimSpace(s)
	negative := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		negative = s[0] == '-'
		s = s[1:]
	}
	if s == "" {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return 0, false
		}
		if n < math.MaxInt32 {
			n = n*10 + int(s[i]-'0')
		}
	}
	if negative {
		n = -n
	}
	return n, true
}

func boundingBoxPath(s *SVG, node *Node, fontSize float64) BoundingBox {
	var b strings.Builder
	for _, c := range node.Get("d", "") {
		if c < 0x80 && strings.IndexByte(pathLetters, byte(c)) >= 0 {
			b.WriteString(" " + string(c) + " ")
		} else {
			b.WriteRune(c)
		}
	}
	pathData := normalize(b.String())

	box := emptyBoundingBox
	var previousX, previousY float64
	letter := byte('M') // Move as default
	commands := 0
	defer func() { s.charge(commands, segmentsPerUnit, segmentWeight) }()
	for pathData != "" {
		commands++
		pathData = trimSpace(pathData)
		if first, _ := cutSpace(pathData); isPathLetter(first) {
			var token string
			token, pathData = cutSpace(pathData)
			letter = token[0]
		}
		progress := len(pathData)
		consumed := true

		switch letter {
		case 'a', 'A':
			rx, ry, rest := point(s, pathData, fontSize)
			pathData = rest
			rotationText, rest, found := strings.Cut(pathData, " ")
			if !found {
				fail("not enough values to unpack in an arc")
			}
			pathData = rest
			rotation := radians(mustFloat(rotationText))

			var large, sweep bool
			large, pathData = pathFlag(pathData)
			sweep, pathData = pathFlag(pathData)

			var x, y float64
			x, y, pathData = point(s, pathData, fontSize)
			if letter == 'a' {
				x += previousX
				y += previousY
			}

			x1, y1, width, height := ellipticalArcBoundingBox(
				previousX, previousY, rx, ry, rotation, large, sweep, x, y)
			box = box.Extend([2]float64{x1, y1}, [2]float64{x1 + width, y1 + height})
			previousX, previousY = x, y

		case 'c', 'C':
			x1, y1, rest := point(s, pathData, fontSize)
			x2, y2, rest := point(s, rest, fontSize)
			x, y, rest := point(s, rest, fontSize)
			pathData = rest
			if letter == 'c' {
				x1, y1 = x1+previousX, y1+previousY
				x2, y2 = x2+previousX, y2+previousY
				x, y = x+previousX, y+previousY
			}
			box = box.Extend([2]float64{x1, y1}, [2]float64{x2, y2}, [2]float64{x, y})
			previousX, previousY = x, y

		case 'h', 'H':
			var xs string
			xs, pathData = cutSpace(pathData)
			x, _ := s.point(xs, "0", fontSize)
			if letter == 'h' {
				x += previousX
			}
			box = box.Extend([2]float64{x, previousY})
			previousX = x

		case 'l', 'L', 'm', 'M', 't', 'T':
			x, y, rest := point(s, pathData, fontSize)
			pathData = rest
			if letter == 'l' || letter == 'm' || letter == 't' {
				x += previousX
				y += previousY
			}
			box = box.Extend([2]float64{x, y})
			previousX, previousY = x, y

		case 'q', 'Q', 's', 'S':
			x1, y1, rest := point(s, pathData, fontSize)
			x, y, rest := point(s, rest, fontSize)
			pathData = rest
			if letter == 'q' || letter == 's' {
				x1, y1 = x1+previousX, y1+previousY
				x, y = x+previousX, y+previousY
			}
			box = box.Extend([2]float64{x1, y1}, [2]float64{x, y})
			previousX, previousY = x, y

		case 'v', 'V':
			var ys string
			ys, pathData = cutSpace(pathData)
			_, y := s.point("0", ys, fontSize)
			if letter == 'v' {
				y += previousY
			}
			box = box.Extend([2]float64{previousX, y})
			previousY = y

		default:
			consumed = false
		}

		pathData = trimSpace(pathData)
		if !consumed && len(pathData) == progress && pathData != "" {
			// Values following a command that takes none are never read.
			fail("unexpected values after path command %q", letter)
		}
	}
	return box
}

// textBoundingBox returns the bounding box of the text drawn by node, or
// emptyBoundingBox while the node has not been drawn.
func textBoundingBox(node *Node) BoundingBox {
	if node.TextBoundingBox == (BoundingBox{}) {
		return emptyBoundingBox
	}
	return node.TextBoundingBox
}

func boundingBoxText(_ *SVG, node *Node, _ float64) BoundingBox {
	return textBoundingBox(node)
}

func boundingBoxG(s *SVG, node *Node, fontSize float64) BoundingBox {
	box := emptyBoundingBox
	for _, child := range node.Children() {
		childBox, ok := s.calculateBoundingBox(child, fontSize, true)
		if !ok || !childBox.Valid() {
			continue
		}
		childBox = transformBoundingBox(s, child, fontSize, childBox)
		box = box.Extend(
			[2]float64{childBox[0], childBox[1]},
			[2]float64{childBox[0] + childBox[2], childBox[1] + childBox[3]})
	}
	return box
}

func boundingBoxUse(s *SVG, node *Node, fontSize float64) BoundingBox {
	tree := useTree(s, node)
	if tree == nil {
		return emptyBoundingBox
	}
	x, y := s.point(node.Get("x", ""), node.Get("y", ""), fontSize)
	box := nodeBoundingBox(s, tree, fontSize, true)
	box = BoundingBox{box[0] + x, box[1] + y, box[2], box[3]}
	return transformBoundingBox(s, tree, fontSize, box)
}

// transformBoundingBox applies the transform of a node to a bounding box.
func transformBoundingBox(s *SVG, node *Node, fontSize float64, box BoundingBox) BoundingBox {
	m, ok := s.nodeTransform(node, fontSize)
	if !ok {
		return box
	}
	apply := func(x, y float64) [2]float64 {
		return [2]float64{m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]}
	}
	minX, minY := box[0], box[1]
	maxX, maxY := minX+box[2], minY+box[3]
	return emptyBoundingBox.Extend(
		apply(minX, minY), apply(minX, maxY), apply(maxX, minY), apply(maxX, maxY))
}

// ellipticalArcBoundingBox returns the bounding box of the arc of an
// ellipse (SVG 1.1 §F.6.5) from (x1, y1) to (x, y).
func ellipticalArcBoundingBox(x1, y1, rx, ry, phi float64, large, sweep bool, x, y float64) (float64, float64, float64, float64) {
	rx, ry = math.Abs(rx), math.Abs(ry)
	endpoints := func() (float64, float64, float64, float64) {
		return nanMin(x, x1), nanMin(y, y1), math.Abs(x - x1), math.Abs(y - y1)
	}
	if rx == 0 || ry == 0 {
		return endpoints()
	}

	x1prime := math.Cos(phi)*(x1-x)/2 + math.Sin(phi)*(y1-y)/2
	y1prime := -math.Sin(phi)*(x1-x)/2 + math.Cos(phi)*(y1-y)/2

	radicant := square(rx)*square(ry) - square(rx)*square(y1prime) - square(ry)*square(x1prime)
	denominator := square(rx)*square(y1prime) + square(ry)*square(x1prime)
	if denominator == 0 {
		fail("float division by zero")
	}
	radicant /= denominator
	var cxprime, cyprime float64

	if radicant < 0 {
		ratio := rx / ry
		radicant = square(y1prime) + square(x1prime)/square(ratio)
		if radicant < 0 {
			return endpoints()
		}
		ry = math.Sqrt(radicant)
		rx = ratio * ry
	} else {
		factor := math.Sqrt(radicant)
		if large == sweep {
			factor = -factor
		}
		cxprime = factor * rx * y1prime / ry
		cyprime = -factor * ry * x1prime / rx
	}

	cx := cxprime*math.Cos(phi) - cyprime*math.Sin(phi) + (x1+x)/2
	cy := cxprime*math.Sin(phi) + cyprime*math.Cos(phi) + (y1+y)/2

	var minX, maxX, minY, maxY, tminX, tmaxX, tminY, tmaxY float64
	switch {
	case phi == 0 || phi == math.Pi:
		minX, tminX = cx-rx, math.Atan2(0, -rx)
		maxX, tmaxX = cx+rx, math.Atan2(0, rx)
		minY, tminY = cy-ry, math.Atan2(-ry, 0)
		maxY, tmaxY = cy+ry, math.Atan2(ry, 0)
	case phi == math.Pi/2 || phi == 3*math.Pi/2:
		minX, tminX = cx-ry, math.Atan2(0, -ry)
		maxX, tmaxX = cx+ry, math.Atan2(0, ry)
		minY, tminY = cy-rx, math.Atan2(-rx, 0)
		maxY, tmaxY = cy+rx, math.Atan2(rx, 0)
	default:
		tminX = -math.Atan(ry * math.Tan(phi) / rx)
		tmaxX = math.Pi - math.Atan(ry*math.Tan(phi)/rx)
		minX = cx + rx*math.Cos(tminX)*math.Cos(phi) - ry*math.Sin(tminX)*math.Sin(phi)
		maxX = cx + rx*math.Cos(tmaxX)*math.Cos(phi) - ry*math.Sin(tmaxX)*math.Sin(phi)
		if minX > maxX {
			minX, maxX = maxX, minX
			tminX, tmaxX = tmaxX, tminX
		}
		tmpY := cy + rx*math.Cos(tminX)*math.Sin(phi) + ry*math.Sin(tminX)*math.Cos(phi)
		tminX = math.Atan2(minX-cx, tmpY-cy)
		tmpY = cy + rx*math.Cos(tmaxX)*math.Sin(phi) + ry*math.Sin(tmaxX)*math.Cos(phi)
		tmaxX = math.Atan2(maxX-cx, tmpY-cy)

		tminY = math.Atan(ry / (math.Tan(phi) * rx))
		tmaxY = math.Atan(ry/(math.Tan(phi)*rx)) + math.Pi
		minY = cy + rx*math.Cos(tminY)*math.Sin(phi) + ry*math.Sin(tminY)*math.Cos(phi)
		maxY = cy + rx*math.Cos(tmaxY)*math.Sin(phi) + ry*math.Sin(tmaxY)*math.Cos(phi)
		if minY > maxY {
			minY, maxY = maxY, minY
			tminY, tmaxY = tmaxY, tminY
		}
		tmpX := cx + rx*math.Cos(tminY)*math.Cos(phi) - ry*math.Sin(tminY)*math.Sin(phi)
		tminY = math.Atan2(tmpX-cx, minY-cy)
		tmpX = cx + rx*math.Cos(tmaxY)*math.Cos(phi) - ry*math.Sin(tmaxY)*math.Sin(phi)
		tmaxY = math.Atan2(maxY-cy, tmpX-cx)
	}

	angle1 := math.Atan2(y1-cy, x1-cx)
	angle2 := math.Atan2(y-cy, x-cx)
	if !sweep {
		angle1, angle2 = angle2, angle1
	}
	otherArc := false
	if angle1 > angle2 {
		angle1, angle2 = angle2, angle1
		otherArc = true
	}

	// outside reports whether the angle t is out of the arc.
	outside := func(t float64) bool {
		out := angle1 > t || angle2 < t
		if otherArc {
			return !out
		}
		return out
	}
	if outside(tminX) {
		minX = nanMin(x, x1)
	}
	if outside(tmaxX) {
		maxX = nanMax(x, x1)
	}
	if outside(tminY) {
		minY = nanMin(y, y1)
	}
	if outside(tmaxY) {
		maxY = nanMax(y, y1)
	}
	return minX, minY, maxX - minX, maxY - minY
}
