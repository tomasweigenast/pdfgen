package cascade_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

var lime = [4]float64{0, 1, 0, 1}

func TestCascadeOrderWithEqualSpecificities(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc := csstest.Parse(t, `
      <style>
        .a { color: red }
        .b { color: red }
        .a { color: lime }
        .c { color: lime }
        .c { color: red }
        .c { color: lime }
        p.d { color: red }
        .d.e { color: lime }
      </style>
      <style>
        .f { color: lime }
      </style>
      <p class="b a"></p>
      <p class="c"></p>
      <p class="e d"></p>
      <p class="c f"></p>
      <p class="a b"></p>`)
	sf := csstest.StyleFor(t, doc, cascade.Options{})
	for i, p := range csstest.Elements(doc, "p") {
		if got := rgba(sf.Get(p, "").Color()); got != lime {
			t.Errorf("paragraph %d: color = %v, want lime", i+1, got)
		}
	}
}

// Important user declarations win over important author ones, which win
// over normal author ones, which win over normal user ones, whatever their
// specificity and duplicates.
func TestImportantDeclarationsBetweenOrigins(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc := csstest.Parse(t, `
      <style>
        #one { color: red !important }
        .two { color: lime !important }
        #three { color: lime }
        p:nth-child(4) { color: red !important }
        p:nth-child(4) { color: red !important }
      </style>
      <p id="one"></p>
      <p class="two"></p>
      <p id="three"></p>
      <p></p>`)
	user := cascade.ParseStylesheet(`
      p:nth-child(1) { color: lime !important }
      body p:nth-child(2) { color: red }
      body p:nth-child(3) { color: red }
      p:nth-child(4) { color: lime !important }`, "", nil)
	user2 := cascade.ParseStylesheet(`p:nth-child(2) { color: red } p:nth-child(4) { color: red }`, "", nil)
	sf := csstest.StyleFor(t, doc, cascade.Options{UserStylesheets: []*cascade.Stylesheet{user, user2}})
	for i, p := range csstest.Elements(doc, "p") {
		if got := rgba(sf.Get(p, "").Color()); got != lime {
			t.Errorf("paragraph %d: color = %v, want lime", i+1, got)
		}
	}
}

// Elements whose style is shared keep their own pseudo-elements, in the
// order of the document.
func TestSharedStylesKeepPseudoElements(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc := csstest.Parse(t, `
      <style>
        p::before { content: "a" }
        p.x::before { content: "b" }
        p::after { color: lime }
      </style>
      <p></p><p class="x"></p><p></p><p style="color: blue"></p><p class="x"></p>`)
	sf := csstest.StyleFor(t, doc, cascade.Options{})
	ps := csstest.Elements(doc, "p")
	if sf.Get(ps[0], "") != sf.Get(ps[2], "") || sf.Get(ps[1], "") != sf.Get(ps[4], "") {
		t.Error("paragraphs with the same rules do not share their style")
	}
	if sf.Get(ps[3], "") == sf.Get(ps[0], "") {
		t.Error("a paragraph with a style attribute shares its style")
	}
	for i, p := range ps {
		want := "a"
		if i == 1 || i == 4 {
			want = "b"
		}
		before := sf.Get(p, "before")
		if before == nil {
			t.Fatalf("paragraph %d has no ::before style", i+1)
		}
		if got := fmt.Sprint(before.Content()); !strings.Contains(got, want) {
			t.Errorf("paragraph %d: ::before content = %s, want %q", i+1, got, want)
		}
		after := sf.Get(p, "after")
		if after == nil || rgba(after.Color()) != lime {
			t.Errorf("paragraph %d: ::after is not lime", i+1)
		}
	}
}

// Elements matching more rules than the matching storage kept from one
// element to the next alternate with elements matching a few, in
// stylesheets of different sizes.
func TestCascadeAlternatingLargeAndSmallMatches(t *testing.T) {
	testutil.AssertNoLogs(t)
	const rules = 5000
	var big strings.Builder
	big.WriteString("<style>")
	for i := range rules {
		fmt.Fprintf(&big, ".big { color: rgb(%d 0 0) } .big::before { content: \"%d\" }\n", i%256, i)
	}
	big.WriteString(".big { color: lime }</style>")
	var body strings.Builder
	for i := range 6 {
		if i%2 == 0 {
			body.WriteString(`<p class="big"></p>`)
		} else {
			body.WriteString(`<p class="small"></p>`)
		}
	}
	doc := csstest.Parse(t, big.String()+
		`<style>.small { color: blue } .small { color: lime }</style>`+
		strings.Replace(big.String(), "lime", "lime !important", 1)+
		body.String())
	sf := csstest.StyleFor(t, doc, cascade.Options{})
	for i, p := range csstest.Elements(doc, "p") {
		if got := rgba(sf.Get(p, "").Color()); got != lime {
			t.Errorf("paragraph %d: color = %v, want lime", i+1, got)
		}
		before := sf.Get(p, "before")
		if i%2 == 1 {
			if before != nil {
				t.Errorf("paragraph %d has a ::before style", i+1)
			}
			continue
		}
		if before == nil {
			t.Fatalf("paragraph %d has no ::before style", i+1)
		}
		if got, want := fmt.Sprint(before.Content()), fmt.Sprint(rules-1); !strings.Contains(got, want) {
			t.Errorf("paragraph %d: ::before content = %s, want %q", i+1, got, want)
		}
	}
}
