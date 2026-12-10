package boxes_test

import (
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
)

// Text nodes split by comments, or by elements without boxes, are merged
// into one text box in linear time: appending each one to the text built so
// far copied it again, a quadratic cost.
func TestManyTextNodesAreMergedInLinearTime(t *testing.T) {
	const n = 20000
	src := `<p>` + strings.Repeat(`aaaaaaa<!---->`, n/2) + strings.Repeat(`aaaaaaa<b style="display: none"></b>`, n/2) + `</p>`
	doc := boxtest.NewDocument(t, src, boxtest.Options{})
	var root boxes.Box
	const limit = 256 << 20
	if a := allocatedBy(func() { root = doc.Build(t) }); a > limit {
		t.Errorf("building allocated %d MB, want at most %d MB", a>>20, limit>>20)
	}
	var texts []string
	for d := range boxes.Descendants(root, true) {
		if tb, ok := d.(*boxes.TextBox); ok {
			texts = append(texts, tb.Text)
		}
	}
	if len(texts) != 1 || texts[0] != strings.Repeat("a", 7*n) {
		t.Errorf("got %d text boxes, want one with the whole text", len(texts))
	}
}

// Consecutive strings of generated content are merged the same way.
func TestManyContentStringsAreMerged(t *testing.T) {
	src := `<style>p::before { content: ` + strings.Repeat(`"ab" `, 5000) + `}</style><p>`
	root := boxtest.ParseAll(t, src)
	var texts []string
	for d := range boxes.Descendants(root, true) {
		if tb, ok := d.(*boxes.TextBox); ok {
			texts = append(texts, tb.Text)
		}
	}
	if len(texts) != 1 || texts[0] != strings.Repeat("ab", 5000) {
		t.Errorf("got %d text boxes, want one with the whole text", len(texts))
	}
}
