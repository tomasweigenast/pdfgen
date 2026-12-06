package images

import "github.com/tomasweigenast/pdfgen/internal/css/syntax"

// NormalizeStopPositions maps positions to the range from 0 to 1, and
// returns the original first and last positions along with the normalized
// ones. Positions that are all equal are normalized to 0.
func NormalizeStopPositions(positions []float64) (first, last float64, normalized []float64) {
	return normalizeStopPositions(positions)
}

// GradientAverageColor is the average color of a gradient whose colors are
// at the given positions.
func GradientAverageColor(colors []syntax.Color, positions []float64) syntax.Color {
	return gradientAverageColor(colors, positions)
}
