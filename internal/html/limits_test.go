package html

import "testing"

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
