package validation

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestOverflowLonghands(t *testing.T) {
	for _, k := range []string{"visible", "hidden", "clip", "scroll", "auto"} {
		assertValue(t, "overflow-x: "+k, props.Keyword(k))
		assertValue(t, "overflow-y: "+k, props.Keyword(k))
	}
	for _, css := range []string{
		"overflow-x: none", "overflow-y: 10px", "overflow-x: hidden auto",
		"overflow-y: ellipsis", "overflow-x: hidden, auto",
	} {
		assertInvalid(t, css)
	}
}

func TestOverflowShorthand(t *testing.T) {
	both := func(x, y string) values {
		return values{"overflow-x": props.Keyword(x), "overflow-y": props.Keyword(y)}
	}
	assertExpands(t, "overflow: hidden", both("hidden", "hidden"))
	assertExpands(t, "overflow: clip", both("clip", "clip"))
	assertExpands(t, "overflow: hidden auto", both("hidden", "auto"))
	assertExpands(t, "overflow: visible  clip", both("visible", "clip"))
	assertExpands(t, "overflow: scroll visible", both("scroll", "visible"))
	assertExpands(t, "overflow: inherit", inherit("overflow-x", "overflow-y"))
	assertExpands(t, "overflow: initial", values{})
	assertExpands(t, "overflow: unset", values{"overflow-x": props.Keyword("unset"), "overflow-y": props.Keyword("unset")})
	for _, css := range []string{
		"overflow: none",
		"overflow: hidden 10px", "overflow: auto inherit",
	} {
		assertExpansionInvalid(t, css)
	}
	for _, css := range []string{"overflow: hidden auto scroll", "overflow: hidden, auto"} {
		assertExpansionInvalid(t, css, "overflow takes one or two values")
	}
}

func TestUnsetKeyword(t *testing.T) {
	unset := props.Keyword("unset")
	for _, css := range []string{
		"color: unset", "width: unset", "margin-top: unset", "display: unset",
		"overflow-x: unset", "font-size: unset", "background-color: unset",
	} {
		assertValue(t, css, unset)
	}
	assertExpands(t, "margin: unset", sides("margin-*", unset))
	assertExpands(t, "padding: unset", sides("padding-*", unset))
	assertExpands(t, "word-wrap: unset", values{"overflow-wrap": unset})
	assertExpands(t, "text-decoration: unset", values{
		"text-decoration-line": unset, "text-decoration-color": unset,
		"text-decoration-style": unset, "text-decoration-thickness": unset,
	})
	// Only a lone keyword is a global keyword.
	assertInvalid(t, "width: unset unset")
	assertInvalid(t, "overflow-x: hidden unset")
}

func TestUnsetCustomProperty(t *testing.T) {
	assertValue(t, "--x: unset", props.Keyword("inherit"))
}

func TestColorMixValidation(t *testing.T) {
	for _, css := range []string{
		"color: color-mix(in srgb, red, blue)",
		"background-color: color-mix(in oklab, red 30%, blue)",
		"border-top-color: color-mix(in oklch longer hue, red, blue)",
		"outline-color: color-mix(in srgb-linear, red, blue)",
		"text-decoration-color: color-mix(in srgb, red, blue)",
	} {
		if v := getValue(t, css, ""); v == nil {
			t.Errorf("%s: rejected", css)
		}
	}
	for _, css := range []string{
		"color: color-mix(in lab, red, blue)",
		"color: color-mix(in srgb, red)",
		"background-color: color-mix(red, blue)",
		"color: color-mix(in srgb, red 150%, blue)",
		"color: color-mix(in srgb, currentcolor, nope)",
	} {
		assertInvalid(t, css)
	}
}

func TestColorMixWithCurrentColorIsKeptForTheComputedValue(t *testing.T) {
	v := getValue(t, "background-color: color-mix(in srgb, currentcolor, blue)", "")
	c, ok := v.(props.Color)
	if !ok || c.Token == nil {
		t.Fatalf("got %#v, want a color that keeps its tokens", v)
	}
	if c.IsCurrentColor() {
		t.Error("the mix is the currentcolor keyword")
	}
	// In shorthands.
	got := expandToMap(t, "border: 1px solid color-mix(in srgb, currentcolor, blue)")
	if _, ok := got["border-top-color"].(props.Color); !ok {
		t.Errorf("border-top-color = %#v", got["border-top-color"])
	}
	got = expandToMap(t, "text-decoration: underline color-mix(in srgb, red, blue)")
	if _, ok := got["text-decoration-color"].(props.Color); !ok {
		t.Errorf("text-decoration-color = %#v", got["text-decoration-color"])
	}
}
