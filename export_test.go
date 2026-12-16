package pdfgen

import (
	"context"
	"io"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/computed"
	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// UseTestUA makes h render with the test user agent stylesheet, which
// declares the test font, instead of the default one.
func UseTestUA(t testing.TB, h *HTML) {
	t.Helper()
	// The path does not depend on the working directory, which tests
	// change.
	_, file, _, _ := runtime.Caller(0)
	css, err := CSSFromFile(filepath.Join(filepath.Dir(file), "testdata", "resources", "test_ua.css"))
	if err != nil {
		t.Fatalf("open the test user agent stylesheet: %v", err)
	}
	h.uaStylesheets = []*CSS{css}
}

// ParsedDocument returns the parsed HTML document of h.
func ParsedDocument(h *HTML) *html.Document { return h.doc }

// BeforeHeading returns the style of h1::before in a document styled by c
// as a user stylesheet, with the default user agent stylesheet.
func BeforeHeading(t testing.TB, c *CSS) *computed.Style {
	t.Helper()
	doc, err := html.ParseString("<h1>", "")
	if err != nil {
		t.Fatal(err)
	}
	env := &cascade.Environment{MediaType: DefaultMediaType, FontConfig: NewFontConfiguration().config}
	sheet, err := c.stylesheet(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	styleFor, err := cascade.ComputeAll(doc, cascade.Options{Environment: env, UserStylesheets: []*cascade.Stylesheet{sheet}})
	if err != nil {
		t.Fatal(err)
	}
	for _, el := range doc.Elements() {
		if el.LocalName() == "h1" {
			return styleFor.Get(el, "before")
		}
	}
	t.Fatal("no h1 element")
	return nil
}

// ReadAttachment reads the source of a, as writing a PDF file does, and
// returns its content and its URL.
func ReadAttachment(a *Attachment) (content []byte, url string, err error) {
	src, err := a.source(context.Background())
	if err != nil {
		return nil, "", err
	}
	defer src.Body.Close()
	content, err = io.ReadAll(src.Body)
	return content, src.BaseURL, err
}

// JPEGQualityOf returns the JPEG quality that rendering with o asks of the
// images.
func JPEGQualityOf(o Options) int { return o.jpegQuality() }

// RestoreLogger puts the logger of the package back as it was when t ends.
func RestoreLogger(t testing.TB) {
	t.Cleanup(logging.SetOutput(io.Discard, logging.Silent))
}
