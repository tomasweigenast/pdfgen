package layout

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// paginateInlineWithin lays out a document and fails the test when that takes
// longer than limit, which is far more than the layout needs.
func paginateInlineWithin(t *testing.T, limit time.Duration, source string) []*boxes.PageBox {
	t.Helper()
	done := make(chan []*boxes.PageBox, 1)
	go func() { done <- paginate(t, source) }()
	select {
	case pages := <-done:
		return pages
	case <-time.After(limit):
		t.Fatalf("layout takes more than %v", limit)
		return nil
	}
}

func TestNestedInlineBlocksThatWrapAreLaidOutOnce(t *testing.T) {
	noLogs(t)
	// From some depth on, each inline-block is too wide to follow the text
	// of its parent and moves to the next line.
	const depth = 32
	pages := paginateInlineWithin(t, 30*time.Second, `
		<style>
			@page { size: 200px 2000px }
			body { font: 10px/1 testfont; margin: 0 }
			span { display: inline-block }
		</style>`+strings.Repeat("<span>ab ab ", depth)+strings.Repeat("</span>", depth))
	if len(pages) != 1 {
		t.Errorf("got %d pages, want 1", len(pages))
	}
}

func TestNestedInlineBlocksAtTheEndOfPaddedInlineBoxes(t *testing.T) {
	noLogs(t)
	const depth = 32
	paginateInlineWithin(t, 30*time.Second, `
		<style>
			body { font: 10px/1 testfont }
			span { display: inline-block }
			i { padding-right: 1px }
		</style>`+strings.Repeat("<span><i>", depth)+"x"+strings.Repeat("</i></span>", depth))
}

func TestInlineBlockThatDoesNotFitMovesToTheNextLine(t *testing.T) {
	noLogs(t)
	doc := renderPage(t, `
		<style>
			@page { size: 100px }
			body { font: 10px/1 testfont; margin: 0 }
			span { display: inline-block; width: 60px }
		</style>
		<div>abcd <span>x</span> <span>y</span></div>`)
	div := kids(t, doc.body(t), 1)[0]
	lines := kids(t, div, 3)
	for i, want := range []float64{0, 10, 20} {
		if got := lines[i].Base().PositionY; got != want {
			t.Errorf("line %d at %g, want %g", i, got, want)
		}
	}
	for i, line := range lines[1:] {
		block := at(t, line, 0)
		if block.Kind() != boxes.KindInlineBlock || block.Base().PositionX != 0 {
			t.Errorf("line %d holds %s at %g, want an inline-block at 0", i+1, block.Kind(), block.Base().PositionX)
		}
	}
}

func TestDeeplyNestedInlineBlocksMeasureTheirContentOnce(t *testing.T) {
	noLogs(t)
	// Each inline-block shrinks to fit its content, which holds all the
	// inline-blocks inside it: measuring that content again at each level
	// is quadratic in the depth.
	const depth = 300
	text := strings.Repeat("ab ", 65)
	paginateInlineWithin(t, 40*time.Second, `
		<style>
			body { font: 10px/1 testfont }
			span { display: inline-block }
		</style>`+strings.Repeat("<span>"+text, depth)+strings.Repeat("</span>", depth))
}
