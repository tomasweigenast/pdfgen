package layout_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

const footnoteStyle = `
	<style>
		@page { size: 9px 7px }
		div { font-family: testfont; font-size: 2px; line-height: 1 }
		span { float: footnote }
	</style>`

// textBox returns the text of a text box, failing the test for other boxes.
func textBox(t testing.TB, box boxes.Box) string {
	t.Helper()
	text, ok := box.(*boxes.TextBox)
	if !ok {
		t.Fatalf("%v is not a text box", box)
	}
	return text.Text
}

// firstText returns the text of the first child of a box, which must be a
// text box.
func firstText(t testing.TB, box boxes.Box) string {
	t.Helper()
	list := boxes.ChildrenOf(box)
	if len(list) == 0 {
		t.Fatalf("%v has no children", box)
	}
	return textBox(t, list[0])
}

func wantString(t testing.TB, name, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %q, want %q", name, got, want)
	}
}

func wantFloat(t testing.TB, name string, got, want float64) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

// treePosition returns the path, page index first, to the first box of the
// pages, in tree order, that matches.
func treePosition(pages []*boxes.PageBox, match func(boxes.Box) bool) []int {
	list := make([]boxes.Box, len(pages))
	for i, page := range pages {
		list[i] = page
	}
	return boxPosition(list, match)
}

func boxPosition(list []boxes.Box, match func(boxes.Box) bool) []int {
	for i, box := range list {
		if match(box) {
			return []int{i}
		}
		if position := boxPosition(boxes.ChildrenOf(box), match); position != nil {
			return append([]int{i}, position...)
		}
	}
	return nil
}

func isText(letter string) func(boxes.Box) bool {
	return func(box boxes.Box) bool {
		text, ok := box.(*boxes.TextBox)
		return ok && text.Text == letter
	}
}

// pageFootnoteArea returns the html box and the footnote area of a page.
func pageFootnoteArea(t testing.TB, page boxes.Box) (html, area boxes.Box) {
	t.Helper()
	list := children(t, page, 2)
	if _, ok := list[1].(*boxes.FootnoteAreaBox); !ok {
		t.Fatalf("second child of the page is %v, want a footnote area", list[1])
	}
	return list[0], list[1]
}

// wantSingleFootnote checks the marker and the text of the only line of the
// first footnote of a footnote area.
func wantSingleFootnote(t testing.TB, area boxes.Box, marker, text string) {
	t.Helper()
	line := boxes.ChildrenOf(boxes.ChildrenOf(area)[0])[0]
	list := children(t, line, 2)
	wantString(t, "footnote marker", firstText(t, list[0]), marker)
	wantString(t, "footnote text", textBox(t, list[1]), text)
}

func TestInlineFootnote(t *testing.T) {
	page := onlyPage(t, renderPages(t, footnoteStyle+`<div>abc<span>de</span></div>`))
	html, area := pageFootnoteArea(t, page)
	div := child(t, child(t, html))
	line := children(t, boxes.ChildrenOf(div)[0], 2)
	wantString(t, "div text", textBox(t, line[0]), "abc")
	wantString(t, "footnote call", firstText(t, line[1]), "1")
	wantFloat(t, "div text y", line[0].Base().PositionY, 0)
	wantSingleFootnote(t, area, "1.", "de")
	wantFloat(t, "footnote area y", area.Base().PositionY, 5)
}

func TestBlockFootnote(t *testing.T) {
	page := onlyPage(t, renderPages(t, `
		<style>
			@page { size: 9px 7px }
			div { font-family: testfont; font-size: 2px; line-height: 1 }
			div.footnote { float: footnote }
		</style>
		<div>abc<div class="footnote">de</div></div>`))
	html, area := pageFootnoteArea(t, page)
	div := child(t, child(t, html))
	line := children(t, boxes.ChildrenOf(div)[0], 2)
	wantString(t, "div text", textBox(t, line[0]), "abc")
	wantString(t, "footnote call", firstText(t, line[1]), "1")
	wantFloat(t, "div text y", line[0].Base().PositionY, 0)
	wantSingleFootnote(t, area, "1.", "de")
	wantFloat(t, "footnote area y", area.Base().PositionY, 5)
}

func TestLongFootnote(t *testing.T) {
	page := onlyPage(t, renderPages(t, footnoteStyle+`<div>abc<span>de f</span></div>`))
	html, area := pageFootnoteArea(t, page)
	div := child(t, child(t, html))
	line := children(t, boxes.ChildrenOf(div)[0], 2)
	wantString(t, "div text", textBox(t, line[0]), "abc")
	wantString(t, "footnote call", firstText(t, line[1]), "1")
	wantFloat(t, "div text y", line[0].Base().PositionY, 0)
	lines := children(t, boxes.ChildrenOf(area)[0], 2)
	first := children(t, lines[0], 2)
	second := boxes.ChildrenOf(lines[1])[0]
	wantString(t, "footnote marker", firstText(t, first[0]), "1.")
	wantString(t, "footnote first line", textBox(t, first[1]), "de")
	wantFloat(t, "footnote area y", area.Base().PositionY, 3)
	wantString(t, "footnote second line", textBox(t, second), "f")
	wantFloat(t, "footnote second line y", second.Base().PositionY, 5)
}

func TestFootnoteMarkerAfterPseudoElement(t *testing.T) {
	t.Skip("not supported: selectors are limited to one pseudo-element")
	page := onlyPage(t, renderPages(t, `
		<style>
			@page { size: 9px 7px }
			div { font-family: testfont; font-size: 2px; line-height: 1 }
			span { float: footnote }
			::footnote-marker::after { content: '|' }
		</style>
		<div>abc<span>de</span></div>`))
	_, area := pageFootnoteArea(t, page)
	line := boxes.ChildrenOf(boxes.ChildrenOf(area)[0])[0]
	marker := children(t, line, 2)[0]
	wantString(t, "footnote marker", firstText(t, marker), "1.|")
}

func TestSeveralFootnotes(t *testing.T) {
	pages := pagesOf(t, renderPages(t, footnoteStyle+
		`<div>abcd e<span>fg</span> hijk l<span>mn</span></div>`), 2)

	html1, area1 := pageFootnoteArea(t, pages[0])
	div1 := child(t, child(t, html1))
	lines := children(t, div1, 2)
	wantString(t, "page 1 line 1", firstText(t, lines[0]), "abcd")
	line2 := children(t, lines[1], 2)
	wantString(t, "page 1 line 2", textBox(t, line2[0]), "e")
	wantString(t, "page 1 footnote call", firstText(t, line2[1]), "1")
	wantSingleFootnote(t, area1, "1.", "fg")

	html2, area2 := pageFootnoteArea(t, pages[1])
	div2 := child(t, child(t, html2))
	lines = children(t, div2, 2)
	wantString(t, "page 2 line 1", firstText(t, lines[0]), "hijk")
	line2 = children(t, lines[1], 2)
	wantString(t, "page 2 line 2", textBox(t, line2[0]), "l")
	wantString(t, "page 2 footnote call", firstText(t, line2[1]), "2")
	wantSingleFootnote(t, area2, "2.", "mn")
}

func TestReportedFootnoteAloneOnNextPage(t *testing.T) {
	pages := pagesOf(t, renderPages(t, footnoteStyle+
		`<div>abc<span>f1</span> hij<span>f2</span></div>`), 2)

	html1, area1 := pageFootnoteArea(t, pages[0])
	div1 := child(t, child(t, html1))
	lines := children(t, div1, 2)
	line1 := children(t, lines[0], 2)
	wantString(t, "line 1", textBox(t, line1[0]), "abc")
	wantString(t, "call 1", firstText(t, line1[1]), "1")
	line2 := children(t, lines[1], 2)
	wantString(t, "line 2", textBox(t, line2[0]), "hij")
	wantString(t, "call 2", firstText(t, line2[1]), "2")
	wantSingleFootnote(t, area1, "1.", "f1")

	html2, area2 := pageFootnoteArea(t, pages[1])
	children(t, html2, 0)
	wantSingleFootnote(t, area2, "2.", "f2")
}

func TestReportedFootnoteWithFollowingText(t *testing.T) {
	pages := pagesOf(t, renderPages(t, footnoteStyle+
		`<div>abc<span>f1</span> hij<span>f2</span> wow</div>`), 2)

	html1, area1 := pageFootnoteArea(t, pages[0])
	div1 := child(t, child(t, html1))
	lines := children(t, div1, 2)
	line1 := children(t, lines[0], 2)
	wantString(t, "line 1", textBox(t, line1[0]), "abc")
	wantString(t, "call 1", firstText(t, line1[1]), "1")
	line2 := children(t, lines[1], 2)
	wantString(t, "line 2", textBox(t, line2[0]), "hij")
	wantString(t, "call 2", firstText(t, line2[1]), "2")
	wantSingleFootnote(t, area1, "1.", "f1")

	html2, area2 := pageFootnoteArea(t, pages[1])
	div2 := child(t, child(t, html2))
	wantString(t, "page 2 line", firstText(t, child(t, div2)), "wow")
	wantSingleFootnote(t, area2, "2.", "f2")
}

func TestReportedFootnoteKeepsLaterFootnotesTogether(t *testing.T) {
	pages := pagesOf(t, renderPages(t, `
		<style>
			@page { size: 9px 10px }
			div { font-family: testfont; font-size: 2px; line-height: 1 }
			span { float: footnote }
		</style>
		<div>
		  abc<span>1</span>
		  def<span>v long 2</span>
		  ghi<span>3</span>
		</div>`), 2)

	html1, area1 := pageFootnoteArea(t, pages[0])
	div1 := child(t, child(t, html1))
	lines := children(t, div1, 3)
	for i, want := range []string{"abc", "def", "ghi"} {
		wantString(t, fmt.Sprintf("line %d", i+1), firstText(t, lines[i]), want)
		call := boxes.ChildrenOf(lines[i])[1]
		wantString(t, fmt.Sprintf("call %d", i+1), firstText(t, call), fmt.Sprint(i+1))
	}
	footnote1 := child(t, area1)
	first := boxes.ChildrenOf(footnote1)[0]
	wantString(t, "footnote 1 marker", firstText(t, boxes.ChildrenOf(first)[0]), "1.")
	wantString(t, "footnote 1 text", textBox(t, boxes.ChildrenOf(first)[1]), "1")

	_, area2 := pageFootnoteArea(t, pages[1])
	notes := children(t, area2, 2)
	lines2 := boxes.ChildrenOf(notes[0])
	wantString(t, "footnote 2 marker", firstText(t, boxes.ChildrenOf(lines2[0])[0]), "2.")
	wantString(t, "footnote 2 line 1", textBox(t, boxes.ChildrenOf(lines2[0])[1]), "v")
	wantString(t, "footnote 2 line 2", firstText(t, lines2[1]), "long")
	wantString(t, "footnote 2 line 3", firstText(t, lines2[2]), "2")
	lines3 := boxes.ChildrenOf(notes[1])
	wantString(t, "footnote 3 marker", firstText(t, boxes.ChildrenOf(lines3[0])[0]), "3.")
	wantString(t, "footnote 3 text", textBox(t, boxes.ChildrenOf(lines3[0])[1]), "3")
}

func wantSortedPositions(t testing.TB, pages []*boxes.PageBox, letters string) {
	t.Helper()
	positions := make([][]int, len(letters))
	for i, letter := range letters {
		positions[i] = treePosition(pages, isText(string(letter)))
	}
	sorted := slices.Clone(positions)
	slices.SortStableFunc(sorted, slices.Compare)
	for i := range positions {
		if !slices.Equal(positions[i], sorted[i]) {
			t.Fatalf("positions %v are not in tree order", positions)
		}
	}
}

func TestReportedSequentialFootnotes(t *testing.T) {
	pages := renderPages(t, footnoteStyle+`
		<div>
			a<span>b</span><span>c</span><span>d</span><span>e</span>
		</div>`)
	wantSortedPositions(t, pages, "abcde")
}

func TestReportedSequentialFootnotesOnSecondLine(t *testing.T) {
	pages := renderPages(t, footnoteStyle+`
		<div>
			aaa a<span>b</span><span>c</span><span>d</span><span>e</span>
		</div>`)
	wantSortedPositions(t, pages, "abc")
}

func TestFootnoteReportedWithOrphans(t *testing.T) {
	pages := pagesOf(t, renderPages(t, `
	  <style>
		@page { size: 20px }
		body {
		  font-family: testfont; font-size: 2px; line-height: 1;
		  orphans: 2; widows: 2;
		}
		span { float: footnote }
	  </style>
	  <div>
		a<br>
		b<br>
		c<br>
		d<br>
		e
	  </div>
	  <div>
		f<span>1</span><span>2</span><span>3</span><span>4</span><br>
		g<br>
		h<br>
		i
	  </div>`), 2)
	html, area := pageFootnoteArea(t, pages[0])
	divs := children(t, child(t, html), 2)
	children(t, divs[0], 5)
	children(t, divs[1], 2)
	children(t, area, 3)
	html, area = pageFootnoteArea(t, pages[1])
	children(t, child(t, child(t, html)), 2)
	children(t, area, 1)
}

// orphanFootnoteStyle lays out 2px lines on 20px pages, 10 lines per page
// without footnotes, keeping at least two lines of a paragraph together at
// the end and at the start of a page.
const orphanFootnoteStyle = `
	  <style>
		@page { size: 20px }
		body { font-family: testfont; font-size: 2px; line-height: 1; orphans: 2; widows: 2 }
		span { float: footnote }
	  </style>`

// wantFootnotePages checks that each of the two pages holds a single div
// with the given number of lines and a footnote area with the given number
// of footnotes.
func wantFootnotePages(t *testing.T, pages []*boxes.PageBox, lines, footnotes [2]int) {
	t.Helper()
	for i, page := range pages {
		html, area := pageFootnoteArea(t, page)
		children(t, child(t, child(t, html)), lines[i])
		children(t, area, footnotes[i])
	}
}

func TestFootnoteOnCurrentLineKeptWithOrphans(t *testing.T) {
	pages := pagesOf(t, renderPages(t, orphanFootnoteStyle+`
	  <div>
		a<br>
		b<span>1</span><br>
		c<br>
		d<br>
		e<br>
		f<br>
		g<br>
		h
	  </div>
	  <div>
		i<br>
		j<span>2</span><br>
		k<br>
		l<br>
		m
	  </div>`), 2)
	wantFootnotePages(t, pages, [2]int{8, 5}, [2]int{1, 1})
}

func TestFootnoteOnPreviousLineKeptWithOrphans(t *testing.T) {
	pages := pagesOf(t, renderPages(t, orphanFootnoteStyle+`
	  <div>
		a<br>
		b<span>1</span><br>
		c<br>
		d<br>
		e<br>
		f<br>
		g
	  </div>
	  <div>
		i<span>2</span><br>
		j<br>
		k<br>
		l<br>
		m
	  </div>`), 2)
	wantFootnotePages(t, pages, [2]int{7, 5}, [2]int{1, 1})
}

func TestFootnotesOnPreviousAndCurrentLinesReportedWithOrphans(t *testing.T) {
	pages := pagesOf(t, renderPages(t, orphanFootnoteStyle+`
	  <div>
		a<br>
		b<span>1</span><br>
		c<br>
		d<br>
		e<br>
		f<br>
		g
	  </div>
	  <div>
		i<span>2</span><br>
		j<span>3</span><br>
		k<br>
		l<span>4</span><br>
		m
	  </div>`), 2)
	wantFootnotePages(t, pages, [2]int{7, 5}, [2]int{1, 3})
}

func TestFootnoteAreaAfterCall(t *testing.T) {
	for _, test := range []struct{ css, tail string }{
		{"p { break-inside: avoid }", "<br>e<br>f"},
		{"p { widows: 4 }", "<br>e<br>f"},
		{"p + p { break-before: avoid }", "</p><p>e<br>f"},
		{"p + p { break-before: avoid }", "<span>y</span><span>z</span></p><p>e"},
	} {
		t.Run(test.css+" "+test.tail, func(t *testing.T) {
			pages := renderPages(t, `
				<style>
					@page { size: 9px 10px; margin: 0 }
					body {
						font-family: testfont; font-size: 2px; line-height: 1;
						orphans: 2; widows: 2; margin: 0;
					}
					span { float: footnote }
					`+test.css+`
				</style>
				<div>a<br>b</div>
				<p>c<br>d<span>x</span>`+test.tail+`</p>`)
			call := treePosition(pages, func(box boxes.Box) bool {
				return box.Base().ElementTag == "span::footnote-call"
			})
			area := treePosition(pages, func(box boxes.Box) bool {
				_, ok := box.(*boxes.FootnoteAreaBox)
				return ok
			})
			if call == nil || area == nil || slices.Compare(call, area) >= 0 {
				t.Fatalf("footnote call at %v, footnote area at %v", call, area)
			}
		})
	}
}

func TestFootnoteDisplayInline(t *testing.T) {
	page := onlyPage(t, renderPages(t, `
		<style>
			@page { size: 9px 50px }
			div { font-family: testfont; font-size: 2px; line-height: 1 }
			span { float: footnote; footnote-display: inline }
		</style>
		<div>abc<span>d</span> fgh<span>i</span></div>`))
	html, area := pageFootnoteArea(t, page)
	div := child(t, child(t, html))
	lines := children(t, div, 2)
	line1 := children(t, lines[0], 2)
	line2 := children(t, lines[1], 2)
	wantString(t, "line 1", textBox(t, line1[0]), "abc")
	wantString(t, "line 2", textBox(t, line2[0]), "fgh")
	wantString(t, "call 1", firstText(t, line1[1]), "1")
	wantString(t, "call 2", firstText(t, line2[1]), "2")
	line := boxes.ChildrenOf(area)[0]
	notes := boxes.ChildrenOf(line)
	note1 := children(t, notes[0], 2)
	note2 := children(t, notes[1], 2)
	wantString(t, "marker 1", firstText(t, note1[0]), "1.")
	wantString(t, "footnote 1", textBox(t, note1[1]), "d")
	wantString(t, "marker 2", firstText(t, note2[0]), "2.")
	wantString(t, "footnote 2", textBox(t, note2[1]), "i")
}

func wantFootnoteLines(t testing.TB, area boxes.Box, lines ...string) {
	t.Helper()
	list := children(t, boxes.ChildrenOf(area)[0], len(lines))
	first := children(t, list[0], 2)
	wantString(t, "footnote marker", firstText(t, first[0]), "1.")
	wantString(t, "footnote line 1", textBox(t, first[1]), lines[0])
	for i := 1; i < len(lines); i++ {
		wantString(t, fmt.Sprintf("footnote line %d", i+1), firstText(t, list[i]), lines[i])
	}
}

func wantCallOnFirstPage(t testing.TB, page boxes.Box) {
	t.Helper()
	html := child(t, page)
	div := child(t, child(t, html))
	line := children(t, boxes.ChildrenOf(div)[0], 2)
	wantString(t, "div text", textBox(t, line[0]), "abc")
	wantString(t, "footnote call", firstText(t, line[1]), "1")
}

func TestFootnoteLongerThanSpaceLeft(t *testing.T) {
	pages := pagesOf(t, renderPages(t, footnoteStyle+
		`<div>abc<span>def ghi jkl</span></div>`), 2)
	wantCallOnFirstPage(t, pages[0])
	html2, area := pageFootnoteArea(t, pages[1])
	children(t, html2, 0)
	wantFootnoteLines(t, area, "def", "ghi", "jkl")
}

func TestFootnoteLongerThanPage(t *testing.T) {
	// The footnote overflows the page.
	pages := pagesOf(t, renderPages(t, footnoteStyle+
		`<div>abc<span>def ghi jkl mno</span></div>`), 2)
	wantCallOnFirstPage(t, pages[0])
	html2, area := pageFootnoteArea(t, pages[1])
	children(t, html2, 0)
	wantFootnoteLines(t, area, "def", "ghi", "jkl", "mno")
}

func TestFootnotePolicyLine(t *testing.T) {
	pages := pagesOf(t, renderPages(t, `
		<style>
			@page { size: 9px 9px }
			div {
				font-family: testfont; font-size: 2px; line-height: 1;
				orphans: 2; widows: 2;
			}
			span { float: footnote; footnote-policy: line }
		</style>
		<div>abc def ghi jkl<span>1</span></div>`), 2)
	html := child(t, pages[0])
	lines := children(t, child(t, child(t, html)), 2)
	wantString(t, "page 1 line 1", firstText(t, lines[0]), "abc")
	wantString(t, "page 1 line 2", firstText(t, lines[1]), "def")

	html, area := pageFootnoteArea(t, pages[1])
	lines = children(t, child(t, child(t, html)), 2)
	wantString(t, "page 2 line 1", firstText(t, lines[0]), "ghi")
	wantString(t, "page 2 line 2", firstText(t, lines[1]), "jkl")
	wantString(t, "call", firstText(t, boxes.ChildrenOf(lines[1])[1]), "1")
	wantSingleFootnote(t, area, "1.", "1")
}

func TestFootnotePolicyBlock(t *testing.T) {
	pages := pagesOf(t, renderPages(t, `
		<style>
			@page { size: 9px 9px }
			div { font-family: testfont; font-size: 2px; line-height: 1 }
			span { float: footnote; footnote-policy: block }
		</style>
		<div>abc</div><div>def ghi jkl<span>1</span></div>`), 2)
	html := child(t, pages[0])
	line := child(t, child(t, child(t, html)))
	wantString(t, "page 1 line", firstText(t, line), "abc")

	html, area := pageFootnoteArea(t, pages[1])
	lines := children(t, child(t, child(t, html)), 3)
	for i, want := range []string{"def", "ghi", "jkl"} {
		wantString(t, fmt.Sprintf("page 2 line %d", i+1), firstText(t, lines[i]), want)
	}
	wantString(t, "call", firstText(t, boxes.ChildrenOf(lines[2])[1]), "1")
	wantSingleFootnote(t, area, "1.", "1")
}

func TestFootnoteRepagination(t *testing.T) {
	page := onlyPage(t, renderPages(t, `
		<style>
			@page { size: 9px 7px }
			div { font-family: testfont; font-size: 2px; line-height: 1 }
			div::after { content: counter(pages) }
			span { float: footnote }
		</style>
		<div>ab<span>de</span></div>`))
	html, area := pageFootnoteArea(t, page)
	div := child(t, child(t, html))
	line := children(t, boxes.ChildrenOf(div)[0], 3)
	wantString(t, "div text", textBox(t, line[0]), "ab")
	wantString(t, "footnote call", firstText(t, line[1]), "1")
	wantFloat(t, "div text y", line[0].Base().PositionY, 0)
	wantString(t, "pages counter", firstText(t, line[2]), "1")
	wantSingleFootnote(t, area, "1.", "de")
	wantFloat(t, "footnote area y", area.Base().PositionY, 5)
}

func TestReportedFootnoteRepagination(t *testing.T) {
	pages := pagesOf(t, renderPages(t, `
		<style>
			@page { size: 5px }
			div { font-family: testfont; font-size: 2px; line-height: 1 }
			span { float: footnote }
			a::after { content: target-counter(attr(href), page) }
		</style>
		<div><a href="#i">a</a> bb<span>de</span> <i id="i">fg</i></div>`), 2)
	html := child(t, pages[0])
	lines := children(t, child(t, child(t, html)), 2)
	a := child(t, lines[0])
	wantString(t, "link text", firstText(t, a), "a")
	wantString(t, "target counter", firstText(t, boxes.ChildrenOf(a)[1]), "2")
	line2 := children(t, lines[1], 3)
	wantString(t, "line 2", textBox(t, line2[0]), "bb")
	wantString(t, "footnote call", firstText(t, line2[1]), "1")

	html, area := pageFootnoteArea(t, pages[1])
	line := child(t, child(t, child(t, html)))
	wantString(t, "page 2 text", firstText(t, child(t, line)), "fg")
	wantSingleFootnote(t, area, "1.", "de")
	wantFloat(t, "footnote area y", area.Base().PositionY, 3)
}

func TestFootnoteMaxHeight(t *testing.T) {
	pages := pagesOf(t, renderPages(t, `
	  <style>
		@page {
			size: 12px 6px;
			@footnote { margin-left: 1px; max-height: 4px }
		}
		div { font-family: testfont; font-size: 2px; line-height: 1 }
		div.footnote { float: footnote }
	  </style>
	  <div>ab<div class="footnote">c</div><div class="footnote">d</div>
	  <div class="footnote">e</div></div>
	  <div>fg</div>`), 2)
	html1, area1 := pageFootnoteArea(t, pages[0])
	div := child(t, child(t, html1))
	line := children(t, boxes.ChildrenOf(div)[0], 5)
	wantString(t, "div text", textBox(t, line[0]), "ab")
	wantString(t, "call 1", firstText(t, line[1]), "1")
	wantString(t, "call 2", firstText(t, line[2]), "2")
	wantString(t, "space", textBox(t, line[3]), " ")
	wantString(t, "call 3", firstText(t, line[4]), "3")
	notes := children(t, area1, 2)
	for i, want := range []string{"c", "d"} {
		note := children(t, child(t, notes[i]), 2)
		wantString(t, "marker", firstText(t, note[0]), fmt.Sprintf("%d.", i+1))
		wantString(t, "footnote", textBox(t, note[1]), want)
	}

	html2, area2 := pageFootnoteArea(t, pages[1])
	div2 := child(t, child(t, html2))
	wantString(t, "page 2 text", textBox(t, child(t, boxes.ChildrenOf(div2)[0])), "fg")
	note := children(t, child(t, boxes.ChildrenOf(area2)[0]), 2)
	wantString(t, "marker 3", firstText(t, note[0]), "3.")
	wantString(t, "footnote 3", textBox(t, note[1]), "e")
}

// tableBodyOf returns the only table body of the only table of a page.
func tableBodyOf(t testing.TB, html boxes.Box) boxes.Box {
	t.Helper()
	wrapper := child(t, child(t, html))
	return child(t, child(t, wrapper))
}

func wantCellText(t testing.TB, row boxes.Box, want string, n int) []boxes.Box {
	t.Helper()
	line := child(t, child(t, row))
	list := children(t, line, n)
	wantString(t, "cell text", textBox(t, list[0]), want)
	return list
}

func wantTableFootnote(t testing.TB, area boxes.Box) {
	t.Helper()
	note := child(t, area)
	list := children(t, child(t, note), 2)
	wantString(t, "footnote", textBox(t, list[1]), "f")
}

func TestFootnoteInAbortedTableRow(t *testing.T) {
	pages := pagesOf(t, boxtest.RenderPages(t, `
	  <style>
		@page {size: 10px 35px}
		body {font-family: testfont; font-size: 2px}
		tr {height: 10px}
		.footnote {float: footnote}
	  </style>
	  <table><tbody>
		<tr><td>abc</td></tr>
		<tr><td>abc</td></tr>
		<tr><td>abc</td></tr>
		<tr><td>def<div class="footnote">f</div></td></tr>
	  </tbody></table>
	`), 2)
	html := child(t, pages[0])
	for _, row := range boxes.ChildrenOf(tableBodyOf(t, html)) {
		wantCellText(t, row, "abc", 1)
	}
	html, area := pageFootnoteArea(t, pages[1])
	row := child(t, tableBodyOf(t, html))
	wantCellText(t, row, "def", 2)
	wantTableFootnote(t, area)
}

func TestFootnoteInAbortedTableGroup(t *testing.T) {
	pages := pagesOf(t, boxtest.RenderPages(t, `
	  <style>
		@page {size: 10px 35px}
		body {font-family: testfont; font-size: 2px}
		tr {height: 10px}
		tbody {break-inside: avoid}
		.footnote {float: footnote}
	  </style>
	  <table>
		<tbody>
		  <tr><td>abc</td></tr>
		  <tr><td>abc</td></tr>
		</tbody>
		<tbody>
		  <tr><td>def<div class="footnote">f</div></td></tr>
		  <tr><td>ghi</td></tr>
		</tbody>
	  </table>
	`), 2)
	html := child(t, pages[0])
	for _, row := range boxes.ChildrenOf(tableBodyOf(t, html)) {
		wantCellText(t, row, "abc", 1)
	}
	html, area := pageFootnoteArea(t, pages[1])
	rows := children(t, tableBodyOf(t, html), 2)
	wantCellText(t, rows[0], "def", 2)
	wantCellText(t, rows[1], "ghi", 1)
	wantTableFootnote(t, area)
}

func TestFootnoteBottomMargin(t *testing.T) {
	page := onlyPage(t, renderPages(t, `
		<style>
			@page { size: 9px 7px }
			div { font-family: testfont; font-size: 2px; line-height: 1 }
			span { float: footnote; margin-bottom: 1px }
		</style>
		<div>abc<span>de</span></div>`))
	html, area := pageFootnoteArea(t, page)
	div := child(t, child(t, html))
	line := children(t, boxes.ChildrenOf(div)[0], 2)
	wantString(t, "div text", textBox(t, line[0]), "abc")
	wantString(t, "footnote call", firstText(t, line[1]), "1")
	wantFloat(t, "div text y", line[0].Base().PositionY, 0)
	wantSingleFootnote(t, area, "1.", "de")
	wantFloat(t, "footnote area y", area.Base().PositionY, 5)
}

const footnoteColumnsStyle = `
	<style>
		@page { size: 9px }
		html { font: 2px/1 testfont }
		div { columns: 2 }
		span { float: footnote }
	</style>`

func TestFootnotesInColumnsConvergeAtTheEnd(t *testing.T) {
	pages := pagesOf(t, renderPages(t, footnoteColumnsStyle+`
		<div>
			a<span>1</span>
			b<span>2</span>
			c
			d<span>3</span>
		</div>
		<p>e</p>`), 2)

	html, area := pageFootnoteArea(t, pages[0])
	columns := children(t, child(t, child(t, html)), 2)
	wantFloat(t, "column 1 height", columns[0].Base().Height.V, 4)
	wantFloat(t, "column 2 height", columns[1].Base().Height.V, 4)
	wantFloat(t, "page 1 footnote area height", area.Base().Height.V, 4)

	html, area = pageFootnoteArea(t, pages[1])
	p := child(t, child(t, html))
	wantFloat(t, "p height", p.Base().Height.V, 2)
	wantFloat(t, "page 2 footnote area height", area.Base().Height.V, 2)
}

func TestFootnotesInColumnsConverge(t *testing.T) {
	pages := pagesOf(t, renderPages(t, footnoteColumnsStyle+`
		<div>
			a<span>1</span>
			b<span>2</span>
			c
			d<span>3</span>
			e
			f
		</div>
		<p>g</p>`), 2)

	html, area := pageFootnoteArea(t, pages[0])
	columns := children(t, child(t, child(t, html)), 2)
	wantFloat(t, "column 1 height", columns[0].Base().Height.V, 4)
	wantFloat(t, "column 2 height", columns[1].Base().Height.V, 4)
	wantFloat(t, "page 1 footnote area height", area.Base().Height.V, 4)

	html, area = pageFootnoteArea(t, pages[1])
	list := children(t, child(t, html), 2)
	columns = children(t, list[0], 2)
	wantFloat(t, "column 1 height", columns[0].Base().Height.V, 2)
	wantFloat(t, "column 2 height", columns[1].Base().Height.V, 2)
	wantFloat(t, "p height", list[1].Base().Height.V, 2)
	wantFloat(t, "page 2 footnote area height", area.Base().Height.V, 2)
}

// The footnotes of a grid in columns are reported, then laid out again when
// the lines that call them are removed: fewer footnotes may be left reported
// than were reported for the line.
func TestFootnotesReportedThenRemovedInGridInColumns(t *testing.T) {
	pages := pagesOf(t, renderPages(t, `
      <style>
        @page { size: 437px 242px; margin: 5px; @footnote { border-top: 1px solid } }
        body { margin: 0; font: 10px/1.2 testfont }
        span { float: footnote }
        .columns { columns: 3; height: 120px }
      </style>
      <div class="columns">
        <div class="columns"></div>
        <div style="display: grid; grid-template-columns: 1fr 1fr">
          <p><span></span> lorem ccc lorem a dolor bb</p>
          <p><span></span></p>
        </div>
      </div>`), 1)
	_, area := pageFootnoteArea(t, pages[0])
	children(t, area, 2)
	wantFloat(t, "footnote area height", area.Base().Height.V, 24)
	wantFloat(t, "footnote area y", area.Base().PositionY, 212)
}

// When the footnote area is higher than its height before the columns even
// without footnotes, reporting footnotes stops when there are none left.
func TestColumnFootnotesReportedUntilNoneLeft(t *testing.T) {
	pages := renderPages(t, `
      <style>
        @page { size: 397px 246px; margin: 5px; @footnote { border-top: 1px solid } }
        body { margin: 0; font: 10px/1.2 testfont }
      </style>
      dolor amet ccc bb ipsum a a amet lorem dolor
      <div style="columns: 3; height: 120px"><table style="border-collapse: collapse; border: 1px solid">
          <thead><th>h</th></thead>
          <td>sit ccc amet ipsum dolor a ipsum dolor amet lorem amet ipsum</td>
          <tr>ipsum a bb amet sitlorem lorem ipsum</tr>
          <td>dolor lorem sit dolor ccc ipsum sit a dolor bb a a</td>
          <tr>bb amet lorem dolor bb ccc bb bbamet sit amet a ccclorem bb dolor</tr>
          <td>a ccc a bb sit bb bb ipsum ccc sit ipsum</td>
          <tr>dolor bb sit dolor lorem<td></td><td>amet sit a lorem dolor</td></tr>
        </table>amet lorem dolor sit ccc lorem bb ipsum ccc<span style="float: footnote"></span></div>`)
	_, area := pageFootnoteArea(t, pages[len(pages)-1])
	children(t, area, 1)
}
