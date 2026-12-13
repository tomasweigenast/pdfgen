package draw

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
)

// filterChain returns the functions of filters that are drawn one after the
// other on the painted element, the product of the opacities that apply to
// the result as a whole, and whether hue-rotate(), which blend modes cannot
// compute, is skipped.
//
// Opacity commutes with every function but drop-shadow(), whose shadow
// follows the alpha of its input: an opacity before a drop-shadow() stays
// in the chain. Functions that change nothing are left out, and
// consecutive blurs are one blur, whose variance is the sum of theirs.
func filterChain(filters props.Filters) (chain props.Filters, opacity float64, hueRotate bool) {
	opacity = 1
	for _, f := range filters {
		switch f.Name {
		case "opacity":
			opacity *= f.Amount
			continue
		case "hue-rotate":
			hueRotate = hueRotate || math.Mod(f.Amount, 2*math.Pi) != 0
			continue
		case "blur":
			sigma := f.Length.Dimension.Value
			if !(sigma > 0) {
				continue
			}
			if last := len(chain) - 1; last >= 0 && chain[last].Name == "blur" {
				previous := chain[last].Length.Dimension.Value
				chain[last].Length = props.Px(math.Min(math.Hypot(previous, sigma), maxFilterDeviation))
				continue
			}
			f.Length = props.Px(math.Min(sigma, maxFilterDeviation))
		case "drop-shadow":
			if opacity < 1 {
				chain = append(chain, props.FilterFunction{Name: "opacity", Amount: opacity})
				opacity = 1
			}
		case "grayscale", "sepia", "invert":
			if f.Amount == 0 {
				continue
			}
		case "brightness", "contrast", "saturate":
			if f.Amount == 1 {
				continue
			}
		}
		chain = append(chain, f)
	}
	return chain, opacity, hueRotate
}

// boundFilters returns the functions of chain that are drawn on s, and the
// number of times they paint the element (see [stream.Stream.Repeats]).
// Beyond MaxFilterFunctions, and where they would make s painted more than
// [stream.MaxRepeats] times, functions are left out and blurred shadows
// drawn sharp, with a warning.
func boundFilters(s *stream.Stream, chain props.Filters) (kept props.Filters, repeats float64) {
	if len(chain) > MaxFilterFunctions {
		s.WarnOnce("filter-functions", "filter: only the first %d functions of a list are drawn", MaxFilterFunctions)
		chain = chain[:MaxFilterFunctions]
	}

	budget := stream.MaxRepeats / s.Repeats()
	repeats = 1
	for i := 0; i < len(chain); i++ {
		end := i + 1
		if colorFilters[chain[i].Name] {
			for end < len(chain) && colorFilters[chain[end].Name] {
				end++
			}
		}
		run := chain[i:end]
		factor := filterRepeats(run)
		if repeats*factor > budget && run[0].Name == "drop-shadow" && run[0].Shadow.Blur.Dimension.Value > 0 {
			sharp := run[0]
			sharp.Shadow.Blur = props.Px(0)
			run = props.Filters{sharp}
			factor = filterRepeats(run)
			s.WarnOnce("filter-repeats-sharp",
				"filter: shadows blurred within other blurs are drawn sharp, they would make the document too slow to show")
		}
		if repeats*factor > budget {
			s.WarnOnce("filter-repeats",
				"filter: functions applied within blurs and other functions too many times are left out, they would make the document too slow to show")
		} else {
			repeats *= factor
			kept = append(kept, run...)
		}
		i = end - 1
	}
	return kept, repeats
}

// filterRepeats is the number of times that drawFilters paints the input of
// run, a function or a run of color functions.
func filterRepeats(run props.Filters) float64 {
	switch f := run[0]; f.Name {
	case "blur":
		return 2 * stream.BlurRepeats(f.Length.Dimension.Value)
	case "drop-shadow":
		if sigma := math.Min(f.Shadow.Blur.Dimension.Value/2, maxFilterDeviation); sigma > 0 {
			return 1 + stream.BlurRepeats(sigma)
		}
		return 2
	case "opacity":
		return 1
	}
	// The colors without alpha (AddUnpremultiplied) paint the input twice:
	// its colors and its alpha. sepia() and saturate() above 1 paint those
	// colors twice, once in a copy and once under it. The result paints
	// the colors and the alpha of the input once more.
	layer := 2.0
	for _, f := range run {
		if f.Name == "sepia" || f.Name == "saturate" && f.Amount > 1 {
			layer *= 2
		}
	}
	return 1 + layer
}

// MaxFilterFunctions bounds the number of functions of a filter list that
// are drawn. Each one is a group that paints the group of the one before,
// which readers composite recursively.
const MaxFilterFunctions = 16

// maxFilterDeviation bounds the standard deviation of the blurs of
// filters, in px: the groups of a blur reach about four times as far, and
// readers fail on coordinates of billions. A blur that large spreads the
// element so thin that it hardly shows.
const maxFilterDeviation = 1 << 16

// filterNodes is the cost of a color function or an opacity in nodes of the
// budget of drawn nodes (see [stream.Stream.ChargeNodes]): a few groups.
const filterNodes = 8

// colorFilters are the filter functions that change colors only, drawn
// together on the colors of their input without its alpha.
var colorFilters = map[props.Keyword]bool{
	"brightness": true, "contrast": true, "grayscale": true,
	"invert": true, "saturate": true, "sepia": true,
}

// drawFilters paints form through the functions of chain, in order, as new
// groups of s covering the box (x, y, width, height), and returns the last
// one. form is painted with the transparency of the whole element: the
// filter functions apply to the element once composited (Filter Effects 1
// §5). Nothing is rasterized: each function is a group that paints its
// input, with blend modes, soft masks and averaged copies.
func drawFilters(s *stream.Stream, form *stream.Stream, chain props.Filters, style *computed.Style,
	x, y, width, height float64) *stream.Stream {
	current := form
	for i := 0; i < len(chain); i++ {
		f := chain[i]
		switch {
		case f.Name == "opacity":
			if !s.ChargeNodes(filterNodes) {
				continue
			}
			group := s.AddGroup(x, y, width, height)
			group.SetAlpha(f.Amount, true, nil)
			group.SetAlpha(f.Amount, false, nil)
			group.DrawXObject(group.Refer(current))
			current = group
		case f.Name == "blur":
			sigma := f.Length.Dimension.Value
			if !s.ChargeNodes(2 * stream.BlurMaskNodes(sigma)) {
				continue
			}
			if blurred := s.AddBlur(current, x, y, width, height, sigma); blurred != nil {
				current = blurred
			}
		case f.Name == "drop-shadow":
			current = dropShadow(s, current, f.Shadow, style, x, y, width, height)
		case colorFilters[f.Name]:
			end := i + 1
			for end < len(chain) && colorFilters[chain[end].Name] {
				end++
			}
			if s.ChargeNodes(filterNodes * (end - i)) {
				current = drawColorFilters(s, current, chain[i:end], x, y, width, height)
			}
			i = end - 1
		}
	}
	return current
}

// dropShadow returns a new group of s that paints the shadow of form, then
// form (Filter Effects 1 §13.6): the alpha of form moved by the offset of
// the shadow, blurred by half its blur radius, in its color.
func dropShadow(s, form *stream.Stream, shadow props.TextShadow, style *computed.Style,
	x, y, width, height float64) *stream.Stream {
	group := s.AddGroup(x, y, width, height)
	dx, dy, blur := shadow.X.Dimension.Value, shadow.Y.Dimension.Value, shadow.Blur.Dimension.Value
	c := shadow.Color.Color
	if shadow.Color.IsCurrentColor() {
		c = getColor(style, props.PropColor)
	}
	// A shadow that reaches farther than a PDF can hold is not drawn.
	reach := math.Abs(dx) + math.Abs(dy) + 2*math.Abs(blur)
	if c.Alpha > 0 && reach <= maxShadowReach && s.ChargeNodes(1) {
		group.PushState()
		group.Transform(1, 0, 0, 1, dx, dy)
		var mask *stream.BlurMask
		if sigma := math.Min(blur/2, maxFilterDeviation); sigma > 0 && s.ChargeNodes(stream.BlurMaskNodes(sigma)) {
			mask = group.AddBlurMask(x, y, width, height, sigma, func(coverage *stream.Stream) {
				coverage.PushState()
				coverage.UseAlphaOf(form, x, y, width, height)
				coverage.SetColor(white, false)
				coverage.Rectangle(x, y, width, height)
				coverage.Fill(false)
				coverage.PopState()
			})
		}
		if mask != nil {
			group.UseMask(mask)
			group.SetColor(c, false)
			group.Rectangle(mask.X, mask.Y, mask.Width, mask.Height)
		} else {
			group.UseAlphaOf(form, x, y, width, height)
			group.SetColor(c, false)
			group.Rectangle(x, y, width, height)
		}
		group.Fill(false)
		group.PopState()
	}
	group.DrawXObject(group.Refer(form))
	return group
}

var (
	white = gray(1, 1)
	// sepiaTint is the sum of each row of the sepia matrix (Filter Effects
	// 1 §13.9): sepia(1) of a gray g is g times the tint, clamped.
	sepiaTint = [3]float64{0.393 + 0.769 + 0.189, 0.349 + 0.686 + 0.168, 0.272 + 0.534 + 0.131}
)

func gray(value, alpha float64) syntax.Color {
	return rgb(value, value, value, alpha)
}

func rgb(r, g, b, alpha float64) syntax.Color {
	return syntax.Color{Space: syntax.SRGB, Coordinates: []float64{r, g, b}, Alpha: alpha}
}

// drawColorFilters returns a new group of s that paints form through the
// color functions of chain, in order (Filter Effects 1 §13). They apply to
// the colors of form without its alpha, an opaque layer, which is then
// painted through the alpha of form.
//
// Each function is a layer painted over the colors with a blend mode (ISO
// 32000-1 §11.3.5) that computes it:
//   - invert(a) is a white layer with alpha a, in Difference mode: 1 − c;
//   - brightness(b) multiplies by b, by Multiply with a gray b below 1, by
//     ColorDodge with a gray 1 − 1/b above 1, which divides by 1/b;
//   - contrast(k) below 1 is a gray 0.5 with alpha 1 − k; above 1, a
//     ColorDodge then a ColorBurn compose the line k(c − 0.5) + 0.5, whose
//     clamps match theirs;
//   - grayscale(a) is a gray layer with alpha a in Saturation mode;
//   - sepia(a) is a gray image tinted by ColorDodge and Multiply, painted
//     with alpha a;
//   - saturate(s) is grayscale(1 − s) below 1; above 1, its input with its
//     contrast raised by s gives the saturation, in Saturation mode.
//
// The blend modes weigh the channels with the luminance of PDF, 0.3, 0.59
// and 0.11, instead of the 0.2126, 0.7152 and 0.0722 of the matrices of
// grayscale(), sepia() and saturate(): their grays differ by a few levels.
func drawColorFilters(s, form *stream.Stream, chain props.Filters, x, y, width, height float64) *stream.Stream {
	layer := s.AddUnpremultiplied(form, x, y, width, height)
	paint := func(target *stream.Stream, mode string, c syntax.Color) {
		target.PushState()
		if mode != "" {
			target.SetBlendMode(mode)
		}
		target.SetColor(c, false)
		target.Rectangle(x, y, width, height)
		target.Fill(false)
		target.PopState()
	}
	// contrast paints the line k(c − 0.5) + 0.5 for k > 1 on target: a
	// color dodge multiplies by a = 2k/(1 + k), a color burn maps c to
	// 1 − b(1 − c) with b = (1 + k)/2.
	contrast := func(target *stream.Stream, k float64) {
		a, b := 2*k/(1+k), (1+k)/2
		paint(target, "ColorDodge", gray(1-1/a, 1))
		paint(target, "ColorBurn", gray(1/b, 1))
	}
	// over returns a new group holding layer with source painted over it,
	// with the blend mode and the alpha given.
	over := func(source *stream.Stream, mode string, alpha float64) *stream.Stream {
		group := s.AddGroup(x, y, width, height)
		group.DrawXObject(group.Refer(layer))
		group.PushState()
		group.SetBlendMode(mode)
		group.SetAlpha(alpha, false, nil)
		group.DrawXObject(group.Refer(source))
		group.PopState()
		return group
	}
	copyOf := func() *stream.Stream {
		group := s.AddGroup(x, y, width, height)
		group.DrawXObject(group.Refer(layer))
		return group
	}

	for _, f := range chain {
		a := f.Amount
		switch f.Name {
		case "invert":
			paint(layer, "Difference", gray(1, a))
		case "brightness":
			if math.IsInf(a, 1) {
				paint(layer, "ColorDodge", gray(1, 1))
			} else if a > 1 {
				paint(layer, "ColorDodge", gray(1-1/a, 1))
			} else {
				paint(layer, "Multiply", gray(a, 1))
			}
		case "contrast":
			if a < 1 {
				paint(layer, "", gray(0.5, 1-a))
			} else {
				contrast(layer, math.Min(a, maxContrast))
			}
		case "grayscale":
			paint(layer, "Saturation", gray(0.5, a))
		case "sepia":
			sepia := copyOf()
			paint(sepia, "Saturation", gray(0.5, 1))
			paint(sepia, "ColorDodge", rgb(1-1/sepiaTint[0], 1-1/sepiaTint[1], 0, 1))
			paint(sepia, "Multiply", rgb(1, 1, sepiaTint[2], 1))
			layer = over(sepia, "Normal", a)
		case "saturate":
			if a < 1 {
				paint(layer, "Saturation", gray(0.5, 1-a))
				continue
			}
			saturated := copyOf()
			contrast(saturated, math.Min(a, maxContrast))
			layer = over(saturated, "Saturation", 1)
		}
	}

	result := s.AddGroup(x, y, width, height)
	result.PushState()
	result.UseAlphaOf(form, x, y, width, height)
	result.DrawXObject(result.Refer(layer))
	result.PopState()
	return result
}

// maxContrast bounds the factor of contrast() and saturate() above 1: past
// it, every channel is 0 or 1 on 8 bits, and the grays of the blend modes
// would be too close to 0 or 1 to be written.
const maxContrast = 1 << 10
