package pdfgen_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// assertMeta renders source and compares its metadata with want. The
// attachments, custom and XMP metadata of the document are not part of
// Metadata yet.
func assertMeta(t *testing.T, source string, want pdfgen.Metadata) {
	t.Helper()
	got := docRender(t, fakeHTML(t, source), pdfgen.Options{}).Metadata
	if got.Title != want.Title || got.Description != want.Description || got.Generator != want.Generator ||
		got.Lang != want.Lang || got.Created != want.Created || got.Modified != want.Modified ||
		!slices.Equal(got.Authors, want.Authors) || !slices.Equal(got.Keywords, want.Keywords) {
		t.Errorf("metadata = %+v\nwant %+v", got, want)
	}
}

func TestRenderedMetadataOfEmptyDocument(t *testing.T) {
	testutil.AssertNoLogs(t)
	assertMeta(t, "<body>", pdfgen.Metadata{})
}

func TestRenderedMetadataOfEveryField(t *testing.T) {
	testutil.AssertNoLogs(t)
	assertMeta(t, `
            <html lang="en"><head>
            <meta name=author content="I Me &amp; Myself">
            <meta name=author content="Smith, John">
            <title>Test document</title>
            <h1>Another title</h1>
            <meta name=generator content="Human after all">
            <meta name=generator content="Human">
            <meta name=dummy content=ignored>
            <meta name=dummy>
            <meta content=ignored>
            <meta>
            <meta name=keywords content="html ,	css,
                                         pdf,css">
            <meta name=dcterms.created content=2011-04>
            <meta name=dcterms.created content=2011-05>
            <meta name=dcterms.modified content=2013>
            <meta name=keywords content="Python; pydyf">
            <meta name=description content="Blah… ">
            <meta name=description content="*Oh-no/">
            <meta name=dcterms.modified content=2012>
            </head></html>
        `, pdfgen.Metadata{
		Authors:     []string{"I Me & Myself", "Smith, John"},
		Title:       "Test document",
		Generator:   "Human after all",
		Keywords:    []string{"html", "css", "pdf", "Python; pydyf"},
		Description: "Blah… ",
		Created:     "2011-04",
		Modified:    "2013",
		Lang:        "en",
	})
}

func TestRenderedMetadataFirstTitleAndEmptyAuthor(t *testing.T) {
	testutil.AssertNoLogs(t)
	assertMeta(t, `
            <title>One</title>
            <meta name=Author>
            <title>Two</title>
            <title>Three</title>
            <meta name=author content=Me>
        `, pdfgen.Metadata{Title: "One", Authors: []string{"", "Me"}})
}

func TestRenderedMetadataWithInvalidDate(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	assertMeta(t, `
                <meta name=dcterms.created content=wrong>
                <meta name=author content=Me>
                <title>Title</title>
            `, pdfgen.Metadata{Title: "Title", Authors: []string{"Me"}})
	lines := logs.Lines()
	if len(lines) != 1 {
		t.Fatalf("got %d logs, want 1: %v", len(lines), lines)
	}
	if want := "Invalid date"; !strings.Contains(lines[0], want) {
		t.Errorf("log %q does not contain %q", lines[0], want)
	}
}
