package validation_test

import (
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/css/validation"
)

// valueSeeds are declarations that reach the validators of integers, lists,
// math functions, gradients and grids.
var valueSeeds = [][2]string{
	{"color", "red"}, {"margin", "1px 2px"}, {"width", "calc(1em + 2px)"},
	{"font", "12px serif"}, {"unknown-property", "var(--missing)"},
	{"grid-template-columns", "repeat(100000000, 1px [a] minmax(1px, 1fr))"},
	{"grid-template-rows", "subgrid repeat(auto-fill, [a] [b])"},
	{"grid-template-areas", `"a a ." "b b ."`},
	{"grid-row", "span 99999999999 a / -3"},
	{"column-count", "2147483648"}, {"tab-size", "1e30"}, {"z-index", "-99999999999999999999"},
	{"order", "9223372036854775808"}, {"orphans", "0"}, {"widows", "1e3"},
	{"counter-reset", "a 99999999999999999999 b -1 c"}, {"counter-increment", "a 1e9"},
	{"image-resolution", "1e308dpi snap from-image"},
	{"width", "calc(min(1px, max(2em, clamp(1px, 50%, 3vw))) * sin(1rad) / 0)"},
	{"height", "calc(1px * (2 + (3 * (4 - 5))) / infinity)"},
	{"background-image", "linear-gradient(red 0, blue 1e300%, 10px, green -1e300px)"},
	{"background-image", "repeating-radial-gradient(circle 1e-300px at 50% 50%, red, blue 0)"},
	{"content", `attr(title) counter(a, upper-roman) counters(b, ".", lower-alpha) "x"`},
	{"string-set", "header content(text) attr(x)"},
	{"font-family", strings.Repeat("a, ", 200) + "serif"},
	{"transition", "opacity 1s, width 2s ease-in, all 0s"},
	{"transform", "matrix(1e308, 0, 0, 1e308, 0, 0) rotate(1e308deg) scale(-0)"},
	{"font-variation-settings", `"wght" 1e400, "wdth" -0`},
	{"font-feature-settings", `"liga" 99999999999`},
	{"border-image-slice", "1e309 fill"},
	{"color", "color-mix(in oklch longer hue, color-mix(in srgb, red 1e309%, blue), rgb(from red r g calc(b * 1e309)))"},
	{"background-color", "rgb(from color-mix(in lab, currentcolor, transparent 0%) calc(r / 0) g b / none)"},
	{"filter", "blur(1e309px) drop-shadow(1e30px -1e30px 1e30px red) contrast(1e309) saturate(-1) hue-rotate(1e309deg)"},
	{"text-shadow", "1e30px 1e30px 1e309px red, 0 0 0 color-mix(in srgb, red, blue)"},
	{"mask-image", "linear-gradient(red, transparent), url(m.svg#x), none"},
	{"mask-size", "1e-30px 1e309px"},
	{"writing-mode", "sideways-lr"},
	{"text-emphasis-style", `"\1F600\1F600"`},
	{"text-combine-upright", "digits 99999999999"},
}

var (
	ctxOnce sync.Once
	ctx     *computed.Context
)

// computeAll computes every longhand of a style declaring cascaded.
func computeAll(cascaded computed.Cascaded) {
	ctxOnce.Do(func() { ctx = computed.NewContext(nil) })
	root := computed.NewStyle(ctx, nil, nil, nil, "", "")
	s := computed.NewStyle(ctx, root, root, cascaded, "", "")
	for id := range props.NumProps() {
		s.Get(props.PropID(id))
	}
}

func cascade(declarations []validation.Declaration) computed.Cascaded {
	c := computed.Cascaded{}
	for _, d := range declarations {
		c[d.Name] = computed.Declared{Value: d.Value, Weight: computed.Weight{Precedence: 3, Layer: math.Inf(1)}}
	}
	return c
}

// FuzzValidateValue checks that a value, once accepted, can be computed.
func FuzzValidateValue(f *testing.F) {
	for _, seed := range valueSeeds {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, name, value string) {
		if len(name) > 1024 || len(value) > 16<<10 {
			t.Skip()
		}
		v, err := validation.Validate(syntax.ParseComponentValueList(value, true), name, "")
		if v == nil || err != nil {
			return
		}
		if _, ok := props.ID(name); !ok {
			return
		}
		computeAll(computed.Cascaded{name: {Value: v, Weight: computed.Weight{Precedence: 3, Layer: math.Inf(1)}}})
	})
}

// FuzzPreprocessDeclarations runs whole declaration blocks, shorthands
// included, through validation and expansion, then computes the result.
// Expanders must only give known longhands, each with a value.
func FuzzPreprocessDeclarations(f *testing.F) {
	for _, seed := range valueSeeds {
		f.Add(seed[0] + ":" + seed[1])
	}
	for _, seed := range []string{
		"font: italic small-caps bold condensed 12px/1.5 a, b, serif",
		"background: url(a.png) no-repeat 1px 2px / cover, linear-gradient(red, blue) red",
		"border: 1px solid red; border-image: url(x) 30 30 round; border-radius: 1px 2px / 3px",
		"grid: auto-flow dense 1px / repeat(3, 1fr); grid-area: a / b / c / d",
		"grid-template: [a] \"x x\" 1px [b] \"y y\" 2px / 1fr 1fr",
		"flex: 1 1 0; flex-flow: row-reverse wrap; place-items: center end",
		"text-decoration: underline dotted red 1px; columns: 3 1em; list-style: square inside",
		"margin: var(--a); --a: 1px 2px; padding: var(--b, 3px)",
		"line-clamp: 3 \"…\"; text-emphasis: filled red; mask-border: url(m) 1 / 2 / 3 round",
		"outline: 1px dashed; overflow: hidden scroll; gap: 1px 2px; inset: 1px",
		"page-break-before: always; break-after: page",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, css string) {
		if len(css) > 16<<10 {
			t.Skip()
		}
		declarations := validation.PreprocessDeclarations(nil, "https://example.org/", syntax.ParseBlocksContents(css, false, false))
		for _, d := range declarations {
			if strings.HasPrefix(d.Name, "--") {
				continue
			}
			if _, ok := props.ID(d.Name); !ok {
				t.Fatalf("unknown longhand %q from %q", d.Name, css)
			}
			if d.Value == nil {
				t.Fatalf("nil value for %q from %q", d.Name, css)
			}
		}
		computeAll(cascade(declarations))
	})
}

// FuzzPreprocessDescriptors runs the descriptors of @font-face,
// @counter-style and @color-profile through validation.
func FuzzPreprocessDescriptors(f *testing.F) {
	for _, seed := range [][2]string{
		{"font-face", `font-family: "A"; src: url(a.woff2) format("woff2") tech(color-COLRv1), local(B); font-weight: 100 900`},
		{"font-face", `font-stretch: 50% 200%; unicode-range: U+0-10FFFF, U+4??, U+FFFFFFFF; font-feature-settings: "liga" 0`},
		{"font-face", `font-variant: small-caps historical-forms; font-display: swap; size-adjust: 1e308%`},
		{"counter-style", `system: fixed 99999999999; symbols: a "b" url(c); additive-symbols: 1000 M, 900 CM`},
		{"counter-style", `system: extends decimal; range: -infinity 0, 1 infinity; pad: 99999999999 "0"`},
		{"counter-style", `negative: "(" ")"; prefix: x; suffix: ""; fallback: lower-roman; speak-as: auto`},
		{"color-profile", `src: url(p.icc); rendering-intent: perceptual; components: a, b`},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, rule, css string) {
		if len(css) > 16<<10 {
			t.Skip()
		}
		for _, d := range validation.PreprocessDescriptors(nil, rule, "https://example.org/", syntax.ParseBlocksContents(css, false, false)) {
			if d.Name == "" {
				t.Fatalf("descriptor without a name from %q", css)
			}
		}
	})
}

// FuzzPreprocessRuleDeclarations runs a rule with nested rules through
// validation. Every declaration must carry compiled selectors.
func FuzzPreprocessRuleDeclarations(f *testing.F) {
	for _, seed := range [][2]string{
		{"p", "color: red; a { color: blue; & b, c & { margin: 0 } }"},
		{"a, b", "c, d { e, f { g, h { color: red } } }"},
		{"&", "& & { width: 1px } .x & { height: 2px }"},
		{"div > p:nth-child(2n+1)", "@media print { color: red } :is(&) { top: 0 }"},
	} {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, prelude, css string) {
		if len(prelude)+len(css) > 16<<10 {
			t.Skip()
		}
		out, err := validation.PreprocessRuleDeclarations(nil, "", syntax.ParseBlocksContents(css, false, false), syntax.ParseComponentValueList(prelude, false))
		if err != nil {
			return
		}
		for _, d := range out {
			if len(d.Selectors) == 0 {
				t.Fatalf("declaration %q without selectors", d.Name)
			}
		}
	})
}
