package computed

import (
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	tk "github.com/tomasweigenast/pdfgen/internal/css/tokens"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

func init() {
	register(computeTextShadow, "text-shadow")
}

// computeTextShadow computes the lengths of the shadows to absolute px and
// their colors, currentColor being kept for the drawing to resolve. Math
// functions that depend on the style, such as calc(1em + 2px), are resolved
// here. A function that cannot be resolved, or a blur radius that resolves
// to a negative length, makes the declaration invalid at computed-value time
// (CSS Values 4 §10.12): the property is then inherited, with a warning.
func computeTextShadow(ctx props.ComputeContext, id props.PropID, v props.Value) props.Value {
	shadows, ok := v.(props.TextShadows)
	if !ok {
		return v
	}
	out := make(props.TextShadows, len(shadows))
	for i, s := range shadows {
		x, okX := shadowLength(ctx, id, s.X)
		y, okY := shadowLength(ctx, id, s.Y)
		blur, okBlur := shadowLength(ctx, id, s.Blur)
		if !okX || !okY || !okBlur || blur.Dimension.Value < 0 {
			logging.Warnf(ctx.Logger(), "Invalid text-shadow lengths, the inherited value is used instead")
			if ctx.IsRootElement() {
				return props.TextShadows{}
			}
			return ctx.ParentValue(id)
		}
		out[i] = props.TextShadow{X: x, Y: y, Blur: blur, Color: color(ctx, id, s.Color)}
	}
	return out
}

// shadowLength computes l to px, resolving its math function if any. It
// reports false when the function cannot be resolved to a length.
func shadowLength(ctx props.ComputeContext, id props.PropID, l props.Length) (props.Length, bool) {
	if l.Calc == nil {
		return length(ctx, id, l), true
	}
	resolved, err := tk.ResolveMath(l.Calc.Function, ctx, id.Name(), nil)
	if err != nil || resolved == nil {
		return props.Length{}, false
	}
	switch t := resolved.(type) {
	case *syntax.DimensionToken:
		return props.Px(clampPixels(ctx.ToPixels(t.Value, t.LowerUnit, id.Name()))), true
	case *syntax.NumberToken:
		if t.Value == 0 {
			return props.Px(0), true
		}
	}
	return props.Length{}, false
}
