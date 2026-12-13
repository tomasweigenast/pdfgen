package validation

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

func opacityFilters(amounts ...float64) props.Filters {
	filters := props.Filters{}
	for _, a := range amounts {
		filters = append(filters, props.FilterFunction{Name: "opacity", Amount: a})
	}
	return filters
}

func TestFilterOpacityParsesNumbersAndPercentages(t *testing.T) {
	for _, tt := range []struct {
		rule string
		want props.Filters
	}{
		{"none", props.Filters{}},
		{"NONE", props.Filters{}},
		{"opacity(0.5)", opacityFilters(0.5)},
		{"opacity(50%)", opacityFilters(0.5)},
		{"OPACITY(.25)", opacityFilters(0.25)},
		{"opacity()", opacityFilters(1)},
		{"opacity(0)", opacityFilters(0)},
		{"opacity(1)", opacityFilters(1)},
		{"opacity(2)", opacityFilters(1)},
		{"opacity(150%)", opacityFilters(1)},
		{"opacity(calc(0.2 + 0.3))", opacityFilters(0.5)},
		{"opacity(0.5) opacity(20%)", opacityFilters(0.5, 0.2)},
	} {
		assertValue(t, "filter: "+tt.rule, tt.want)
	}
}

func TestFilterInvalidDeclarationsAreIgnored(t *testing.T) {
	for _, rule := range []string{
		"opacity(-0.5)", "opacity(-10%)", "opacity(1 2)", "opacity(1, 2)", "opacity(red)",
		"opacity(1px)", "opacity", "none opacity(1)", "opacity(1) none", "opacity(1), opacity(1)",
		"unknown(1)", "1", "auto",
	} {
		assertInvalid(t, "filter: "+rule)
	}
}

func amountFilter(name string, amount float64) props.FilterFunction {
	return props.FilterFunction{Name: props.Keyword(name), Amount: amount}
}

// The functions that take an amount default to 1 (100%). grayscale(),
// invert(), opacity() and sepia() clamp it to 1, the others do not.
func TestFilterAmountFunctions(t *testing.T) {
	for _, tt := range []struct {
		rule string
		want props.Filters
	}{
		{"grayscale(0.5)", props.Filters{amountFilter("grayscale", 0.5)}},
		{"grayscale()", props.Filters{amountFilter("grayscale", 1)}},
		{"grayscale(200%)", props.Filters{amountFilter("grayscale", 1)}},
		{"sepia(30%)", props.Filters{amountFilter("sepia", 0.3)}},
		{"sepia(7)", props.Filters{amountFilter("sepia", 1)}},
		{"invert(0.25)", props.Filters{amountFilter("invert", 0.25)}},
		{"invert(2)", props.Filters{amountFilter("invert", 1)}},
		{"brightness(2)", props.Filters{amountFilter("brightness", 2)}},
		{"brightness()", props.Filters{amountFilter("brightness", 1)}},
		{"brightness(0)", props.Filters{amountFilter("brightness", 0)}},
		{"contrast(150%)", props.Filters{amountFilter("contrast", 1.5)}},
		{"saturate(3)", props.Filters{amountFilter("saturate", 3)}},
		{"SATURATE(.5)", props.Filters{amountFilter("saturate", 0.5)}},
	} {
		assertValue(t, "filter: "+tt.rule, tt.want)
	}
}

func TestFilterHueRotateTakesAnAngle(t *testing.T) {
	for _, tt := range []struct {
		rule string
		want float64
	}{
		{"hue-rotate(90deg)", math.Pi / 2},
		{"hue-rotate(0.5turn)", math.Pi},
		{"hue-rotate(-1rad)", -1},
		{"hue-rotate(0)", 0},
		{"hue-rotate()", 0},
	} {
		got, ok := getValue(t, "filter: "+tt.rule, "").(props.Filters)
		if !ok || len(got) != 1 || got[0].Name != "hue-rotate" || math.Abs(got[0].Amount-tt.want) > 1e-12 {
			t.Errorf("filter: %s = %#v, want hue-rotate(%g rad)", tt.rule, got, tt.want)
		}
	}
}

func TestFilterBlurTakesALength(t *testing.T) {
	blur := func(l props.Length) props.Filters {
		return props.Filters{{Name: "blur", Length: l}}
	}
	assertValue(t, "filter: blur(2px)", blur(px(2)))
	assertValue(t, "filter: blur(1em)", blur(dim(1, "em")))
	assertValue(t, "filter: blur()", blur(px(0)))
	assertValue(t, "filter: blur(0)", blur(num(0)))
}

func TestFilterDropShadow(t *testing.T) {
	named := func(name string) props.Color {
		c, _ := syntax.ParseColorString(name)
		return props.Color{Color: c}
	}
	shadow := func(x, y, blur props.Length, color props.Color) props.Filters {
		return props.Filters{{Name: "drop-shadow", Shadow: props.TextShadow{X: x, Y: y, Blur: blur, Color: color}}}
	}
	assertValue(t, "filter: drop-shadow(1px 2px)", shadow(px(1), px(2), px(0), currentColor))
	assertValue(t, "filter: drop-shadow(1px 2px 3px red)", shadow(px(1), px(2), px(3), named("red")))
	assertValue(t, "filter: drop-shadow(blue -1px 2em)", shadow(px(-1), dim(2, "em"), px(0), named("blue")))
}

// Functions follow each other, in order, any number of times.
func TestFilterChains(t *testing.T) {
	got, ok := getValue(t, "filter: invert(1) blur(1px) opacity(0.5) drop-shadow(1px 1px red) invert(0)", "").(props.Filters)
	if !ok {
		t.Fatalf("filter chain ignored")
	}
	var names []string
	for _, f := range got {
		names = append(names, string(f.Name))
	}
	if want := "invert blur opacity drop-shadow invert"; strings.Join(names, " ") != want {
		t.Errorf("filter chain = %v, want %s", names, want)
	}
}

func TestFilterInvalidFunctionsAreIgnored(t *testing.T) {
	for _, rule := range []string{
		"grayscale(-1)", "sepia(red)", "invert(1px)", "brightness(-50%)", "contrast(1 2)",
		"saturate(-0.1)", "hue-rotate(90)", "hue-rotate(10%)", "hue-rotate(1deg 2deg)",
		"blur(-1px)", "blur(50%)", "blur(1)", "blur(1px 2px)",
		"drop-shadow()", "drop-shadow(1px)", "drop-shadow(1px 2px -3px)", "drop-shadow(1px 2px 3px 4px)",
		"drop-shadow(red 1px blue 2px)", "drop-shadow(1px red 2px)", "drop-shadow(1px 2px, 3px 4px)",
		"grayscale(1), blur(1px)", "blur(1px) none",
	} {
		assertInvalid(t, "filter: "+rule)
	}
}

// References to SVG filter elements are not supported: the declaration is
// ignored with a warning.
func TestFilterReferencesIgnoreTheDeclaration(t *testing.T) {
	for _, rule := range []string{"url(#filter)", "url(filters.svg#f) opacity(1)", "blur(1px) url(#f)"} {
		assertInvalid(t, "filter: "+rule, "filter references are not supported")
	}
}

func TestMaskLonghands(t *testing.T) {
	url := props.Image{Type: "url", URL: "https://example.org/foo/mask.png"}
	none := props.Image{Type: "none"}
	assertValue(t, "mask-image: none", props.Images{none})
	assertValue(t, "mask-image: url(mask.png)", props.Images{url})
	assertValue(t, "mask-image: url(mask.png), none", props.Images{url, none})
	if v, ok := getValue(t, "mask-image: linear-gradient(red, blue)", "").(props.Images); !ok || len(v) != 1 || v[0].Type != "linear-gradient" {
		t.Errorf("mask-image: linear-gradient(red, blue) = %#v", v)
	}
	if v, ok := getValue(t, "mask-image: radial-gradient(red, transparent)", "").(props.Images); !ok || len(v) != 1 || v[0].Type != "radial-gradient" {
		t.Errorf("mask-image: radial-gradient(red, transparent) = %#v", v)
	}
	assertValue(t, "mask-mode: alpha, luminance, match-source", kws("alpha", "luminance", "match-source"))
	assertValue(t, "mask-repeat: repeat-x, space round", props.Repeats{{X: "repeat", Y: "no-repeat"}, {X: "space", Y: "round"}})
	assertValue(t, "mask-position: right 2px bottom", props.Positions{{OriginX: "right", X: px(2), OriginY: "bottom", Y: pct(0)}})
	assertValue(t, "mask-size: contain, 10px auto", props.BackgroundSizes{{Keyword: "contain"}, {Width: px(10), Height: kw("auto")}})
	assertValue(t, "mask-origin: content-box, fill-box, view-box", kws("content-box", "fill-box", "view-box"))
	assertValue(t, "mask-clip: no-clip, stroke-box", kws("no-clip", "stroke-box"))
	assertValue(t, "mask-composite: add, subtract, intersect, exclude", kws("add", "subtract", "intersect", "exclude"))
}

func TestMaskLonghandsInvalidDeclarationsAreIgnored(t *testing.T) {
	for _, rule := range []string{
		"mask-image: red", "mask-image: url(a.png) url(b.png)", "mask-image: url(a.png),",
		"mask-mode: luminosity", "mask-mode: alpha luminance",
		"mask-repeat: repeat-x repeat", "mask-size: -1px", "mask-size: 1px 2px 3px",
		"mask-origin: no-clip", "mask-origin: margin-box", "mask-clip: margin-box",
		"mask-composite: xor", "mask-position: left left",
	} {
		assertInvalid(t, rule)
	}
}

// A url() to an element of the document references an SVG mask element
// (CSS Masking 1 §6.1).
func TestMaskElementReferences(t *testing.T) {
	element := props.Image{Type: "element", URL: "mask"}
	assertValue(t, "mask-image: url(#mask)", props.Images{element})
	assertValue(t, "mask-image: url(#mask), none", props.Images{element, {Type: "none"}})
	if m := expandToMap(t, "mask: url(#mask) luminance"); !reflect.DeepEqual(m["mask-image"], props.Images{element}) {
		t.Errorf("mask-image = %#v, want %#v", m["mask-image"], props.Images{element})
	}
}

func TestMaskShorthand(t *testing.T) {
	url := props.Image{Type: "url", URL: "https://example.org/foo/mask.png"}
	allLonghands := func(v values) values {
		full := values{
			"mask-image":     props.Images{{Type: "none"}},
			"mask-position":  props.Positions{{OriginX: "left", X: pct(0), OriginY: "top", Y: pct(0)}},
			"mask-size":      props.BackgroundSizes{{Width: kw("auto"), Height: kw("auto")}},
			"mask-repeat":    props.Repeats{{X: "repeat", Y: "repeat"}},
			"mask-origin":    kws("border-box"),
			"mask-clip":      kws("border-box"),
			"mask-composite": kws("add"),
			"mask-mode":      kws("match-source"),
		}
		for k, val := range v {
			full[k] = val
		}
		return full
	}
	assertExpands(t, "mask: none", allLonghands(nil))
	assertExpands(t, "mask: url(mask.png)", allLonghands(values{"mask-image": props.Images{url}}))
	assertExpands(t, "mask: url(mask.png) center / 10px no-repeat luminance", allLonghands(values{
		"mask-image":    props.Images{url},
		"mask-position": props.Positions{{OriginX: "left", X: pct(50), OriginY: "top", Y: pct(50)}},
		"mask-size":     props.BackgroundSizes{{Width: px(10), Height: kw("auto")}},
		"mask-repeat":   props.Repeats{{X: "no-repeat", Y: "no-repeat"}},
		"mask-mode":     kws("luminance"),
	}))
	// One box sets the origin and the clip, two set them in turn.
	assertExpands(t, "mask: content-box url(mask.png)", allLonghands(values{
		"mask-image": props.Images{url}, "mask-origin": kws("content-box"), "mask-clip": kws("content-box"),
	}))
	assertExpands(t, "mask: padding-box url(mask.png) content-box", allLonghands(values{
		"mask-image": props.Images{url}, "mask-origin": kws("padding-box"), "mask-clip": kws("content-box"),
	}))
	assertExpands(t, "mask: url(mask.png) no-clip padding-box subtract", allLonghands(values{
		"mask-image": props.Images{url}, "mask-origin": kws("padding-box"), "mask-clip": kws("no-clip"),
		"mask-composite": kws("subtract"),
	}))
	assertExpands(t, "mask: url(mask.png) repeat-y, none alpha", allLonghands(values{
		"mask-image":     props.Images{url, {Type: "none"}},
		"mask-position":  props.Positions{{OriginX: "left", X: pct(0), OriginY: "top", Y: pct(0)}, {OriginX: "left", X: pct(0), OriginY: "top", Y: pct(0)}},
		"mask-size":      props.BackgroundSizes{{Width: kw("auto"), Height: kw("auto")}, {Width: kw("auto"), Height: kw("auto")}},
		"mask-repeat":    props.Repeats{{X: "no-repeat", Y: "repeat"}, {X: "repeat", Y: "repeat"}},
		"mask-origin":    kws("border-box", "border-box"),
		"mask-clip":      kws("border-box", "border-box"),
		"mask-composite": kws("add", "add"),
		"mask-mode":      kws("match-source", "alpha"),
	}))
}

// A global keyword applies to the whole shorthand, mask-border longhands
// included, and unset is one of them.
func TestMaskShorthandAcceptsGlobalKeywords(t *testing.T) {
	for _, keyword := range []string{"initial", "inherit", "unset"} {
		got := values{}
		for _, d := range PreprocessDeclarations(nil, testBaseURL, syntax.ParseBlocksContents("mask: "+keyword, false, false)) {
			got[d.Name] = d.Value
		}
		if len(got) != len(maskLonghands) {
			t.Errorf("mask: %s expands to %d longhands, want %d", keyword, len(got), len(maskLonghands))
			continue
		}
		for _, name := range maskLonghands {
			if got[name] != props.Keyword(keyword) {
				t.Errorf("mask: %s sets %s to %#v", keyword, name, got[name])
			}
		}
	}
}

// The mask shorthand resets mask-border to its initial value.
func TestMaskShorthandResetsMaskBorder(t *testing.T) {
	got := map[string]bool{}
	for _, d := range PreprocessDeclarations(nil, testBaseURL, syntax.ParseBlocksContents("mask: none", false, false)) {
		if d.Value == props.Keyword("initial") {
			got[d.Name] = true
		}
	}
	for _, name := range []string{
		"mask-border-source", "mask-border-slice", "mask-border-width",
		"mask-border-outset", "mask-border-repeat", "mask-border-mode",
	} {
		if !got[name] {
			t.Errorf("mask does not reset %s", name)
		}
	}
}

func TestMaskShorthandInvalidDeclarationsAreIgnored(t *testing.T) {
	for _, rule := range []string{
		"mask: url(a.png) url(b.png)", "mask: alpha luminance", "mask: add subtract",
		"mask: no-clip no-clip", "mask: border-box padding-box content-box",
		"mask: center / auto auto auto", "mask: center /", "mask: url(a.png),",
		"mask: red", "mask: repeat repeat-x", "mask: unset none", "mask: none initial",
	} {
		assertExpansionInvalid(t, rule)
	}
}
