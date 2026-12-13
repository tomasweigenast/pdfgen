package validation

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func fitContent(arg props.Length) props.Length {
	arg.Keyword = "fit-content()"
	return arg
}

func TestIntrinsicSizeKeywords(t *testing.T) {
	for _, prop := range []string{
		"width", "height", "min-width", "min-height", "max-width", "max-height",
		"inline-size", "block-size", "min-inline-size", "max-block-size",
	} {
		for _, k := range []string{"min-content", "max-content", "fit-content"} {
			assertValue(t, prop+": "+k, kw(k))
		}
		assertValue(t, prop+": fit-content(40px)", fitContent(px(40)))
		assertValue(t, prop+": fit-content(25%)", fitContent(pct(25)))
		assertValue(t, prop+": FIT-CONTENT(0)", fitContent(dim(0, "")))
		for _, rule := range []string{
			"fit-content()", "fit-content(auto)", "fit-content(min-content)",
			"fit-content(-1px)", "fit-content(1px, 2px)", "fit-content(1px 2px)",
			"min-content()", "stretch-content", "fit-content 1px",
		} {
			assertInvalid(t, prop+": "+rule)
		}
	}
}

func TestIntrinsicSizeKeywordsKeepOtherValues(t *testing.T) {
	assertValue(t, "width: auto", kw("auto"))
	assertValue(t, "min-width: auto", kw("auto"))
	assertValue(t, "max-width: none", px(inf(1)))
	assertValue(t, "width: 10px", px(10))
	assertInvalid(t, "width: none")
	assertInvalid(t, "min-width: none")
	assertInvalid(t, "max-width: auto")
}

func TestIntrinsicSizeKeywordsAreCaseInsensitive(t *testing.T) {
	for _, prop := range []string{"width", "height", "min-width", "max-height"} {
		assertValue(t, prop+": MIN-CONTENT", kw("min-content"))
		assertValue(t, prop+": Max-Content", kw("max-content"))
		assertValue(t, prop+": Fit-Content", kw("fit-content"))
		assertValue(t, prop+": FIT-CONTENT( 40PX )", fitContent(px(40)))
	}
}

func TestIntrinsicSizeFitContentMathArgument(t *testing.T) {
	v := getValue(t, "width: fit-content(calc(10px + 2em))", "")
	l, ok := v.(props.Length)
	if !ok {
		t.Fatalf("got %#v, want a length", v)
	}
	if l.Keyword != "fit-content()" || l.Calc == nil {
		t.Fatalf("got %#v, want the fit-content() keyword with a math argument", l)
	}
}

func TestIntrinsicSizeKeywordsOnlyOnSizingProperties(t *testing.T) {
	for _, css := range []string{
		"padding-left: min-content",
		"padding: 1px max-content",
		"margin-top: fit-content",
		"margin: fit-content(10px) 0",
		"border-top-width: min-content",
		"font-size: fit-content(10px)",
		"line-height: min-content",
		"text-indent: max-content",
		"column-width: fit-content(10px)",
	} {
		assertInvalid(t, css)
	}
}

func TestIntrinsicSizeMoreInvalidValues(t *testing.T) {
	for _, rule := range []string{
		"fit-content(40)",
		"fit-content(-0.5px)",
		"fit-content(-1%)",
		"fit-content(1px,)",
		"fit-content((10px))",
		"fit-content(10px) 5px",
		"min-content max-content",
	} {
		assertInvalid(t, "width: "+rule)
	}
}

func TestIntrinsicSizeFitContentMathOnSizingProperties(t *testing.T) {
	for _, prop := range []string{
		"width", "height", "min-width", "min-height", "max-width", "max-height",
		"inline-size", "block-size", "min-inline-size", "min-block-size",
		"max-inline-size", "max-block-size",
	} {
		v := getValue(t, prop+": fit-content(calc(10px + 2em))", "")
		l, ok := v.(props.Length)
		if !ok || l.Keyword != "fit-content()" || l.Calc == nil {
			t.Errorf("%s: got %#v, want the fit-content() keyword with a math argument", prop, v)
		}
	}
}

func TestIntrinsicSizeFitContentMathWithPercentages(t *testing.T) {
	v := getValue(t, "width: fit-content(calc(1em + 50%))", "")
	l, ok := v.(props.Length)
	if !ok || l.Keyword != "fit-content()" || l.Calc == nil {
		t.Errorf("got %#v, want the fit-content() keyword with a math argument", v)
	}
}

func TestIntrinsicSizeFitContentInvalidMath(t *testing.T) {
	assertInvalid(t, "width: fit-content(calc(1px * 1px))")
	assertInvalid(t, "min-height: fit-content(calc(1px * 1px))")
}
