package layout_test

import (
	"slices"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
)

func TestTextShadowPreservesLineLayoutAcrossPages(t *testing.T) {
	const source = `<style>
		@page { size: 25px 20px; margin: 0 }
		body, p { margin: 0 }
		p { font: 10px/1 testfont; orphans: 1; widows: 1 }
	</style>`
	const text = `<span>ab cd ef gh ij</span></p>`
	plain := pagesOf(t, renderPages(t, source+`<p>`+text), 3)
	shadowed := pagesOf(t, renderPages(t, source+`<p style="text-shadow: calc(2em + 1px) -15px red">`+text), 3)

	type fragment struct {
		text          string
		x, y          float64
		width, height float64
	}
	fragments := func(page *boxes.PageBox, wantShadow bool) []fragment {
		var runs []fragment
		for box := range boxes.Descendants(page, false) {
			run, ok := box.(*boxes.TextBox)
			if !ok {
				continue
			}
			runs = append(runs, fragment{run.Text, run.PositionX, run.PositionY, run.Width.V, run.Height.V})
			if wantShadow {
				shadows := run.Style.TextShadow()
				if len(shadows) != 1 || shadows[0].X != props.Px(21) || shadows[0].Y != props.Px(-15) {
					t.Errorf("text fragment %q has shadow %+v, want offset (21px, -15px)", run.Text, shadows)
				}
			}
		}
		return runs
	}
	for i, page := range shadowed {
		want, got := fragments(plain[i], false), fragments(page, true)
		if len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("page %d fragments = %+v, want plain fragments %+v", i+1, got, want)
		}
	}
}
