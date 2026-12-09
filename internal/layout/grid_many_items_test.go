package layout

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
)

// A grid of thousands of auto-placed items is a plain document: placing each
// item must not cost the items placed before it, or the placement budget
// drops the last ones.
func TestGridPlacesThousandsOfAutoPlacedItems(t *testing.T) {
	noLogs(t)
	const items = 3000
	pages := paginate(t, `<style>@page{size:200px 400px} body{margin:0;font:10px/1 testfont}</style>`+
		`<div style="display:grid;grid-template-columns:repeat(4,1fr)">`+
		strings.Repeat("<div>x</div>", items)+`</div>`)
	n := 0
	for _, page := range pages {
		for d := range boxes.Descendants(page, false) {
			if text, ok := d.(*boxes.TextBox); ok && text.Text == "x" {
				n++
			}
		}
	}
	if n != items {
		t.Errorf("laid out %d items, want %d", n, items)
	}
}
