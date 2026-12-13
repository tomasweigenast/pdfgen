package computed

import (
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

func init() {
	register(computeFilter, "filter")
	register(computeImages, "mask-image")
	register(computePositions, "mask-position")
	register(computeBackgroundSize, "mask-size")
}

// computeFilter computes the lengths of blur() and drop-shadow() to
// absolute px, and the color of drop-shadow(), currentColor being kept for
// the drawing to resolve. A math function that cannot be resolved, or a
// blur that resolves to a negative length, makes the declaration invalid at
// computed-value time (CSS Values 4 §10.12): filter, which is not
// inherited, then takes its initial value none, with a warning.
func computeFilter(ctx props.ComputeContext, id props.PropID, v props.Value) props.Value {
	filters, ok := v.(props.Filters)
	if !ok {
		return v
	}
	out := make(props.Filters, len(filters))
	for i, f := range filters {
		switch f.Name {
		case "blur":
			l, ok := shadowLength(ctx, id, f.Length)
			if !ok || l.Dimension.Value < 0 {
				logging.Warnf(ctx.Logger(), "Invalid blur() length in filter, the declaration is ignored")
				return props.Filters{}
			}
			f.Length = l
		case "drop-shadow":
			s := f.Shadow
			x, okX := shadowLength(ctx, id, s.X)
			y, okY := shadowLength(ctx, id, s.Y)
			blur, okBlur := shadowLength(ctx, id, s.Blur)
			if !okX || !okY || !okBlur || blur.Dimension.Value < 0 {
				logging.Warnf(ctx.Logger(), "Invalid drop-shadow() lengths in filter, the declaration is ignored")
				return props.Filters{}
			}
			f.Shadow = props.TextShadow{X: x, Y: y, Blur: blur, Color: color(ctx, id, s.Color)}
		}
		out[i] = f
	}
	return out
}
