package selector

import (
	"testing"
)

const fuzzDocument = `<html lang="en"><body>
<div id="content" class="note a"><p class="x" title="t-1">a</p><p/><span lang="fr-CA"><a href="#x">l</a></span></div>
<form><fieldset disabled=""><legend><input id="i"/></legend><input type="checkbox" checked=""/></fieldset></form>
<ul><li/><li class="x"/><li/><li id="last"><div><div><div><p/></div></div></div></li></ul>
</body></html>`

func FuzzCompileAndMatch(f *testing.F) {
	for _, seed := range []string{
		"div", `#main > p.note`, `[lang|=en]`, `:nth-child(2n+1)`, `div:not(`, `p ~ p + p`, `div div > div p`,
		`:is(p, .x):where(li) :has(> a, ~ p)`, `:nth-last-of-type(odd of .x, li)`, `[title^="t" i]`, `*|*`,
		`:lang(fr, en)`, `:enabled, :disabled, :checked`, `::before`, `p::first-line`, `:has(:has(:has(p)))`,
		`:nth-child(n-99999999999999999999)`, `:not(:is(:where(:has(div div div))))`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 16<<10 {
			t.Skip()
		}
		selectors, err := CompileString(input, map[string]string{"h": XHTMLNamespace})
		if err != nil {
			return
		}
		root := parseXML(t, fuzzDocument, true)
		var m Matcher
		for i := range selectors {
			for _, v := range selectors[i].Specificity {
				if v < 0 {
					t.Fatalf("negative specificity %v", selectors[i].Specificity)
				}
			}
			m.Add(selectors[i], i)
		}
		// The Matcher index must not change which selectors match.
		for _, el := range root.subtree() {
			want := map[int]bool{}
			for i := range selectors {
				if selectors[i].Match(el) {
					want[i] = true
				}
			}
			got := m.Match(el)
			if len(got) != len(want) {
				t.Fatalf("Matcher found %d matches, Selector.Match %d", len(got), len(want))
			}
			for j, match := range got {
				if !want[match.Payload.(int)] {
					t.Fatalf("Matcher matched selector %d alone", match.Payload)
				}
				if j > 0 && compareSpecificity(got[j-1].Specificity, match.Specificity) > 0 {
					t.Fatal("matches are not sorted by specificity")
				}
			}
		}
	})
}
