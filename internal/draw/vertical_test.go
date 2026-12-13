package draw_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// verticalPage returns a document in the font of emphasisFontCSS, whose
// letters and ideographs fill their em box, with the writing mode.
func verticalPage(t testing.TB, mode, size, font, css, body string) string {
	t.Helper()
	return emphasisPage(t, size, font, "0", "html { writing-mode: "+mode+" } "+css, body)
}

// Lines go down, from the right in vertical-rl and from the left in
// vertical-lr; ideographs are upright, letters turned, both filling the line.
func TestVerticalTextPixels(t *testing.T) {
	testutil.AssertPixels(t, `
		__BBBB
		__BBBB
		____BB
		____BB
	`, verticalPage(t, "vertical-rl", "6px 4px", "2px", "", "<p>中文中</p>"))
	testutil.AssertPixels(t, `
		BBBB__
		BBBB__
		BB____
		BB____
	`, verticalPage(t, "vertical-lr", "6px 4px", "2px", "", "<p>中文中</p>"))
	for _, orientation := range []string{"mixed", "upright"} {
		testutil.AssertPixels(t, `
			__BBBB
			__BBBB
			__BBBB
			__BBBB
		`, verticalPage(t, "vertical-rl", "6px 4px", "2px", "", "<p style='text-orientation: "+orientation+"'>ab cd</p>"))
	}
}

func TestVerticalBoxesPixels(t *testing.T) {
	testutil.AssertPixels(t, `
		__RGGGGB
		__RGGGGB
		__RGGGGB
		__RGGGGB
		________
	`, verticalPage(t, "vertical-rl", "8px 5px", "2px", `
		div { width: 4px; height: 4px; background: lime; border-right: 1px solid blue;
		      border-left: 1px solid red }`, "<div></div>"))
	// margin-block-start is the left margin in vertical-lr, and
	// padding-inline-start the top padding.
	testutil.AssertPixels(t, `
		__GGGG__
		__GGGG__
		________
		________
		__BBBB__
	`, verticalPage(t, "vertical-lr", "8px 5px", "2px", `
		div { width: 4px; height: 2px; background: blue; margin-block-start: 2px;
		      padding-inline-start: 2px; background-clip: content-box;
		      border-top: 2px solid lime }`, "<div></div>"))
}

// The underline is on the left of vertical text, under the alphabetic
// baseline of the turned letters.
func TestVerticalUnderlinePixels(t *testing.T) {
	testutil.AssertPixels(t, `
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
		________RRBBBBBBBBBB
	`, verticalPage(t, "vertical-rl", "20px 10px", "10px", `
		p { text-decoration: underline red 2px; text-underline-offset: 2px }`, "<p>中</p>"))
}

// The underline is on the left in vertical-lr too, where the lines follow
// one another to the right.
func TestVerticalLRUnderlinePixels(t *testing.T) {
	testutil.AssertPixels(t, `
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
		__RRBBBBBBBBBB______
	`, verticalPage(t, "vertical-lr", "20px 10px", "10px", `
		body { padding-left: 4px }
		p { text-decoration: underline red 2px; text-underline-offset: 2px }`, "<p>中</p>"))
}

// The overline is on the right of vertical text, across the line. The
// bullet does not fill the em box, so the line shows next to it.
func TestVerticalOverlinePixels(t *testing.T) {
	testutil.AssertPixels(t, `
		______________________RR
		______________________RR
		______________________RR
		_________________BBBB_RR
		_________________BBBB_RR
		_________________BBBB_RR
		_________________BBBB_RR
		______________________RR
		______________________RR
		______________________RR
		________________________
		________________________
	`, verticalPage(t, "vertical-rl", "24px 12px", "10px",
		`p { text-decoration: overline red 2px }`, "<p>•</p>"))
}

// The line-through is on the central baseline, in the middle of the line.
func TestVerticalLineThroughPixels(t *testing.T) {
	testutil.AssertPixels(t, `
		___________________R____
		___________________R____
		___________________R____
		_________________BBRB___
		_________________BBRB___
		_________________BBRB___
		_________________BBRB___
		___________________R____
		___________________R____
		___________________R____
		___________________R____
		________________________
	`, verticalPage(t, "vertical-rl", "24px 12px", "10px",
		`p { text-decoration: line-through red 2px }`, "<p>•</p>"))
}

// A table is drawn horizontally, as an image, after the blocks before it.
func TestVerticalTablePixels(t *testing.T) {
	testutil.AssertPixels(t, `
		__RRRGGGBB
		__RRRGGGBB
		________BB
		________BB
		________BB
		________BB
	`, verticalPage(t, "vertical-rl", "10px 6px", "2px", `
		table { border-spacing: 0 } td { padding: 0 }
		td div { width: 3px; height: 2px; background: red }`,
		`<div style="width: 2px; height: 6px; background: blue"></div>
		<table><tr><td><div></div><td><div style="background: lime"></div></table>`))
}

// Emphasis marks are upright, on the right of vertical text, or on its left
// with text-emphasis-position: left.
func TestVerticalTextEmphasisPixels(t *testing.T) {
	marks := func(position string) string {
		return verticalPage(t, "vertical-rl", "60px 20px", "20px",
			"body { padding: 0 10px } p { text-emphasis: filled circle red; text-emphasis-position: over "+position+" }", "<p>中</p>")
	}
	// The marks are half the font size, 8px wide in the test font, and
	// centered on the ideograph.
	testutil.AssertPixels(t, `
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB_RRRRRRRR_
		______________________________BBBBBBBBBBBBBBBBBBBB_RRRRRRRR_
		______________________________BBBBBBBBBBBBBBBBBBBB_RRRRRRRR_
		______________________________BBBBBBBBBBBBBBBBBBBB_RRRRRRRR_
		______________________________BBBBBBBBBBBBBBBBBBBB_RRRRRRRR_
		______________________________BBBBBBBBBBBBBBBBBBBB_RRRRRRRR_
		______________________________BBBBBBBBBBBBBBBBBBBB_RRRRRRRR_
		______________________________BBBBBBBBBBBBBBBBBBBB_RRRRRRRR_
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
	`, marks("right"))
	testutil.AssertPixels(t, `
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		_____________________RRRRRRRR_BBBBBBBBBBBBBBBBBBBB__________
		_____________________RRRRRRRR_BBBBBBBBBBBBBBBBBBBB__________
		_____________________RRRRRRRR_BBBBBBBBBBBBBBBBBBBB__________
		_____________________RRRRRRRR_BBBBBBBBBBBBBBBBBBBB__________
		_____________________RRRRRRRR_BBBBBBBBBBBBBBBBBBBB__________
		_____________________RRRRRRRR_BBBBBBBBBBBBBBBBBBBB__________
		_____________________RRRRRRRR_BBBBBBBBBBBBBBBBBBBB__________
		_____________________RRRRRRRR_BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
		______________________________BBBBBBBBBBBBBBBBBBBB__________
	`, marks("left"))
}
