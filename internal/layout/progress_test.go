package layout

import (
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/html"
)

func TestLayoutThatDoesNotProgressFails(t *testing.T) {
	// The cell split in columns resumes at the same content on every page.
	pages, err := paginateWithError(t, `<style>
	  @page { size: 408px 155px; margin: 5px; @footnote { border-top: 1px solid } }
	  body { margin: 0; font: 10px/1.2 testfont }
	</style><table style="border-collapse: collapse; border: 1px solid"><tfoot></tfoot>`+
		`<td>a amet lorem dolor bb bb ipsum dolor bb</td>`+
		`<td rowspan="3">dolor sit dolor dolor ipsum ipsum ccc sit</td>`+
		`<td><div style="column-width: 40px">amet a amet a amet ipsum`+
		`<p>sit sit dolor ccc amet amet ccc dolor</p>dolor ccc amet dolor ipsum dolor`+
		`<div style="display: grid; grid-auto-flow: column">ccc sit lorem lorem ccc ccc a dolor</div>`+
		`</div></td></table>`)
	if err == nil || !strings.Contains(err.Error(), "does not progress") {
		t.Fatalf("got %d pages and error %v, want a layout that does not progress", len(pages), err)
	}
}

func TestFixedBoxBrokenAgainOnEveryPageFails(t *testing.T) {
	// The page has no room for the flow, so each page shows only the rest
	// of the fixed boxes broken on the previous page and lays out the
	// stuck line again, which breaks its fixed box at the same point
	// again: the flow and the out-of-flow boxes both end where they ended.
	before := allocatedBytes()
	pages, err := paginateWithin(t, time.Minute, `<style>
	  @page { size: 100px; margin: 60px }
	  body { margin: 0; font: 8px testfont }
	  .fixed { position: fixed }
	</style>x<div class="fixed">b y</div><span> t</span><span class="fixed">s t</span>`)
	if err == nil || !strings.Contains(err.Error(), "does not progress") {
		t.Fatalf("got %d pages and error %v, want a layout that does not progress", len(pages), err)
	}
	if len(pages) > 2*maxStalledPages {
		t.Errorf("got %d pages before the layout stopped", len(pages))
	}
	if allocated := allocatedBytes() - before; allocated > 64<<20 {
		t.Errorf("the layout allocated %d MiB", allocated>>20)
	}
}

func TestBlankPagesAreProgress(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<style>@page { size: 100px } body { margin: 0 } div { break-before: right; height: 10px }</style>`)
	for range 40 {
		b.WriteString(`<div></div>`)
	}
	pages, err := paginateWithError(t, b.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 79 {
		t.Fatalf("got %d pages, want 79", len(pages))
	}
}

func TestStuckGridOfTablesFails(t *testing.T) {
	pages, err := paginateWithError(t, `<style>
	  @page { size: 444px 289px; margin: 5px; @footnote { border-top: 1px solid } }
	  body { margin: 0; font: 10px/1.2 testfont }
	</style><div style="display: grid; grid-template-columns: 1fr 1fr"><p></p>ccc`+
		`<div style="display: grid; grid-auto-flow: column">`+
		`<table style="border-spacing: 3px"><td rowspan="1">dolor lorem a bb ccc bb</td>`+
		`<tr><td>dolor amet bb amet amet amet amet</td></tr>`+
		`<td>ccc sit dolor sit ccc a ipsum bb ccc ipsum ccc dolor</td></table>`+
		`<table style="">amet amet dolor amet a sit lorem sit`+
		`<td colspan="3">lorem amet lorem sit ipsum sit ccc bb a</td>`+
		`<td>ccc bb ccc lorem bb lorem lorem ccc dolor dolor a</td></table></div></div>`)
	if err == nil || !strings.Contains(err.Error(), "does not progress") {
		t.Fatalf("got %d pages and error %v, want a layout that does not progress", len(pages), err)
	}
}

func TestStallDetector(t *testing.T) {
	a := pageEnd{resume: ResumeAt{0: {3: nil}}}
	b := pageEnd{resume: ResumeAt{1: nil}, reported: 1}
	c := pageEnd{resume: ResumeAt{2: nil}}
	element := &html.Element{}
	broken := func(at int) pageEnd {
		return pageEnd{resume: a.resume, outOfFlow: []outOfFlowEnd{{element, "div", ResumeAt{0: {at: nil}}}}}
	}
	tests := []struct {
		name string
		ends func(i int) pageEnd
		want bool
	}{
		{"same end", func(int) pageEnd { return a }, true},
		{"two ends in turn", func(i int) pageEnd { return []pageEnd{a, b}[i%2] }, true},
		{"three ends in turn", func(i int) pageEnd { return []pageEnd{a, b, c}[i%3] }, true},
		{"as many ends in turn as the window", func(i int) pageEnd {
			return pageEnd{resume: ResumeAt{i % stallWindow: nil}}
		}, true},
		{"more ends in turn than the window", func(i int) pageEnd {
			return pageEnd{resume: ResumeAt{i % (stallWindow + 1): nil}}
		}, false},
		{"out-of-flow box progressing", broken, false},
		{"out-of-flow box broken at the same point", func(int) pageEnd { return broken(1) }, true},
		{"out-of-flow boxes of other elements in turn", func(i int) pageEnd {
			end := broken(1)
			end.outOfFlow[0].element = []*html.Element{element, {}, {}}[i%3]
			return end
		}, false},
		{"same flow, footnote count in turn", func(i int) pageEnd { return pageEnd{resume: a.resume, reported: i % 2} }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d stallDetector
			stuck := false
			for i := 0; i <= maxStalledPages+stallWindow && !stuck; i++ {
				stuck = d.add(tt.ends(i))
			}
			if stuck != tt.want {
				t.Errorf("stuck = %v, want %v", stuck, tt.want)
			}
		})
	}
}

func TestStallDetectorForgivesShortStalls(t *testing.T) {
	var d stallDetector
	for i := range 1000 {
		end := pageEnd{resume: ResumeAt{i / maxStalledPages: nil}}
		if d.add(end) {
			t.Fatalf("stuck at page %d", i)
		}
	}
}

// A flow that does not progress can break the same float again on every
// page: the copies left to place pile up, each at the same point, and the
// pages must still end at the same place for the stall to be seen.
func TestPageEndCountsABoxBrokenAgainAtTheSamePointOnce(t *testing.T) {
	float := parseBox(t, `<div style="float: left">`, "div")
	ctx := &Context{}
	ctx.CreateBFC(nil, nil)
	var d stallDetector
	stuck := false
	for i := 0; i <= maxStalledPages+1 && !stuck; i++ {
		ctx.addBrokenOutOfFlow(float.Copy(), float, float, ResumeAt{2: nil})
		stuck = d.add(pageEndOf(ctx, ResumeAt{0: nil}, 0))
	}
	if !stuck {
		t.Fatalf("not stuck with %d copies of a float broken at the same point", len(ctx.brokenOutOfFlow))
	}
}
