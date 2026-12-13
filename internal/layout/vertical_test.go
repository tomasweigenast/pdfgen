package layout_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// verticalBody lays out a document whose root has the writing mode, in pages
// of 100×50px without margins, and returns its pages and the body of the
// first one.
func verticalBody(t *testing.T, mode, css, body string) ([]*boxes.PageBox, boxes.Box) {
	t.Helper()
	pages := boxtest.RenderPages(t, `<style>
		@page { size: 100px 50px; margin: 0 }
		html { writing-mode: `+mode+` }
		body { margin: 0; font: 10px/1 testfont }
		`+css+`</style><body>`+body)
	if len(pages) == 0 {
		t.Fatal("no page")
	}
	html := pages[0].Children[0]
	return pages, boxes.ChildrenOf(html)[0]
}

type rect struct{ x, y, w, h float64 }

func borderRect(b boxes.Box) rect {
	return rect{b.BorderBoxX(), b.BorderBoxY(), b.BorderWidth(), b.BorderHeight()}
}

func TestVerticalBlocksStackAlongTheBlockAxis(t *testing.T) {
	tests := []struct {
		mode   string
		first  rect
		second rect
		body   rect
	}{
		// The block axis goes right to left, and the inline axis down.
		{"vertical-rl", rect{90, 0, 10, 20}, rect{65, 3, 20, 30}, rect{65, 0, 35, 50}},
		{"vertical-lr", rect{0, 0, 10, 20}, rect{15, 3, 20, 30}, rect{0, 0, 35, 50}},
	}
	for _, test := range tests {
		t.Run(test.mode, func(t *testing.T) {
			testutil.AssertNoLogs(t)
			_, body := verticalBody(t, test.mode, "div { width: 10px; height: 20px }",
				`<div></div><div style="width: 20px; height: 30px; margin-block-start: 5px; margin-inline-start: 3px"></div>`)
			divs := boxes.ChildrenOf(body)
			if len(divs) != 2 {
				t.Fatalf("got %d children, want 2", len(divs))
			}
			for i, want := range []rect{test.first, test.second} {
				if got := borderRect(divs[i]); got != want {
					t.Errorf("div %d: border box %+v, want %+v", i, got, want)
				}
			}
			// The body fills the inline axis, and its block size is the
			// one of its content.
			if got := borderRect(body); got != test.body {
				t.Errorf("body: border box %+v, want %+v", got, test.body)
			}
		})
	}
}

// Margins, borders and paddings are physical once laid out: the block start
// is on the right in vertical-rl and on the left in vertical-lr, and the
// inline start on the top.
func TestVerticalBoxSidesArePhysical(t *testing.T) {
	css := `div { margin: 1px 2px 3px 4px; padding: 5px 6px 7px 8px;
		border-style: solid; border-width: 1px 2px 3px 4px }`
	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		_, body := verticalBody(t, mode, css, `<div></div>`)
		d := boxes.ChildrenOf(body)[0].Base()
		got := [12]float64{d.MarginTop.V, d.MarginRight.V, d.MarginBottom.V, d.MarginLeft.V,
			d.PaddingTop, d.PaddingRight, d.PaddingBottom, d.PaddingLeft,
			d.BorderTopWidth, d.BorderRightWidth, d.BorderBottomWidth, d.BorderLeftWidth}
		if want := [12]float64{1, 2, 3, 4, 5, 6, 7, 8, 1, 2, 3, 4}; got != want {
			t.Errorf("%s: sides %v, want %v", mode, got, want)
		}
		// The div fills the inline axis, minus its margins, borders and
		// paddings, and is as wide as its content.
		if d.Height.V != 50-1-3-5-7-1-3 || d.Width.V != 0 {
			t.Errorf("%s: content box %g×%g, want 0×30", mode, d.Width.V, d.Height.V)
		}
		// The block start margin edge is the one of the page.
		x := 100 - 2 - 2 - 6
		if mode == "vertical-lr" {
			x = 4 + 4 + 8
		}
		if d.ContentBoxX() != float64(x) || d.ContentBoxY() != 1+1+5 {
			t.Errorf("%s: content box at %g,%g, want %d,7", mode, d.ContentBoxX(), d.ContentBoxY(), x)
		}
	}
}

// The lines of text are vertical: their text boxes are as wide as the line
// and as high as the text.
func TestVerticalLinesOfText(t *testing.T) {
	for _, test := range []struct {
		mode   string
		firstX float64
		nextX  float64
	}{
		{"vertical-rl", 90, 80},
		{"vertical-lr", 0, 10},
	} {
		_, body := verticalBody(t, test.mode, "", `<p>abcd efgh</p>`)
		lines := boxes.ChildrenOf(boxes.ChildrenOf(body)[0])
		if len(lines) != 2 {
			t.Fatalf("%s: got %d lines, want 2", test.mode, len(lines))
		}
		for i, x := range []float64{test.firstX, test.nextX} {
			text := boxes.ChildrenOf(lines[i])[0]
			got := rect{text.Base().PositionX, text.Base().PositionY, text.MarginWidth(), text.MarginHeight()}
			if want := (rect{x, 0, 10, 40}); got != want {
				t.Errorf("%s: line %d text %+v, want %+v", test.mode, i, got, want)
			}
			if lines[i].Base().PositionX != x || lines[i].MarginWidth() != 10 {
				t.Errorf("%s: line %d at x %g, %g wide", test.mode, i, lines[i].Base().PositionX, lines[i].MarginWidth())
			}
		}
	}
}

func TestVerticalTextAlign(t *testing.T) {
	for align, y := range map[string]float64{"start": 0, "center": 15, "end": 30, "left": 0, "right": 30} {
		_, body := verticalBody(t, "vertical-rl", "p { text-align: "+align+" }", `<p>ab</p>`)
		text := boxes.ChildrenOf(boxes.ChildrenOf(boxes.ChildrenOf(body)[0])[0])[0]
		if got := text.Base().PositionY; got != y {
			t.Errorf("text-align: %s: text at y %g, want %g", align, got, y)
		}
	}
}

// Images keep their size, and their middle is on the central baseline.
func TestVerticalImage(t *testing.T) {
	_, body := verticalBody(t, "vertical-rl", "img { width: 8px; height: 4px }", `<p><img src="pattern.png"></p>`)
	line := boxes.ChildrenOf(boxes.ChildrenOf(body)[0])[0]
	img := boxes.ChildrenOf(line)[0]
	if got := borderRect(img); got != (rect{91, 0, 8, 4}) {
		t.Errorf("image %+v, want {91 0 8 4}", got)
	}
	if got := line.MarginWidth(); got != 10 {
		t.Errorf("line is %g thick, want 10", got)
	}
	// Images without a size turn their natural size too.
	_, body = verticalBody(t, "vertical-lr", "", `<p><img src="pattern.png" style="height: 8px"></p>`)
	img = boxes.ChildrenOf(boxes.ChildrenOf(boxes.ChildrenOf(body)[0])[0])[0]
	if got := img.BorderWidth(); got != 8 {
		t.Errorf("image with a ratio is %g wide, want 8", got)
	}
}

// The pages are filled along the block axis, each from its block start.
func TestVerticalPagination(t *testing.T) {
	for _, test := range []struct {
		mode  string
		first float64
	}{{"vertical-rl", 80}, {"vertical-lr", 0}} {
		pages, _ := verticalBody(t, test.mode, "div { width: 20px }", strings.Repeat("<div></div>", 7))
		if len(pages) != 2 {
			t.Fatalf("%s: got %d pages, want 2", test.mode, len(pages))
		}
		var counts []int
		for i, page := range pages {
			body := boxes.ChildrenOf(page.Children[0])[0]
			divs := boxes.ChildrenOf(body)
			counts = append(counts, len(divs))
			if got := divs[0].Base().PositionX; got != test.first {
				t.Errorf("%s: page %d starts at x %g, want %g", test.mode, i+1, got, test.first)
			}
			if page.Width.V != 100 || page.Height.V != 50 {
				t.Errorf("%s: page %d is %g×%g", test.mode, i+1, page.Width.V, page.Height.V)
			}
		}
		if fmt.Sprint(counts) != "[5 2]" {
			t.Errorf("%s: divs on the pages %v, want [5 2]", test.mode, counts)
		}
	}
}

// Tables, flex containers and floats are laid out horizontally, as images.
func TestVerticalIslandsAreReplaced(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	_, body := verticalBody(t, "vertical-rl", "td { padding: 0 }",
		`<table style="border-spacing: 0"><tr><td><div style="width: 12px; height: 7px"></div></td></tr></table>`)
	island := boxes.ChildrenOf(body)[0]
	if island.Kind() != boxes.KindBlockReplaced {
		t.Fatalf("table is a %s box, want a block replaced box", island.Kind())
	}
	// The width of the image is the width of the table, its height the
	// height of the table.
	if got := borderRect(island); got != (rect{88, 0, 12, 7}) {
		t.Errorf("table image %+v, want {88 0 12 7}", got)
	}
	if !strings.Contains(strings.Join(logs.Warnings(), "\n"), "laid out horizontally in a vertical document") {
		t.Errorf("no warning in %q", logs.Warnings())
	}
}

func TestVerticalRunningElementsStayInTheMargins(t *testing.T) {
	pages, body := verticalBody(t, "vertical-rl", `@page { margin: 10px; @top-center { content: element(h) } }
		.h { position: running(h) }`, `<div class=h>ab</div><p>cd</p>`)
	if n := len(boxes.ChildrenOf(body)); n != 1 {
		t.Errorf("body has %d children, want the paragraph only", n)
	}
	var found bool
	for _, child := range pages[0].Children {
		if m, ok := child.(*boxes.MarginBox); ok && m.AtKeyword == "@top-center" {
			found = true
			// The margin box is horizontal, at the top of the page.
			if m.Base().PositionY != 0 || m.MarginHeight() != 10 {
				t.Errorf("margin box at y %g, %g high", m.Base().PositionY, m.MarginHeight())
			}
		}
	}
	if !found {
		t.Error("no @top-center margin box")
	}
}

// The text of the first line is indented down the inline axis, and the
// lines after it are not.
func TestVerticalTextIndent(t *testing.T) {
	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		_, body := verticalBody(t, mode, "p { text-indent: 12px }", `<p>abcd efgh</p>`)
		lines := boxes.ChildrenOf(boxes.ChildrenOf(body)[0])
		if len(lines) != 2 {
			t.Fatalf("%s: got %d lines, want 2", mode, len(lines))
		}
		for i, want := range []float64{12, 0} {
			text := boxes.ChildrenOf(lines[i])[0]
			if got := text.Base().PositionY; got != want {
				t.Errorf("%s: line %d starts at y %g, want %g", mode, i+1, got, want)
			}
		}
	}
}

// An inline-block keeps its physical size and sits in the line, before and
// after the text around it.
func TestVerticalInlineBlock(t *testing.T) {
	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		_, body := verticalBody(t, mode,
			"span { display: inline-block; width: 6px; height: 8px }", `<p>a<span></span>b</p>`)
		line := boxes.ChildrenOf(boxes.ChildrenOf(body)[0])[0]
		var span boxes.Box
		var texts []boxes.Box
		for _, child := range boxes.ChildrenOf(line) {
			if child.Kind() == boxes.KindInlineBlock {
				span = child
			} else if child.Kind() == boxes.KindText {
				texts = append(texts, child)
			}
		}
		if span == nil || len(texts) != 2 {
			t.Fatalf("%s: got inline-block %v and %d texts", mode, span != nil, len(texts))
		}
		if got := [2]float64{span.Base().Width.V, span.Base().Height.V}; got != [2]float64{6, 8} {
			t.Errorf("%s: inline-block is %g×%g, want 6×8", mode, got[0], got[1])
		}
		lb, sb := line.Base(), span.Base()
		if sb.PositionX < lb.PositionX || sb.PositionX+sb.MarginWidth() > lb.PositionX+lb.MarginWidth() {
			t.Errorf("%s: inline-block at %g spans %g, line at %g is %g wide",
				mode, sb.PositionX, sb.PositionX+sb.MarginWidth(), lb.PositionX, lb.MarginWidth())
		}
		if !(texts[0].Base().PositionY < sb.PositionY && sb.PositionY < texts[1].Base().PositionY) {
			t.Errorf("%s: inline-block at y %g between texts at y %g and %g",
				mode, sb.PositionY, texts[0].Base().PositionY, texts[1].Base().PositionY)
		}
	}
}

// Percentages of the physical width and height of a vertical document are
// those of its block and inline sizes.
func TestVerticalPercentageSizes(t *testing.T) {
	for _, test := range []struct {
		mode string
		x    float64
	}{
		{"vertical-rl", 60},
		{"vertical-lr", 0},
	} {
		// The body is 80px wide and the page 100px wide and 50px high.
		_, body := verticalBody(t, test.mode,
			"body { width: 80px } div { width: 50%; height: 25% }", `<div></div>`)
		d := boxes.ChildrenOf(body)[0].Base()
		if got := [3]float64{d.Width.V, d.Height.V, d.PositionX}; got != [3]float64{40, 12.5, test.x} {
			t.Errorf("%s: div is %g×%g at x %g, want 40×12.5 at x %g",
				test.mode, got[0], got[1], got[2], test.x)
		}
	}
}

// In vertical writing modes, physical and logical declarations set the same
// geometry, which depends on the writing mode and the direction.
func TestVerticalLogicalPropertiesGiveTheSameGeometry(t *testing.T) {
	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		blockStart, blockEnd := "right", "left"
		topLeft, topRight := "border-end-start-radius", "border-start-start-radius"
		if mode == "vertical-lr" {
			blockStart, blockEnd = "left", "right"
			topLeft, topRight = "border-start-start-radius", "border-end-start-radius"
		}
		documents := [][]string{
			{`<div style="margin-top: 2px">`, `<div style="margin-inline-start: 2px">`},
			{`<div style="margin-bottom: 2px">`, `<div style="margin-inline-end: 2px">`},
			{fmt.Sprintf(`<div style="margin-%s: 2px">`, blockStart), `<div style="margin-block-start: 2px">`},
			{fmt.Sprintf(`<div style="margin-%s: 2px">`, blockEnd), `<div style="margin-block-end: 2px">`},
			{`<div style="padding-top: 2px; padding-bottom: 3px">`,
				`<div style="padding-inline-start: 2px; padding-inline-end: 3px">`},
			{fmt.Sprintf(`<div style="padding-%s: 2px; padding-%s: 3px">`, blockStart, blockEnd),
				`<div style="padding-block-start: 2px; padding-block-end: 3px">`},
			{`<div style="border-top: 2px solid">`, `<div style="border-inline-start: 2px solid">`},
			{fmt.Sprintf(`<div style="border-%s: 2px solid">`, blockStart),
				`<div style="border-block-start: 2px solid">`},
			{`<div style="width: 9px">`, `<div style="block-size: 9px">`},
			{`<div style="height: 13px">`, `<div style="inline-size: 13px">`},
			{`<div style="min-width: 9px; max-height: 13px">`,
				`<div style="min-block-size: 9px; max-inline-size: 13px">`},
			{`<div style="border-top-left-radius: 3px">`,
				fmt.Sprintf(`<div style="%s: 3px">`, topLeft)},
			{`<div style="border-top-right-radius: 3px">`,
				fmt.Sprintf(`<div style="%s: 3px">`, topRight)},
			{`<div style="direction: rtl; margin-top: 2px">`,
				`<div style="direction: rtl; margin-inline-end: 2px">`},
		}
		base := `<style>
			@page { size: 40px 60px; margin: 0 }
			html { writing-mode: ` + mode + ` }
			body { margin: 0; font: 4px testfont }
			div { background: pink; background-clip: padding-box; width: 7px; height: 11px }
		</style>`
		for i, group := range documents {
			t.Run(mode+"/"+fmt.Sprint(i+1), func(t *testing.T) {
				var want string
				for j, document := range group {
					got := divGeometry(onlyPage(t, renderPages(t, base+document)))
					if j == 0 {
						want = got
						continue
					}
					if got != want {
						t.Errorf("document %d differs from the first:\n%s\nwant:\n%s\n%s",
							j+1, got, want, document)
					}
				}
			})
		}
	}
}

// A block split between pages loses its decoration at the block ends of
// each fragment: the right and left sides of a vertical box.
func TestVerticalSplitDecorationIsOnTheBlockSides(t *testing.T) {
	body := `<div>` + strings.Repeat("<p>a</p>", 20) + `</div>`
	for _, test := range []struct {
		mode string
		// The left and right border widths of each fragment.
		left, right [3]float64
	}{
		{"vertical-rl", [3]float64{0, 0, 2}, [3]float64{2, 0, 0}},
		{"vertical-lr", [3]float64{2, 0, 0}, [3]float64{0, 0, 2}},
	} {
		pages, _ := verticalBody(t, test.mode,
			`div { border: 2px solid; width: 250px } p { margin: 0; height: 20px }`, body)
		if len(pages) != 3 {
			t.Fatalf("%s: got %d pages, want 3", test.mode, len(pages))
		}
		for i, page := range pages {
			div := boxes.ChildrenOf(boxes.ChildrenOf(page.Children[0])[0])[0].Base()
			if div.BorderTopWidth != 2 || div.BorderBottomWidth != 2 {
				t.Errorf("%s: fragment %d inline borders %g and %g, want 2",
					test.mode, i+1, div.BorderTopWidth, div.BorderBottomWidth)
			}
			if div.BorderLeftWidth != test.left[i] || div.BorderRightWidth != test.right[i] {
				t.Errorf("%s: fragment %d borders left %g right %g, want %g and %g",
					test.mode, i+1, div.BorderLeftWidth, div.BorderRightWidth, test.left[i], test.right[i])
			}
		}
	}
}

// A vertical document is laid out from many boxes and islands in the time
// and memory of a horizontal one.
func TestVerticalHostileDocument(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	var b strings.Builder
	for i := range 400 {
		fmt.Fprintf(&b, "<p>ab cd <span style='display: inline-table'>t%d</span> ef</p><table><tr><td>%d</table>", i, i)
	}
	pages, _ := verticalBody(t, "vertical-rl", "", b.String())
	if len(pages) < 10 {
		t.Errorf("got %d pages", len(pages))
	}
	if n := len(logs.Warnings()); n != 1 {
		t.Errorf("got %d warnings, want 1: %q", n, logs.Warnings())
	}
}
