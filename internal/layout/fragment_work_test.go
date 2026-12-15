package layout

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// countItems returns the number of text boxes "x" in pages.
func countItems(pages []*boxes.PageBox) int {
	n := 0
	for _, page := range pages {
		for d := range boxes.Descendants(page, false) {
			if text, ok := d.(*boxes.TextBox); ok && text.Text == "x" {
				n++
			}
		}
	}
	return n
}

var fragmentWorkContainers = map[string]string{
	"flex column": `<div style="display:flex;flex-direction:column">`,
	"flex row":    `<div style="display:flex;flex-wrap:wrap">`,
	"grid":        `<div style="display:grid;grid-template-columns:repeat(4,1fr)">`,
}

// Each page of a flex or grid container lays out the items left for it
// again: a container of thousands of items split across hundreds of pages
// took minutes. Past a budget of items laid out again in a pass of the
// layout, the rest of the container is laid out as a block, with a
// warning, and no item is lost.
func TestSplitFlexAndGridContainersAreBounded(t *testing.T) {
	defer func(n int) { maxFragmentWork = n }(maxFragmentWork)
	maxFragmentWork = 2000
	const items = 1500
	for name, open := range fragmentWorkContainers {
		t.Run(name, func(t *testing.T) {
			logs := logging.StartCapture()
			defer logs.Close()
			pages := paginate(t, `<style>@page{size:200px 100px} body{margin:0;font:10px/1 testfont}</style>`+
				open+strings.Repeat("<div>x</div>", items)+`</div>`)
			if n := countItems(pages); n != items {
				t.Errorf("laid out %d items on %d pages, want %d", n, len(pages), items)
			}
			warned := 0
			for _, w := range logs.Warnings() {
				if strings.Contains(w, "laid out as blocks") {
					warned++
				}
			}
			if warned != 1 {
				t.Errorf("warnings %q, want one that the containers are laid out as blocks", logs.Warnings())
			}
		})
	}
}

// Within the budget, nothing changes.
func TestSplitFlexAndGridContainersWithinTheBudget(t *testing.T) {
	const items = 600
	for name, open := range fragmentWorkContainers {
		t.Run(name, func(t *testing.T) {
			noLogs(t)
			pages := paginate(t, `<style>@page{size:200px 100px} body{margin:0;font:10px/1 testfont}</style>`+
				open+strings.Repeat("<div>x</div>", items)+`</div>`)
			if n := countItems(pages); n != items {
				t.Errorf("laid out %d items, want %d", n, items)
			}
		})
	}
}

// The default budget keeps a container of tens of thousands of items
// within seconds. The limit is generous, for shared CI runners several
// times slower than a development machine: it catches runaway growth, not
// a slow machine.
func TestSplitFlexAndGridContainersOfManyItems(t *testing.T) {
	if raceEnabled || testing.Short() {
		t.Skip("lays out tens of thousands of items")
	}
	const items = 32000
	for name, open := range fragmentWorkContainers {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			pages := paginate(t, `<style>body{font:10px/1 testfont}</style>`+
				open+strings.Repeat("<i>x</i>", items)+`</div>`)
			if d := time.Since(start); d > 60*time.Second {
				t.Errorf("layout took %s", d)
			}
			if n := countItems(pages); n != items {
				t.Errorf("laid out %d items, want %d", n, items)
			}
		})
	}
}
