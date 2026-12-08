package selector

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

func newDiv(parent *testElement) *testElement {
	el := &testElement{name: xml.Name{Local: "div"}, attrs: map[xml.Name]string{}, parent: parent, html: true}
	if parent != nil {
		el.index = len(parent.children)
		parent.children = append(parent.children, el)
	}
	return el
}

// Combinators and :has() used to be matched by plain backtracking, which is
// exponential in the number of nested combinators on deep or wide trees.
func TestMatchingCostIsPolynomial(t *testing.T) {
	const size, levels = 400, 8
	root := newDiv(nil)
	leaf := root
	for i := 1; i < size; i++ {
		leaf = newDiv(leaf)
	}
	wide := newDiv(nil)
	var last *testElement
	for i := 0; i < size; i++ {
		last = newDiv(wide)
	}
	nest := func(open, inner string) string {
		return strings.Repeat(open, levels) + inner + strings.Repeat(")", levels)
	}
	cases := []struct {
		selector string
		el       *testElement
	}{
		{"x " + strings.Repeat("div ", levels), leaf},
		{"x" + strings.Repeat(" div > div", levels), leaf},
		{"x" + strings.Repeat(" ~ div", levels), last},
		{nest(":has(", "x"), root},
		{nest(":has(~ ", "x"), wide.children[0]},
		{nest(":has(> ", "x"), root},
		{"div" + nest(":nth-child(n of ", "x"), last},
		{"div" + nest(":nth-last-child(n of :not(x) ", "x"), wide.children[0]},
	}
	for _, c := range cases {
		sels, err := CompileString(c.selector, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.selector, err)
		}
		done := make(chan bool)
		go func() { done <- sels[0].Match(c.el) }()
		select {
		case got := <-done:
			if got {
				t.Errorf("%s: unexpected match", c.selector)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: matching did not finish", c.selector)
		}
	}
}
