package svg

import (
	"math"
	"slices"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// maxGradientStops is the number of color stops at which a repeated or
// reflected gradient stops the drawing of the document. A vector or a radius
// much smaller than the painted area would otherwise repeat its colors
// millions of times and exhaust the memory of the process.
const maxGradientStops = 10000

func init() {
	drawGradient = drawGradientNode
}

// colorCouple is the start and end colors of a gradient segment, with the
// exponent of its interpolation function.
type colorCouple struct {
	c0, c1 []float64
	n      float64
}

// drawGradientNode sets the fill, or the stroke, to the linearGradient or
// radialGradient element, as a tiling pattern painting a shading.
func drawGradientNode(s *SVG, node, gradient *Node, fontSize, opacity float64, stroke bool) bool {
	var positions []float64
	var colors []syntax.Color
	for _, child := range gradient.Children() {
		previous := 0.0
		if len(positions) > 0 {
			previous = positions[len(positions)-1]
		}
		positions = append(positions, nanMax(previous, size(child.Get("offset", ""), fontSize, 1)))
		stopOpacity := alphaValue(child.Get("stop-opacity", "1")) * opacity
		stopColor := color(child.Get("stop-color", "black"))
		stopColor.Alpha *= stopOpacity
		colors = append(colors, stopColor)
	}

	// The stops written are charged to the document below.
	s.charge(len(colors), stopsPerUnit, 0)
	switch len(colors) {
	case 0:
		return false
	case 1:
		// Set as a fill color, even for strokes.
		s.stream.SetColor(colors[0], false)
		return true
	}

	boundingBox, ok := s.calculateBoundingBox(node, fontSize, stroke)
	if !ok || !boundingBox.Valid() {
		return false
	}
	var bx1, by1, width, height float64
	var m matrix.Matrix
	if gradient.Get("gradientUnits", "") == "userSpaceOnUse" {
		bx1, by1, width, height = boundingBox[0], boundingBox[1], boundingBox[2], boundingBox[3]
		m = matrix.Identity
	} else {
		bx1, by1, width, height = 0, 0, 1, 1
		m = matrix.New(boundingBox[2], 0, 0, boundingBox[3], boundingBox[0], boundingBox[1])
	}

	spread := gradient.Get("spreadMethod", "pad")
	repeating := spread == "repeat" || spread == "reflect"
	if repeating {
		if positions[0] > 0 {
			positions = slices.Insert(positions, 0, 0)
			colors = slices.Insert(colors, 0, colors[0])
		}
		if positions[len(positions)-1] < 1 {
			positions = append(positions, 1)
			colors = append(colors, colors[len(colors)-1])
		}
	} else {
		// Add explicit colors at boundaries if needed, because PDF doesn't
		// extend color stops that are not displayed.
		if positions[0] == positions[1] {
			if gradient.Tag() == "radialGradient" {
				// Avoid negative radius for radial gradients.
				positions = slices.Insert(positions, 0, 0)
			} else {
				positions = slices.Insert(positions, 0, positions[0]-1)
			}
			colors = slices.Insert(colors, 0, colors[0])
		}
		if positions[len(positions)-2] == positions[len(positions)-1] {
			positions = append(positions, positions[len(positions)-1]+1)
			colors = append(colors, colors[len(colors)-1])
		}
	}

	_, hasTransform := gradient.Attrib["gradientTransform"]
	var transformMatrix matrix.Matrix
	if hasTransform {
		transformMatrix = transform(gradient.Get("gradientTransform", ""), "0 0", fontSize, s.normalizedDiagonal)
		m = transformMatrix.Mul(m)
	}

	var shadingType int
	var coords []float64
	switch gradient.Tag() {
	case "linearGradient":
		shadingType = 2
		x1 := size(gradient.Get("x1", "0"), fontSize, width)
		y1 := size(gradient.Get("y1", "0"), fontSize, height)
		x2 := size(gradient.Get("x2", "100%"), fontSize, width)
		y2 := size(gradient.Get("y2", "0"), fontSize, height)
		positions, colors, coords = spreadLinearGradient(spread, positions, colors, x1, y1, x2, y2, boundingBox, m)
	case "radialGradient":
		shadingType = 3
		cx := size(gradient.Get("cx", "50%"), fontSize, width)
		cy := size(gradient.Get("cy", "50%"), fontSize, height)
		r := size(gradient.Get("r", "50%"), fontSize, math.Hypot(width, height))
		fx, fy := cx, cy
		if v, ok := gradient.Attrib["fx"]; ok {
			fx = size(v, fontSize, width)
		}
		if v, ok := gradient.Attrib["fy"]; ok {
			fy = size(v, fontSize, height)
		}
		fr := size(gradient.Get("fr", "0"), fontSize, math.Hypot(width, height))
		positions, colors, coords = spreadRadialGradient(spread, positions, colors, fx, fy, fr, cx, cy, r, width, height, m)
	default:
		fail("unsupported gradient %q", gradient.Tag())
	}

	if repeating {
		// A repeated gradient is written with the stops it was spread into.
		s.charge(len(colors), stopsPerUnit, 0)
	}
	s.chargeDocument(len(colors) * stopWeight / 64)
	alphas := make([]float64, len(colors))
	for i, c := range colors {
		alphas[i] = c.Alpha
	}
	alphaCouples := make([][2]float64, len(alphas)-1)
	colorCouples := make([]colorCouple, len(colors)-1)
	for i := range colorCouples {
		alphaCouples[i] = [2]float64{alphas[i], alphas[i+1]}
		colorCouples[i] = colorCouple{rgb(colors[i]), rgb(colors[i+1]), 1}
	}

	// Premultiply colors.
	for i, alpha := range alphas {
		if alpha == 0 {
			if i > 0 {
				colorCouples[i-1].c1 = colorCouples[i-1].c0
			}
			if i < len(colors)-1 {
				colorCouples[i].c0 = colorCouples[i].c1
			}
		}
	}
	for i, a := range alphaCouples {
		if a[0] != 0 && a[1] != 0 && a != [2]float64{1, 1} {
			colorCouples[i].n = a[0] / a[1]
		}
	}

	if hasTransform {
		bx2, by2 := bx1+width, by1+height
		inverse, ok := transformMatrix.Invert()
		if !ok {
			fail("gradient transform is not invertible")
		}
		bx1, by1 = inverse.TransformPoint(bx1, by1)
		bx2, by2 = inverse.TransformPoint(bx2, by2)
		width, height = bx2-bx1, by2-by1

		// Ensure that width and height are positive to please some PDF
		// readers.
		if bx1 > bx2 {
			width = -width
			bx1 = bx2
		}
		if by1 > by2 {
			height = -height
			by1 = by2
		}
	}

	pattern := s.stream.AddPattern(bx1, by1, width, height, width, height, m.Mul(s.stream.CTM()))
	group := pattern.AddGroup(bx1, by1, width, height)

	domain := []float64{positions[0], positions[len(positions)-1]}
	extend := !repeating
	encode := make([]float64, 0, 2*len(colorCouples))
	for range colorCouples {
		encode = append(encode, 0, 1)
	}
	bounds := positions[1 : len(positions)-1]
	subFunctions := make([]stream.Function, len(colorCouples))
	for i, c := range colorCouples {
		subFunctions[i] = stream.InterpolationFunction(domain, c.c0, c.c1, c.n)
	}
	function := stream.StitchingFunction(domain, encode, bounds, subFunctions)
	shading := group.AddShading(shadingType, domain, coords, extend, function, "")

	if slices.ContainsFunc(alphas, func(a float64) bool { return a != 1 }) {
		alphaStream := group.SetAlphaState(bx1, by1, width, height, "luminosity")
		subFunctions := make([]stream.Function, len(alphaCouples))
		for i, a := range alphaCouples {
			subFunctions[i] = stream.InterpolationFunction([]float64{0, 1}, a[:1], a[1:], 1)
		}
		function := stream.StitchingFunction(domain, encode, bounds, subFunctions)
		alphaShading := alphaStream.AddShading(shadingType, domain, coords, extend, function, "DeviceGray")
		alphaStream.PaintShading(alphaShading)
	}

	group.PaintShading(shading)
	pattern.SetAlpha(1, false, nil)
	pattern.DrawXObject(group.ID())
	s.stream.SetColorSpace("Pattern", stroke)
	s.stream.SetColorSpecial(pattern.ID(), stroke)
	return true
}

// rgb returns the first three coordinates of a color.
func rgb(c syntax.Color) []float64 {
	values := c.Values()
	return values[:min(3, len(values))]
}

// spreadLinearGradient returns the stops and the coordinates of a linear
// gradient, with its colors repeated to cover the bounding box when it is
// repeated or reflected.
func spreadLinearGradient(spread string, positions []float64, colors []syntax.Color,
	x1, y1, x2, y2 float64, boundingBox BoundingBox, m matrix.Matrix) ([]float64, []syntax.Color, []float64) {
	first, last, positions := images.NormalizeStopPositions(positions)
	if spread == "repeat" || spread == "reflect" {
		if first == last {
			// A solid color is returned where the caller expects stops,
			// which makes the whole document fail.
			fail("cannot spread a gradient whose stops are all at the same position")
		}

		// Define defined gradient length and steps between positions.
		stopLength := last - first
		positionSteps := make([]float64, len(positions)-1)
		for i := range positionSteps {
			positionSteps[i] = positions[i+1] - positions[i]
		}
		reversedSteps := slices.Clone(positionSteps)
		slices.Reverse(reversedSteps)
		reversedColors := slices.Clone(colors)
		slices.Reverse(reversedColors)

		// Create cycles used to add colors.
		var nextSteps, previousSteps []float64
		var nextColors, previousColors []syntax.Color
		if spread == "repeat" {
			nextSteps = append([]float64{0}, positionSteps...)
			nextColors = colors
			previousSteps = append([]float64{0}, reversedSteps...)
			previousColors = reversedColors
		} else {
			nextSteps = slices.Concat([]float64{0}, reversedSteps, []float64{0}, positionSteps)
			nextColors = slices.Concat(reversedColors, colors)
			previousSteps = slices.Concat([]float64{0}, positionSteps, []float64{0}, reversedSteps)
			previousColors = slices.Concat(colors, reversedColors)
		}
		nextColors = slices.Clone(nextColors)
		previousColors = slices.Clone(previousColors)

		// Normalize bounding box.
		bx1, by1, bw, bh := boundingBox[0], boundingBox[1], boundingBox[2], boundingBox[3]
		bx2, by2 := bx1+bw, by1+bh
		if bw <= 0 {
			bx1, bx2 = bx1+bw, bx1
		}
		if bh <= 0 {
			by1, by2 = by1+bh, by1
		}

		// Transform gradient vector coordinates.
		tx1, ty1 := m.TransformPoint(x1, y1)
		tx2, ty2 := m.TransformPoint(x2, y2)

		// Find the extremities of the repeating vector, by projecting the
		// bounding box corners on the gradient vector.
		xb, yb := tx1, ty1
		xv, yv := tx2-tx1, ty2-ty1
		xa1, xa2 := bx2, bx1
		if tx1 < tx2 {
			xa1, xa2 = bx1, bx2
		}
		ya1, ya2 := by2, by1
		if ty1 < ty2 {
			ya1, ya2 = by1, by2
		}
		squaredLength := square(math.Hypot(xv, yv))
		if squaredLength == 0 {
			fail("cannot spread a gradient whose vector is empty")
		}
		minVector := ((xa1-xb)*xv + (ya1-yb)*yv) / squaredLength
		maxVector := ((xa2-xb)*xv + (ya2-yb)*yv) / squaredLength

		// Add colors after last step.
		for i := 0; last < maxVector; i++ {
			if len(colors) > maxGradientStops {
				fail("gradient repeated too many times")
			}
			step := nextSteps[i%len(nextSteps)]
			colors = append(colors, nextColors[i%len(nextColors)])
			positions = append(positions, positions[len(positions)-1]+step)
			last += step * stopLength
		}

		// Add colors before first step.
		for i := 0; first > minVector; i++ {
			if len(colors) > maxGradientStops {
				fail("gradient repeated too many times")
			}
			step := previousSteps[i%len(previousSteps)]
			colors = slices.Insert(colors, 0, previousColors[i%len(previousColors)])
			positions = slices.Insert(positions, 0, positions[0]-step)
			first -= step * stopLength
		}
	}

	x1, x2 = x1+(x2-x1)*first, x1+(x2-x1)*last
	y1, y2 = y1+(y2-y1)*first, y1+(y2-y1)*last
	return positions, colors, []float64{x1, y1, x2, y2}
}

// spreadRadialGradient returns the stops and the coordinates of a radial
// gradient, with its colors repeated outside and inside to cover the
// bounding box when it is repeated or reflected.
func spreadRadialGradient(spread string, positions []float64, colors []syntax.Color,
	fx, fy, fr, cx, cy, r, width, height float64, m matrix.Matrix) ([]float64, []syntax.Color, []float64) {
	first, last, positions := images.NormalizeStopPositions(positions)
	fr, r = fr+(r-fr)*first, fr+(r-fr)*last
	coords := func() []float64 { return []float64{fx, fy, fr, cx, cy, r} }

	if spread != "repeat" && spread != "reflect" {
		return positions, colors, coords()
	}

	// Keep original lists and values, they're useful.
	originalColors := slices.Clone(colors)
	originalPositions := slices.Clone(positions)

	// Get the maximum distance between the center and the corners, to find
	// how many times we have to repeat the colors outside.
	inverse, ok := m.Invert()
	if !ok {
		fail("gradient matrix is not invertible")
	}
	tw, th := inverse.TransformPoint(width, height)
	maxDistance := math.Hypot(nanMax(math.Abs(fx), math.Abs(tw-fx)), nanMax(math.Abs(fy), math.Abs(th-fy)))
	gradientLength := r - fr
	if gradientLength == 0 {
		fail("cannot spread a gradient whose circles have the same radius")
	}
	repeatAfterFloat := math.Ceil((maxDistance - r) / gradientLength)
	if (repeatAfterFloat+1)*float64(len(originalColors)) > maxGradientStops {
		fail("gradient repeated too many times")
	}
	repeatAfter := mustInt(repeatAfterFloat)
	if repeatAfter > 0 {
		// Repeat colors and extrapolate positions.
		repeat := 1 + repeatAfter
		if spread == "repeat" {
			colors = nil
			for range repeat {
				colors = append(colors, originalColors...)
			}
		} else {
			colors = nil
			for i := range repeat {
				colors = append(colors, reversedIf(originalColors, i%2 != 0)...)
			}
		}
		var newPositions []float64
		for i := range repeat {
			for _, position := range positions {
				newPositions = append(newPositions, float64(i)+position)
			}
		}
		positions = newPositions
		r += gradientLength * float64(repeatAfter)
	}

	if fr == 0 {
		// Inner circle has 0 radius, no need to repeat inside, return.
		return positions, colors, coords()
	}

	// Find how many times we have to repeat the colors inside.
	repeatBefore := fr / gradientLength

	// Set the inner circle size to 0.
	fr = 0

	// Find how many times the whole gradient can be repeated.
	if repeatBefore*float64(len(originalColors))+float64(len(colors)) > maxGradientStops {
		fail("gradient repeated too many times")
	}
	fullRepeat := mustInt(repeatBefore)
	if fullRepeat != 0 {
		// Repeat colors and extrapolate positions.
		if spread == "repeat" {
			for range fullRepeat {
				colors = append(colors, originalColors...)
			}
		} else {
			for i := range fullRepeat {
				colors = append(colors, reversedIf(originalColors, (i+repeatAfter)%2 != 0)...)
			}
		}
		var newPositions []float64
		for i := range fullRepeat {
			for _, position := range originalPositions {
				newPositions = append(newPositions, float64(i-fullRepeat)+position)
			}
		}
		positions = append(newPositions, positions...)
	}

	// Find the ratio of gradient that must be added to reach the center.
	partialRepeat := repeatBefore - float64(fullRepeat)
	if partialRepeat == 0 {
		// No partial repeat, return.
		return positions, colors, coords()
	}
	if !(partialRepeat > 0 && partialRepeat < 1) {
		// An inner circle larger than the outer one (or a NaN) gives a
		// negative count, which has no stops to search.
		fail("gradient repeat count out of range")
	}

	// Iterate through positions in reverse order, from the outer circle to
	// the original inner circle, to find positions from the inner circle
	// (including full repeats) to the center.
	ratio := 1 - partialRepeat
	if spread == "reflect" {
		originalColors = reversedIf(originalColors, true)
	}
	n := len(originalPositions)
	for i := 1; i <= n; i++ {
		position := originalPositions[n-i]
		if position == ratio {
			// The center is a color of the gradient, truncate original
			// colors and positions and prepend them.
			colors = slices.Concat(originalColors[len(originalColors)-i:], colors)
			newPositions := make([]float64, 0, i)
			for _, p := range originalPositions[n-i:] {
				newPositions = append(newPositions, p-float64(fullRepeat)-1)
			}
			positions = append(newPositions, positions...)
			break
		}
		if position < ratio {
			// The center is between two colors of the gradient, define the
			// center color as the average of these two gradient colors.
			c := originalColors[len(originalColors)-i]
			nextColor := originalColors[len(originalColors)-i+1]
			nextPosition := originalPositions[n-i+1]
			averageColors := []syntax.Color{c, c, nextColor, nextColor}
			averagePositions := []float64{position, ratio, ratio, nextPosition}
			zeroColor := images.GradientAverageColor(averageColors, averagePositions)
			colors = slices.Concat([]syntax.Color{zeroColor}, originalColors[len(originalColors)-i+1:], colors)
			newPositions := []float64{ratio - 1 - float64(fullRepeat)}
			for _, p := range originalPositions[n-i+1:] {
				newPositions = append(newPositions, p-1-float64(fullRepeat))
			}
			positions = append(newPositions, positions...)
			break
		}
	}

	return positions, colors, coords()
}

// reversedIf returns a copy of colors, reversed when reverse is set.
func reversedIf(colors []syntax.Color, reverse bool) []syntax.Color {
	out := slices.Clone(colors)
	if reverse {
		slices.Reverse(out)
	}
	return out
}

// mustInt converts a whole number to an int, failing for NaN and infinities,
// which have no integer value.
func mustInt(f float64) int {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		fail("cannot convert float %v to integer", f)
	}
	return int(f)
}
