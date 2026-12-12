package cascade_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// The matching storage of the cascade is reused from one element to the next
// and dropped after a run of elements that do not need it. A large element,
// a long run of small ones and another large element must all keep the
// styles of the unaffected elements and the order of their rules.
func TestCascadeScratchDroppedBetweenLargeElements(t *testing.T) {
	testutil.AssertNoLogs(t)
	const rules = 4200
	var css strings.Builder
	css.WriteString("<style>")
	for i := range rules {
		fmt.Fprintf(&css, ".big { color: rgb(%d 0 0) } .big::before { content: \"%d\" }\n", i%256, i)
	}
	css.WriteString(".big { color: lime } .small { color: blue }</style>")
	var body strings.Builder
	body.WriteString(`<p class="big"></p>`)
	for range 130 {
		body.WriteString(`<p class="small"></p>`)
	}
	body.WriteString(`<p class="big"></p>`)
	doc := csstest.Parse(t, css.String()+body.String())
	sf := csstest.StyleFor(t, doc, cascade.Options{})
	ps := csstest.Elements(doc, "p")
	if len(ps) != 132 {
		t.Fatalf("found %d paragraphs, want 132", len(ps))
	}
	green := [4]float64{0, 1, 0, 1}
	blue := [4]float64{0, 0, 1, 1}
	for i, p := range ps {
		big := i == 0 || i == len(ps)-1
		want := blue
		if big {
			want = green
		}
		if got := rgba(sf.Get(p, "").Color()); got != want {
			t.Errorf("paragraph %d: color = %v, want %v", i+1, got, want)
		}
		before := sf.Get(p, "before")
		if !big {
			if before != nil {
				t.Errorf("paragraph %d has a ::before style", i+1)
			}
			continue
		}
		if before == nil {
			t.Fatalf("paragraph %d has no ::before style", i+1)
		}
		if got, want := fmt.Sprint(before.Content()), fmt.Sprint(rules-1); !strings.Contains(got, want) {
			t.Errorf("paragraph %d: ::before content = %s, want %q", i+1, got, want)
		}
	}
}

// Rules of equal specificity keep the order of their sheets and of their
// source when the matching storage is reused across many elements.
func TestCascadeScratchKeepsRuleOrderAcrossSheets(t *testing.T) {
	testutil.AssertNoLogs(t)
	var body strings.Builder
	for range 200 {
		body.WriteString(`<p></p>`)
	}
	doc := csstest.Parse(t, `
      <style>p { color: red } p::before { content: "a" }</style>
      <style>p { color: lime } p::before { content: "b" }</style>`+body.String())
	sf := csstest.StyleFor(t, doc, cascade.Options{})
	ps := csstest.Elements(doc, "p")
	if len(ps) != 200 {
		t.Fatalf("found %d paragraphs, want 200", len(ps))
	}
	green := [4]float64{0, 1, 0, 1}
	for i, p := range ps {
		if got := rgba(sf.Get(p, "").Color()); got != green {
			t.Errorf("paragraph %d: color = %v, want lime", i+1, got)
		}
		before := sf.Get(p, "before")
		if before == nil {
			t.Fatalf("paragraph %d has no ::before style", i+1)
		}
		if got := fmt.Sprint(before.Content()); !strings.Contains(got, "b") {
			t.Errorf("paragraph %d: ::before content = %s, want \"b\"", i+1, got)
		}
	}
}
