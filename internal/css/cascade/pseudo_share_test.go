package cascade_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/targets"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// Pseudo-elements share their style when their elements share theirs and
// they match the same rules, and only then.
func TestPseudoElementsShareStyles(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc := csstest.Parse(t, `
      <style>
        p::before, p::after { content: "a" }
        p.x::before { content: "b" }
        p.red { color: red }
        li::marker { color: lime }
      </style>
      <p></p><p></p><p class="x"></p><p class="red"></p><p style="color: blue"></p>
      <ul><li></li><li></li></ul>`)
	sf := csstest.StyleFor(t, doc, cascade.Options{})
	ps := csstest.Elements(doc, "p")
	before := func(i int) any { return sf.Get(ps[i], "before") }
	if before(0) == nil || before(0) != before(1) {
		t.Error("equivalent paragraphs do not share their ::before style")
	}
	if sf.Get(ps[0], "after") == before(0) {
		t.Error("::before and ::after share a style")
	}
	if got := sf.Get(ps[0], "after").PseudoType(); got != "after" {
		t.Errorf("::after style is for %q", got)
	}
	for _, i := range []int{2, 3, 4} {
		if before(i) == before(0) {
			t.Errorf("paragraph %d shares the ::before style of the first one", i+1)
		}
	}
	if got := fmt.Sprint(sf.Get(ps[2], "before").Content()); !strings.Contains(got, "b") {
		t.Errorf("::before content of p.x = %s, want b", got)
	}
	if got := rgba(sf.Get(ps[3], "before").Color()); got != [4]float64{1, 0, 0, 1} {
		t.Errorf("::before of p.red does not inherit its color: %v", got)
	}
	if got := rgba(sf.Get(ps[4], "before").Color()); got != [4]float64{0, 0, 1, 1} {
		t.Errorf("::before of a paragraph with a style attribute does not inherit its color: %v", got)
	}
	lis := csstest.Elements(doc, "li")
	if m := sf.Get(lis[0], "marker"); m == nil || m != sf.Get(lis[1], "marker") || rgba(m.Color()) != lime {
		t.Error("equivalent list items do not share a lime ::marker style")
	}
}

// A pseudo-element that declares an anchor keeps a style of its own, and
// the collector meets its anchor once per pseudo-element: a second
// pseudo-element with the same anchor defines it twice.
func TestPseudoElementsWithAnchorKeepTheirStyle(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	doc := csstest.Parse(t, `
      <style>
        p::before { content: "a"; anchor: "one" }
      </style>
      <p></p><p></p>`)
	collector := targets.NewCollector()
	sf := csstest.StyleFor(t, doc, cascade.Options{Targets: collector})
	ps := csstest.Elements(doc, "p")
	if sf.Get(ps[0], "before") == sf.Get(ps[1], "before") {
		t.Error("pseudo-elements with an anchor share their style")
	}
	if collector.Target("one") == nil {
		t.Error("anchor of ::before is not collected")
	}
	if got := logs.Messages(); len(got) != 1 || !strings.Contains(got[0], "Anchor defined twice") {
		t.Errorf("logs = %q, want one anchor defined twice", got)
	}
}
