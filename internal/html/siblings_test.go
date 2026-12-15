package html

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/css/selector"
)

// Structural selectors that look at the siblings of an element, matched
// against every element of a long list, take time linear in the length of
// the list: one element with tens of thousands of siblings must not cost
// minutes. The user agent stylesheet itself has such selectors for
// <option>.
func TestSiblingSelectorsOnLongLists(t *testing.T) {
	const n = 40000
	doc, err := ParseString("<div>"+strings.Repeat("<i>a</i>", n)+"<b></b>"+strings.Repeat("<i>a</i>", 10)+"</div>", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, sel := range []string{
		"i:last-of-type", "i:first-of-type", "i:only-of-type", "i:nth-last-child(2n)", "i:nth-of-type(2n)",
		"i:nth-last-of-type(3n+1)", "b ~ i", "i:not(b ~ i)", "i:has(~ b)",
		"select:not(:has(option[selected])) option:first-of-type",
		"option[selected]:not(option[selected] ~ option[selected])",
	} {
		t.Run(sel, func(t *testing.T) {
			compiled, err := selector.CompileString(sel, nil)
			if err != nil {
				t.Fatal(err)
			}
			var m selector.Matcher
			m.Add(compiled[0], nil)
			cache := &selector.Cache{}
			start := time.Now()
			matched := 0
			var out []selector.Match
			for _, el := range doc.elements {
				out = m.MatchIntoCache(el, out, cache)
				matched += len(out)
			}
			if d := time.Since(start); d > 3*time.Second {
				t.Errorf("matching took %s", d)
			}
			// The results are those of matching each element alone.
			for _, i := range []int{0, 1, 2, n - 1, n, n + 1, n + 2, len(doc.elements) - 1} {
				el := doc.elements[i]
				want := compiled[0].Match(el)
				got := len(m.MatchIntoCache(el, nil, cache)) > 0
				if got != want {
					t.Errorf("element %d <%s> index %d: cached match %t, want %t", i, el.LocalName(), el.Index(), got, want)
				}
			}
			_ = fmt.Sprint(matched)
		})
	}
}

// The positions of an element among the siblings of its type are those
// found by walking the siblings.
func TestTypePositions(t *testing.T) {
	doc, err := ParseString("<div><i></i><b></b><i></i><svg><i/></svg><i></i><b></b></div><p></p>", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, el := range doc.elements {
		before, after := 0, 0
		for s := el.PreviousSibling(); s != nil; s = s.PreviousSibling() {
			if s.LocalName() == el.LocalName() && s.Namespace() == el.Namespace() {
				before++
			}
		}
		for s := el.NextSibling(); s != nil; s = s.NextSibling() {
			if s.LocalName() == el.LocalName() && s.Namespace() == el.Namespace() {
				after++
			}
		}
		index, count := el.TypePosition()
		if index != before || count != before+after+1 {
			t.Errorf("<%s> at %d: TypePosition() = %d, %d; want %d, %d", el.LocalName(), el.Index(), index, count, before, before+after+1)
		}
		if got, want := el.SiblingCount(), el.Index()+1+func() int {
			n := 0
			for s := el.NextSibling(); s != nil; s = s.NextSibling() {
				n++
			}
			return n
		}(); got != want {
			t.Errorf("<%s> at %d: SiblingCount() = %d, want %d", el.LocalName(), el.Index(), got, want)
		}
	}
}
