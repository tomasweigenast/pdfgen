package html

import (
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Spans size the table grid and the number of column boxes, so a huge value
// in a small document must not reach the box builder (HTML Living Standard
// §4.9.4 and §4.9.11 clamp span and colspan to 1000).
func TestSpanClamping(t *testing.T) {
	doc := parseWithBase(t, `<table><colgroup span=2147483647></colgroup><colgroup><col span=99999999999999999999><col span=1000><col span=1001></colgroup>
		<tr><td colspan=2147483647><td colspan=1000><td colspan=1001 rowspan=2147483647></table>`)
	var spans, colspans []int
	for _, e := range doc.Elements() {
		switch e.LocalName() {
		case "colgroup":
			if !e.HasChildElement("col") {
				spans = append(spans, e.Span())
			}
		case "col":
			spans = append(spans, e.Span())
		case "td":
			colspans = append(colspans, e.ColSpan())
		}
	}
	for i, want := range []int{1000, 1000, 1000, 1000} {
		if spans[i] != want {
			t.Errorf("span %d = %d, want %d", i, spans[i], want)
		}
	}
	for i, want := range []int{1000, 1000, 1000} {
		if colspans[i] != want {
			t.Errorf("colspan %d = %d, want %d", i, colspans[i], want)
		}
	}
}

// The HTML tokenizer accepts tag names that are not XML names; one of them
// must not make the whole inline svg unparseable.
func TestSVGMarkupDropsInvalidElementNames(t *testing.T) {
	doc := parseWithBase(t, `<svg><x"y><circle/></x"y><a=b/><rect width="1"/></svg>`)
	markup := find(t, doc, "svg").SVGMarkup()
	if err := xml.Unmarshal([]byte(markup), new(struct{ XMLName xml.Name })); err != nil {
		t.Fatalf("%v\n%s", err, markup)
	}
	if !strings.Contains(markup, `<rect width="1"/>`) || strings.Contains(markup, "circle") {
		t.Errorf("markup = %s", markup)
	}
}

// Deduplicating keywords must stay linear: a quadratic scan took 40 s for
// the 100 000 keywords of a 700 kB meta element.
func TestManyKeywordsAreLinear(t *testing.T) {
	var b strings.Builder
	for i := range 100000 {
		fmt.Fprintf(&b, "k%d, k%d,", i, i)
	}
	doc := parseWithBase(t, `<meta name=keywords content="`+b.String()+`"><meta name=keywords content="k7, new">`)
	start := time.Now()
	m := doc.Metadata(nil)
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Metadata took %v", elapsed)
	}
	if len(m.Keywords) != 100002 || m.Keywords[0] != "k0" || m.Keywords[100000] != "" || m.Keywords[100001] != "new" {
		t.Errorf("%d keywords, last %q", len(m.Keywords), m.Keywords[len(m.Keywords)-1])
	}
}
