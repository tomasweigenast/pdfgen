package draw

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// MaxEffectDepth bounds how deep the groups of filters and masks nest. Each
// level is a group, and a mask a second one, that readers composite on their
// own: deeper levels are drawn without their filter and mask.
const MaxEffectDepth = 64

// hasEffects reports whether style has a filter or a mask, which make the
// box a stacking context (Filter Effects 1 §5, CSS Masking 1 §6.1).
func hasEffects(style *computed.Style) bool {
	if len(style.Filter()) > 0 {
		return true
	}
	for _, image := range style.MaskImage() {
		if image.Type != "none" {
			return true
		}
	}
	return false
}

// effects returns the opacity of the filter of a stacking context, the
// functions of its filter drawn as groups and the number of times they
// paint the context (see filterChain and boundFilters), and its mask,
// nil when it has none. They apply to the context as a whole, once it is
// painted (Filter Effects 1 §5, CSS Masking 1 §6). Where the standard of the
// document forbids transparency, and below MaxEffectDepth, they are left
// out with a warning.
func effects(s *stream.Stream, ctx *StackingContext) (opacity float64, chain props.Filters, repeats float64, mask *boxes.Mask) {
	opacity, repeats = 1, 1
	style := ctx.Box.Base().Style
	if !hasEffects(style) {
		return opacity, nil, repeats, nil
	}
	chain, opacity, hueRotate := filterChain(style.Filter())
	if hueRotate {
		s.WarnOnce("filter-hue-rotate", "filter: hue-rotate() is not supported, it is skipped")
	}
	mask = ctx.Page.Masks[ctx.source]
	if opacity == 1 && len(chain) == 0 && mask == nil {
		return opacity, nil, 1, nil
	}
	if s.NoTransparency() {
		s.WarnOnce("effects-transparency",
			"Filters and masks need transparency, which the PDF variant forbids: they are left out")
		return 1, nil, 1, nil
	}
	if s.Depth() >= MaxEffectDepth {
		s.WarnOnce("effects-depth",
			"Filters and masks nested more than %d levels deep: the deeper ones are left out", MaxEffectDepth)
		return 1, nil, 1, nil
	}
	chain, repeats = boundFilters(s, chain)
	if mask != nil && mask.OtherLayer {
		s.WarnOnce("mask-layers", "Only one layer of mask-image is drawn: the others are ignored")
	}
	return opacity, chain, repeats, mask
}

// applyMask sets the mask of a stacking context in the graphics state of s,
// as a soft mask (ISO 32000-1 §11.6.5) holding the mask image painted
// over the given bounds. m is the transform of the box, which its mask
// layer follows.
func applyMask(s *stream.Stream, mask *boxes.Mask, m *matrix.Matrix, x, y, width, height float64) {
	mode := "alpha"
	if mask.Luminance {
		// The backdrop of a luminosity group is black (ISO 32000-1
		// §11.6.5.2): what the image does not cover hides the box, like a
		// transparent area of the image does in CSS.
		mode = "luminosity"
	}
	group := s.SetAlphaState(x, y, width, height, mode)
	if m != nil {
		group.Transform(m.Values())
	}
	layer := &mask.Layer
	currentColor := mask.Style.ResolvedColor(props.PropColor).Color
	img := layer.Image
	if img == nil {
		if g, ok := images.GradientFromProps(layer.Source, currentColor); ok {
			img = g
		}
	}
	// The mask is not content: tagged documents mark it as an artifact.
	drawImageLayer(group, layer, img, string(mask.Style.ImageRendering()), true)
}

// setGroupAlpha sets the alpha with which a group is painted, in its own
// graphics state: the state of a soft mask resets the alpha that s
// remembers.
func setGroupAlpha(s *stream.Stream, alpha float64) {
	s.SetState(writer.NewDict("Type", writer.Name("ExtGState"), "ca", alpha, "CA", alpha))
}
