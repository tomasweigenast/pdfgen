package layout

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// The limit on the layouts of nested containers must not take items away from
// a long list of plain flex rows in one flex wrapper.
func TestManyFlexRowsKeepTheirItems(t *testing.T) {
	noLogs(t)
	const rows = 400
	pages := gridPages(t, 1, `<style>@page{size:100px 100000px}body{font:2px/1 testfont}</style>
      <article style="display:flex;flex-direction:column">`+
		strings.Repeat(`<div style="display:flex"><div>a</div><div>b</div></div>`, rows)+`</article>`)
	_, body := pageBody(t, pages[0])
	article := expectChildren(t, body, 1)[0]
	for i, row := range expectChildren(t, article, rows) {
		if len(boxesChildren(row)) != 2 {
			t.Fatalf("row %d has %d items, want 2", i, len(boxesChildren(row)))
		}
	}
}

func boxesChildren(b boxes.Box) []boxes.Box { return boxes.ChildrenOf(b) }
