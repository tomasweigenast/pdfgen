package layout

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// wrapLines lays out a paragraph 100px wide, in a font whose characters are
// 10px wide, and returns the text of its lines.
func wrapLines(t *testing.T, style, contents string) []string {
	t.Helper()
	source := fmt.Sprintf(`<p style="font: 10px testfont; width: 100px; %s">%s`, style, contents)
	f := newLineFixture(t, source, "p", 100)
	var lines []string
	for _, result := range f.layout(t, blockOptions{}, 0, 0) {
		lines = append(lines, strings.TrimSpace(allText(result.Line)))
	}
	return lines
}

func assertLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestTextWrapBalanceEqualizesTwoLines(t *testing.T) {
	assertLines(t, wrapLines(t, "", "aaaa bbbb cc"), "aaaa bbbb", "cc")
	assertLines(t, wrapLines(t, "text-wrap: balance", "aaaa bbbb cc"), "aaaa", "bbbb cc")
	assertLines(t, wrapLines(t, "text-wrap-style: balance", "aaaa bbbb cc"), "aaaa", "bbbb cc")
}

func TestTextWrapBalanceKeepsTheNumberOfLines(t *testing.T) {
	// The narrowest width that keeps three lines is that of "bb cc".
	assertLines(t, wrapLines(t, "", "aaaaaaaa bb cc dd ee"), "aaaaaaaa", "bb cc dd", "ee")
	assertLines(t, wrapLines(t, "text-wrap: balance", "aaaaaaaa bb cc dd ee"), "aaaaaaaa", "bb cc", "dd ee")
	// And that of "cc dd" keeps four.
	assertLines(t, wrapLines(t, "text-wrap: balance", "aaaaaaaa bbbbbbbb cc dd ee ff"),
		"aaaaaaaa", "bbbbbbbb", "cc dd", "ee ff")
}

func TestTextWrapBalanceLeavesBalancedTextAlone(t *testing.T) {
	assertLines(t, wrapLines(t, "text-wrap: balance", "aaaa bbbb"), "aaaa bbbb")
	assertLines(t, wrapLines(t, "text-wrap: balance", "aaaa bbbb cccc dddd"), "aaaa bbbb", "cccc dddd")
}

func TestTextWrapBalanceInheritsAndNests(t *testing.T) {
	source := `<div style="text-wrap: balance; font: 10px testfont; width: 100px"><p>aaaa bbbb cc</p>`
	f := newLineFixture(t, source, "p", 100)
	var lines []string
	for _, result := range f.layout(t, blockOptions{}, 0, 0) {
		lines = append(lines, strings.TrimSpace(allText(result.Line)))
	}
	assertLines(t, lines, "aaaa", "bbbb cc")
}

func TestTextWrapBalanceBeyondTheLimitIsAuto(t *testing.T) {
	// Eleven lines: balancing would move "dd" to the last line.
	text := strings.Repeat("aaaaaaaa ", 9) + "bb cc dd ee"
	auto := wrapLines(t, "", text)
	if len(auto) != 11 {
		t.Fatalf("auto makes %d lines, want 11", len(auto))
	}
	assertLines(t, wrapLines(t, "text-wrap: balance", text), auto...)

	// Ten lines are still balanced.
	text = strings.Repeat("aaaaaaaa ", 8) + "bb cc dd ee"
	auto = wrapLines(t, "", text)
	balanced := wrapLines(t, "text-wrap: balance", text)
	if len(auto) != 10 || len(balanced) != 10 {
		t.Fatalf("%d and %d lines, want 10", len(auto), len(balanced))
	}
	if auto[8] != "bb cc dd" || balanced[8] != "bb cc" || balanced[9] != "dd ee" {
		t.Errorf("auto %q, balanced %q", auto[7:], balanced[7:])
	}
}

func TestTextWrapStableAndPrettyAreAuto(t *testing.T) {
	for _, style := range []string{"stable", "pretty", "auto"} {
		assertLines(t, wrapLines(t, "text-wrap: "+style, "aaaa bbbb cc"), "aaaa bbbb", "cc")
	}
}

func TestTextWrapNowrapDoesNotWrap(t *testing.T) {
	for _, style := range []string{"text-wrap: nowrap", "text-wrap-mode: nowrap", "white-space: nowrap",
		"white-space: pre", "text-wrap: nowrap balance"} {
		assertLines(t, wrapLines(t, style, "aaaa bbbb cccc dddd"), "aaaa bbbb cccc dddd")
	}
	// The line overflows its box.
	f := newLineFixture(t, `<p style="font: 10px testfont; width: 50px; text-wrap: nowrap">aa bb cc dd`, "p", 50)
	lines := f.layout(t, blockOptions{}, 0, 0)
	if len(lines) != 1 || lines[0].Line.Width.V != 110 {
		t.Fatalf("%d lines, the first %v wide; want one of 110", len(lines), lines[0].Line.Width)
	}
}

func TestTextWrapModeAndWhiteSpaceAgree(t *testing.T) {
	// white-space sets text-wrap-mode, and the later of the two wins.
	assertLines(t, wrapLines(t, "white-space: nowrap; text-wrap-mode: wrap", "aaaa bbbb cc"), "aaaa bbbb", "cc")
	assertLines(t, wrapLines(t, "text-wrap-mode: nowrap; white-space: normal", "aaaa bbbb cc"), "aaaa bbbb", "cc")
	assertLines(t, wrapLines(t, "text-wrap-mode: nowrap; white-space: pre-wrap", "aaaa bbbb cc"), "aaaa bbbb", "cc")
	// Preserved white space wraps in pre-wrap, which a nowrap makes pre.
	assertLines(t, wrapLines(t, "white-space: pre-wrap", "aaaa bbbb cc"), "aaaa bbbb", "cc")
	assertLines(t, wrapLines(t, "white-space: pre-wrap; text-wrap: nowrap", "aaaa bbbb cc"), "aaaa bbbb cc")
	assertLines(t, wrapLines(t, "white-space: pre; text-wrap: wrap", "aaaa bbbb cc"), "aaaa bbbb", "cc")
}

func TestTextWrapNowrapIsInheritedUntilWhiteSpaceOverridesIt(t *testing.T) {
	source := `<div style="font: 10px testfont; text-wrap: nowrap; width: 100px">` +
		`<p style="white-space: normal">aaaa bbbb cc</p>`
	f := newLineFixture(t, source, "p", 100)
	if lines := f.layout(t, blockOptions{}, 0, 0); len(lines) != 2 {
		t.Fatalf("%d lines, want 2: white-space resets text-wrap-mode", len(lines))
	}
	f = newLineFixture(t, strings.Replace(source, ` style="white-space: normal"`, "", 1), "p", 100)
	if lines := f.layout(t, blockOptions{}, 0, 0); len(lines) != 1 {
		t.Fatalf("%d lines, want 1: text-wrap-mode is inherited", len(lines))
	}
}

// firstOffset returns the horizontal position of the text of a line.
func firstOffset(line *boxes.LineBox) float64 {
	return boxes.ChildrenOf(line)[0].Base().PositionX
}

func TestTextWrapBalanceAlignsInTheFullWidth(t *testing.T) {
	source := `<p style="font: 10px testfont; width: 100px; text-wrap: balance; text-align: center">aaaa bbbb cc`
	f := newLineFixture(t, source, "p", 100)
	lines := f.layout(t, blockOptions{}, 0, 0)
	if len(lines) != 2 {
		t.Fatalf("%d lines, want 2", len(lines))
	}
	// "aaaa" is 40px and "bbbb cc" 70px, centered in 100px.
	if x := firstOffset(lines[0].Line); x != 30 {
		t.Errorf("first line at %g, want 30", x)
	}
	if x := firstOffset(lines[1].Line); x != 15 {
		t.Errorf("second line at %g, want 15", x)
	}
}

func TestTextWrapBalanceInRightToLeftText(t *testing.T) {
	source := `<p style="font: 10px testfont; width: 100px; direction: rtl; text-wrap: balance">aaaa bbbb cc`
	f := newLineFixture(t, source, "p", 100)
	lines := f.layout(t, blockOptions{}, 0, 0)
	if len(lines) != 2 {
		t.Fatalf("%d lines, want 2", len(lines))
	}
	// Lines start at the right edge of the full width.
	for i, line := range lines {
		if right := firstOffset(line.Line) + line.Line.Width.V; right != 100 {
			t.Errorf("line %d ends at %g, want 100", i+1, right)
		}
	}
}

func TestTextWrapBalanceInCJKText(t *testing.T) {
	// Twelve ideographs of 10px make a line of ten and one of two.
	got := wrapLines(t, "", "一二三四五六七八九十甲乙")
	if len(got) != 2 || len([]rune(got[1])) != 2 {
		t.Fatalf("auto lines = %q", got)
	}
	got = wrapLines(t, "text-wrap: balance", "一二三四五六七八九十甲乙")
	if len(got) != 2 || len([]rune(got[0])) != 6 || len([]rune(got[1])) != 6 {
		t.Fatalf("balanced lines = %q, want 6 and 6", got)
	}
}

func TestTextWrapBalanceWithTextIndent(t *testing.T) {
	// The indent is part of the first line: "aaaa" and the indent fill 60px.
	got := wrapLines(t, "text-wrap: balance; text-indent: 20px", "aaaa bbbb cc")
	assertLines(t, got, "aaaa", "bbbb cc")
	// Without a break to move, the text is as auto lays it out.
	got = wrapLines(t, "text-wrap: balance; text-indent: 30px", "aaaa bbbb")
	assertLines(t, got, "aaaa", "bbbb")
}

func TestTextWrapBalanceWithHyphens(t *testing.T) {
	// A soft hyphen is a break that balancing may use.
	got := wrapLines(t, "text-wrap: balance; hyphens: manual", "aaaa bb&shy;bb cc")
	if len(got) != 2 {
		t.Fatalf("lines = %q", got)
	}
}

func TestTextWrapBalanceInsideInlineBoxes(t *testing.T) {
	got := wrapLines(t, "text-wrap: balance", "aaaa <b>bbbb</b> cc")
	assertLines(t, got, "aaaa", "bbbb cc")
}

func TestTextWrapBalanceLeavesFloatsToAuto(t *testing.T) {
	// Floats are laid out once, not once per trial: the text is as auto
	// lays it out.
	text := `aaaa <span style="float: left; width: 5px; height: 5px"></span>bbbb cc`
	assertLines(t, wrapLines(t, "text-wrap: balance", text), wrapLines(t, "", text)...)
}

func TestTextWrapBalanceAcrossPages(t *testing.T) {
	// The lines of each page are balanced on their own and none is lost.
	source := `<style>@page { size: 100px 30px; margin: 0 }
	p { font: 10px/10px testfont; margin: 0; text-wrap: balance }</style>
	<p>aaaaaaaa bbbbbbbb cc dd ee ff`
	pages := paginate(t, source)
	if len(pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pages))
	}
	var text string
	for _, page := range pages {
		text += allText(page)
	}
	if got, want := strings.Join(strings.Fields(text), ""), "aaaaaaaabbbbbbbbccddeeff"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestTextWrapBalanceOfAHugeParagraphIsBounded(t *testing.T) {
	words := strings.Repeat("lorem ipsum dolor ", 20000)
	pages, err := paginateWithin(t, time.Minute,
		`<style>body { font: 8px testfont } p { text-wrap: balance }</style><p>`+words)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("no pages")
	}
}

func TestTextWrapBalanceOfManyTitlesIsBounded(t *testing.T) {
	titles := strings.Repeat(`<h2>aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk</h2>`, 300)
	pages, err := paginateWithin(t, time.Minute,
		`<style>body { font: 8px testfont } h2 { text-wrap: balance; width: 90px }</style>`+titles)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("no pages")
	}
}

func TestTextWrapBalanceInRightToLeftTextBreaksTheLines(t *testing.T) {
	assertLines(t, wrapLines(t, "direction: rtl", "aaaa bbbb cc"), "aaaa bbbb", "cc")
	assertLines(t, wrapLines(t, "direction: rtl; text-wrap: balance", "aaaa bbbb cc"), "aaaa", "bbbb cc")
}

func TestTextWrapNowrapKeepsCJKOnOneLine(t *testing.T) {
	assertLines(t, wrapLines(t, "", "一二三四五六七八九十甲乙"), "一二三四五六七八九十", "甲乙")
	assertLines(t, wrapLines(t, "text-wrap: nowrap", "一二三四五六七八九十甲乙"), "一二三四五六七八九十甲乙")
}

func TestWhiteSpacePreLineStillWrapsWithNowrap(t *testing.T) {
	assertLines(t, wrapLines(t, "white-space: pre-line; text-wrap-mode: nowrap", "aaaa bbbb cc"), "aaaa bbbb", "cc")
}

func TestTextWrapBalanceLeavesPreservedWhiteSpaceAlone(t *testing.T) {
	assertLines(t, wrapLines(t, "white-space: pre; text-wrap-style: balance", "aaaa bbbb cccc dddd"), "aaaa bbbb cccc dddd")
}

func TestTextWrapBalanceLeavesFirstLetterToAuto(t *testing.T) {
	f := newLineFixture(t,
		`<style>p::first-letter { font-size: 20px }</style>`+
			`<p style="font: 10px testfont; width: 100px; text-wrap: balance">aaaa bbbb cc`, "p", 100)
	if f.block.Base().FirstLetterStyle() == nil {
		t.Fatal("the paragraph has no first-letter style")
	}
	var lines []string
	for _, result := range f.layout(t, blockOptions{FirstLetterStyle: f.block.Base().FirstLetterStyle()}, 0, 0) {
		lines = append(lines, strings.TrimSpace(allText(result.Line)))
	}
	// Without a first-letter style the same text balances to "aaaa" and
	// "bbbb cc".
	assertLines(t, lines, "aaaa bbbb", "cc")
}

func TestTextWrapBalanceLeavesAtomicInlinesToAuto(t *testing.T) {
	text := `aaaa <span style="display: inline-block; width: 5px; height: 5px"></span>bbbb cc`
	auto := wrapLines(t, "", text)
	assertLines(t, auto, "aaaa bbbb", "cc")
	assertLines(t, wrapLines(t, "text-wrap: balance", text), auto...)
}

func TestTextWrapBalanceLeavesPositionedContentToAuto(t *testing.T) {
	text := `aaaa <span style="position: absolute"></span>bbbb cc`
	auto := wrapLines(t, "", text)
	assertLines(t, auto, "aaaa bbbb", "cc")
	assertLines(t, wrapLines(t, "text-wrap: balance", text), auto...)
}

func TestTextWrapBalanceOfTooManyInlineBoxesIsBounded(t *testing.T) {
	// Within the box budget the content is balanced.
	under := strings.Repeat("<span></span>", 1999) + "aaaa bbbb cc"
	assertLines(t, wrapLines(t, "text-wrap: balance", under), "aaaa", "bbbb cc")

	text := strings.Repeat("<span></span>", 2001) + "aaaa bbbb cc"
	auto := wrapLines(t, "", text)
	assertLines(t, auto, "aaaa bbbb", "cc")
	// Over the box budget the lines stay as auto.
	assertLines(t, wrapLines(t, "text-wrap: balance", text), auto...)
}

func TestTextWrapBalanceOfOneUnbreakableLineIsAuto(t *testing.T) {
	assertLines(t, wrapLines(t, "text-wrap: balance", "aaaaaaaaaaaaaaaaaaaa"), "aaaaaaaaaaaaaaaaaaaa")
}

func TestTextWrapBalanceWithJustifiedText(t *testing.T) {
	assertLines(t, wrapLines(t, "text-wrap: balance; text-align: justify", "aaaa bbbb cc"), "aaaa", "bbbb cc")
}

func TestTextWrapBalanceOfWordsWiderThanTheBoxWithIndent(t *testing.T) {
	// Each word takes a line whatever the width, so the balanced width can
	// fall below the indent: the layout must still make progress and keep
	// every word.
	got := wrapLines(t, "text-wrap: balance; text-indent: 30px", "aaaaaaaaaa bbbbbbbbbb cc")
	if joined := strings.Join(got, " "); strings.Join(strings.Fields(joined), "") != "aaaaaaaaaabbbbbbbbbbcc" {
		t.Errorf("lines = %q", got)
	}
}

func TestTextWrapBalanceRepeatsInEachPageFragment(t *testing.T) {
	source := `<style>@page { size: 100px 10px; margin: 0 }
	p { font: 10px/10px testfont; margin: 0; text-wrap: balance }</style>
	<p>aaaa bbbb cc`
	pages := paginate(t, source)
	if len(pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pages))
	}
	if got := strings.TrimSpace(allText(pages[0])); got != "aaaa" {
		t.Errorf("first page = %q, want %q", got, "aaaa")
	}
	if got := strings.TrimSpace(allText(pages[1])); got != "bbbb cc" {
		t.Errorf("second page = %q, want %q", got, "bbbb cc")
	}
}
