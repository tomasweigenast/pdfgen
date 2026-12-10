package svg

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tomasweigenast/pdfgen/internal/matrix"
)

func init() {
	tags["path"] = drawPath
}

const pathLetters = "achlmqstvzACHLMQSTVZ"

// Work done by one node, in items per unit of the nodes budget. A node counts
// as one unit by itself; the budget would otherwise not see a marker, a use
// element or a pattern repeating a node with thousands of segments or
// letters, and the work is the product of the two.
const (
	segmentsPerUnit = 32 // path segments and polyline points
	lettersPerUnit  = 4  // letters of a text, which are laid out one by one
	stopsPerUnit    = 4  // color stops of a gradient, written for each shape it paints
)

// Weight of an item in the budget of drawn nodes shared by all the vector
// images of the page's document (stream.MaxDrawnNodes), in 64ths of a node.
// That budget bounds what the images leave in the page content and
// resources, a node leaving about 200 bytes, so the weights follow the
// memory an item takes rather than the time it takes to draw.
const (
	segmentWeight   = 8   // about 25 bytes of path operators
	letterWeight    = 48  // a glyph and its positioning, about 150 bytes
	primitiveWeight = 16  // a transformation or blend mode, about 40 bytes
	stopWeight      = 576 // two interpolation functions, about 1.8 kB
)

// charge adds the work of a node to the nodes budget, failing the drawing
// when it is exhausted. items are counted perUnit to the unit, and weight
// 64ths of a node each in the budget of the document.
func (s *SVG) charge(items, perUnit, weight int) {
	s.chargeDocument(items * weight / 64)
	units := items / perUnit
	if units == 0 {
		return
	}
	if s.visited == nil {
		s.visited = new(int)
	}
	*s.visited += units
	if *s.visited > s.elements+maxExpandedNodes {
		fail("too much drawn: the document is too large to expand")
	}
}

// pathCommand is a path letter and the data that follows it.
type pathCommand struct {
	letter byte
	data   string
}

// splitPath splits a normalized path into commands. Anything before the
// first letter is ignored. It reads the string once.
func splitPath(d string) []pathCommand {
	var commands []pathCommand
	start := -1
	for i := 0; i < len(d); i++ {
		if strings.IndexByte(pathLetters, d[i]) < 0 {
			continue
		}
		if start >= 0 {
			commands[len(commands)-1].data = d[start:i]
		}
		commands = append(commands, pathCommand{letter: d[i]})
		start = i + 1
	}
	if start >= 0 {
		commands[len(commands)-1].data = d[start:]
	}
	return commands
}

// rotate rotates the point (x, y) by angle around the origin.
func rotate(x, y, angle float64) (float64, float64) {
	return x*math.Cos(angle) - y*math.Sin(angle), y*math.Cos(angle) + x*math.Sin(angle)
}

// isClose reports whether a and b are equal within a relative tolerance
// of 1e-9.
func isClose(a, b float64) bool {
	if a == b {
		return true
	}
	if math.IsInf(a, 0) || math.IsInf(b, 0) {
		return false
	}
	return math.Abs(a-b) <= 1e-9*math.Max(math.Abs(a), math.Abs(b))
}

// radians converts degrees to radians, multiplying by a rounded factor.
func radians(degrees float64) float64 {
	factor := math.Pi
	factor /= 180
	return degrees * factor
}

func formatFloat(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

// trimSpace removes the white space around s.
func trimSpace(s string) string { return strings.TrimFunc(s, isSpace) }

// cutSpace splits s after its first space. The rest is empty when s has
// none.
func cutSpace(s string) (first, rest string) {
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

// drawPath draws a path element. A malformed path fails the document in
// the same cases a missing value would.
func drawPath(s *SVG, node *Node, fontSize float64) {
	var b strings.Builder
	d := node.Get("d", "")
	for i := 0; i < len(d); i++ {
		if strings.IndexByte(pathLetters, d[i]) >= 0 {
			b.WriteByte(' ')
			b.WriteByte(d[i])
			b.WriteByte(' ')
		} else {
			b.WriteByte(d[i])
		}
	}
	commands := splitPath(trimSpace(normalize(b.String())))

	st := s.stream
	var curX, curY float64
	st.MoveTo(curX, curY)
	var lastLetter byte

	// Variables of the previous commands, as the smooth curves and the
	// relative arcs need them.
	var x, y, x1, y1, x2, y2, x3, y3 float64
	var xSet, ySet bool
	var first [2]float64
	var hasFirst bool

	// Commands put back to be run next, last in first out.
	var pending []pathCommand
	next := 0

	segments := 0
	defer func() { s.charge(segments, segmentsPerUnit, segmentWeight) }()
	for len(pending) > 0 || next < len(commands) {
		segments++
		var cmd pathCommand
		if n := len(pending); n > 0 {
			cmd, pending = pending[n-1], pending[:n-1]
		} else {
			cmd, next = commands[next], next+1
		}
		letter := cmd.letter
		data := trimSpace(cmd.data)
		isM := letter == 'm' || letter == 'M'
		isZ := letter == 'z' || letter == 'Z'
		lastIsZ := lastLetter == 'z' || lastLetter == 'Z'

		if (lastLetter == 0 || lastIsZ) && !isM {
			node.Vertices = append(node.Vertices, [2]float64{curX, curY})
			first, hasFirst = [2]float64{curX, curY}, true
		}
		if lastLetter == 0 || lastIsZ || lastLetter == 'm' || lastLetter == 'M' {
			hasFirst = false
		}
		if !isM && !isZ && !hasFirst {
			first, hasFirst = [2]float64{curX, curY}, true
		}

		switch letter {
		case 'a', 'A':
			x1, y1 = curX, curY
			rx, ry, rest := point(s, data, fontSize)
			data = rest
			rotationText, rest, found := strings.Cut(data, " ")
			if !found {
				fail("not enough values to unpack in an arc")
			}
			data = rest
			rotation := radians(mustFloat(rotationText))

			// The large and sweep flags may not be separated from the
			// following values, so a single character is read for each.
			readFlag := func() rune {
				if data == "" {
					fail("string index out of range in an arc")
				}
				r, n := utf8.DecodeRuneInString(data)
				data = trimSpace(data[n:])
				return r
			}
			largeFlag := readFlag()
			sweepFlag := readFlag()

			x3, y3, data = point(s, data, fontSize)
			if letter == 'a' {
				x3 += x1
				y3 += y1
			}

			flag := func(r rune) int {
				if r < '0' || r > '9' {
					fail("invalid literal for int(): %q", string(r))
				}
				return int(r - '0')
			}
			largeValue, sweepValue := flag(largeFlag), flag(sweepFlag)
			if largeValue > 1 || sweepValue > 1 {
				continue
			}
			large, sweep := largeValue == 1, sweepValue == 1

			// A radius of zero means a straight line.
			if rx == 0 || ry == 0 {
				if data = trimSpace(data); data != "" {
					// The next command keeps the arc letter when it is
					// omitted.
					pending = append(pending, pathCommand{letter, data})
				}
				pending = append(pending, pathCommand{'L', formatFloat(x3) + " " + formatFloat(y3)})
				continue
			}

			// Cancel the rotation of the second point.
			xe, ye := rotate(x3-x1, y3-y1, -rotation)
			yScale := ry / rx
			ye /= yScale

			// Find the angle between the second point and the x axis.
			angle := math.Atan2(ye, xe)

			// Put the second point onto the x axis.
			xe = math.Sqrt(square(xe) + square(ye))
			ye = 0

			// Update the x radius if it is too small.
			rx = nanMax(rx, xe/2)

			// Find one circle centre.
			xc := xe / 2
			// The products are rounded before the subtraction: a fused
			// multiply-subtract can make the difference of equal squares
			// negative, and its root NaN.
			yc := math.Sqrt(square(rx) - square(xc))

			// Choose between the two circles according to flags.
			if large == sweep {
				yc = -yc
			}

			// Put the second point and the center back to their positions.
			xe, ye = rotate(xe, ye, angle)
			xc, yc = rotate(xc, yc, angle)

			// Find the drawing angles.
			angle1 := math.Atan2(-yc, -xc)
			angle2 := math.Atan2(ye-yc, xe-xc)
			for angle1 < 0 || angle2 < 0 {
				angle1 += 2 * math.Pi
				angle2 += 2 * math.Pi
			}

			// Store the tangent angles.
			node.Vertices = append(node.Vertices, [2]float64{-angle1, -angle2})

			// Fix angles to follow large arc flag.
			if isClose(math.Abs(angle2-angle1), math.Pi) {
				if sweep && angle2 < angle1 {
					angle1 -= 2 * math.Pi
				} else if !sweep && angle2 > angle1 {
					angle2 -= 2 * math.Pi
				}
			} else if large == (math.Abs(angle2-angle1) < math.Pi) {
				if angle1 > angle2 {
					angle1 -= 2 * math.Pi
				} else {
					angle2 -= 2 * math.Pi
				}
			}

			// Split arc into 3 Bézier curves when larger than pi.
			angles := [][2]float64{{angle1, angle2}}
			if large {
				step := (angle2 - angle1) / 3
				angles = [][2]float64{
					{angle1, angle1 + step},
					{angle1 + step, angle1 + 2*step},
					{angle1 + 2*step, angle2},
				}
			}

			// Draw Bézier curves.
			m := matrix.New(
				math.Cos(rotation), math.Sin(rotation),
				-math.Sin(rotation)*yScale, math.Cos(rotation)*yScale,
				x1, y1)
			h := 4 / 3.0 * math.Tan((angles[0][1]-angles[0][0])/4)
			for _, a := range angles {
				a1, a2 := a[0], a[1]
				p1x, p1y := m.TransformPoint(
					xc+rx*math.Cos(a1)-h*rx*math.Sin(a1),
					yc+rx*math.Sin(a1)+h*rx*math.Cos(a1))
				p2x, p2y := m.TransformPoint(
					xc+rx*math.Cos(a2)+h*rx*math.Sin(a2),
					yc+rx*math.Sin(a2)-h*rx*math.Cos(a2))
				p3x, p3y := m.TransformPoint(
					xc+rx*math.Cos(a2),
					yc+rx*math.Sin(a2))
				st.CurveTo(p1x, p1y, p2x, p2y, p3x, p3y)
			}

			curX, curY = x3, y3

		case 'c', 'C':
			x, y, xSet, ySet = curX, curY, true, true
			x1, y1, data = point(s, data, fontSize)
			x2, y2, data = point(s, data, fontSize)
			x3, y3, data = point(s, data, fontSize)
			if letter == 'c' {
				x1 += x
				x2 += x
				x3 += x
				y1 += y
				y2 += y
				y3 += y
			}
			node.Vertices = append(node.Vertices, [2]float64{
				-math.Atan2(y-y1, x-x1), math.Atan2(y3-y2, x3-x2)})
			st.CurveTo(x1, y1, x2, y2, x3, y3)
			curX, curY = x3, y3

		case 'h', 'H':
			var token string
			token, data = cutSpace(data)
			oldX, oldY := curX, curY
			x, _ = s.point(token, "", fontSize)
			xSet = true
			if letter == 'h' {
				x += oldX
			}
			angle := 0.0
			if !(x > oldX) {
				angle = math.Pi
			}
			node.Vertices = append(node.Vertices, [2]float64{math.Pi - angle, angle})
			st.LineTo(x, oldY)
			curX, curY = x, oldY

		case 'l', 'L':
			x, y, data = point(s, data, fontSize)
			xSet, ySet = true, true
			oldX, oldY := curX, curY
			if letter == 'l' {
				x += oldX
				y += oldY
			}
			angle := math.Atan2(y-oldY, x-oldX)
			node.Vertices = append(node.Vertices, [2]float64{math.Pi - angle, angle})
			st.LineTo(x, y)
			curX, curY = x, y

		case 'm', 'M':
			x, y, data = point(s, data, fontSize)
			xSet, ySet = true, true
			if lastLetter != 0 && !lastIsZ {
				node.Vertices = append(node.Vertices, noVertex)
			}
			if letter == 'm' {
				x += curX
				y += curY
			}
			st.MoveTo(x, y)
			curX, curY = x, y

		case 'q', 'Q', 't', 'T':
			x1, y1 = curX, curY
			if letter == 'q' || letter == 'Q' {
				x2, y2, data = point(s, data, fontSize)
			} else {
				if lastLetter == 0 {
					fail("path data ends after a command")
				}
				if !strings.ContainsRune("QqTt", rune(lastLetter)) {
					if !xSet || !ySet {
						fail("local variable referenced before assignment")
					}
					x2, y2, x3, y3 = x, y, x, y
				}
				x2 = x1 + x3 - x2
				y2 = y1 + y3 - y2
			}
			x3, y3, data = point(s, data, fontSize)
			if letter == 'q' {
				x2 += x1
				y2 += y1
			}
			if letter == 'q' || letter == 't' {
				x3 += x1
				y3 += y1
			}
			xq1 := x2*2/3 + x1/3
			yq1 := y2*2/3 + y1/3
			xq2 := x2*2/3 + x3/3
			yq2 := y2*2/3 + y3/3
			st.CurveTo(xq1, yq1, xq2, yq2, x3, y3)
			node.Vertices = append(node.Vertices, [2]float64{0, 0})
			curX, curY = x3, y3

		case 's', 'S':
			x, y, xSet, ySet = curX, curY, true, true
			if lastLetter == 0 {
				fail("path data ends after a command")
			}
			if strings.ContainsRune("csCS", rune(lastLetter)) {
				x1 = x3 + (x3 - x2)
				y1 = y3 + (y3 - y2)
			} else {
				x1, y1 = x, y
			}
			x2, y2, data = point(s, data, fontSize)
			x3, y3, data = point(s, data, fontSize)
			if letter == 's' {
				x2 += x
				x3 += x
				y2 += y
				y3 += y
			}
			node.Vertices = append(node.Vertices, [2]float64{
				math.Atan2(y1-y2, x1-x2), math.Atan2(y3-y2, x3-x2)})
			st.CurveTo(x1, y1, x2, y2, x3, y3)
			curX, curY = x3, y3

		case 'v', 'V':
			var token string
			token, data = cutSpace(data)
			oldX, oldY := curX, curY
			_, y = s.point("", token, fontSize)
			ySet = true
			if letter == 'v' {
				y += oldY
			}
			angle := -math.Pi / 2
			if y > oldY {
				angle = math.Pi / 2
			}
			node.Vertices = append(node.Vertices, [2]float64{math.Pi - angle, angle})
			st.LineTo(oldX, y)
			curX, curY = oldX, y

		case 'z', 'Z':
			if hasFirst {
				node.Vertices = append(node.Vertices, noVertex)
				st.ClosePath()
				curX, curY = first[0], first[1]
			}
			if trimSpace(data) != "" {
				fail("unexpected data after a closepath")
			}
		}

		if !isZ {
			node.Vertices = append(node.Vertices, [2]float64{curX, curY})
		}

		if data = trimSpace(data); data != "" {
			nextLetter := letter
			switch letter {
			case 'm':
				nextLetter = 'l'
			case 'M':
				nextLetter = 'L'
			}
			pending = append(pending, pathCommand{nextLetter, data})
		}
		lastLetter = letter
	}
}
