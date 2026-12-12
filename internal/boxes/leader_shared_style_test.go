package boxes_test

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// Equivalent pseudo-elements share their style, but the leader of one of
// them keeps the spaces of its own text only: the other one, whose content
// stops at a missing target before its leader, collapses them.
func TestLeaderDoesNotChangeEquivalentPseudoElements(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	d := boxtest.FakeHTML(t, `
		<style>a::before { content: "x  y" target-counter(attr(href), page) leader(".") }</style>
		<p id="t"><a href="#t"></a><a href="#missing"></a></p>`)
	as := csstest.Elements(d.HTML, "a")
	if len(as) != 2 || d.StyleFor.Get(as[0], "before") != d.StyleFor.Get(as[1], "before") {
		t.Fatal("the ::before styles of the links are not shared")
	}
	root := d.Build(t)
	var texts []string
	for b := range boxes.Descendants(root, false) {
		if tb, ok := b.(*boxes.TextBox); ok && tb.ElementTag == "a::before" {
			texts = append(texts, tb.Text+"|"+string(tb.Style.WhiteSpace()))
		}
	}
	want := []string{"x  y0|pre", ".|pre", "x y|normal"}
	if strings.Join(texts, ";") != strings.Join(want, ";") {
		t.Errorf("::before texts = %q, want %q", texts, want)
	}
	if got := logs.Messages(); len(got) != 1 || !strings.Contains(got[0], "undefined anchor") {
		t.Errorf("logs = %q, want the missing target", got)
	}
}
