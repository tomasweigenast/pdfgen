package validation

import (
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	tk "github.com/tomasweigenast/pdfgen/internal/css/tokens"
)

func init() {
	register(validateTextShadow, 0, "text-shadow")
}

// validateTextShadow parses none | [ <color>? && <length>{2,3} ]#, where
// the lengths are next to each other and the blur radius is not negative
// (CSS Text Decoration 3 §4).
func validateTextShadow(tokens []syntax.Node, _ string) (props.Value, error) {
	if tk.GetSingleKeyword(tokens) == "none" {
		return props.TextShadows{}, nil
	}
	shadows := props.TextShadows{}
	for len(tokens) > 0 {
		var lengths []props.Length
		var color *props.Color
		lastLength := false
		for len(tokens) > 0 {
			token := tokens[0]
			tokens = tokens[1:]
			if syntax.IsLiteral(token, ",") {
				if len(tokens) == 0 {
					// A trailing comma leaves an empty shadow.
					return nil, nil
				}
				break
			}
			if l, ok := tk.GetLength(token, true, false); ok && (len(lengths) == 0 || lastLength) {
				lengths = append(lengths, l)
				lastLength = true
				continue
			}
			if c, ok := parseColor(token); ok && color == nil {
				color = &c
				lastLength = false
				continue
			}
			return nil, nil
		}
		if len(lengths) < 2 || len(lengths) > 3 {
			return nil, nil
		}
		shadow := props.TextShadow{X: lengths[0], Y: lengths[1], Blur: zeroPixels, Color: currentColor}
		if len(lengths) > 2 {
			shadow.Blur = lengths[2]
			if shadow.Blur.Calc == nil && shadow.Blur.Dimension.Value < 0 {
				return nil, nil
			}
		}
		if color != nil {
			shadow.Color = *color
		}
		shadows = append(shadows, shadow)
	}
	return shadows, nil
}
