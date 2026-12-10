package layout_test

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// The head, its style and the body are row groups of one anonymous table,
// and each avoids a page break before it. The text of the style does not fit
// on a page, so its cell is split; on the next page, which the table starts
// empty, the body does not fit after the end of the style either. Keeping
// the break avoided left nothing at all on that page and the layout failed
// with "the root box did not fit". Avoiding a break is a preference that
// gives way when nothing else can end the page (CSS Fragmentation 3 §4.4):
// the table breaks between the groups and the body goes on the next page.
func TestTableBreaksAvoidedBetweenGroupsWhenNothingElseFits(t *testing.T) {
	doc := `<style>@page{height:10px}html,head,style,body{display:table-row-group;` +
		`break-before:avoid-page;border-collapse:collapse}</style><body>abc`
	pages := boxtest.FakeHTML(t, doc, boxtest.WithDefaultUA()).RenderPages(t)
	var text strings.Builder
	for _, page := range pages {
		for box := range boxes.Descendants(page, true) {
			if tb, ok := box.(*boxes.TextBox); ok {
				text.WriteString(tb.Text)
			}
		}
	}
	if !strings.HasSuffix(text.String(), "abc") {
		t.Errorf("the body is not laid out: %d pages, text %q", len(pages), text.String())
	}
}
