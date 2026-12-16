package pdfgen

import (
	"context"
	"fmt"
	"io"

	"github.com/tomasweigenast/pdfgen/internal/css/cascade"
	"github.com/tomasweigenast/pdfgen/internal/css/syntax"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// CSS is a stylesheet given by the user, to pass in Options.Stylesheets. It
// is parsed when a document is rendered, so that its @font-face rules
// register their fonts in the font configuration of that rendering.
type CSS struct {
	text      string
	baseURL   string
	mediaType string
	fetcher   Fetcher
}

// CSSFromString makes a stylesheet from a string. Relative URLs in it
// resolve against the base URL given with WithBaseURL, if any.
func CSSFromString(s string, o ...SourceOption) *CSS {
	c := newSourceConfig(o)
	return &CSS{text: s, baseURL: baseURLOf(c.baseURL), mediaType: c.mediaType, fetcher: c.fetcher}
}

// CSSFromBytes makes a stylesheet from b, decoding it as a browser would:
// with the encoding given by WithEncoding, a byte order mark, an @charset
// rule or, failing those, UTF-8. Relative URLs in it resolve against the
// base URL given with WithBaseURL, if any.
func CSSFromBytes(b []byte, o ...SourceOption) *CSS {
	c := newSourceConfig(o)
	// Reading bytes cannot fail.
	css, _ := readCSS(urls.FromBytes(b, c.baseURL), c)
	return css
}

// CSSFromFile reads a stylesheet from a file. Unless WithBaseURL says
// otherwise, relative URLs in it resolve against the file.
func CSSFromFile(path string, o ...SourceOption) (*CSS, error) {
	c := newSourceConfig(o)
	src, err := urls.OpenPath(path, c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("open stylesheet: %w", err)
	}
	return readCSS(src, c)
}

// CSSFromURL fetches a stylesheet. Unless WithBaseURL says otherwise,
// relative URLs in it resolve against the final URL of the response.
//
// CSSFromURL is CSSFromURLContext with context.Background().
func CSSFromURL(url string, o ...SourceOption) (*CSS, error) {
	return CSSFromURLContext(context.Background(), url, o...)
}

// CSSFromURLContext is CSSFromURL with a context, which the fetch uses.
func CSSFromURLContext(ctx context.Context, url string, o ...SourceOption) (*CSS, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("fetch stylesheet: %w", err)
	}
	c := newSourceConfig(o)
	fetcher := c.fetcherOrDefault()
	defer closeIdleFetcher(fetcher)
	src, err := urls.OpenURL(ctx, internalFetcher(fetcher), url, c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("fetch stylesheet: %w", err)
	}
	return readCSS(src, c)
}

// CSSFromReader reads a stylesheet from r. Without WithBaseURL, relative
// URLs in it resolve against the name of r when it has a Name method, as an
// opened *os.File other than the standard input does. It does not close r.
func CSSFromReader(r io.Reader, o ...SourceOption) (*CSS, error) {
	c := newSourceConfig(o)
	return readCSS(urls.FromReader(r, readerName(r), c.baseURL), c)
}

// CSSGuess opens s as a URL when it starts with a scheme, and as a file path
// otherwise.
//
// CSSGuess is CSSGuessContext with context.Background().
func CSSGuess(s string, o ...SourceOption) (*CSS, error) {
	return CSSGuessContext(context.Background(), s, o...)
}

// CSSGuessContext is CSSGuess with a context, which fetching a URL uses.
func CSSGuessContext(ctx context.Context, s string, o ...SourceOption) (*CSS, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("fetch stylesheet: %w", err)
	}
	c := newSourceConfig(o)
	fetcher := c.fetcherOrDefault()
	defer closeIdleFetcher(fetcher)
	src, err := urls.Guess(ctx, internalFetcher(fetcher), s, c.baseURL)
	if err != nil {
		return nil, err
	}
	return readCSS(src, c)
}

// readCSS decodes the body of src as browsers do, honoring a byte order
// mark, the transport encoding and @charset, and closes it.
func readCSS(src *urls.Source, c *sourceConfig) (*CSS, error) {
	defer src.Body.Close()
	data, err := io.ReadAll(src.Body)
	if err != nil {
		return nil, fmt.Errorf("read stylesheet: %w", err)
	}
	protocol := src.ProtocolEncoding
	if c.encoding != "" {
		protocol = c.encoding
	}
	text, _ := syntax.DecodeStylesheetBytes(data, protocol, nil)
	return &CSS{text: text, baseURL: src.BaseURL, mediaType: c.mediaType, fetcher: c.fetcher}, nil
}

// stylesheet parses the stylesheet in env. A stylesheet made with its own
// media type or fetcher keeps them for its @media and @import rules. The
// error is a fatal fetching error met while importing other stylesheets.
func (c *CSS) stylesheet(ctx context.Context, env *cascade.Environment) (*cascade.Stylesheet, error) {
	local := *env
	if c.mediaType != "" {
		local.MediaType = c.mediaType
	}
	if c.fetcher != nil {
		local.Fetcher = withContext(internalFetcher(c.fetcher), ctx)
	}
	// The stylesheets of the caller are not restricted by the document they
	// style: one without a base URL is the caller's own text and may load
	// local files, one from elsewhere only if it is a local file itself.
	local.Fetcher = urls.Unrestrict(local.Fetcher)
	if c.baseURL != "" {
		local.Fetcher = urls.ForSource(local.Fetcher, c.baseURL)
	}
	sheet := cascade.ParseStylesheet(c.text, c.baseURL, &local)
	if err := local.Err(); err != nil {
		return nil, err
	}
	return sheet, nil
}
