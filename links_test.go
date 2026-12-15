package pdfgen_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// linkCase is what a page of an HTML document is expected to have.
type linkCase struct {
	// base is the base URL of the document, which may be empty.
	base string
	// links and anchors are those of each page, as found in the page.
	links   [][]pdfgen.Link
	anchors []map[string]pdfgen.Rect
	// resolved are the pages once the links of the document are resolved.
	resolved []pdfgen.ResolvedPage
	// warnings are the logs expected from rendering and resolving.
	warnings []string
	// round removes the errors of floating point arithmetic.
	round bool
}

func ext(target string, rect pdfgen.Rect) pdfgen.Link {
	return pdfgen.Link{Kind: "external", Target: target, Rect: rect}
}

func intl(target string, rect pdfgen.Rect) pdfgen.Link {
	return pdfgen.Link{Kind: "internal", Target: target, Rect: rect}
}

func roundRect(r pdfgen.Rect) pdfgen.Rect {
	return pdfgen.Rect{X1: docRound(r.X1), Y1: docRound(r.Y1), X2: docRound(r.X2), Y2: docRound(r.Y2)}
}

// assertLinks renders source and compares the links and anchors of its pages
// with c.
func assertLinks(t *testing.T, source string, c linkCase) {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	var opts []pdfgen.SourceOption
	if c.base != "" {
		opts = append(opts, pdfgen.WithBaseURL(c.base))
	}
	document := docRender(t, fakeHTML(t, source, opts...), pdfgen.Options{})
	round := func(l pdfgen.Link) pdfgen.Link {
		if c.round {
			l.Rect = roundRect(l.Rect)
		}
		return l
	}
	var links [][]pdfgen.Link
	var anchors []map[string]pdfgen.Rect
	for _, page := range document.Pages {
		var pageLinks []pdfgen.Link
		for _, l := range page.Links {
			pageLinks = append(pageLinks, round(l))
		}
		links = append(links, pageLinks)
		pageAnchors := map[string]pdfgen.Rect{}
		for name, r := range page.Anchors {
			if c.round {
				r = roundRect(r)
			}
			pageAnchors[name] = r
		}
		anchors = append(anchors, pageAnchors)
	}
	resolved := pdfgen.ResolvedLinks(document)
	for i := range resolved {
		for j := range resolved[i].Links {
			resolved[i].Links[j] = round(resolved[i].Links[j])
		}
	}

	lines := logs.Lines()
	if len(lines) != len(c.warnings) {
		t.Errorf("got %d logs, want %d:\n%s", len(lines), len(c.warnings), strings.Join(lines, "\n"))
	}
	for i, want := range c.warnings {
		if i < len(lines) && !strings.Contains(lines[i], want) {
			t.Errorf("log %d is %q, want it to contain %q", i, lines[i], want)
		}
	}
	if !reflect.DeepEqual(links, c.links) {
		t.Errorf("links = %+v\nwant %+v", links, c.links)
	}
	if !reflect.DeepEqual(anchors, c.anchors) {
		t.Errorf("anchors = %+v\nwant %+v", anchors, c.anchors)
	}
	if !reflect.DeepEqual(resolved, c.resolved) {
		t.Errorf("resolved links = %+v\nwant %+v", resolved, c.resolved)
	}
}

func TestLinksToExternalAndInternalTargets(t *testing.T) {
	testutil.AssertNoLogs(t)
	assertLinks(t, `
        <style>
            body { font-size: 10px; line-height: 2; width: 200px }
            p { height: 90px; margin: 0 0 10px 0 }
            img { width: 30px; vertical-align: top }
        </style>
        <p><a href="https://example.org"><img src=pattern.png></a></p>
        <p style="padding: 0 10px"><a
            href="#lipsum"><img style="border: solid 1px"
                                src=pattern.png></a></p>
        <p id=hello>Hello, World</p>
        <p id=lipsum>
            <a style="display: block; page-break-before: always; height: 30px"
               href="#hel%6Co"></a>
        </p>
    `, linkCase{
		base: testutil.ResourcePath(t, "<inline HTML>"),
		links: [][]pdfgen.Link{
			{
				ext("https://example.org", pdfgen.Rect{0, 0, 30, 20}),
				ext("https://example.org", pdfgen.Rect{0, 0, 30, 30}),
				intl("lipsum", pdfgen.Rect{10, 100, 42, 120}),
				intl("lipsum", pdfgen.Rect{10, 100, 42, 132}),
			},
			{intl("hello", pdfgen.Rect{0, 0, 200, 30})},
		},
		anchors: []map[string]pdfgen.Rect{
			{"hello": {0, 200, 200, 290}},
			{"lipsum": {0, 0, 200, 90}},
		},
		resolved: []pdfgen.ResolvedPage{
			{
				Links: []pdfgen.Link{
					ext("https://example.org", pdfgen.Rect{0, 0, 30, 20}),
					ext("https://example.org", pdfgen.Rect{0, 0, 30, 30}),
					intl("lipsum", pdfgen.Rect{10, 100, 42, 120}),
					intl("lipsum", pdfgen.Rect{10, 100, 42, 132}),
				},
				Anchors: []pdfgen.ResolvedAnchor{{Name: "hello", X: 0, Y: 200}},
			},
			{
				Links:   []pdfgen.Link{intl("hello", pdfgen.Rect{0, 0, 200, 30})},
				Anchors: []pdfgen.ResolvedAnchor{{Name: "lipsum", X: 0, Y: 0}},
			},
		},
	})
}

// relativeLinkSource has a relative link, whose target depends on the base
// URL of the document.
const relativeLinkSource = `
            <body style="width: 200px">
            <a href="../lipsum/é_%E9" style="display: block; margin: 10px 5px">
        `

func TestLinksResolveRelativeURIAgainstBaseURL(t *testing.T) {
	testutil.AssertNoLogs(t)
	const target = "https://example.org/foo/lipsum/%C3%A9_%E9"
	rect := pdfgen.Rect{5, 10, 195, 10}
	assertLinks(t, relativeLinkSource, linkCase{
		base:     "https://example.org/foo/bar/",
		links:    [][]pdfgen.Link{{ext(target, rect)}},
		anchors:  []map[string]pdfgen.Rect{{}},
		resolved: []pdfgen.ResolvedPage{{Links: []pdfgen.Link{ext(target, rect)}}},
	})
}

func TestLinksEncodeTheNonASCIIPathOfRelativeURI(t *testing.T) {
	testutil.AssertNoLogs(t)
	const target = "https://example.org/foo/lipsum/%C3%A9_%E9"
	rect := pdfgen.Rect{5, 10, 195, 10}
	assertLinks(t, relativeLinkSource, linkCase{
		base:     "https://example.org/foo/bar/",
		links:    [][]pdfgen.Link{{ext(target, rect)}},
		anchors:  []map[string]pdfgen.Rect{{}},
		resolved: []pdfgen.ResolvedPage{{Links: []pdfgen.Link{ext(target, rect)}}},
	})
}

func TestLinksRelativeURIWithoutBaseURLIsKept(t *testing.T) {
	testutil.AssertNoLogs(t)
	rect := pdfgen.Rect{5, 10, 195, 10}
	assertLinks(t, `
            <body style="width: 200px">
            <a href="../lipsum" style="display: block; margin: 10px 5px">
        `, linkCase{
		links:    [][]pdfgen.Link{{ext("../lipsum", rect)}},
		anchors:  []map[string]pdfgen.Rect{{}},
		resolved: []pdfgen.ResolvedPage{{Links: []pdfgen.Link{ext("../lipsum", rect)}}},
	})
}

func TestLinksInternalAndAbsoluteWithoutBaseURL(t *testing.T) {
	testutil.AssertNoLogs(t)
	links := []pdfgen.Link{
		intl("lipsum", pdfgen.Rect{5, 10, 195, 10}),
		ext("https://example.org/", pdfgen.Rect{0, 10, 200, 10}),
	}
	assertLinks(t, `
            <body style="width: 200px">
            <a href="#lipsum" id="lipsum"
                style="display: block; margin: 10px 5px"></a>
            <a href="https://example.org/" style="display: block"></a>
        `, linkCase{
		links:   [][]pdfgen.Link{links},
		anchors: []map[string]pdfgen.Rect{{"lipsum": {5, 10, 195, 10}}},
		resolved: []pdfgen.ResolvedPage{{
			Links:   links,
			Anchors: []pdfgen.ResolvedAnchor{{Name: "lipsum", X: 5, Y: 10}},
		}},
	})
}

func TestLinksToTheAnchorOfTheSameElement(t *testing.T) {
	testutil.AssertNoLogs(t)
	links := []pdfgen.Link{intl("lipsum", pdfgen.Rect{5, 10, 195, 10})}
	assertLinks(t, `
            <body style="width: 200px">
            <a href="#lipsum" style="display: block; margin: 10px 5px" id="lipsum">
        `, linkCase{
		links:   [][]pdfgen.Link{links},
		anchors: []map[string]pdfgen.Rect{{"lipsum": {5, 10, 195, 10}}},
		resolved: []pdfgen.ResolvedPage{{
			Links:   links,
			Anchors: []pdfgen.ResolvedAnchor{{Name: "lipsum", X: 5, Y: 10}},
		}},
	})
}

func TestLinksToMissingAnchorAreDropped(t *testing.T) {
	testutil.AssertNoLogs(t)
	assertLinks(t, `
            <style> a { display: block; height: 15px } </style>
            <body style="width: 200px">
                <a href="#lipsum"></a>
                <a href="#missing" id="lipsum"></a>
        `, linkCase{
		links: [][]pdfgen.Link{{
			intl("lipsum", pdfgen.Rect{0, 0, 200, 15}),
			intl("missing", pdfgen.Rect{0, 15, 200, 30}),
		}},
		anchors: []map[string]pdfgen.Rect{{"lipsum": {0, 15, 200, 30}}},
		resolved: []pdfgen.ResolvedPage{{
			Links:   []pdfgen.Link{intl("lipsum", pdfgen.Rect{0, 0, 200, 15})},
			Anchors: []pdfgen.ResolvedAnchor{{Name: "lipsum", X: 0, Y: 15}},
		}},
		warnings: []string{"ERROR: No anchor #missing for internal URI reference"},
	})
}

func TestLinksAndAnchorsOfTransformedBoxes(t *testing.T) {
	testutil.AssertNoLogs(t)
	links := []pdfgen.Link{intl("lipsum", pdfgen.Rect{30, 10, 70, 210})}
	assertLinks(t, `
            <body style="width: 100px; transform: translateY(100px)">
            <a href="#lipsum" id="lipsum" style="display: block; height: 20px;
                transform: rotate(90deg) scale(2)">
        `, linkCase{
		links:   [][]pdfgen.Link{links},
		anchors: []map[string]pdfgen.Rect{{"lipsum": {70, 10, 30, 210}}},
		resolved: []pdfgen.ResolvedPage{{
			Links:   links,
			Anchors: []pdfgen.ResolvedAnchor{{Name: "lipsum", X: 70, Y: 10}},
		}},
		round: true,
	})
}

func TestLinksToDownloadedAttachments(t *testing.T) {
	testutil.AssertNoLogs(t)
	links := []pdfgen.Link{{Kind: "attachment", Target: "pattern.png", Rect: pdfgen.Rect{5, 10, 195, 10}}}
	assertLinks(t, `
            <body style="width: 200px">
            <a rel=attachment href="pattern.png" download="wow.png"
                style="display: block; margin: 10px 5px">
        `, linkCase{
		links:    [][]pdfgen.Link{links},
		anchors:  []map[string]pdfgen.Rect{{}},
		resolved: []pdfgen.ResolvedPage{{Links: links}},
	})
}

func TestLinksOfAttachmentWithoutHrefAreIgnored(t *testing.T) {
	testutil.AssertNoLogs(t)
	assertLinks(t, `
            <body style="width: 200px">
            <a rel=attachment download="wow.png"
                style="display: block; margin: 10px 5px">
        `, linkCase{
		links:    [][]pdfgen.Link{nil},
		anchors:  []map[string]pdfgen.Rect{{}},
		resolved: []pdfgen.ResolvedPage{{}},
	})
}

func TestLinksWithBaseURLKeepExternalURI(t *testing.T) {
	testutil.AssertNoLogs(t)
	links := []pdfgen.Link{ext("https://example.org", pdfgen.Rect{5, 10, 195, 10})}
	assertLinks(t, `
            <body style="width: 200px">
            <a href="https://example.org"
               style="display: block; margin: 10px 5px">
        `, linkCase{
		base:     "https://example.org",
		links:    [][]pdfgen.Link{links},
		anchors:  []map[string]pdfgen.Rect{{}},
		resolved: []pdfgen.ResolvedPage{{Links: links}},
	})
}

func TestPageLinksAndAnchorsAreCopies(t *testing.T) {
	document := docRender(t, fakeHTML(t, `
		<a href="#x" id="x" style="display: block">a</a>`), pdfgen.Options{})
	page := document.Pages[0]
	if len(page.Links) != 1 || len(page.Anchors) != 1 {
		t.Fatalf("page has %d links and %d anchors, want 1 and 1", len(page.Links), len(page.Anchors))
	}
	page.Links[0].Target = "changed"
	delete(page.Anchors, "x")
	resolved := pdfgen.ResolvedLinks(document)
	if got := resolved[0].Links; len(got) != 1 || got[0].Target != "x" {
		t.Errorf("resolved links = %+v, want the link to x", got)
	}
	if got := resolved[0].Anchors; len(got) != 1 || got[0].Name != "x" {
		t.Errorf("resolved anchors = %+v, want x", got)
	}
}

func TestLinksOfEmptyFlexAndGridItems(t *testing.T) {
	testutil.AssertNoLogs(t)
	tests := []struct {
		name   string
		source string
		rect   pdfgen.Rect
	}{
		{"flex", `<body style="width: 200px">
			<div style="display: flex">
			  <a href="https://example.org" style="width: 10px; height: 10px">`, pdfgen.Rect{0, 0, 10, 10}},
		{"grid", `<body style="width: 200px">
			<div style="display: grid">
			  <a href="https://example.org" style="height: 10px">`, pdfgen.Rect{0, 0, 200, 10}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			link := ext("https://example.org", tt.rect)
			assertLinks(t, tt.source, linkCase{
				base:     "https://example.org",
				links:    [][]pdfgen.Link{{link}},
				anchors:  []map[string]pdfgen.Rect{{}},
				resolved: []pdfgen.ResolvedPage{{Links: []pdfgen.Link{link}}},
			})
		})
	}
}
