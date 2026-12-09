package cascade_test

import (
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// Each page has its own page type, as the index is part of it. The pages
// that the same @page selectors match share their styles, and those of their
// margin boxes, instead of keeping a copy each: thousands of pages kept
// gigabytes of identical styles.
func TestPagesMatchingTheSameRulesShareTheirStyles(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc := parseFile(t, "doc1.html")
	user := cascade.ParseStylesheet(`
      @page { margin: 10px; @top-left { content: 'a' } }
      @page :first { margin: 20px }`, "", nil)
	sf := csstest.StyleFor(t, doc, cascade.Options{UserStylesheets: []*cascade.Stylesheet{user}})

	pages := []cascade.PageType{{Side: "right", Index: 0}, {Side: "left", Index: 1}, {Side: "left", Index: 3}}
	for _, page := range pages {
		sf.SetPageTypeComputedStyles(page)
	}
	if sf.Page(pages[0], "") == sf.Page(pages[1], "") {
		t.Error("the first page shares the style of the others")
	}
	for _, box := range []string{"", "@top-left"} {
		if a, b := sf.Page(pages[1], box), sf.Page(pages[2], box); a == nil || a != b {
			t.Errorf("pages 2 and 4 have distinct %q styles", box)
		}
	}
	if sf.Page(pages[2], "@top-right") != nil {
		t.Error("@top-right has a style")
	}
}
