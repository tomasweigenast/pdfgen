package stream

import (
	"math"
	"strconv"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

// MaxBlurSamples bounds the number of copies that a blur takes along each
// axis: a blur mask draws its coverage form 2×MaxBlurSamples times at most,
// however large the blur.
const MaxBlurSamples = 32

// minBlurSamples is the number of copies taken by the smallest blurs.
const minBlurSamples = 4

// BlurOffsets returns the offsets, along one axis, of the copies whose
// average is the blur of a drawing by a Gaussian of standard deviation
// sigma: the quantiles of the Gaussian at the middle of n equal parts of
// its mass, so that every copy weighs the same, spread to the variance σ².
// Their number is a power of
// two, so that they average in a balanced tree of halves, and makes copies
// at most 0.3px apart near the middle, up to MaxBlurSamples copies. It
// returns nil when sigma is not positive and finite.
func BlurOffsets(sigma float64) []float64 {
	if !(sigma > 0) || math.IsInf(sigma, 1) {
		return nil
	}
	n := minBlurSamples
	for n < MaxBlurSamples && float64(n) < 8*sigma {
		n *= 2
	}
	offsets := make([]float64, n)
	variance := 0.0
	for i := range offsets {
		p := (float64(i) + 0.5) / float64(n)
		offsets[i] = math.Sqrt2 * math.Erfinv(2*p-1)
		variance += offsets[i] * offsets[i] / float64(n)
	}
	// The quantiles leave the tails out: they are spread so that their
	// variance is the one of the Gaussian.
	scale := sigma / math.Sqrt(variance)
	for i := range offsets {
		offsets[i] *= scale
	}
	return offsets
}

// BlurMask is a soft mask holding a drawing blurred by a Gaussian, made by
// [Stream.AddBlurMask] and applied with [Stream.UseMask].
type BlurMask struct {
	state string
	// form is the opaque form whose luminosity is the mask.
	form *Stream
	// X, Y, Width and Height are the box out of which the mask hides
	// everything: the box of the drawing grown by the reach of the blur.
	X, Y, Width, Height float64
}

// AddBlurMask makes a luminosity soft mask (ISO 32000-1 §11.6.5) holding
// the coverage that paint draws, blurred by a Gaussian of standard
// deviation sigma, in the current user space of s. paint draws on a form,
// over a black background, in white where the mask shows what is painted
// through it: text, paths or a white box seen through another mask. It must
// draw within the box (x, y, width, height). It returns nil when sigma does
// not blur.
//
// The blur is separable: copies of the coverage moved along x are averaged
// into a form, and copies of that form moved along y into the mask. Copies
// are opaque and averaged as averageCopies does, so the mask is their
// average, whatever their coverage. The coverage form is drawn once and
// referenced 2n times, n being the length of BlurOffsets, with
// n/blurChunk-1 groups along each axis when n is over blurChunk. Readers
// paint it n*n times, though: each copy along y paints the n copies along x
// again (see [BlurRepeats]).
//
// The mask is registered once and can be applied any number of times, moved
// by the CTM in effect where UseMask is called.
func (s *Stream) AddBlurMask(x, y, width, height, sigma float64, paint func(*Stream)) *BlurMask {
	offsets := BlurOffsets(sigma)
	if offsets == nil {
		return nil
	}
	// Beyond the farthest copy and a pixel of antialiasing, nothing shows.
	reach := math.Abs(offsets[0]) + 1
	mx, my, mw, mh := x-reach, y-reach, width+2*reach, height+2*reach

	// The outer mask averages copies of the form holding the horizontal
	// blur, moved along y. Each copy covers the mask box, so the form is
	// grown along y by the reach.
	mask := s.AddGroup(mx, my, mw, mh)
	hx, hy, hw, hh := mx, my-reach, mw, mh+2*reach
	horizontal := mask.AddGroup(hx, hy, hw, hh)
	averageCopies(mask, horizontal, offsets, false, mx, my, mw, mh)

	// The horizontal form is opaque: black, and white seen through the
	// average of copies of the coverage moved along x, which is its
	// luminosity.
	fill(horizontal, hx, hy, hw, hh, black)
	horizontal.PushState()
	inner := horizontal.AddGroup(hx, hy, hw, hh)
	horizontal.applyMaskState(inner, "Luminosity")
	fill(horizontal, hx, hy, hw, hh, white)
	horizontal.PopState()

	cx, cy, cw, ch := hx-reach, hy, hw+2*reach, hh
	coverage := inner.AddGroup(cx, cy, cw, ch)
	averageCopies(inner, coverage, offsets, true, hx, hy, hw, hh)
	fill(coverage, cx, cy, cw, ch, black)
	paint(coverage)

	return &BlurMask{
		state: s.addMaskState(mask, "Luminosity"),
		form:  mask,
		X:     mx, Y: my, Width: mw, Height: mh,
	}
}

// UseMask sets m as the soft mask of the graphics state of s, which must be
// the stream that made it. The caller saves and restores the state around
// what it paints through the mask.
func (s *Stream) UseMask(m *BlurMask) {
	s.SetGraphicsState(m.state)
	s.alpha, s.strokeAlpha = "", ""
}

var (
	black = syntax.Color{Space: syntax.SRGB, Coordinates: []float64{0, 0, 0}, Alpha: 1}
	white = syntax.Color{Space: syntax.SRGB, Coordinates: []float64{1, 1, 1}, Alpha: 1}
)

// blurChunk is the number of copies that averageCopies averages in a
// running mean, painted one over the other without groups. Readers that
// composite with 8 bits round each step, which adds up over long runs.
const blurChunk = 8

// averageCopies paints on s the average of copies of form, one per offset,
// moved along x when horizontal is set and along y otherwise. The copies must
// be opaque over the box (x, y, width, height), and s must not have anything
// painted yet.
//
// Up to blurChunk copies are painted in a running mean: the k-th one with
// alpha 1/k over the ones before it. More copies are split in halves: the
// average of the first half is painted, then the average of the second half
// over it with alpha 1/2. The first half is painted on s itself, as nothing
// is under it; the second half is painted in a group covering the box.
func averageCopies(s, form *Stream, offsets []float64, horizontal bool, x, y, width, height float64) {
	if len(offsets) <= blurChunk {
		for k, d := range offsets {
			if k > 0 {
				s.SetAlpha(1/float64(k+1), false, nil)
			}
			s.PushState()
			if horizontal {
				s.Transform(1, 0, 0, 1, d, 0)
			} else {
				s.Transform(1, 0, 0, 1, 0, d)
			}
			s.DrawXObject(s.Refer(form))
			s.PopState()
		}
		return
	}
	n := len(offsets) / 2
	averageCopies(s, form, offsets[:n], horizontal, x, y, width, height)
	s.SetAlpha(0.5, false, nil)
	group := s.AddGroup(x, y, width, height)
	averageCopies(group, form, offsets[n:], horizontal, x, y, width, height)
	s.DrawXObject(group.ID())
}

// BlurRepeats is the number of times a blur mask of standard deviation
// sigma paints the drawing it blurs (see [Stream.Repeats]): a copy along y
// of a copy along x, for each pair of offsets. [Stream.AddBlur] paints its
// form twice as many times.
func BlurRepeats(sigma float64) float64 {
	n := float64(len(BlurOffsets(sigma)))
	return n * n
}

// BlurMaskNodes is the cost of a blur mask of standard deviation sigma in
// nodes of the budget of drawn nodes of the document (see
// [Stream.ChargeNodes]), beyond the drawing it blurs. A node stands for
// about 200 bytes of memory: a mask holds a few kilobytes per form, about
// 13 kB with 4 copies along each axis and 38 kB with 32.
func BlurMaskNodes(sigma float64) int {
	return 48 + 9*len(BlurOffsets(sigma))/2
}

// Refer returns the name of form in the resources of s, registering it under
// a new name when s does not have it yet: a form may be painted from forms
// other than the one that made it.
func (s *Stream) Refer(form *Stream) string {
	for _, name := range s.res.xObject.keys {
		if s.res.xObject.vals[name] == form {
			return name
		}
	}
	name := "x" + strconv.Itoa(s.res.xObject.len())
	s.res.xObject.set(name, form)
	return name
}

func fill(s *Stream, x, y, width, height float64, c syntax.Color) {
	s.SetColor(c, false)
	s.Rectangle(x, y, width, height)
	s.Fill(false)
}
