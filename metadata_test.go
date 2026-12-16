package pdfgen_test

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// assertMeta renders source and compares its metadata with want. The
// attachments of the document are not part of Metadata yet.
func assertMeta(t *testing.T, source string, want pdfgen.Metadata) {
	t.Helper()
	got := docRender(t, fakeHTML(t, source), pdfgen.Options{}).Metadata
	if got.Title != want.Title || got.Description != want.Description || got.Generator != want.Generator ||
		got.Lang != want.Lang || got.Created != want.Created || got.Modified != want.Modified ||
		!slices.Equal(got.Authors, want.Authors) || !slices.Equal(got.Keywords, want.Keywords) ||
		!maps.Equal(got.Custom, want.Custom) || len(got.XMPMetadata) != len(want.XMPMetadata) {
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
		Custom:      map[string]string{"dummy": "ignored"},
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

func TestCustomMetadata(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writeFakePDF(t, fakeHTML(t, `<meta name=key content=value />`), pdfgen.Options{CustomMetadata: true})
	if !bytes.Contains(out, []byte("/key")) || !bytes.Contains(out, []byte("value")) {
		t.Errorf("PDF has no custom metadata:\n%s", out)
	}
}

// fakeHTMLFromLatin1 parses an HTML document encoded in ISO-8859-1, as
// read from a file.
func fakeHTMLFromLatin1(t *testing.T, source string) *pdfgen.HTML {
	t.Helper()
	encoded := make([]byte, 0, len(source))
	for _, r := range source {
		encoded = append(encoded, byte(r))
	}
	return withTestUA(t, func() (*pdfgen.HTML, error) { return pdfgen.HTMLFromReader(bytes.NewReader(encoded)) })
}

func TestCustomMetadataWithoutASCIIName(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writeFakePDF(t, fakeHTMLFromLatin1(t, `<meta name=é content=value />`), pdfgen.Options{CustomMetadata: true})
	if bytes.Contains(out, []byte("value")) {
		t.Errorf("PDF has custom metadata without a name:\n%s", out)
	}
}

func TestCustomMetadataWithPartlyASCIIName(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writeFakePDF(t, fakeHTMLFromLatin1(t, `<meta name=a.b/céd0 content=value />`), pdfgen.Options{CustomMetadata: true})
	if !bytes.Contains(out, []byte("/abcd0")) || !bytes.Contains(out, []byte("value")) {
		t.Errorf("PDF has no custom metadata named abcd0:\n%s", out)
	}
}

func TestCustomMetadataIsOptional(t *testing.T) {
	testutil.AssertNoLogs(t)
	out := writeFakePDF(t, fakeHTML(t, `<meta name=key content=value />`), pdfgen.Options{})
	if bytes.Contains(out, []byte("/key")) {
		t.Errorf("PDF has custom metadata without the option:\n%s", out)
	}
}

func TestXMPMetadataFetchErrors(t *testing.T) {
	testutil.AssertNoLogs(t)
	h := fakeHTML(t, "abc", pdfgen.WithFetcher(newFetchCustom(t)))
	err := h.WritePDF(new(bytes.Buffer), pdfgen.Options{XMPMetadata: []string{"file://forbidden.css"}})
	fetchFatal(t, err, "Forbidden URL")
}

func TestXMPMetadataMissingFileStopsTheWriting(t *testing.T) {
	testutil.AssertNoLogs(t)
	doc := docRender(t, fakeHTML(t, "abc"), pdfgen.Options{})
	missing := filepath.Join(t.TempDir(), "missing.xmp")
	var out bytes.Buffer
	err := doc.WritePDF(&out, pdfgen.Options{XMPMetadata: []string{missing}})
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("WritePDF error = %v, want a missing file", err)
	}
	if out.Len() != 0 {
		t.Errorf("WritePDF wrote %d bytes before failing", out.Len())
	}
}

func TestXMPMetadataIsReadWithoutVariant(t *testing.T) {
	testutil.AssertNoLogs(t)
	path := filepath.Join(t.TempDir(), "meta.xmp")
	if err := os.WriteFile(path, []byte("<x:custom/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := docRender(t, fakeHTML(t, "abc"), pdfgen.Options{})
	doc.Metadata.XMPFragments = [][]byte{[]byte("<x:inline/>")}
	var out bytes.Buffer
	if err := doc.WritePDF(&out, pdfgen.Options{UncompressedPDF: true, XMPMetadata: []string{path}}); err != nil {
		t.Fatal(err)
	}
	// Only the PDF variants write an XMP metadata packet.
	if bytes.Contains(out.Bytes(), []byte("/Metadata")) || bytes.Contains(out.Bytes(), []byte("x:custom")) {
		t.Errorf("PDF has XMP metadata without a variant:\n%s", out.Bytes())
	}
}
