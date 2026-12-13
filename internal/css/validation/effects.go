package validation

import (
	"math"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	tk "github.com/tomasweigenast/pdfgen/internal/css/tokens"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

func init() {
	register(validateFilter, 0, "filter")
	register(commaSeparated[props.Images](maskImageItem), 0, "mask-image")
	register(commaSeparated[props.Keywords](maskModeItem), 0, "mask-mode")
	register(commaSeparated[props.Repeats](backgroundRepeatItem), 0, "mask-repeat")
	register(commaSeparated[props.Positions](positionItem), 0, "mask-position")
	register(commaSeparated[props.BackgroundSizes](backgroundSizeItem), 0, "mask-size")
	register(commaSeparated[props.Keywords](maskOriginItem), 0, "mask-origin")
	register(commaSeparated[props.Keywords](maskClipItem), 0, "mask-clip")
	register(commaSeparated[props.Keywords](maskCompositeItem), 0, "mask-composite")
	registerExpander(expandMask, "mask")
}

// filterFunctions are the filter functions of Filter Effects 1 §13.
var filterFunctions = []string{
	"blur", "brightness", "contrast", "drop-shadow", "grayscale",
	"hue-rotate", "invert", "opacity", "saturate", "sepia",
}

// clampedFilters are the filter functions whose amount is clamped to 100%.
var clampedFilters = []string{"grayscale", "invert", "opacity", "sepia"}

// validateFilter parses none | <filter-value-list> (Filter Effects 1 §5).
// References to SVG filter elements are refused as not supported.
func validateFilter(tokens []syntax.Node, baseURL string) (props.Value, error) {
	if tk.GetSingleKeyword(tokens) == "none" {
		return props.Filters{}, nil
	}
	filters := make(props.Filters, 0, len(tokens))
	for _, token := range tokens {
		if _, ok, _ := tk.GetURL(token, baseURL); ok {
			return nil, tk.Invalid("filter references are not supported")
		}
		f := tk.NewFunction(token)
		if !f.IsFunction() || !contains(filterFunctions, f.Name) {
			return nil, nil
		}
		filter, ok := filterFunction(f.Name, f.SplitSpace())
		if !ok {
			return nil, nil
		}
		filters = append(filters, filter)
	}
	if len(filters) == 0 {
		return nil, nil
	}
	return filters, nil
}

// filterFunction parses the arguments of the filter function name (Filter
// Effects 1 §13).
func filterFunction(name string, arguments []syntax.Node) (props.FilterFunction, bool) {
	filter := props.FilterFunction{Name: props.Keyword(name)}
	switch name {
	case "blur":
		// blur( <length>? ), not negative, 0 when omitted.
		filter.Length = zeroPixels
		switch len(arguments) {
		case 0:
		case 1:
			l, ok := tk.GetLength(arguments[0], false, false)
			if !ok {
				return filter, false
			}
			filter.Length = l
		default:
			return filter, false
		}
	case "hue-rotate":
		// hue-rotate( [ <angle> | <zero> ]? ), 0 when omitted.
		switch len(arguments) {
		case 0:
		case 1:
			angle, ok := tk.GetAngle(arguments[0])
			if !ok {
				return filter, false
			}
			filter.Amount = angle
		default:
			return filter, false
		}
	case "drop-shadow":
		// drop-shadow( [ <color>? && <length>{2,3} ] ), with a blur radius
		// that is not negative.
		if len(arguments) == 0 {
			return filter, false
		}
		shadows, err := validateTextShadow(arguments, "")
		list, ok := shadows.(props.TextShadows)
		if err != nil || !ok || len(list) != 1 {
			return filter, false
		}
		filter.Shadow = list[0]
	default:
		// <number> | <percentage>, not negative, 1 when omitted.
		filter.Amount = 1
		switch len(arguments) {
		case 0:
		case 1:
			if n, ok := tk.GetNumber(arguments[0], false, false); ok {
				filter.Amount = n.Value
			} else if p, ok := tk.GetPercentage(arguments[0], false); ok {
				filter.Amount = p.Value / 100
			} else {
				return filter, false
			}
		default:
			return filter, false
		}
		if math.IsNaN(filter.Amount) {
			filter.Amount = 0
		}
		if contains(clampedFilters, name) {
			filter.Amount = math.Min(1, filter.Amount)
		}
	}
	return filter, true
}

// maskImageItem parses a <mask-reference>: none, an <image>, or a url() to
// an element of the document, a reference to an SVG mask element (CSS
// Masking 1 §6.1), kept as an image of type "element" whose URL is the id.
func maskImageItem(tokens []syntax.Node, baseURL string) (props.Image, bool, error) {
	if len(tokens) == 1 {
		if url, ok, err := tk.GetURL(tokens[0], baseURL); err == nil && ok && url.Attr == nil && url.Link.Kind == urls.LinkInternal {
			return props.Image{Type: "element", URL: url.Link.Target}, true, nil
		}
	}
	return backgroundImageItem(tokens, baseURL)
}

var (
	maskModeItem      = keywordItem("alpha", "luminance", "match-source")
	maskOriginItem    = keywordItem(coordBoxes...)
	maskClipItem      = keywordItem(append([]string{"no-clip"}, coordBoxes...)...)
	maskCompositeItem = keywordItem("add", "subtract", "intersect", "exclude")
	// coordBoxes are the <coord-box> keywords of CSS Masking 1 §6.6.
	coordBoxes = []string{"content-box", "padding-box", "border-box", "fill-box", "stroke-box", "view-box"}
)

// maskLonghands are the longhands of mask, which also resets mask-border to
// its initial value (CSS Masking 1 §6.10).
var maskLonghands = []string{
	"mask-image", "mask-position", "mask-size", "mask-repeat", "mask-origin",
	"mask-clip", "mask-composite", "mask-mode",
	"mask-border-source", "mask-border-slice", "mask-border-width",
	"mask-border-outset", "mask-border-repeat", "mask-border-mode",
}

// maskLayerLonghands are the longhands with one value per mask layer.
var maskLayerLonghands = maskLonghands[:8]

func expandMask(tokens []syntax.Node, name, baseURL string) ([]pair, error) {
	pairs := make([]pair, 0, len(maskLonghands))
	if keyword := tk.GetSingleKeyword(tokens); keyword == "initial" || keyword == "inherit" || keyword == "unset" {
		for _, n := range maskLonghands {
			pairs = append(pairs, pair{n, props.Keyword(keyword)})
		}
		return pairs, nil
	}
	if hasVar(tokens) {
		pending := &props.Pending{Name: name, Tokens: tokens}
		for _, n := range maskLonghands {
			pairs = append(pairs, pair{n, pending})
		}
		return pairs, nil
	}

	var layers []layer
	for _, part := range tk.SplitOnComma(tokens) {
		l, err := parseMaskLayer(part, baseURL)
		if err != nil {
			return nil, err
		}
		layers = append(layers, l)
	}
	for _, n := range maskLayerLonghands {
		values := make([]props.Value, len(layers))
		for i, l := range layers {
			values[i] = l[n]
		}
		pairs = append(pairs, pair{n, maskList(n, values)})
	}
	for _, n := range maskLonghands[len(maskLayerLonghands):] {
		pairs = append(pairs, pair{n, props.Keyword("initial")})
	}
	return pairs, nil
}

// parseMaskLayer parses one <mask-layer> (CSS Masking 1 §6.10):
// <mask-reference> || <position> [ / <bg-size> ]? || <repeat-style> ||
// <geometry-box> || [ <geometry-box> | no-clip ] || <compositing-operator> ||
// <masking-mode>. One <geometry-box> sets both mask-origin and mask-clip,
// two set them in this order.
func parseMaskLayer(tokens []syntax.Node, baseURL string) (layer, error) {
	if len(tokens) == 0 {
		return nil, tk.ErrInvalid
	}
	results := layer{}
	set := func(name string, v props.Value) error {
		if _, dup := results[name]; dup {
			return tk.ErrInvalid
		}
		results[name] = v
		return nil
	}
	var boxes []props.Keyword
	for len(tokens) > 0 {
		// A repeat style can take two tokens.
		if len(tokens) >= 2 {
			if v, ok, _ := backgroundRepeatItem(tokens[:2], baseURL); ok {
				if err := set("mask-repeat", v); err != nil {
					return nil, err
				}
				tokens = tokens[2:]
				continue
			}
		}
		token := tokens[:1]
		if v, ok, _ := backgroundRepeatItem(token, baseURL); ok {
			if err := set("mask-repeat", v); err != nil {
				return nil, err
			}
			tokens = tokens[1:]
			continue
		}
		if v, ok, err := maskImageItem(token, baseURL); err != nil {
			return nil, err
		} else if ok {
			if err := set("mask-image", v); err != nil {
				return nil, err
			}
			tokens = tokens[1:]
			continue
		}
		if v, ok, _ := maskModeItem(token, baseURL); ok {
			if err := set("mask-mode", v); err != nil {
				return nil, err
			}
			tokens = tokens[1:]
			continue
		}
		if v, ok, _ := maskCompositeItem(token, baseURL); ok {
			if err := set("mask-composite", v); err != nil {
				return nil, err
			}
			tokens = tokens[1:]
			continue
		}
		if v, ok, _ := maskClipItem(token, baseURL); ok {
			if v == "no-clip" {
				if err := set("mask-clip", v); err != nil {
					return nil, err
				}
			} else {
				boxes = append(boxes, v)
			}
			tokens = tokens[1:]
			continue
		}

		found := false
		for n := min(len(tokens), 4); n >= 1; n-- {
			position, ok, _ := positionItem(tokens[:n], baseURL)
			if !ok {
				continue
			}
			found = true
			if err := set("mask-position", position); err != nil {
				return nil, err
			}
			tokens = tokens[n:]
			if len(tokens) > 0 && syntax.IsLiteral(tokens[0], "/") {
				sized := false
				for _, n := range []int{2, 1} {
					if n+1 > len(tokens) {
						continue
					}
					if size, ok, _ := backgroundSizeItem(tokens[1:n+1], baseURL); ok {
						if err := set("mask-size", size); err != nil {
							return nil, err
						}
						tokens = tokens[n+1:]
						sized = true
						break
					}
				}
				if !sized {
					return nil, tk.ErrInvalid
				}
			}
			break
		}
		if !found {
			return nil, tk.ErrInvalid
		}
	}

	switch len(boxes) {
	case 0:
	case 1:
		if err := set("mask-origin", boxes[0]); err != nil {
			return nil, err
		}
		if _, ok := results["mask-clip"]; !ok {
			results["mask-clip"] = boxes[0]
		}
	case 2:
		if err := set("mask-origin", boxes[0]); err != nil {
			return nil, err
		}
		if err := set("mask-clip", boxes[1]); err != nil {
			return nil, err
		}
	default:
		return nil, tk.ErrInvalid
	}
	for _, n := range maskLayerLonghands {
		if _, ok := results[n]; !ok {
			results[n] = initialMaskLayer(n)
		}
	}
	return results, nil
}

// initialMaskLayer is the value that a mask layer gets for the longhands it
// does not set.
func initialMaskLayer(name string) props.Value {
	switch name {
	case "mask-image":
		return props.Image{Type: "none"}
	case "mask-position":
		return props.Position{OriginX: "left", X: pctLength(0), OriginY: "top", Y: pctLength(0)}
	case "mask-size":
		return props.BackgroundSize{Width: auto, Height: auto}
	case "mask-repeat":
		return props.Repeat{X: "repeat", Y: "repeat"}
	case "mask-composite":
		return props.Keyword("add")
	case "mask-mode":
		return props.Keyword("match-source")
	}
	return props.Keyword("border-box")
}

// maskList makes the typed list of a mask longhand from the value of each
// layer.
func maskList(name string, values []props.Value) props.Value {
	switch name {
	case "mask-image":
		return backgroundList("background-image", values)
	case "mask-repeat":
		return backgroundList("background-repeat", values)
	case "mask-position":
		return backgroundList("background-position", values)
	case "mask-size":
		return backgroundList("background-size", values)
	}
	return backgroundList("", values)
}
