package validation

import (
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	tk "github.com/tomasweigenast/pdfgen/internal/css/tokens"
	"github.com/tomasweigenast/pdfgen/internal/gotext/segmenter"
)

// maxEmphasisRunes bounds the text that is segmented to find the first
// grapheme cluster of a text-emphasis-style string, so that a huge string
// costs nothing. A cluster longer than this is cut.
const maxEmphasisRunes = 64

var emphasisShapes = []string{"dot", "circle", "double-circle", "triangle", "sesame"}

// validateTextEmphasisStyle parses text-emphasis-style (CSS Text Decoration 3
// §3.1): none, a string, or a fill and a shape in any order, either of which
// may be left out.
func validateTextEmphasisStyle(tokens []syntax.Node, _ string) (props.Value, error) {
	return parseTextEmphasisStyle(tokens), nil
}

func parseTextEmphasisStyle(tokens []syntax.Node) props.Value {
	if len(tokens) == 1 {
		if s, ok := tokens[0].(*syntax.StringToken); ok {
			g := firstGrapheme(s.Value)
			if g == "" {
				return nil
			}
			return props.TextEmphasisStyle{Shape: "string", String: g}
		}
		if tk.GetKeyword(tokens[0]) == "none" {
			return props.TextEmphasisStyle{}
		}
	}
	var fill, shape props.Keyword
	if len(tokens) == 0 || len(tokens) > 2 {
		return nil
	}
	for _, token := range tokens {
		k := tk.GetKeyword(token)
		switch {
		case k == "filled" || k == "open":
			if fill != "" {
				return nil
			}
			fill = props.Keyword(k)
		case contains(emphasisShapes, k):
			if shape != "" {
				return nil
			}
			shape = props.Keyword(k)
		default:
			return nil
		}
	}
	if fill == "" {
		fill = "filled"
	}
	if shape == "" {
		// The default shape of horizontal text (CSS Text Decoration 3
		// §3.1); vertical text uses sesame.
		shape = "circle"
	}
	return props.TextEmphasisStyle{Fill: fill, Shape: shape}
}

// firstGrapheme returns the first extended grapheme cluster of s.
func firstGrapheme(s string) string {
	runes := make([]rune, 0, maxEmphasisRunes)
	for _, r := range s {
		if len(runes) == maxEmphasisRunes {
			break
		}
		runes = append(runes, r)
	}
	if len(runes) == 0 {
		return ""
	}
	var seg segmenter.Segmenter
	seg.Init(runes)
	it := seg.GraphemeIterator()
	if !it.Next() {
		return ""
	}
	return string(it.Grapheme().Text)
}

// validateTextEmphasisPosition parses text-emphasis-position (§3.3): over or
// under, and optionally right or left, in any order. A missing right or left
// takes its initial value, so the computed value always holds both:
// {over|under, right|left}.
func validateTextEmphasisPosition(tokens []syntax.Node, _ string) (props.Value, error) {
	if len(tokens) == 0 || len(tokens) > 2 {
		return nil, nil
	}
	side, align := props.Keyword(""), props.Keyword("")
	for _, token := range tokens {
		switch k := props.Keyword(tk.GetKeyword(token)); k {
		case "over", "under":
			if side != "" {
				return nil, nil
			}
			side = k
		case "right", "left":
			if align != "" {
				return nil, nil
			}
			align = k
		default:
			return nil, nil
		}
	}
	if side == "" {
		return nil, nil
	}
	if align == "" {
		align = "right"
	}
	return props.Keywords{side, align}, nil
}

// textEmphasisParts splits the text-emphasis shorthand into its style and
// color (§3.4), which come in any order.
func textEmphasisParts(tokens []syntax.Node, _, _ string) ([]part, error) {
	var style, color []syntax.Node
	for _, token := range tokens {
		if _, ok := syntax.ParseColor(token); ok {
			if color != nil {
				return nil, tk.ErrInvalid
			}
			color = []syntax.Node{token}
			continue
		}
		style = append(style, token)
	}
	if style != nil && parseTextEmphasisStyle(style) == nil {
		return nil, tk.ErrInvalid
	}
	var parts []part
	if style != nil {
		parts = append(parts, part{"-style", style})
	}
	if color != nil {
		parts = append(parts, part{"-color", color})
	}
	return parts, nil
}
