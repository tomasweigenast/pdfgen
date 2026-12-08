package tokens

import (
	"math"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
)

type fuzzStyle struct{}

func (fuzzStyle) ToPixels(value float64, unit, property string) float64 { return value * 16 }

// FuzzValueHelpers runs every value helper on each component value of the
// input and checks the invariants of their results.
func FuzzValueHelpers(f *testing.F) {
	for _, seed := range []string{
		"12px", "-1.5em", "50%", "calc(1px + 2em * 3)", "min(1px, 2%, 3em)", "clamp(1px, 50%, 1e999px)",
		"round(up, 13px, 5px)", "mod(-7, 3)", "rem(7%, -3%)", "pow(2, 1024)", "log(8, 2)", "hypot(3px, 4px)",
		"sin(90deg)", "atan2(1, 0)", "sign(-0)", "abs(-infinity)", "calc(1/0)", "calc(e * pi)",
		"f(calc(1px) g(calc(2px)))", "var(--x)", "url(a.png)", `"text"`, "attr(title)", "counter(c, roman)",
		"counters(c, '.')", "content(first-letter)", "string(s, last)", "element(e)", "target-counter(url(#a), c)",
		"linear-gradient(to left, red 10%, 20%, blue)", "radial-gradient(circle closest-side at 10% top, red, blue)",
		"repeating-linear-gradient(45deg, red, blue 1e999px)", "left 10px top 20%", "center bottom 3px",
		"2dppx", "96dpi", "1turn", "-1e999grad", "99999999999999999999", "image-set(a)", "leader(dotted)",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 16<<10 {
			t.Skip()
		}
		tokens := syntax.ParseComponentValueList(input, true)
		significant := RemoveWhitespace(tokens)
		for _, token := range significant {
			checkValueHelpers(t, token)
		}
		Parse2DPosition(significant)
		ParsePosition(significant)
		GetContentList(significant, "https://example.com/")
		GetSingleKeyword(significant)
		SplitOnComma(significant)
	})
}

func checkValueHelpers(t *testing.T, token syntax.Node) {
	t.Helper()
	for _, integer := range []bool{false, true} {
		if d, ok := GetNumber(token, false, integer); ok && d.Value < 0 {
			t.Fatalf("negative number %v accepted from %s", d.Value, token.Serialize())
		}
		if d, ok := GetNumber(token, true, integer); ok && integer && d.Value != math.Trunc(d.Value) &&
			!math.IsNaN(d.Value) {
			t.Fatalf("non-integral integer %v from %s", d.Value, token.Serialize())
		}
	}
	if d, ok := GetPercentage(token, false); ok && d.Value < 0 {
		t.Fatalf("negative percentage %v accepted from %s", d.Value, token.Serialize())
	}
	if l, ok := GetLength(token, false, true); ok && l.Calc == nil && l.Dimension.Value < 0 {
		t.Fatalf("negative length %v accepted from %s", l.Dimension.Value, token.Serialize())
	}
	GetAngle(token)
	GetResolution(token)
	GetKeyword(token)
	GetCustomIdent(token)
	GetQuote(token)
	GetString(token)
	ParseListStyleType(token)
	CheckVar(token)
	CheckAttr(token, "")
	CheckCounter(token)
	CheckContent(token)
	CheckStringOrElement("string", token)
	GetImage(token, "https://example.com/")
	GetURL(token, "https://example.com/")
	GetTarget(token, "https://example.com/")
	GetContentListToken(token, "https://example.com/")
	referTo := 200.0
	for _, style := range []Style{nil, fuzzStyle{}} {
		for _, refer := range []*float64{nil, &referTo} {
			r, err := ResolveMath(token, style, "width", refer)
			if err != nil && r != nil {
				t.Fatalf("ResolveMath gave both %s and %v", r.Serialize(), err)
			}
			switch r.(type) {
			case nil, *syntax.NumberToken, *syntax.PercentageToken, *syntax.DimensionToken, *syntax.FunctionBlock:
			default:
				t.Fatalf("ResolveMath gave a %s", r.Type())
			}
			if r != nil && CheckMath(r) {
				t.Fatalf("ResolveMath left a math function in %s", r.Serialize())
			}
		}
	}
}
