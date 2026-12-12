package selector

import (
	"testing"
)

// MatchInto must produce what Match produces for every element, clearing
// the entries of a longer previous result and reusing the storage.
func TestMatchIntoMatchesMatchForEveryElement(t *testing.T) {
	root := parseXML(t, `<html xmlns="http://www.w3.org/1999/xhtml">
		<div id="a" class="c"><p id="x" class="c"/><b/><i/></div>
		<p/><span class="c"/></html>`, true)
	m := &Matcher{}
	for _, css := range []string{"#x", "p", ".c", "div > p", "p.c", "i + b", "p, .c", "span"} {
		addAll(t, m, css, nil)
	}
	elements := root.subtree()
	sequences := [][]*testElement{elements, reversedElements(elements)}
	for _, seq := range sequences {
		var buf []Match
		for _, el := range seq {
			want := m.Match(el)
			got := m.MatchInto(el, buf)
			if len(got) != len(want) {
				t.Fatalf("%s: MatchInto returned %d matches, want %d", el.LocalName(), len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("%s: match %d = %+v, want %+v", el.LocalName(), i, got[i], want[i])
				}
			}
			if len(want) > 0 && cap(buf) >= len(want) && &got[0] != &buf[:1][0] {
				t.Errorf("%s: MatchInto did not reuse the storage it was given", el.LocalName())
			}
			buf = got
		}
	}
}

func reversedElements(elements []*testElement) []*testElement {
	out := make([]*testElement, len(elements))
	for i, el := range elements {
		out[len(elements)-1-i] = el
	}
	return out
}
