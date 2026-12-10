package layout

import (
	"math"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// inlineContainerFragments lays out source and returns the fragments of the
// inline-level containers of the given kind, failing on boxes with a
// position or a height that is not finite, and checks that each text is
// laid out once.
func inlineContainerFragments(t *testing.T, source string, kind boxes.Kind, texts ...string) []boxes.Box {
	t.Helper()
	pages, err := paginateWithin(t, 20*time.Second, source)
	if err != nil {
		t.Fatal(err)
	}
	var fragments []boxes.Box
	seen := map[string]int{}
	for _, page := range pages {
		for box := range boxes.Descendants(page, false) {
			b := box.Base()
			for _, v := range []float64{b.PositionX, b.PositionY, b.Height.V} {
				if math.IsInf(v, 0) || math.IsNaN(v) {
					t.Fatalf("%s box at (%v, %v) is %v high", box.Kind(), b.PositionX, b.PositionY, b.Height.V)
				}
			}
			if box.Kind() == kind {
				fragments = append(fragments, box)
			}
			if text, ok := box.(*boxes.TextBox); ok {
				seen[text.Text]++
			}
		}
	}
	for _, text := range texts {
		if seen[text] != 1 {
			t.Errorf("text %q laid out %d times, want 1", text, seen[text])
		}
	}
	return fragments
}

// A forced break inside an item of an inline-level grid splits the grid,
// and the next line resumes it after the break instead of starting it over
// on every line and page.
func TestInlineGridSplitByForcedBreakResumesOnNextLine(t *testing.T) {
	fragments := inlineContainerFragments(t, `<style>body { font: 8px testfont }</style>
	  <div style="display: inline-grid"><div>a<div style="break-before: page">b</div></div></div>c`,
		boxes.KindInlineGrid, "a", "b", "c")
	if len(fragments) != 2 {
		t.Fatalf("got %d fragments of the grid, want 2", len(fragments))
	}
	if first, second := fragments[0].Base(), fragments[1].Base(); second.PositionY <= first.PositionY {
		t.Errorf("second fragment at y=%v, want below the first at y=%v", second.PositionY, first.PositionY)
	}
}

func TestInlineFlexSplitByForcedBreakResumesOnNextLine(t *testing.T) {
	fragments := inlineContainerFragments(t, `<style>body { font: 8px testfont }</style>
	  <div style="display: inline-flex; flex-direction: column">
	    <div>a<div style="break-before: page">b</div></div></div>c`,
		boxes.KindInlineFlex, "a", "b", "c")
	if len(fragments) != 2 {
		t.Fatalf("got %d fragments of the flex container, want 2", len(fragments))
	}
}

// In a table cell, where nothing breaks the page, the lines that started
// the grid over never ended and took all the memory.
func TestInlineGridInTableCellSplitByForcedBreakEnds(t *testing.T) {
	inlineContainerFragments(t, `<style>body { font: 8px testfont }</style>
	  <table><tr style="display: inline-grid">
	    <td><div>a<div style="break-before: page">b</div></div></td></tr></table>`,
		boxes.KindInlineGrid, "a", "b")
}

// The rows of a grid that a forced break splits fill the rest of the page;
// an inline-level grid has no page bottom to reach and keeps the height of
// its content.
func TestInlineGridSplitByForcedBreakKeepsContentHeight(t *testing.T) {
	fragments := inlineContainerFragments(t, `<style>body { font: 8px testfont }</style>
	  <div style="display: inline-grid"><div>a<div style="break-before: page">b</div></div></div>`,
		boxes.KindInlineGrid)
	for _, fragment := range fragments {
		if h := fragment.Base().Height.V; h != 8 {
			t.Errorf("fragment is %v high, want the 8px of its line", h)
		}
	}
}
