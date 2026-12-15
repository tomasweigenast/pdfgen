package syntax

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzTokenize(f *testing.F) {
	for _, seed := range []string{
		`a{color:red}`, `url("a b.png")`, `url(a\ b.png)`, `1e2px`, `/* open`, `"open`, `\\26 `,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 64<<10 {
			t.Skip()
		}
		nodes := ParseComponentValueList(input, false)
		if hasErrors(nodes) {
			t.Skip()
		}
		serialized := Serialize(nodes)
		canonical := Serialize(ParseComponentValueList(serialized, false))
		if got := Serialize(ParseComponentValueList(canonical, false)); got != canonical {
			t.Fatalf("serialization does not converge: %q became %q", canonical, got)
		}
	})
}

// treeDepth returns the deepest nesting of blocks, functions, rules and
// declarations.
func treeDepth(nodes []Node) int {
	depth := 0
	for _, node := range nodes {
		var inner [][]Node
		switch n := node.(type) {
		case *ParenthesesBlock:
			inner = [][]Node{n.Content}
		case *SquareBracketsBlock:
			inner = [][]Node{n.Content}
		case *CurlyBracketsBlock:
			inner = [][]Node{n.Content}
		case *FunctionBlock:
			inner = [][]Node{n.Arguments}
		case *QualifiedRule:
			inner = [][]Node{n.Prelude, n.Content}
		case *AtRule:
			inner = [][]Node{n.Prelude, n.Content}
		case *Declaration:
			inner = [][]Node{n.Value}
		default:
			continue
		}
		for _, list := range inner {
			depth = max(depth, 1+treeDepth(list))
		}
	}
	return depth
}

// hasErrors reports whether a parse error appears at any depth.
func hasErrors(nodes []Node) bool {
	for _, node := range nodes {
		switch n := node.(type) {
		case *ParseError:
			return true
		case *ParenthesesBlock:
			if hasErrors(n.Content) {
				return true
			}
		case *SquareBracketsBlock:
			if hasErrors(n.Content) {
				return true
			}
		case *CurlyBracketsBlock:
			if hasErrors(n.Content) {
				return true
			}
		case *FunctionBlock:
			if hasErrors(n.Arguments) {
				return true
			}
		case *QualifiedRule:
			if hasErrors(n.Prelude) || hasErrors(n.Content) {
				return true
			}
		case *AtRule:
			if hasErrors(n.Prelude) || hasErrors(n.Content) {
				return true
			}
		case *Declaration:
			if hasErrors(n.Value) {
				return true
			}
		}
	}
	return false
}

// checkParsed checks the invariants shared by the parsers: bounded nesting,
// and a serialization that reaches a fixed point after one reparse.
func checkParsed(t *testing.T, nodes []Node, parse func(string) []Node) {
	t.Helper()
	// Rules and declarations add a level on top of the block nesting.
	if d := treeDepth(nodes); d > MaxNestingDepth+2 {
		t.Fatalf("nesting depth %d", d)
	}
	// Input with parse errors (unclosed strings, URLs or comments) does not
	// survive serialization unchanged.
	if hasErrors(nodes) {
		return
	}
	once := Serialize(parse(Serialize(nodes)))
	if twice := Serialize(parse(once)); twice != once {
		t.Fatalf("serialization does not converge: %q became %q", once, twice)
	}
}

func FuzzParseStylesheet(f *testing.F) {
	for _, seed := range []string{
		`a { color: red }`, `@media print { p { margin: 1px } }`, `a{`, `/*x*/`,
		`@import url(a.css) print; @page :first { @top-left { content: "x" } }`,
		`<!-- a { b: c } -->`, `a{b:c!important;d:{e}}`, `@font-face{unicode-range:U+0-7F,u+4??}`,
		`a{b:url(x}`, "a{b:'x\\\n'}",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 64<<10 {
			t.Skip()
		}
		parse := func(s string) []Node { return ParseStylesheet(s, true, true) }
		checkParsed(t, parse(input), parse)
		ParseRuleList(input, false, false)
		ParseOneRule(input, false)
	})
}

func FuzzParseDeclarationList(f *testing.F) {
	for _, seed := range []string{
		`color: red; margin: 1px`, `--x: {a:b};`, `!important`, `font: 12px serif`,
		`a: b; @media print { c: d }`, `--y: [(f(`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 64<<10 {
			t.Skip()
		}
		parse := func(s string) []Node { return ParseDeclarationList(s, true, true) }
		checkParsed(t, parse(input), parse)
		parse = func(s string) []Node { return ParseBlocksContents(s, true, true) }
		checkParsed(t, parse(input), parse)
		ParseOneDeclaration(input, false)
		ParseOneComponentValue(input, false)
	})
}

func FuzzDecodeStylesheetBytes(f *testing.F) {
	for _, seed := range []string{
		`@charset "utf-8"; a{}`, `@charset "latin1"; \xe9`, "\xef\xbb\xbfa{}", "\xff\xfea\x00",
		`@charset "utf-16"; a`, `@charset "x`,
	} {
		f.Add([]byte(seed), "")
	}
	f.Add([]byte("a{}"), "windows-1252")
	f.Fuzz(func(t *testing.T, input []byte, protocol string) {
		if len(input) > 64<<10 {
			t.Skip()
		}
		css, _ := DecodeStylesheetBytes(input, protocol, nil)
		if !utf8.ValidString(css) {
			t.Fatalf("decoded stylesheet is not valid UTF-8: %q", css)
		}
	})
}

func FuzzParseNth(f *testing.F) {
	for _, seed := range []string{
		"odd", "even", "2n+1", "-n+3", "+n", "n- 2", "-n-1", "3", "99999999999999999999n", "n-99999999999999999999",
		"+ n", "2n + -1", "1.5n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 4<<10 {
			t.Skip()
		}
		a, b, ok := ParseNth(input)
		if !ok {
			return
		}
		// The canonical An+B form parses back to the same values.
		canonical := strconv.Itoa(a) + "n" + "+" + strconv.Itoa(b)
		if b < 0 {
			canonical = strconv.Itoa(a) + "n" + strconv.Itoa(b)
		}
		a2, b2, ok := ParseNth(canonical)
		if !ok || a2 != a || b2 != b {
			t.Fatalf("%q gave %d, %d; %q gave %d, %d, %v", input, a, b, canonical, a2, b2, ok)
		}
	})
}

func FuzzParseColor(f *testing.F) {
	for _, seed := range []string{
		"red", "#abc", "#abcd", "#aabbccdd", "rgb(1 2 3 / 50%)", "rgba(1, 2, 3, .5)", "hsl(120deg 50% 50%)",
		"hwb(1turn 10% 10%)", "lab(50% 10 10)", "lch(50% 10 1rad)", "oklab(.5 .1 .1)", "oklch(.5 .1 none)",
		"color(display-p3 1 0 0)", "color(xyz-d50 1 1 1 / 1)", "light-dark(red, blue)", "currentcolor",
		"rgb(1e999 0 0)", "hsl(0 1e999% 50%)",
		"color-mix(in srgb, red, blue)", "color-mix(in oklch longer hue, red 0%, blue 0%)",
		"color-mix(in hsl, color-mix(in lab, red 1e999%, blue), transparent)",
		"rgb(from red r g b / alpha)", "oklch(from color-mix(in srgb, red, blue) calc(l * 2) c h)",
		"hsl(from rgb(from red r g b) h s calc(l / 0))", "color(from red srgb r g b)",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 4<<10 {
			t.Skip()
		}
		for _, scheme := range [][]string{nil, {"dark"}} {
			if c, ok := ParseColorString(input, scheme...); ok {
				checkColor(t, c)
				if !c.IsCurrentColor() {
					for _, space := range []string{SRGB, XYZD65} {
						if d, ok := c.To(space); ok {
							checkColor(t, d)
						}
					}
				}
			}
		}
		if c, ok := ParseColor4String(input); ok {
			checkColor(t, c)
		}
		if c, _, ok := ParseColor3String(input); ok {
			// Alpha is clipped; the other channels keep what the color
			// says, which may be out of range (see RGBA).
			if !(c.A >= 0 && c.A <= 1) || math.IsNaN(c.R) || math.IsNaN(c.G) || math.IsNaN(c.B) {
				t.Fatalf("color 3 with alpha out of range or a channel that is not a number: %+v", c)
			}
		}
	})
}

func checkColor(t *testing.T, c Color) {
	t.Helper()
	if !(c.Alpha >= 0 && c.Alpha <= 1) {
		t.Fatalf("alpha out of range: %+v", c)
	}
	// A color in a custom space, color(--profile ...), has as many
	// coordinates as it was given, none included: their number depends on
	// the profile, which the parser does not know (CSS Color 5 §10.1).
	if !c.IsCurrentColor() && !strings.HasPrefix(c.Space, "--") && len(c.Coordinates) != 3 {
		t.Fatalf("%d coordinates: %+v", len(c.Coordinates), c)
	}
}
