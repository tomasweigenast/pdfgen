package draw

import (
	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/layout"
	"github.com/tomasweigenast/pdfgen/internal/matrix"
	"github.com/tomasweigenast/pdfgen/internal/pdf/stream"
	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
)

// MaxEffectDepth bounds how deep the groups of filters and masks nest. Each
// level is a group, and a mask a second one, that readers composite on their
// own: deeper levels are drawn without their filter and mask.
const MaxEffectDepth = 64

// effectGroupNodes is the cost of a group of a filter or a mask in nodes of
// the budget of drawn nodes (see [stream.Stream.ChargeNodes]).
const effectGroupNodes = filterNodes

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
	// The context is drawn in a group, and its filter in a second one when
	// the element is transformed; a mask is a group per layer and one to
	// composite them. These groups are charged to the budget of the
	// document, past which the context is drawn without its effects.
	groups := 2
	if mask != nil {
		groups += 1 + len(mask.Layers)
	}
	if !s.ChargeNodes(effectGroupNodes * groups) {
		return 1, nil, 1, nil
	}
	chain, repeats = boundFilters(s, chain)
	if mask != nil && mask.Cut {
		s.WarnOnce("mask-layers", "More than %d mask layers: the others are ignored", layout.MaxMaskLayers)
	}
	return opacity, chain, repeats, mask
}

// applyMask sets the mask of a stacking context in the graphics state of s,
// as a soft mask (ISO 32000-1 §11.6.5) holding its layers painted over the
// given bounds. m is the transform of the box, which its mask layers
// follow.
//
// A mask with one drawn layer is that layer, in its mode. Several layers
// are composited in an opaque luminosity group, in which each layer is the
// gray of its coverage: white where it shows the box, black where it hides
// it. The operators of mask-composite are then blend modes of gray layers
// (ISO 32000-1 §11.3.5): add, the source over the destination, is a screen;
// intersect a multiplication; exclude an exclusion; and subtract the
// multiplication of the source by the inverse of the destination, a
// difference with white.
func applyMask(s *stream.Stream, mask *boxes.Mask, m *matrix.Matrix, x, y, width, height float64) {
	steps := maskSteps(mask.Layers)
	switch len(steps) {
	case 0:
		// Nothing shows: an empty alpha mask hides the context.
		s.SetAlphaState(x, y, width, height, "alpha")
		return
	case 1:
		group := s.SetAlphaState(x, y, width, height, maskMode(steps[0].layer))
		drawMaskLayer(group, steps[0].layer, mask.Style, m)
		return
	}
	group := s.SetAlphaState(x, y, width, height, "luminosity")
	fillGray(group, x, y, width, height, 0)
	for i, step := range steps {
		if i == 0 {
			drawCoverage(group, step.layer, mask.Style, m, x, y, width, height)
			continue
		}
		coverage := group.AddGroup(x, y, width, height)
		fillGray(coverage, x, y, width, height, 0)
		drawCoverage(coverage, step.layer, mask.Style, m, x, y, width, height)
		group.PushState()
		switch step.composite {
		case "subtract":
			group.SetBlendMode("Difference")
			fillGray(group, x, y, width, height, 1)
			group.SetBlendMode("Multiply")
		case "intersect":
			group.SetBlendMode("Multiply")
		case "exclude":
			group.SetBlendMode("Exclusion")
		default:
			group.SetBlendMode("Screen")
		}
		group.DrawXObject(coverage.ID())
		group.PopState()
	}
}

// maskStep is a layer of a mask composited with the ones below it.
type maskStep struct {
	layer     *boxes.MaskLayer
	composite props.Keyword
}

// maskSteps returns the layers that are drawn to composite the layers of a
// mask, from the bottom one up, the first one drawn as it is. Transparent
// layers are not drawn: one added or excluded changes nothing, one
// subtracted from or intersected with the layers below leaves nothing of
// them, as does a layer intersected with nothing.
func maskSteps(layers []boxes.MaskLayer) []maskStep {
	var steps []maskStep
	for i := len(layers) - 1; i >= 0; i-- {
		layer := &layers[i]
		composite := layer.Composite
		if i == len(layers)-1 {
			composite = "add"
		}
		switch {
		case layer.None:
			if composite == "subtract" || composite == "intersect" {
				steps = nil
			}
		case len(steps) == 0:
			if composite != "intersect" {
				steps = []maskStep{{layer, "add"}}
			}
		default:
			steps = append(steps, maskStep{layer, composite})
		}
	}
	return steps
}

// maskMode returns the mode of the soft mask of a layer.
func maskMode(layer *boxes.MaskLayer) string {
	if layer.Luminance {
		// The backdrop of a luminosity group is black (ISO 32000-1
		// §11.6.5.2): what the image does not cover hides the box, like a
		// transparent area of the image does in CSS.
		return "luminosity"
	}
	return "alpha"
}

// drawCoverage paints, over the black bounds of s, the coverage of a mask
// layer in white.
func drawCoverage(s *stream.Stream, layer *boxes.MaskLayer, style *computed.Style, m *matrix.Matrix, x, y, width, height float64) {
	s.PushState()
	group := s.SetAlphaState(x, y, width, height, maskMode(layer))
	drawMaskLayer(group, layer, style, m)
	fillGray(s, x, y, width, height, 1)
	s.PopState()
}

// drawMaskLayer draws the image of a mask layer in group, moved by the
// transform m of the box.
func drawMaskLayer(group *stream.Stream, layer *boxes.MaskLayer, style *computed.Style, m *matrix.Matrix) {
	if m != nil {
		group.Transform(m.Values())
	}
	rendering := string(style.ImageRendering())
	if layer.Element != nil {
		b := layer.Box
		// The mask is not content: tagged documents mark it as an artifact.
		group.Artifact(func() {
			group.PushState()
			group.Transform(1, 0, 0, 1, b.X, b.Y)
			layer.Element.Draw(group, b.Width, b.Height, rendering)
			group.PopState()
		})
		return
	}
	img := layer.Layer.Image
	if img == nil {
		currentColor := style.ResolvedColor(props.PropColor).Color
		if g, ok := images.GradientFromProps(layer.Layer.Source, currentColor); ok {
			img = g
		}
	}
	// The mask is not content: tagged documents mark it as an artifact.
	drawImageLayer(group, &layer.Layer, img, rendering, true)
}

// fillGray fills the box (x, y, width, height) of s with an opaque gray.
func fillGray(s *stream.Stream, x, y, width, height, gray float64) {
	s.SetColor(syntax.Color{Space: syntax.SRGB, Coordinates: []float64{gray, gray, gray}, Alpha: 1}, false)
	s.Rectangle(x, y, width, height)
	s.Fill(false)
}

// setGroupAlpha sets the alpha with which a group is painted, in its own
// graphics state: the state of a soft mask resets the alpha that s
// remembers.
func setGroupAlpha(s *stream.Stream, alpha float64) {
	s.SetState(writer.NewDict("Type", writer.Name("ExtGState"), "ca", alpha, "CA", alpha))
}
