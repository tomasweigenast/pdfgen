package layout_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/boxes"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/css/props"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
	"github.com/tomasweigenast/pdfgen/internal/testutil/boxtest"
	"github.com/tomasweigenast/pdfgen/internal/testutil/csstest"
)

// noteCalls returns the boxes of the note calls of the pages, fragments
// included, in page order, with the index of their page.
func noteCalls(pages []*boxes.PageBox) (calls []boxes.Box, pageOf []int) {
	for i, page := range pages {
		for d := range boxes.Descendants(page, false) {
			if _, ok := d.(boxes.Parent); ok && strings.HasSuffix(d.Base().ElementTag, "::note-call") {
				calls = append(calls, d)
				pageOf = append(pageOf, i)
			}
		}
	}
	return calls, pageOf
}

// wantCallLink checks that a note call has an anchor of its own and links
// to its note, and returns its anchor.
func wantCallLink(t *testing.T, call boxes.Box) string {
	t.Helper()
	b := call.Base()
	anchor := string(b.Style.Anchor())
	number, ok := strings.CutPrefix(anchor, "call-")
	if !ok {
		t.Fatalf("note call anchor = %q, want call-N", anchor)
	}
	if b.Link == nil || b.Link.Target != "note-"+number {
		t.Errorf("note call %s links to %+v, want note-%s", anchor, b.Link, number)
	}
	return anchor
}

// Equivalent notes share their computed styles, yet each call on a line
// gets its own anchor and links to its own note.
func TestEquivalentNotesOnOneLineKeepTheirAnchors(t *testing.T) {
	page := onlyPage(t, renderPages(t, `
		<style>
			@page {
				size: 60px 12px;
				@note-area { content: element(sidenotes, all-once) }
			}
			div { font: 2px/1 testfont }
			span { position: note(sidenotes); display: block }
			span::note-call { content: "*" }
		</style>
		<div>a<span>de</span>b<span>de</span>c<span>de</span></div>`))
	calls, _ := noteCalls([]*boxes.PageBox{page})
	if len(calls) != 3 {
		t.Fatalf("got %d note calls, want 3", len(calls))
	}
	seen := map[string]bool{}
	for i, call := range calls {
		if y := call.Base().PositionY; y != calls[0].Base().PositionY {
			t.Errorf("call %d is at y = %v, not on the first line", i+1, y)
		}
		anchor := wantCallLink(t, call)
		if seen[anchor] {
			t.Errorf("anchor %s is given to two calls", anchor)
		}
		seen[anchor] = true
		note := call.Base().Note()
		if note == nil {
			t.Fatalf("call %d has no note", i+1)
		}
		if got, want := string(note.Base().Style.Anchor()), "note-"+strings.TrimPrefix(anchor, "call-"); got != want {
			t.Errorf("note of call %d has anchor %q, want %q", i+1, got, want)
		}
	}
}

// A note call broken across lines and pages keeps one anchor and one link
// for all its fragments, which the next call does not share.
func TestNoteCallFragmentsShareTheirAnchor(t *testing.T) {
	pages := renderPages(t, `
		<style>
			@page {
				size: 12px 4px;
				@note-area { content: element(sidenotes, all-once) }
			}
			div { font: 2px/1 testfont }
			span { position: note(sidenotes); display: block }
			span::note-call { content: "a b c d e f" }
		</style>
		<div>x<span>de</span>y<span>ij</span></div>`)
	calls, pageOf := noteCalls(pages)
	fragments := map[string][]boxes.Box{}
	pagesOf := map[string]map[int]bool{}
	var order []string
	for i, call := range calls {
		anchor := wantCallLink(t, call)
		if fragments[anchor] == nil {
			order = append(order, anchor)
			pagesOf[anchor] = map[int]bool{}
		}
		fragments[anchor] = append(fragments[anchor], call)
		pagesOf[anchor][pageOf[i]] = true
	}
	if len(order) != 2 {
		t.Fatalf("calls have anchors %v, want two", order)
	}
	if n := len(pagesOf[order[0]]); n < 2 {
		t.Fatalf("first call has fragments on %d page, want several pages", n)
	}
	for _, list := range fragments {
		for _, f := range list[1:] {
			if f.Base().Style != list[0].Base().Style {
				t.Errorf("fragments of %s do not share their style", order[0])
			}
		}
	}
	if fragments[order[0]][0].Base().Style == fragments[order[1]][0].Base().Style {
		t.Error("two note calls share their style")
	}
}

// Building and laying out boxes leaves the styles that equivalent
// pseudo-elements share as the cascade computed them: the boxes that need
// another value, such as an outside marker or the table of a ::before
// displayed as a table, have a copy of their own.
func TestSharedPseudoElementStylesStayUnchanged(t *testing.T) {
	testutil.AssertNoLogs(t)
	d := boxtest.FakeHTML(t, `
		<style>
			@page { size: 40px 40px }
			body { font: 2px/1 testfont }
			li { list-style-position: outside }
			li::marker { color: lime }
			p::before { content: "t"; display: table; margin-top: 3px; width: 5px }
			p::after { content: "z"; position: relative; top: 1px }
			p::first-letter { color: lime; position: absolute }
			span::footnote-call { color: lime }
			span { float: footnote }
		</style>
		<ul><li>a</li><li>b</li></ul>
		<p>cd<span>x</span></p><p>cd<span>x</span></p>`)
	type pseudo struct {
		el     *html.Element
		pseudo string
	}
	lis := csstest.Elements(d.HTML, "li")
	ps := csstest.Elements(d.HTML, "p")
	spans := csstest.Elements(d.HTML, "span")
	pairs := [][2]pseudo{
		{{lis[0], "marker"}, {lis[1], "marker"}},
		{{ps[0], "before"}, {ps[1], "before"}},
		{{ps[0], "after"}, {ps[1], "after"}},
		{{ps[0], "first-letter"}, {ps[1], "first-letter"}},
		{{spans[0], "footnote-call"}, {spans[1], "footnote-call"}},
	}
	ids := []props.PropID{
		props.PropPosition, props.PropDisplay, props.PropFloat,
		props.PropMarginTop, props.PropWidth, props.PropTop, props.PropAnchor,
	}
	snapshot := func(p pseudo) string {
		style := d.StyleFor.Get(p.el, p.pseudo)
		if style == nil {
			t.Fatalf("::%s has no style", p.pseudo)
		}
		// The anonymous styles that hang from the style of a
		// pseudo-element are shared with it, as the block of an outside
		// marker around its anonymous text.
		var b strings.Builder
		for _, s := range []*computed.Style{style, style.Anonymous(), style.Anonymous().Anonymous()} {
			for _, id := range ids {
				fmt.Fprintf(&b, "%v;", s.Get(id))
			}
		}
		return b.String()
	}
	before := make([]string, len(pairs))
	for i, pair := range pairs {
		if d.StyleFor.Get(pair[0].el, pair[0].pseudo) != d.StyleFor.Get(pair[1].el, pair[1].pseudo) {
			t.Errorf("::%s styles are not shared", pair[0].pseudo)
		}
		before[i] = snapshot(pair[0])
	}
	d.RenderPages(t)
	for i, pair := range pairs {
		if got := snapshot(pair[0]); got != before[i] {
			t.Errorf("::%s style changed by layout:\n got %s\nwant %s", pair[0].pseudo, got, before[i])
		}
	}
}
