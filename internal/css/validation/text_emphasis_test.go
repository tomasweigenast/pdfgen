package validation

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

func TestTextEmphasisStyle(t *testing.T) {
	tests := []struct {
		css  string
		want props.TextEmphasisStyle
	}{
		{"none", props.TextEmphasisStyle{}},
		{"dot", props.TextEmphasisStyle{Fill: "filled", Shape: "dot"}},
		{"open dot", props.TextEmphasisStyle{Fill: "open", Shape: "dot"}},
		{"triangle open", props.TextEmphasisStyle{Fill: "open", Shape: "triangle"}},
		{"filled sesame", props.TextEmphasisStyle{Fill: "filled", Shape: "sesame"}},
		{"double-circle", props.TextEmphasisStyle{Fill: "filled", Shape: "double-circle"}},
		{"open", props.TextEmphasisStyle{Fill: "open", Shape: "circle"}},
		{"filled", props.TextEmphasisStyle{Fill: "filled", Shape: "circle"}},
		{`"*"`, props.TextEmphasisStyle{Shape: "string", String: "*"}},
		{`"abc"`, props.TextEmphasisStyle{Shape: "string", String: "a"}},
		{"\"éx\"", props.TextEmphasisStyle{Shape: "string", String: "é"}},
		{"\"\U0001F468\u200D\U0001F469\"", props.TextEmphasisStyle{Shape: "string", String: "\U0001F468\u200D\U0001F469"}},
	}
	for _, tt := range tests {
		assertValue(t, "text-emphasis-style: "+tt.css, tt.want)
	}
}

func TestTextEmphasisStyleInvalid(t *testing.T) {
	for _, css := range []string{
		`""`, "dot dot", "open filled", "dot circle", "dot open filled", "red", "1px",
		`"a" dot`, "none dot", "none none", "filled open dot", "foo",
	} {
		assertInvalid(t, "text-emphasis-style: "+css)
	}
}

func TestTextEmphasisStyleHugeStringKeepsFirstGrapheme(t *testing.T) {
	// A string of a million combining marks costs nothing and is cut to
	// the first cluster that fits the cap.
	css := `text-emphasis-style: "a` + strings.Repeat("́", 1<<20) + `"`
	got, ok := getValue(t, css, "").(props.TextEmphasisStyle)
	if !ok || got.Shape != "string" {
		t.Fatalf("got %#v", got)
	}
	if n := len([]rune(got.String)); n > maxEmphasisRunes {
		t.Errorf("mark has %d runes, want at most %d", n, maxEmphasisRunes)
	}
}

func TestTextEmphasisPosition(t *testing.T) {
	tests := map[string]props.Keywords{
		"over right":  kws("over", "right"),
		"under left":  kws("under", "left"),
		"left under":  kws("under", "left"),
		"right over":  kws("over", "right"),
		"under":       kws("under", "right"),
		"over":        kws("over", "right"),
		"under right": kws("under", "right"),
	}
	for css, want := range tests {
		assertValue(t, "text-emphasis-position: "+css, want)
	}
	for _, css := range []string{"left", "right", "over under", "left right", "over left right", "over right left", "auto", "above", "1px", "none"} {
		assertInvalid(t, "text-emphasis-position: "+css)
	}
}

func TestTextEmphasisColor(t *testing.T) {
	assertValue(t, "text-emphasis-color: red", rgb(1, 0, 0, 1))
	assertValue(t, "text-emphasis-color: currentcolor", currentColor)
	assertInvalid(t, "text-emphasis-color: dot")
}

func TestTextEmphasisShorthand(t *testing.T) {
	red := rgb(1, 0, 0, 1)
	tests := []struct {
		rule string
		want values
	}{
		{"dot", values{"text-emphasis-style": props.TextEmphasisStyle{Fill: "filled", Shape: "dot"}}},
		{"red", values{"text-emphasis-color": red}},
		{"open triangle red", values{"text-emphasis-style": props.TextEmphasisStyle{Fill: "open", Shape: "triangle"}, "text-emphasis-color": red}},
		{`red "x"`, values{"text-emphasis-style": props.TextEmphasisStyle{Shape: "string", String: "x"}, "text-emphasis-color": red}},
		{"none", values{"text-emphasis-style": props.TextEmphasisStyle{}}},
		{"inherit", inherit("text-emphasis-style", "text-emphasis-color")},
	}
	for _, tt := range tests {
		assertExpands(t, "text-emphasis: "+tt.rule, tt.want)
	}
	for _, rule := range []string{"red blue", "currentcolor currentcolor", "dot dot", "dot circle", `"a" "b"`, "1px", "dot red green"} {
		assertExpansionInvalid(t, "text-emphasis: "+rule)
	}
}

// The shorthand sets the style and the color only: text-emphasis-position is
// not reset (CSS Text Decoration 3 §3.3) and keeps inheriting on its own.
func TestTextEmphasisShorthandKeepsPosition(t *testing.T) {
	assertExpands(t, "text-emphasis-position: under left; text-emphasis: open dot red", values{
		"text-emphasis-style":    props.TextEmphasisStyle{Fill: "open", Shape: "dot"},
		"text-emphasis-color":    rgb(1, 0, 0, 1),
		"text-emphasis-position": kws("under", "left"),
	})
}

// currentcolor is a <color> of the shorthand, and computes to itself.
func TestTextEmphasisShorthandCurrentColor(t *testing.T) {
	assertExpands(t, "text-emphasis: currentcolor double-circle", values{
		"text-emphasis-style": props.TextEmphasisStyle{Fill: "filled", Shape: "double-circle"},
		"text-emphasis-color": currentColor,
	})
}

// The shorthand resets the longhands it does not set, as CSS shorthands do.
func TestTextEmphasisShorthandResetsOmittedLonghands(t *testing.T) {
	declarations := func(css string) values {
		t.Helper()
		capture := startCapture()
		result := PreprocessDeclarations(nil, testBaseURL, syntax.ParseBlocksContents(css, false, false))
		capture.Close()
		if logs := capture.Lines(); len(logs) != 0 {
			t.Fatalf("%q: unexpected logs %q", css, logs)
		}
		m := values{}
		for _, d := range result {
			m[d.Name] = d.Value
		}
		return m
	}
	dot := props.TextEmphasisStyle{Fill: "filled", Shape: "dot"}
	tests := []struct {
		css  string
		want values
	}{
		{"text-emphasis: dot", values{
			"text-emphasis-style": dot,
			"text-emphasis-color": props.Keyword("initial"),
		}},
		{"text-emphasis: red", values{
			"text-emphasis-style": props.Keyword("initial"),
			"text-emphasis-color": rgb(1, 0, 0, 1),
		}},
		{"text-emphasis: initial", values{
			"text-emphasis-style": props.Keyword("initial"),
			"text-emphasis-color": props.Keyword("initial"),
		}},
	}
	for _, tt := range tests {
		if got := declarations(tt.css); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s\n got  %#v\n want %#v", tt.css, got, tt.want)
		}
	}
}

// Keywords are ASCII case-insensitive, as everywhere in CSS.
func TestTextEmphasisKeywordsAreCaseInsensitive(t *testing.T) {
	assertValue(t, "text-emphasis-style: OPEN Triangle", props.TextEmphasisStyle{Fill: "open", Shape: "triangle"})
	assertValue(t, "text-emphasis-style: DOUBLE-CIRCLE", props.TextEmphasisStyle{Fill: "filled", Shape: "double-circle"})
	assertValue(t, "text-emphasis-position: UNDER Left", kws("under", "left"))
	assertExpands(t, "text-emphasis: RED Open Dot", values{
		"text-emphasis-style": props.TextEmphasisStyle{Fill: "open", Shape: "dot"},
		"text-emphasis-color": rgb(1, 0, 0, 1),
	})
}

// A declaration with far more tokens than the grammar allows is rejected
// without walking them, so a hostile value costs nothing.
func TestTextEmphasisRejectsHugeTokenLists(t *testing.T) {
	assertInvalid(t, "text-emphasis-style: "+strings.Repeat("dot ", 10000))
	assertInvalid(t, "text-emphasis-position: "+strings.Repeat("over ", 10000))
	assertExpansionInvalid(t, "text-emphasis: "+strings.Repeat("red ", 10000))
}
