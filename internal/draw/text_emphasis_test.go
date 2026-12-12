package draw_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// emphasisPage returns a document in the font of emphasisFontCSS, in blue
// and with the line height of its font size, whose body is body and whose
// extra rules are css.
func emphasisPage(t testing.TB, size, font, padding, css, body string) string {
	t.Helper()
	return "<style>" + emphasisFontCSS(t) + `
		@page { size: ` + size + ` }
		body { color: blue; font: ` + font + `/1 emph; margin: 0; padding: ` + padding + ` }
		p { margin: 0 }
		` + css + `
	</style>` + body
}

// The glyphs of the marks of the test font are aligned to the pixels of a
// mark of 10px, which is half of a font size of 20px: a mark is 8px wide, over
// a text that starts 10px from the top, and the marks reach 1px under the
// top of the page.
func TestTextEmphasisShapes(t *testing.T) {
	tests := []struct {
		name, style, pixels string
	}{
		{
			"filled circle", "filled circle",
			`
			________________________
			________RRRRRRRR________
			________RRRRRRRR________
			________RRRRRRRR________
			________RRRRRRRR________
			________RRRRRRRR________
			________RRRRRRRR________
			________RRRRRRRR________
			________RRRRRRRR________
			________________________
			__BBBBBBBBBBBBBBBBBBBB__
			__BBBBBBBBBBBBBBBBBBBB__
			`,
		},
		{
			"open circle", "open circle",
			`
			________________________
			________RRRRRRRR________
			________RRRRRRRR________
			________RR____RR________
			________RR____RR________
			________RR____RR________
			________RR____RR________
			________RRRRRRRR________
			________RRRRRRRR________
			________________________
			__BBBBBBBBBBBBBBBBBBBB__
			__BBBBBBBBBBBBBBBBBBBB__
			`,
		},
		{
			"filled dot", "dot",
			`
			________________________
			________________________
			________________________
			__________RRRR__________
			__________RRRR__________
			__________RRRR__________
			__________RRRR__________
			________________________
			________________________
			________________________
			__BBBBBBBBBBBBBBBBBBBB__
			__BBBBBBBBBBBBBBBBBBBB__
			`,
		},
		{
			"open dot", "open dot",
			`
			________________________
			________________________
			________________________
			__________RRRR__________
			__________R__R__________
			__________R__R__________
			__________RRRR__________
			________________________
			________________________
			________________________
			__BBBBBBBBBBBBBBBBBBBB__
			__BBBBBBBBBBBBBBBBBBBB__
			`,
		},
		{
			"open triangle", "open triangle",
			`
			________________________
			___________R____________
			___________RR___________
			___________RR___________
			__________RRRR__________
			__________R__R__________
			_________RR__RR_________
			_________R____R_________
			________RRRRRRRR________
			________________________
			__BBBBBBBBBBBBBBBBBBBB__
			__BBBBBBBBBBBBBBBBBBBB__
			`,
		},
		{
			"filled double-circle", "double-circle",
			`
			________________________
			________RRRRRRRR________
			________R______R________
			________R_RRRR_R________
			________R_RRRR_R________
			________R_RRRR_R________
			________R_RRRR_R________
			________R______R________
			________RRRRRRRR________
			________________________
			__BBBBBBBBBBBBBBBBBBBB__
			__BBBBBBBBBBBBBBBBBBBB__
			`,
		},
		{
			"open double-circle", "open double-circle",
			`
			________________________
			________RRRRRRRR________
			________R______R________
			________R_RRRR_R________
			________R_R__R_R________
			________R_R__R_R________
			________R_RRRR_R________
			________R______R________
			________RRRRRRRR________
			________________________
			__BBBBBBBBBBBBBBBBBBBB__
			__BBBBBBBBBBBBBBBBBBBB__
			`,
		},
		{
			"filled sesame", "filled sesame",
			`
			________________________
			___________RR___________
			___________RR___________
			___________RR___________
			___________RR___________
			___________RR___________
			___________RR___________
			___________RR___________
			___________RR___________
			________________________
			__BBBBBBBBBBBBBBBBBBBB__
			__BBBBBBBBBBBBBBBBBBBB__
			`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertPixels(t, tt.pixels, emphasisPage(t, "24px 12px", "20px", "10px 2px 0",
				"p { text-emphasis: "+tt.style+" red }", "<p>a</p>"))
		})
	}
}

// Marks set under the text hang from the bottom of its em box.
func TestTextEmphasisUnder(t *testing.T) {
	testutil.AssertPixels(t, `
		________________________
		________RRRRRRRR________
		________RRRRRRRR________
		________RRRRRRRR________
		________RRRRRRRR________
		________RRRRRRRR________
		________RRRRRRRR________
		________RRRRRRRR________
		________RRRRRRRR________
		________________________
		________________________
		________________________
	`, emphasisPage(t, "24px 12px", "20px", "0 2px",
		"p { position: relative; top: -20px; text-emphasis: filled circle red; text-emphasis-position: under }",
		"<p>a</p>"))
}

// left and right only matter in vertical text, so they do not move marks.
func TestTextEmphasisPositionSideIsIgnoredInHorizontalText(t *testing.T) {
	page := func(position string) string {
		return emphasisPage(t, "24px 12px", "20px", "10px 2px 0",
			"p { text-emphasis: filled circle red; text-emphasis-position: "+position+" }", "<p>a</p>")
	}
	testutil.AssertSameRenderings(t, 0, page("over right"), page("over left"), page("over"))
}

func TestTextEmphasisColor(t *testing.T) {
	const marks = `
		________________________
		_____XXXX______XXXX_____
		_____XXXX______XXXX_____
		_____XXXX______XXXX_____
		_____XXXX______XXXX_____
		_____XXXX______XXXX_____
		__%[1]s__
		__%[1]s__
	`
	tests := []struct {
		name, css, mark, text string
	}{
		{"currentcolor by default", "text-emphasis-style: filled circle", "B", "BBBBBBBBBBBBBBBBBBBB"},
		{"explicit color", "text-emphasis: filled circle red", "R", "BBBBBBBBBBBBBBBBBBBB"},
		{"color follows the text color", "text-emphasis-style: filled circle; color: green", "g", "gggggggggggggggggggg"},
		{"explicit color is not the text color", "text-emphasis-style: filled circle; text-emphasis-color: red; color: green", "R", "gggggggggggggggggggg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pixels := strings.ReplaceAll(strings.Replace(marks, "%[1]s", tt.text, -1), "X", tt.mark)
			testutil.AssertPixels(t, pixels, emphasisPage(t, "24px 8px", "10px", "6px 2px 0",
				"p { "+tt.css+" }", "<p>xy</p>"))
		})
	}
}

// Spaces, word separators, control characters and punctuation have no mark.
func TestTextEmphasisSkipsSpacesAndPunctuation(t *testing.T) {
	testutil.AssertPixels(t, `
		______________________________________________________
		_____RRRR________________RRRR________________RRRR_____
		_____RRRR________________RRRR________________RRRR_____
		_____RRRR________________RRRR________________RRRR_____
		_____RRRR________________RRRR________________RRRR_____
		_____RRRR________________RRRR________________RRRR_____
		__BBBBBBBBBB__________BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB__
		__BBBBBBBBBB__________BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB__
	`, emphasisPage(t, "54px 8px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red }", "<p>a b,c</p>"))
	// No-break spaces are word separators too, and so is the punctuation
	// next to a letter.
	testutil.AssertPixels(t, `
		______________________________________________________
		_____RRRR____________________________________RRRR_____
		_____RRRR____________________________________RRRR_____
		_____RRRR____________________________________RRRR_____
		_____RRRR____________________________________RRRR_____
		_____RRRR____________________________________RRRR_____
		__BBBBBBBBBB____________________BBBBBBBBBBBBBBBBBBBB__
		__BBBBBBBBBB____________________BBBBBBBBBBBBBBBBBBBB__
	`, emphasisPage(t, "54px 8px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red; white-space: pre }", "<p>a&nbsp;&nbsp;!c</p>"))
}

func TestTextEmphasisCJK(t *testing.T) {
	testutil.AssertPixels(t, `
		________________________
		_____RRRR______RRRR_____
		_____RRRR______RRRR_____
		_____RRRR______RRRR_____
		_____RRRR______RRRR_____
		_____RRRR______RRRR_____
		__BBBBBBBBBBBBBBBBBBBB__
		__BBBBBBBBBBBBBBBBBBBB__
	`, emphasisPage(t, "24px 8px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red }", "<p>中文</p>"))
}

// A base character with its combining mark is one cluster and has one mark.
func TestTextEmphasisCombiningMarksShareTheMark(t *testing.T) {
	testutil.AssertPixels(t, `
		________________________
		_____RRRR______RRRR_____
		_____RRRR______RRRR_____
		_____RRRR______RRRR_____
		_____RRRR______RRRR_____
		_____RRRR______RRRR_____
		__BBBBBBBBBBBBBBBBBBBB__
		__BBBBBBBBBBBBBBBBBBBB__
	`, emphasisPage(t, "24px 8px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red }", "<p>a&#x301;b</p>"))
}

// A string mark is its first grapheme, drawn in the font of the text.
func TestTextEmphasisStringMark(t *testing.T) {
	testutil.AssertPixels(t, `
		________________________
		_____RRRRR_____RRRRR____
		_____RRRRR_____RRRRR____
		_____RRRRR_____RRRRR____
		_____RRRRR_____RRRRR____
		_____RRRRR_____RRRRR____
		__BBBBBBBBBBBBBBBBBBBB__
		__BBBBBBBBBBBBBBBBBBBB__
	`, emphasisPage(t, "24px 8px", "10px", "6px 2px 0",
		`p { text-emphasis: "ab" red }`, "<p>xy</p>"))
}

// The properties are inherited, and none turns the marks off.
func TestTextEmphasisInheritance(t *testing.T) {
	testutil.AssertPixels(t, `
		______________________________________
		_____RRRR________________RRRR_________
		_____RRRR________________RRRR_________
		_____RRRR________________RRRR_________
		_____RRRR________________RRRR_________
		_____RRRR________________RRRR_________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB______
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB______
	`, emphasisPage(t, "38px 8px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red } .off { text-emphasis: none }",
		`<p>a<span class=off>b</span><span>c</span></p>`))
}

func TestTextEmphasisNoneAndInvisibleDrawNothing(t *testing.T) {
	const blank = `
		________________________
		________________________
		________________________
		________________________
		________________________
		________________________
		__BBBBBBBBBBBBBBBBBBBB__
		__BBBBBBBBBBBBBBBBBBBB__
	`
	for _, css := range []string{"text-emphasis: none red", "text-emphasis-style: bogus"} {
		testutil.AssertPixels(t, blank, emphasisPage(t, "24px 8px", "10px", "6px 2px 0", "p { "+css+" }", "<p>xy</p>"))
	}
	testutil.AssertPixels(t, strings.ReplaceAll(blank, "B", "_"), emphasisPage(t, "24px 8px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red; visibility: hidden }", "<p>xy</p>"))
}

// The marks take no room: the line keeps its height, and the marks of a line
// reach the one before it.
func TestTextEmphasisDoesNotChangeLineHeight(t *testing.T) {
	testutil.AssertPixels(t, `
		______________
		_____RRRR_____
		_____RRRR_____
		_____RRRR_____
		_____RRRR_____
		_____RRRR_____
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
	`, emphasisPage(t, "14px 26px", "10px", "6px 2px 0",
		".e { text-emphasis: filled circle red }", "<p class=e>a</p><p>a</p>"))
}

var (
	actualTextBlock = regexp.MustCompile(`(?s)/Span\s*<</ActualText \(\)>>\s*BDC.*?EMC`)
	showOperator    = regexp.MustCompile(`\b(TJ|Tj)\b`)
)

// The marks are drawn in marked content that has an empty ActualText, so that
// extracting the text of the page gives the text alone.
func TestTextEmphasisIsNotExtractedAsText(t *testing.T) {
	html := func(css string) string {
		return emphasisPage(t, "100px 30px", "10px", "10px 2px 0", css, "<p>ab c</p><p>de</p>")
	}
	plain := string(rendertest.PDF(t, html("")))
	marked := string(rendertest.PDF(t, html("p { text-emphasis: filled circle red }")))

	blocks := actualTextBlock.FindAllString(marked, -1)
	if len(blocks) != 2 {
		t.Fatalf("found %d marked sequences with an empty ActualText, want 2 (one per line):\n%s", len(blocks), marked)
	}
	for _, b := range blocks {
		if got := len(showOperator.FindAllString(b, -1)); got != 2 && got != 3 {
			t.Errorf("a sequence shows %d marks, want one for each letter of its line", got)
		}
	}
	rest := actualTextBlock.ReplaceAllString(marked, "")
	if got, want := len(showOperator.FindAllString(rest, -1)), len(showOperator.FindAllString(plain, -1)); got != want {
		t.Errorf("the text is shown %d times outside the marks, want %d as without marks", got, want)
	}
}

// Thousands of clusters get their marks: the number of marks is that of the
// letters, and the rendering stays small.
func TestTextEmphasisManyClusters(t *testing.T) {
	text := strings.Repeat("ab́ c.", 4000)
	pdf := rendertest.PDF(t, emphasisPage(t, "200px 400px", "8px", "0",
		"p { text-emphasis: open double-circle red; overflow-wrap: anywhere }", "<p>"+text+"</p>"))
	if len(pdf) > 8<<20 {
		t.Errorf("PDF of %d bytes for 24000 characters", len(pdf))
	}
	if got := len(actualTextBlock.FindAll(pdf, -1)); got == 0 {
		t.Error("no marks drawn")
	}
}

// A long mark string is cut to its first grapheme.
func TestTextEmphasisHugeStringMark(t *testing.T) {
	huge := strings.Repeat("a", 1<<16)
	testutil.AssertPixels(t, `
		________________________
		_____RRRRR_____RRRRR____
		_____RRRRR_____RRRRR____
		_____RRRRR_____RRRRR____
		_____RRRRR_____RRRRR____
		_____RRRRR_____RRRRR____
		__BBBBBBBBBBBBBBBBBBBB__
		__BBBBBBBBBBBBBBBBBBBB__
	`, emphasisPage(t, "24px 8px", "10px", "6px 2px 0",
		`p { text-emphasis: "a`+huge+`" red }`, "<p>xy</p>"))
}

// The mark is centered on the cluster, so it moves with the text when an
// indent or an alignment moves the glyphs.
func TestTextEmphasisMarksFollowTextIndent(t *testing.T) {
	testutil.AssertPixels(t, `
		______________________________
		______________RRRRRRRR________
		______________RRRRRRRR________
		______________RRRRRRRR________
		______________RRRRRRRR________
		______________RRRRRRRR________
		______________RRRRRRRR________
		______________RRRRRRRR________
		______________RRRRRRRR________
		______________________________
		________BBBBBBBBBBBBBBBBBBBB__
		________BBBBBBBBBBBBBBBBBBBB__
	`, emphasisPage(t, "30px 12px", "20px", "10px 2px 0",
		"p { text-indent: 6px; text-emphasis: filled circle red }", "<p>a</p>"))
}

// Every line of a wrapped paragraph marks its own clusters, including the
// second line, whose fragment has its own position.
func TestTextEmphasisMarksOnWrappedLines(t *testing.T) {
	testutil.AssertPixels(t, `
		______________
		_____RRRR_____
		_____RRRR_____
		_____RRRR_____
		_____RRRR_____
		_____RRRR_____
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBRRRRBBB__
		__BBBRRRRBBB__
		__BBBRRRRBBB__
		__BBBRRRRBBB__
		__BBBRRRRBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		__BBBBBBBBBB__
		______________
		______________
		______________
		______________
	`, emphasisPage(t, "14px 30px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red }", "<p>a a</p>"))
}

// left and right only matter in vertical text, so they do not move marks set
// under the text either.
func TestTextEmphasisPositionSideIsIgnoredUnderTheText(t *testing.T) {
	page := func(position string) string {
		return emphasisPage(t, "24px 12px", "20px", "0 2px",
			"p { position: relative; top: -20px; text-emphasis: filled circle red; text-emphasis-position: "+position+" }",
			"<p>a</p>")
	}
	testutil.AssertSameRenderings(t, 0, page("under right"), page("under left"), page("under"))
}

// Punctuation has no mark unless it NFKD normalizes to one of the symbols the
// spec lists (CSS Text Decoration 3 §3.1): # is such a symbol, ! is not.
func TestTextEmphasisMarksListedPunctuation(t *testing.T) {
	testutil.AssertPixels(t, `
		____________________________________________________________
		_____RRRR______RRRR______RRRR_______________________________
		_____RRRR______RRRR______RRRR_______________________________
		_____RRRR______RRRR______RRRR_______________________________
		_____RRRR______RRRR______RRRR_______________________________
		_____RRRR______RRRR______RRRR_______________________________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB____________________________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB____________________________
	`, emphasisPage(t, "60px 8px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red }", "<p>a#b</p>"))
}

// Every mark uses the font of its own element at half its size: the span is
// half as big as the paragraph, and so is its mark.
func TestTextEmphasisUsesTheElementFontSize(t *testing.T) {
	testutil.AssertPixels(t, `
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		__BBBBBBBBBBBBBBBBBBBB__________________
		__BBBBBBBBBBBBBBBBBBBB__________________
		__BBBBBBBBBBBBBBBBBBBB__________________
		__BBBBBBBBBBBBBBBBBBBB___RRRR___________
		__BBBBBBBBBBBBBBBBBBBB___RRRR___________
		__BBBBBBBBBBBBBBBBBBBB___RRRR___________
		__BBBBBBBBBBBBBBBBBBBB___RRRR___________
		__BBBBBBBBBBBBBBBBBBBB___RRRR___________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBB__________________
		__BBBBBBBBBBBBBBBBBBBB__________________
	`, emphasisPage(t, "40px 30px", "20px", "10px 2px 0",
		"span { font-size: 10px; text-emphasis: filled circle red }", "<p>a<span>b</span></p>"))
}

// Ellipsizing the first line leaves the marks of the clusters it shows only:
// the inserted ellipsis has none.
func TestTextEmphasisEllipsizedTextMarksShownClusters(t *testing.T) {
	testutil.AssertPixels(t, `
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		______________________________
		_____RRRR_____________________
		_____RRRR_____________________
		_____RRRR_____________________
		_____RRRR_____________________
		_____RRRR_____________________
		__BBBBBBBBBB__________________
		__BBBBBBBBBB__________________
		__BBBBBBBBBB__________________
		__BBBBBBBBBB__________________
		__BBBBBBBBBB__________________
		__BBBBBBBBBB__________________
		__BBBBBBBBBB__________________
		__BBBBBBBBBB_B__B_B___________
		__BBBBBBBBBB__________________
		__BBBBBBBBBB__________________
		______________________________
		______________________________
	`, emphasisPage(t, "30px 30px", "10px", "6px 2px 0",
		"p { width: 25px; padding-top: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-emphasis: filled circle red }",
		"<p>abcd</p>"))
}

// The ellipsis that clamps a block is not a cluster of the text, so it has no
// mark either.
func TestTextEmphasisClampedTextMarksShownClusters(t *testing.T) {
	testutil.AssertPixels(t, `
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		________________________________________
		_____RRRR______RRRR______RRRR___________
		_____RRRR______RRRR______RRRR___________
		_____RRRR______RRRR______RRRR___________
		_____RRRR______RRRR______RRRR___________
		_____RRRR______RRRR______RRRR___________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB_B__B_B_
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBBBBBBBBBBBB________
		________________________________________
		________________________________________
	`, emphasisPage(t, "40px 30px", "10px", "6px 2px 0",
		"p { width: 35px; padding-top: 12px; line-clamp: 1; overflow-wrap: anywhere; text-emphasis: filled circle red }",
		"<p>abcdefghij</p>"))
}

// A right-to-left run gets a mark over each cluster at the visual position of
// the glyphs, which runs against the order of the text.
func TestTextEmphasisRightToLeftText(t *testing.T) {
	testutil.AssertPixels(t, `
		______________________________
		_____RRRR______RRRR___________
		_____RRRR______RRRR___________
		_____RRRR______RRRR___________
		_____RRRR______RRRR___________
		_____RRRR______RRRR___________
		__BBBBBBBBBBBBBBBBBBBB________
		__BBBBBBBBBBBBBBBBBBBB________
	`, emphasisPage(t, "30px 8px", "10px", "6px 2px 0",
		"p { text-emphasis: filled circle red }", "<p dir=rtl>אב</p>"))
}

// The text of a page with marks is extracted without them: the marks are
// drawn inside an artifact whose ActualText is empty.
func TestTextEmphasisIsNotExtractedAsTextByReaders(t *testing.T) {
	path, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not found in PATH")
	}
	pdf := rendertest.PDF(t, emphasisPage(t, "100px 30px", "10px", "10px 2px 0",
		"p { text-emphasis: filled circle red }", "<p>ab c</p>"))
	file := filepath.Join(t.TempDir(), "emphasis.pdf")
	if err := os.WriteFile(file, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path, "-enc", "UTF-8", file, "-").CombinedOutput()
	if err != nil {
		t.Fatalf("pdftotext: %v\n%s", err, out)
	}
	if got := strings.Join(strings.Fields(string(out)), " "); got != "ab c" {
		t.Errorf("extracted text = %q, want %q", got, "ab c")
	}
}
