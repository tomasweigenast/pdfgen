package pdfgen

import (
	"context"
	"fmt"
	"io"

	"github.com/tomasweigenast/pdfgen/internal/html"
	"github.com/tomasweigenast/pdfgen/internal/logging"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// HTML is a parsed HTML document, ready to be rendered. Rendering does not
// modify it, so it can be rendered more than once, with different options,
// including by several goroutines at the same time.
type HTML struct {
	doc       *html.Document
	fetcher   Fetcher
	mediaType string
	// sourceBase is the base URL of the source, before any <base> element:
	// it decides whether the document may load local files (see
	// fetcherForSource).
	sourceBase string
	// uaStylesheets replace the default user agent stylesheets when not
	// nil. Only the tests set them.
	uaStylesheets []*CSS
}

// HTMLFromString parses HTML held in a string. Relative references resolve
// against the base URL given with WithBaseURL, if any.
func HTMLFromString(s string, o ...SourceOption) (*HTML, error) {
	c := newSourceConfig(o)
	logging.Progressf("Step 1 - Parsing HTML")
	doc, err := html.ParseString(s, baseURLOf(c.baseURL))
	if err != nil {
		return nil, err
	}
	return newHTML(doc, c, baseURLOf(c.baseURL)), nil
}

// HTMLFromBytes parses HTML held in b, decoding it as a browser would: with
// the encoding given by WithEncoding, a byte order mark, a meta element or,
// failing those, windows-1252. Relative references resolve against the
// base URL given with WithBaseURL, if any.
func HTMLFromBytes(b []byte, o ...SourceOption) (*HTML, error) {
	c := newSourceConfig(o)
	return parseSource(urls.FromBytes(b, c.baseURL), c)
}

// HTMLFromFile reads and parses an HTML file. Unless WithBaseURL says
// otherwise, relative references resolve against the file.
func HTMLFromFile(path string, o ...SourceOption) (*HTML, error) {
	c := newSourceConfig(o)
	src, err := urls.OpenPath(path, c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("open document: %w", err)
	}
	return parseSource(src, c)
}

// HTMLFromURL fetches and parses an HTML document. Unless WithBaseURL says
// otherwise, relative references resolve against the final URL of the
// response, after redirects.
//
// HTMLFromURL is HTMLFromURLContext with context.Background().
func HTMLFromURL(url string, o ...SourceOption) (*HTML, error) {
	return HTMLFromURLContext(context.Background(), url, o...)
}

// HTMLFromURLContext is HTMLFromURL with a context, which the fetch uses.
// The resources of the document are fetched when it is rendered, with the
// context of the rendering.
func HTMLFromURLContext(ctx context.Context, url string, o ...SourceOption) (*HTML, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("fetch document: %w", err)
	}
	c := newSourceConfig(o)
	c.fetcher = c.fetcherOrDefault()
	defer closeIdleFetcher(c.fetcher)
	src, err := urls.OpenURL(ctx, internalFetcher(c.fetcher), url, c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("fetch document: %w", err)
	}
	return parseSource(src, c)
}

// HTMLFromReader reads and parses an HTML document from r. Without
// WithBaseURL, relative references resolve against the name of r when it
// has a Name method, as an opened *os.File other than the standard input
// does; otherwise the document has no base URL and they cannot be resolved.
// It does not close r.
func HTMLFromReader(r io.Reader, o ...SourceOption) (*HTML, error) {
	c := newSourceConfig(o)
	return parseSource(urls.FromReader(r, readerName(r), c.baseURL), c)
}

// HTMLGuess opens s as a URL when it starts with a scheme, and as a file
// path otherwise.
//
// HTMLGuess is HTMLGuessContext with context.Background().
func HTMLGuess(s string, o ...SourceOption) (*HTML, error) {
	return HTMLGuessContext(context.Background(), s, o...)
}

// HTMLGuessContext is HTMLGuess with a context, which fetching a URL uses.
func HTMLGuessContext(ctx context.Context, s string, o ...SourceOption) (*HTML, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("fetch document: %w", err)
	}
	c := newSourceConfig(o)
	c.fetcher = c.fetcherOrDefault()
	defer closeIdleFetcher(c.fetcher)
	src, err := urls.Guess(ctx, internalFetcher(c.fetcher), s, c.baseURL)
	if err != nil {
		return nil, err
	}
	return parseSource(src, c)
}

// parseSource parses the body of src and closes it.
func parseSource(src *urls.Source, c *sourceConfig) (*HTML, error) {
	defer src.Body.Close()
	logging.Progressf("Step 1 - Parsing HTML - %s", src.BaseURL)
	doc, err := html.Parse(src.Body, c.encoding, src.BaseURL, html.WithTransportEncoding(src.ProtocolEncoding))
	if err != nil {
		return nil, err
	}
	return newHTML(doc, c, src.BaseURL), nil
}

// newHTML returns the document parsed from a source whose base URL is base,
// before any <base> element: it decides whether the document may load
// local files (see fetcherForSource).
func newHTML(doc *html.Document, c *sourceConfig, base string) *HTML {
	mediaType := c.mediaType
	if mediaType == "" {
		mediaType = DefaultMediaType
	}
	return &HTML{doc: doc, fetcher: c.fetcherOrDefault(), mediaType: mediaType, sourceBase: base}
}

// baseURLOf turns a base URL option into a URL: file paths become file URLs
// and an empty value stays empty.
func baseURLOf(base string) string {
	if base == "" {
		return ""
	}
	return urls.EnsureURL(base)
}
