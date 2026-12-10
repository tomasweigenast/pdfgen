package images

import (
	"log/slog"
	"math"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// maxHint is the exponent of a PDF interpolation function that stands for a
// hint at the end of its segment, kept small enough to stay finite. It also
// bounds the exponents of hints close to the end: a hint one ulp before the
// next stop would give about 6e15, and with x^65536 the color already jumps
// within the last 1e-5 of the segment, far below what can be rendered.
const maxHint = 1 << 16

// resolveLength returns the absolute value of l in px, percentages being
// relative to ref. It reports false for keywords and for lengths that cannot
// be resolved at this stage, which gradients treat as missing.
func resolveLength(logger *slog.Logger, l props.Length, ref float64) (float64, bool) {
	if l.IsKeyword() {
		return 0, false
	}
	if l.Calc != nil {
		logging.Warnf(logger, "Unresolved calc() in a gradient, using the default instead")
		return 0, false
	}
	var v float64
	switch l.Dimension.Unit {
	case "px", "":
		v = l.Dimension.Value
	case "%":
		v = ref * l.Dimension.Value / 100
	default:
		logging.Warnf(logger, "Unsupported unit %q in a gradient, using the default instead", l.Dimension.Unit)
		return 0, false
	}
	// Numbers too large for a float64 ("1e400px") are infinite, and give
	// no usable coordinate in the PDF.
	if math.IsInf(v, 0) || math.IsNaN(v) {
		logging.Warnf(logger, "Infinite length in a gradient, using the default instead")
		return 0, false
	}
	return v, true
}

// processColorStops gives the color stops and hints positions along a
// gradient vector of the given length (CSS Images 3 §3.4.3), and turns the
// hints into the exponents of PDF interpolation functions (ISO 32000-1
// §7.10.3). Unset positions are nil, and so are the hints that are keywords:
// both are placed halfway between their neighbors, as hints are positions of
// the same sequence as the stops. Stop positions are returned in px.
func processColorStops(logger *slog.Logger, vectorLength float64, positions []*props.Length, hints []props.Length) ([]float64, []float64) {
	// stops interleaves positions and hints: p0, h0, p1, h1, ..., pn.
	stops := make([]float64, 2*len(positions)-1)
	for i := range stops {
		stops[i] = math.NaN()
		var l *props.Length
		if i%2 == 0 {
			l = positions[i/2]
		} else if i/2 < len(hints) {
			l = &hints[i/2]
		}
		if l == nil {
			continue
		}
		if v, ok := resolveLength(logger, *l, vectorLength); ok {
			stops[i] = v
		}
	}

	if math.IsNaN(stops[0]) {
		stops[0] = 0
	}
	if last := len(stops) - 1; math.IsNaN(stops[last]) {
		stops[last] = vectorLength
	}

	previous := stops[0]
	for i, p := range stops {
		if math.IsNaN(p) {
			continue
		}
		if p < previous {
			stops[i] = previous
		} else {
			previous = p
		}
	}

	previousSet := 0
	for i := 1; i < len(stops); i++ {
		if math.IsNaN(stops[i]) {
			continue
		}
		base := stops[previousSet]
		increment := (stops[i] - base) / float64(i-previousSet)
		for j := 1; j < i-previousSet; j++ {
			stops[previousSet+j] = base + float64(j)*increment
		}
		previousSet = i
	}

	pdfHints := make([]float64, len(positions)-1)
	for i := range pdfHints {
		before, hint, after := stops[2*i], stops[2*i+1], stops[2*i+2]
		switch {
		case hint == before:
			pdfHints[i] = 0
		case hint == after:
			pdfHints[i] = maxHint
		case before == after:
			pdfHints[i] = 1
		default:
			// Halved, which is exact, so that the distances between huge
			// positions do not overflow.
			ratio := (hint/2 - before/2) / (after/2 - before/2)
			switch {
			case ratio >= 1:
				// Rounded to the end of a segment between huge positions.
				pdfHints[i] = maxHint
			case ratio <= 0:
				pdfHints[i] = 0
			case math.IsNaN(ratio):
				pdfHints[i] = 1
			default:
				pdfHints[i] = min(math.Log(0.5)/math.Log(ratio), maxHint)
			}
		}
	}

	resolved := make([]float64, len(positions))
	for i := range resolved {
		resolved[i] = stops[2*i]
	}
	return resolved, pdfHints
}

// normalizeStopPositions maps positions to the range from 0 to 1. It returns
// the original first and last positions along with the normalized ones.
func normalizeStopPositions(positions []float64) (first, last float64, normalized []float64) {
	first, last = positions[0], positions[len(positions)-1]
	normalized = make([]float64, len(positions))
	// Halved, which is exact, so that the distance between huge positions
	// does not overflow.
	total := last/2 - first/2
	if total == 0 {
		return first, last, normalized
	}
	for i, p := range positions {
		normalized[i] = (p/2 - first/2) / total
	}
	return first, last, normalized
}

// srgbComponents returns the color as non-premultiplied sRGB channels.
func srgbComponents(c syntax.Color) (r, g, b float64) {
	if converted, ok := c.To(syntax.SRGB); ok {
		c = converted
	}
	var rgb [3]float64
	for i := range rgb {
		if i < len(c.Coordinates) && !math.IsNaN(c.Coordinates[i]) {
			rgb[i] = c.Coordinates[i]
		}
	}
	return rgb[0], rgb[1], rgb[2]
}

// gradientAverageColor is the average color of a gradient (CSS Images 3
// §3.5.3), the weighted mean of premultiplied colors over the segments.
func gradientAverageColor(colors []syntax.Color, positions []float64) syntax.Color {
	total := positions[len(positions)-1] - positions[0]
	if total == 0 {
		positions = make([]float64, len(colors))
		for i := range positions {
			positions[i] = float64(i)
		}
		total = float64(len(colors) - 1)
	}
	var r, g, b, a float64
	totalWeight := 2 * total
	for i := 1; i < len(positions); i++ {
		weight := (positions[i] - positions[i-1]) / totalWeight
		for _, j := range [2]int{i - 1, i} {
			cr, cg, cb := srgbComponents(colors[j])
			alpha := colors[j].Alpha
			r += cr * alpha * weight
			g += cg * alpha * weight
			b += cb * alpha * weight
			a += alpha * weight
		}
	}
	if a == 0 {
		return syntax.NewColor(syntax.SRGB, []float64{0, 0, 0}, 0)
	}
	return syntax.NewColor(syntax.SRGB, []float64{r / a, g / a, b / a}, a)
}
