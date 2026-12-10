package draw

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// drawLine strokes the horizontal or vertical segment from (x1, y1) to
// (x2, y2) in the given line style. offset shifts the dash and wave patterns.
//
// colors[0] colors every style; ridge and groove use colors[0] for the outer
// half of the line and colors[1] for the inner one, as returned by
// styledColor. The wavy style only draws horizontal lines.
func drawLine(s *stream.Stream, x1, y1, x2, y2, thickness float64, style props.Keyword, colors [2]syntax.Color, offset float64) {
	vertical := x1 == x2
	if !vertical && y1 != y2 {
		return
	}
	// A negative width, or dashes without a length, are invalid in a PDF
	// (ISO 32000-2 §8.4.3.2 and §8.4.3.6). A line of width zero is the
	// thinnest the reader can draw, but one of dashes of zero has no dashes.
	if !(thickness >= 0) || !finite(x1, y1, x2, y2, thickness) || thickness == 0 && (style == "dashed" || style == "dotted") {
		return
	}
	// Too many dashes are as slow to draw as paths, and dashes closer than a
	// device pixel print as a solid line: draw the line solid.
	if (style == "dashed" || style == "dotted") && !dashesFit(style, thickness, math.Abs(x2-x1)+math.Abs(y2-y1), pageStretch(s)) {
		style = "solid"
	}
	// shifted draws the segment moved by d across its direction.
	shifted := func(d float64) {
		if vertical {
			s.MoveTo(x1+d, y1)
			s.LineTo(x2+d, y2)
		} else {
			s.MoveTo(x1, y1+d)
			s.LineTo(x2, y2+d)
		}
	}

	s.PushState()
	defer s.PopState()
	if style != "ridge" && style != "groove" {
		s.SetColor(colors[0], true)
	}

	switch style {
	case "dashed":
		s.SetDash([]float64{5 * thickness}, offset)
	case "dotted":
		s.SetLineCap(1)
		s.SetDash([]float64{0, 2 * thickness}, offset)
	}

	switch style {
	case "double":
		s.SetLineWidth(thickness / 3)
		shifted(-thickness / 3)
		shifted(thickness / 3)
	case "ridge", "groove":
		s.SetLineWidth(thickness / 2)
		s.SetColor(colors[0], true)
		shifted(thickness / 4)
		s.Stroke()
		s.SetColor(colors[1], true)
		shifted(-thickness / 4)
	case "wavy":
		if vertical {
			return
		}
		drawWave(s, x1, y1, x2, thickness, offset)
	default:
		s.SetLineWidth(thickness)
		s.MoveTo(x1, y1)
		s.LineTo(x2, y2)
	}
	s.Stroke()
}

// maxWaveCurves is the most curves of a wave decoration. A wave advances by
// its thickness, so a thin one along a long line would take as many curves as
// the line is long over the thickness. Past the bound the curves get longer,
// which is not visible at such thicknesses.
const maxWaveCurves = 1 << 12

// drawWave builds the path of a wave of the given thickness along y, clipped
// to its own height, from x1 to x2, or of a straight line as thick as the wave
// when its period is under a device pixel.
func drawWave(s *stream.Stream, x1, y, x2, thickness, offset float64) {
	radius := 0.75 * thickness
	x := x1 - offset
	// A wave without thickness would never advance, and one that has no end
	// would never finish.
	if !(radius > 0) || !finite(radius, x, x2, y) {
		return
	}
	period := 2 * radius
	// A wave shorter than a device pixel touches every pixel of the band that
	// it sweeps, like the pattern of a dotted line (see minDashPeriod): it is
	// a straight line as thick as the band.
	if !(period*pageStretch(s) >= minDashPeriod) {
		s.SetLineWidth(2*radius + thickness)
		s.MoveTo(x1, y)
		s.LineTo(x2, y)
		return
	}
	if (x2-x)/period > maxWaveCurves {
		period = (x2 - x) / maxWaveCurves
	}
	s.Rectangle(x1, y-2*radius, x2-x1, 4*radius)
	s.Clip(false)
	s.EndPath()

	up := 1.0
	s.MoveTo(x, y)
	s.SetLineWidth(thickness)
	// Count the curves instead of advancing x until it reaches x2: far from
	// the origin x+period can equal x, which would never end.
	n := int(math.Min(math.Ceil((x2-x)/period), maxWaveCurves))
	start := x
	for i := 0; i < n; i++ {
		x = start + float64(i)*period
		s.CurveTo(x+period/4, y+up*radius, x+3*period/4, y+up*radius, x+period, y)
		up = -up
	}
}
