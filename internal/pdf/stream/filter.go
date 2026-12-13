package stream

import "math"

// UseAlphaOf sets the alpha of form, painted over the box (x, y, width,
// height), as the soft mask of the graphics state of s (ISO 32000-1
// §11.6.5.2). The caller saves and restores the state around what it paints
// through the mask.
func (s *Stream) UseAlphaOf(form *Stream, x, y, width, height float64) {
	group := s.SetAlphaState(x, y, width, height, "alpha")
	group.DrawXObject(group.Refer(form))
	s.alpha, s.strokeAlpha = "", ""
}

// AddUnpremultiplied returns a new opaque group of s, covering the box (x,
// y, width, height), that holds the colors of form without their alpha:
// where form is partly transparent, the color it paints, as if it were
// opaque, and black where it is fully transparent. Painted through
// [Stream.UseAlphaOf] the same form, it paints form again.
//
// Over black, form paints its color times its alpha. A color dodge (ISO
// 32000-1 §11.3.5) by a layer of 1 − alpha divides it by the alpha.
func (s *Stream) AddUnpremultiplied(form *Stream, x, y, width, height float64) *Stream {
	u := s.AddGroup(x, y, width, height)
	fill(u, x, y, width, height, black)
	u.DrawXObject(u.Refer(form))

	inverse := u.AddGroup(x, y, width, height)
	fill(inverse, x, y, width, height, white)
	inverse.PushState()
	inverse.UseAlphaOf(form, x, y, width, height)
	fill(inverse, x, y, width, height, black)
	inverse.PopState()

	u.PushState()
	u.SetBlendMode("ColorDodge")
	u.DrawXObject(inverse.ID())
	u.PopState()
	return u
}

// AddBlur returns a new group of s that paints form blurred by a Gaussian of
// standard deviation sigma, colors and alpha alike, as feGaussianBlur does
// (Filter Effects 1 §9.9). form must paint within the box (x, y, width,
// height); the blur spreads it by the reach of the blur. It returns nil when
// sigma does not blur. Its cost is twice [BlurMaskNodes].
//
// The colors of form are premultiplied by its alpha when painted over black,
// which makes form opaque: they are blurred as the coverage of
// [Stream.AddBlurMask] is, by averaging moved copies. The blurred alpha is
// a blur mask of the alpha of form. The blurred colors are then divided by
// the blurred alpha, as [Stream.AddUnpremultiplied] does, and painted
// through the blurred alpha.
func (s *Stream) AddBlur(form *Stream, x, y, width, height, sigma float64) *Stream {
	offsets := BlurOffsets(sigma)
	if offsets == nil {
		return nil
	}
	reach := math.Abs(offsets[0]) + 1
	mx, my, mw, mh := x-reach, y-reach, width+2*reach, height+2*reach

	result := s.AddGroup(mx, my, mw, mh)
	alpha := result.AddBlurMask(x, y, width, height, sigma, func(coverage *Stream) {
		coverage.PushState()
		coverage.UseAlphaOf(form, x, y, width, height)
		fill(coverage, x, y, width, height, white)
		coverage.PopState()
	})

	// The colors: copies of form over black moved along x, averaged in an
	// opaque form, then copies of that form moved along y.
	colors := result.AddGroup(mx, my, mw, mh)
	hx, hy, hw, hh := mx, my-reach, mw, mh+2*reach
	horizontal := colors.AddGroup(hx, hy, hw, hh)
	// averageCopies leaves the alpha of its last copy in the state.
	colors.PushState()
	averageCopies(colors, horizontal, offsets, false, mx, my, mw, mh)
	colors.PopState()
	cx, cy, cw, ch := hx-reach, hy, hw+2*reach, hh
	opaque := horizontal.AddGroup(cx, cy, cw, ch)
	averageCopies(horizontal, opaque, offsets, true, hx, hy, hw, hh)
	fill(opaque, cx, cy, cw, ch, black)
	opaque.DrawXObject(opaque.Refer(form))

	// Divided by the blurred alpha: a color dodge by 1 − alpha, the
	// difference between white and the luminosity of the mask.
	inverse := colors.AddGroup(mx, my, mw, mh)
	inverse.DrawXObject(inverse.Refer(alpha.form))
	inverse.PushState()
	inverse.SetBlendMode("Difference")
	fill(inverse, mx, my, mw, mh, white)
	inverse.PopState()
	colors.PushState()
	colors.SetBlendMode("ColorDodge")
	colors.DrawXObject(inverse.ID())
	colors.PopState()

	result.PushState()
	result.UseMask(alpha)
	result.DrawXObject(colors.ID())
	result.PopState()
	return result
}
