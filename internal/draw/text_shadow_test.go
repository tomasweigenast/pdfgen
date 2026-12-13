package draw_test

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/rendertest"
)

// textShadowPage lays out text of the test font, whose glyphs are squares
// of one em, at 2px on lines of 2px.
const textShadowPage = `
	<style>
		@page { size: %s }
		body { margin: 0; color: blue; font-family: testfont; font-size: 2px; line-height: 1 }
		p { margin: 1px }
	</style>`

func TestTextShadowPixels(t *testing.T) {
	tests := []struct {
		name, pixels, page, html string
	}{
		{
			"one shadow",
			`
			______
			_BBBB_
			_BBBBr
			__rrrr
			______
			`,
			"6px 5px",
			`<p style="text-shadow: 1px 1px red">ab`,
		},
		{
			"first shadow on top",
			`
			______
			_BB___
			_BBr__
			__rrG_
			___GG_
			______
			`,
			"6px 6px",
			`<p style="text-shadow: 1px 1px red, 2px 2px lime">a`,
		},
		{
			"negative offset",
			`
			rr____
			rBB___
			_BB___
			______
			`,
			"6px 4px",
			`<p style="text-shadow: -1px -1px red">a`,
		},
		{
			"transparent shadow",
			`
			______
			_BB___
			_BBs__
			__ss__
			______
			`,
			"6px 5px",
			`<p style="text-shadow: 1px 1px rgba(255, 0, 0, 0.5)">a`,
		},
		{
			"current color",
			`
			______
			_rr___
			_rrr__
			__rr__
			______
			`,
			"6px 5px",
			`<p style="color: red; text-shadow: 1px 1px">a`,
		},
		{
			"inherited",
			`
			______
			_BB___
			_BBr__
			__rr__
			______
			`,
			"6px 5px",
			`<p style="text-shadow: 1px 1px red"><span>a`,
		},
		{
			"right to left",
			`
			________
			_____BB_
			____rBB_
			____rr__
			________
			`,
			"8px 5px",
			`<p style="direction: rtl; text-shadow: -1px 1px red">a`,
		},
		{
			"justified",
			`
			__________
			_BB____BB_
			_BB____BB_
			_rr____rr_
			__________
			`,
			"10px 5px",
			`<p style="text-align: justify; text-align-last: justify; text-shadow: 0 1px red">a b`,
		},
		{
			"hidden text casts no shadow",
			`
			______
			______
			______
			______
			______
			`,
			"6px 5px",
			`<p style="visibility: hidden; text-shadow: 1px 1px red">a`,
		},
		{
			"fully transparent shadow",
			`
			______
			_BB___
			_BB___
			______
			______
			`,
			"6px 5px",
			`<p style="text-shadow: 1px 1px transparent">a`,
		},
		{
			"none on a descendant",
			`
			______
			_BB___
			_BB___
			______
			______
			`,
			"6px 5px",
			`<p style="text-shadow: 1px 1px red"><span style="text-shadow: none">a`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			testutil.AssertPixels(t, tt.pixels, fmt.Sprintf(textShadowPage, tt.page)+tt.html)
		})
	}
}

func TestTextShadowInvalidDeclarationPreservesEarlierShadow(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	page := fmt.Sprintf(textShadowPage, "6px 5px")
	testutil.AssertSameRenderings(t, 0,
		page+`<p style="text-shadow: 1px 1px red">a`,
		page+`<p style="text-shadow: 1px 1px red; text-shadow: 1px 1px blue, 2px 2px -1px lime">a`,
	)
	if warnings := logs.Warnings(); len(warnings) != 1 || !strings.Contains(warnings[0], "text-shadow") {
		t.Errorf("warnings = %q, want one for the invalid text-shadow", warnings)
	}
}

func TestTextShadowLimitKeepsFirstEntries(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	page := fmt.Sprintf(textShadowPage, "6px 5px")
	shadows := "1px 1px red" + strings.Repeat(", 0 0 transparent", 31) + ", 3px 1px lime"
	testutil.AssertSameRenderings(t, 0,
		page+`<p style="text-shadow: 1px 1px red">a`,
		page+`<p style="text-shadow: `+shadows+`">a`,
	)
	if warnings := logs.Warnings(); len(warnings) != 1 || !strings.Contains(warnings[0], "32") {
		t.Errorf("warnings = %q, want one about the cap", warnings)
	}
}

// The shadow of decorated text is the text and its decorations: drawn
// alone, with the text transparent, it is the text and decorations in the
// shadow color moved by the shadow offset.
func TestTextShadowCastsDecorations(t *testing.T) {
	testutil.AssertNoLogs(t)
	const page = `<style>
		@page { size: 30px 20px }
		body { margin: 0; font-family: testfont; font-size: 6px; line-height: 2 }
		p { margin: 2px; text-decoration: underline overline line-through; text-decoration-color: currentcolor }
	</style>`
	testutil.AssertSameRenderings(t, 0,
		page+`<p style="color: transparent; text-shadow: 3px 4px red">a b`,
		page+`<p style="color: red; position: relative; left: 3px; top: 4px">a b`,
	)
	// The decorations are part of the shadow: without them it differs.
	testutil.AssertDifferentRenderings(t,
		page+`<p style="color: transparent; text-shadow: 3px 4px red">a b`,
		page+`<p style="color: red; position: relative; left: 3px; top: 4px; text-decoration: none">a b`,
	)
}

func TestTextShadowBlurIsDrawnSharpWithAWarning(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	page := fmt.Sprintf(textShadowPage, "6px 5px")
	testutil.AssertSameRenderings(t, 0,
		page+`<p style="text-shadow: 1px 1px 3px red">a</p><p style="text-shadow: 1px 1px 3px red">a`,
		page+`<p style="text-shadow: 1px 1px red">a</p><p style="text-shadow: 1px 1px red">a`,
	)
	var blur int
	for _, w := range logs.Warnings() {
		if strings.Contains(w, "blur") {
			blur++
		}
	}
	// One warning for the first rendering, not one per text box.
	if blur != 1 {
		t.Errorf("got %d blur warnings, want 1: %q", blur, logs.Warnings())
	}
}

func TestTextShadowIsAnArtifactWithEmptyText(t *testing.T) {
	testutil.AssertNoLogs(t)
	page := fmt.Sprintf(textShadowPage, "6px 5px")
	plain := rendertest.PDF(t, page+`<p>a`)
	shadowed := rendertest.PDF(t, page+`<p style="text-shadow: 1px 1px red, 2px 2px lime">a`)
	if bytes.Contains(plain, []byte("/Artifact")) {
		t.Errorf("text without shadow has an artifact")
	}
	// Both shadows of the box share one marked-content sequence.
	if n := bytes.Count(shadowed, []byte("/Artifact\nBMC\n/Span\n<</ActualText ()>>\nBDC")); n != 1 {
		t.Errorf("got %d shadow sequences, want 1", n)
	}
	if n := bytes.Count(shadowed, []byte(" TJ")); n != 3 {
		t.Errorf("got %d text showing operators, want 3", n)
	}
}

func TestTextShadowListIsCapped(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	var list []string
	for i := range 1000 {
		list = append(list, fmt.Sprintf("%dpx 0 red", i%3))
	}
	page := fmt.Sprintf(textShadowPage, "20px 5px")
	out := rendertest.PDF(t, page+`<p style="text-shadow: `+strings.Join(list, ", ")+`">a`)
	if n := bytes.Count(out, []byte(" TJ")); n != 33 {
		t.Errorf("got %d text showing operators, want 32 shadows and the text", n)
	}
	if w := logs.Warnings(); len(w) != 1 || !strings.Contains(w[0], "32") {
		t.Errorf("warnings = %q, want one about the cap", w)
	}
}

// Lengths are clamped when they are computed, so huge offsets put the
// shadow far off the page with finite numbers.
func TestTextShadowHugeOffsetsStayFinite(t *testing.T) {
	testutil.AssertNoLogs(t)
	page := fmt.Sprintf(textShadowPage, "6px 5px")
	far := page + `<p style="text-shadow: 1e35px 0 red, 0 -1e300px lime, 1px 1px red">a`
	out := rendertest.PDF(t, far)
	bad := regexp.MustCompile(`(?m)^[-+]?(\d*\.?\d+[eE][-+]?\d+|Inf|NaN)$`)
	for _, m := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(out, -1) {
		if content := m[1]; bytes.Contains(content, []byte("BT")) {
			if n := bad.Find(content); n != nil {
				t.Errorf("content holds %q", n)
			}
		}
	}
	testutil.AssertSameRenderings(t, 0, far, page+`<p style="text-shadow: 1px 1px red">a`)
}

// A long list of shadows inherited by thousands of text boxes draws a
// bounded number of shadows per box.
func TestTextShadowHostileListOnManyRuns(t *testing.T) {
	if testing.Short() {
		t.Skip("renders a large document")
	}
	logs := testutil.CaptureLogs(t)
	var list []string
	for i := range 5000 {
		list = append(list, fmt.Sprintf("%dpx %dpx 1px red", i%7, i%5))
	}
	html := `<style>@page { size: 200px } body { font-family: testfont; font-size: 2px; text-shadow: ` +
		strings.Join(list, ", ") + ` }</style><p>` + strings.Repeat("<span>ab</span> ", 3000)
	out := rendertest.PDF(t, html)
	// Each box draws its text and 32 shadows; the spaces between them, which
	// show nothing, draw no shadow.
	n, boxes := bytes.Count(out, []byte(" TJ")), 3000
	if n != boxes*33 {
		t.Errorf("got %d text showing operators for %d boxes, want %d", n, boxes, boxes*33)
	}
	if len(out) > 32<<20 {
		t.Errorf("document is %d bytes", len(out))
	}
	// The cap and the blur are each reported once.
	if w := logs.Warnings(); len(w) != 2 {
		t.Errorf("warnings = %q, want 2", w)
	}
}

// Offsets given by math functions that depend on the font size are drawn
// like the lengths they resolve to.
func TestTextShadowCalcOffsets(t *testing.T) {
	testutil.AssertNoLogs(t)
	page := fmt.Sprintf(textShadowPage, "6px 5px")
	testutil.AssertSameRenderings(t, 0,
		page+`<p style="text-shadow: calc(0.5em) calc(1em - 1px) red">a`,
		page+`<p style="text-shadow: 1px 1px red">a`,
	)
}

// A shadow repeats the line as it is drawn, with its ellipsis: it is the
// ellipsized text moved by the offset, not the whole text.
func TestTextShadowFollowsEllipsizedText(t *testing.T) {
	testutil.AssertNoLogs(t)
	const page = `<style>
		@page { size: 12px 8px }
		body { margin: 0; font-family: testfont; font-size: 2px; line-height: 4 }
		p { margin: 0; width: 7px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis }
	</style>`
	testutil.AssertSameRenderings(t, 0,
		page+`<p style="color: transparent; text-shadow: 1px 1px red">abcde`,
		page+`<p style="color: red; position: relative; left: 1px; top: 1px">abcde`,
	)
}

// List markers are text boxes outside a line: they cast their shadows too.
func TestTextShadowCastsFromListMarkers(t *testing.T) {
	testutil.AssertNoLogs(t)
	const page = `<style>
		@page { size: 12px 6px }
		body { margin: 0; font-family: testfont; font-size: 2px; line-height: 1 }
		ul { margin: 0 0 0 4px; padding: 0 }
		li { list-style-position: inside; list-style-type: disc }
	</style>`
	testutil.AssertSameRenderings(t, 0,
		page+`<ul style="color: transparent; text-shadow: 1px 1px red"><li>a`,
		page+`<ul style="color: red; position: relative; left: 1px; top: 1px"><li>a`,
	)
}
