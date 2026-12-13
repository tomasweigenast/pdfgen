package layout

import "testing"

// Implicit tracks before the explicit grid take the sizes of grid-auto-rows
// and grid-auto-columns backwards, so the track next to the explicit grid has
// the last size (CSS Grid 1 §7.6).
func TestGridImplicitTracksBeforeTheExplicitGrid(t *testing.T) {
	noLogs(t)
	_, article := gridPage(t, `
      <style>
        article {
          display: grid;
          grid-template-rows: 5px;
          grid-template-columns: 4px;
          grid-auto-rows: 10px 20px 30px;
          grid-auto-columns: 1px 2px 3px;
          font: 2px / 1 testfont;
        }
      </style>
      <article>
        <div style="grid-row: -4; grid-column: -3">a</div>
      </article>
    `)
	// Line -4 is the second implicit line before the 2 explicit ones, so two
	// rows come before the explicit one, with the sizes of grid-auto-rows
	// counted backwards from it: 30 + 20, then 5.
	wantFloat(t, "article height", boxHeight(article), 55)
	// Column -3 is the implicit column just before the explicit one.
	item := expectChildren(t, article, 1)[0]
	wantFloat(t, "item width", boxWidth(item), 3)
	wantFloat(t, "item y", posY(item), 0)
}
