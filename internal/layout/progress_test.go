package layout

import (
	"strings"
	"testing"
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
	a := pageEnd{ResumeAt{0: {3: nil}}, 0}
	b := pageEnd{ResumeAt{1: nil}, 1}
	c := pageEnd{ResumeAt{2: nil}, 0}
	tests := []struct {
		name      string
		ends      []pageEnd
		outOfFlow bool
		want      bool
	}{
		{"same end", []pageEnd{a}, false, true},
		{"two ends in turn", []pageEnd{a, b}, false, true},
		{"three ends in turn", []pageEnd{a, b, c}, false, false},
		{"out-of-flow boxes left", []pageEnd{a}, true, false},
		{"same flow, footnote count in turn", []pageEnd{a, {a.resume, 1}}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d stallDetector
			stuck := false
			for i := 0; i <= maxStalledPages+1 && !stuck; i++ {
				stuck = d.add(tt.ends[i%len(tt.ends)], tt.outOfFlow)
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
		end := pageEnd{ResumeAt{i / maxStalledPages: nil}, 0}
		if d.add(end, false) {
			t.Fatalf("stuck at page %d", i)
		}
	}
}
