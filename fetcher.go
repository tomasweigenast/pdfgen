package pdfgen

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// Fetcher retrieves the resources a document refers to: stylesheets,
// images, fonts and other documents. Implement it to serve them from
// somewhere other than the file system and the network.
//
// An error returned by Fetch is reported through the logging output and the
// resource is skipped, unless it is or wraps a *FatalError: then the
// rendering stops with an error that wraps it. Fetch may be called by
// several goroutines at the same time when the fetcher is shared by
// renderings running concurrently. The caller closes the Body of the
// response.
type Fetcher interface {
	Fetch(ctx context.Context, url string, headers http.Header) (*Response, error)
}

// Response is what a Fetcher returns for a URL.
type Response struct {
	// URL is the address the content came from, after any redirects.
	// Relative references in the content resolve against it.
	URL string
	// Status is the HTTP status code, or 200 for other schemes.
	Status int
	// Header holds the HTTP response headers; it may be nil.
	Header http.Header
	// MIMEType is the media type without parameters, in lower case, such
	// as "text/css". Empty or "text/plain" means that the source does not
	// say.
	MIMEType string
	// Encoding is the charset parameter of the content type, if any.
	Encoding string
	// Body is the content. The caller closes it.
	Body io.ReadCloser
}

// FatalError is an error of a Fetcher that stops the rendering instead of
// skipping the resource. DefaultFetcher returns it for every error when its
// FailOnErrors field is set. The error of the rendering wraps it: test for
// it with errors.As.
type FatalError struct {
	// URL is the URL that could not be fetched.
	URL string
	// Err is the cause.
	Err error
}

// Error names the URL; the cause is in Err.
func (e *FatalError) Error() string { return fmt.Sprintf("Error fetching %q", e.URL) }

// Unwrap returns the cause.
func (e *FatalError) Unwrap() error { return e.Err }

// FetchError is the error of DefaultFetcher for a resource that it cannot
// fetch, unless FailOnErrors makes it a *FatalError. The resource is
// skipped and the document is rendered without it.
type FetchError struct {
	// URL is the URL that could not be fetched.
	URL string
	// Err is the cause, such as an *HTTPError or a network error.
	Err error
}

// Error returns the message of the cause.
func (e *FetchError) Error() string { return e.Err.Error() }

// Unwrap returns the cause.
func (e *FetchError) Unwrap() error { return e.Err }

// HTTPError is the cause of a fetch error of DefaultFetcher for an HTTP
// response whose status is not 2xx.
type HTTPError struct {
	// Status is the HTTP status code of the response.
	Status int
	// URL is the requested URL.
	URL string
}

// Error gives the status code and its text.
func (e *HTTPError) Error() string {
	return fmt.Sprintf("HTTP Error %d: %s", e.Status, http.StatusText(e.Status))
}

// DefaultFetcher fetches file:, http:, https: and data: URLs. Other schemes,
// FTP included, are rejected with an error.
//
// The zero value is ready to use and safe for untrusted documents: it has
// no timeout, refuses redirects and refuses connections to private
// networks. NewDefaultFetcher returns the recommended settings: a timeout of
// 10 seconds and redirects followed. Set the fields before the first call
// to Fetch: later changes are ignored. A DefaultFetcher must not be copied
// after its first use; share a pointer instead. A DefaultFetcher can be used
// by several goroutines at the same time, and a nil *DefaultFetcher behaves
// like the zero value.
type DefaultFetcher struct {
	// Timeout bounds connecting, waiting for the response headers and each
	// wait for more of the body, like a socket timeout: a body that keeps
	// arriving may take longer in total. Zero or less means no limit.
	Timeout time.Duration
	// TLSConfig configures HTTPS connections; nil uses the defaults.
	TLSConfig *tls.Config
	// Header holds request headers added to the defaults (User-Agent,
	// Accept and Accept-Encoding).
	Header http.Header
	// AllowedProtocols lists the schemes that may be fetched, compared
	// case-insensitively. Nil allows all of them; an empty slice, none.
	AllowedProtocols []string
	// AllowRedirects makes HTTP redirects be followed. Otherwise a redirect
	// is an error.
	AllowRedirects bool
	// FailOnErrors makes every error a *FatalError.
	FailOnErrors bool
	// AllowPrivateNetworks allows HTTP connections to loopback, private,
	// link-local (such as the 169.254.169.254 metadata service), shared
	// (100.64.0.0/10), multicast and unspecified addresses. By default they
	// are refused, so that a document cannot make the renderer reach the
	// machine or network it runs on. The check is made on the address being
	// dialled, after name resolution, so that it also holds for redirects
	// and for names that resolve differently from one lookup to the next.
	// Set it to render documents served from such addresses, such as
	// http://localhost.
	AllowPrivateNetworks bool

	once  sync.Once
	inner *urls.DefaultFetcher
}

// zeroDefaultFetcher does the fetches of a nil *DefaultFetcher.
var zeroDefaultFetcher DefaultFetcher

// NewDefaultFetcher returns a fetcher with a 10 second timeout that follows
// redirects and refuses connections to private networks.
func NewDefaultFetcher() *DefaultFetcher {
	return &DefaultFetcher{Timeout: 10 * time.Second, AllowRedirects: true}
}

// internal returns the fetcher that does the work, made from the fields of
// f the first time it is needed.
func (f *DefaultFetcher) internal() *urls.DefaultFetcher {
	if f == nil {
		f = &zeroDefaultFetcher
	}
	f.once.Do(func() {
		f.inner = &urls.DefaultFetcher{
			Timeout:              f.Timeout,
			TLSConfig:            f.TLSConfig,
			Header:               f.Header.Clone(),
			AllowedProtocols:     f.AllowedProtocols,
			AllowRedirects:       f.AllowRedirects,
			FailOnErrors:         f.FailOnErrors,
			BlockPrivateNetworks: !f.AllowPrivateNetworks,
		}
	})
	return f.inner
}

// Fetch implements Fetcher. Its errors are a *FetchError, or a *FatalError
// when FailOnErrors is set.
func (f *DefaultFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*Response, error) {
	resp, err := f.internal().Fetch(ctx, url, headers)
	if err != nil {
		// The internal fetcher makes the errors fatal itself, since the
		// internal packages call it directly. Here that is done below.
		var internalFatal *urls.FatalError
		if errors.As(err, &internalFatal) {
			err = internalFatal.Err
		}
		var cause error = publicCause(err)
		var fetchErr *urls.FetchError
		if errors.As(err, &fetchErr) {
			cause = publicCause(fetchErr.Err)
		}
		if f != nil && f.FailOnErrors {
			return nil, &FatalError{URL: url, Err: cause}
		}
		return nil, &FetchError{URL: url, Err: cause}
	}
	return &Response{
		URL:      resp.URL,
		Status:   resp.Status,
		Header:   resp.Header,
		MIMEType: resp.MIMEType,
		Encoding: resp.Encoding,
		Body:     resp.Body,
	}, nil
}

// publicCause replaces the internal HTTP error type by HTTPError.
func publicCause(err error) error {
	var httpErr *urls.HTTPError
	if errors.As(err, &httpErr) && err == error(httpErr) {
		return &HTTPError{Status: httpErr.Status, URL: httpErr.URL}
	}
	return err
}

// closeIdleFetcher closes the HTTP connections that f keeps open for later
// requests, when f is a *DefaultFetcher, so that a rendering leaves no
// connection, nor the goroutines serving it, behind.
func closeIdleFetcher(f Fetcher) {
	if d, ok := f.(*DefaultFetcher); ok && d != nil {
		urls.CloseIdle(d.internal())
	}
}

// publicFatalError is the error of a fatal fetch of an internal default
// fetcher, which errors.As also matches to a *FatalError.
type publicFatalError struct {
	err error
	pub *FatalError
}

func (e *publicFatalError) Error() string { return e.err.Error() }
func (e *publicFatalError) Unwrap() error { return e.err }

func (e *publicFatalError) As(target any) bool {
	if t, ok := target.(**FatalError); ok {
		*t = e.pub
		return true
	}
	return false
}

// publicFatal returns err so that errors.As finds a *FatalError in it when it
// holds the fatal error of an internal default fetcher.
func publicFatal(err error) error {
	var pub *FatalError
	if err == nil || errors.As(err, &pub) {
		return err
	}
	var fatal *urls.FatalError
	if !errors.As(err, &fatal) {
		return err
	}
	cause := fatal.Err
	var fetchErr *urls.FetchError
	if errors.As(cause, &fetchErr) {
		cause = publicCause(fetchErr.Err)
	}
	return &publicFatalError{err: err, pub: &FatalError{URL: fatal.URL, Err: cause}}
}

// fetcherAdapter serves a Fetcher to the internal packages. It is a
// comparable value, so that adapters of the same fetcher are equal.
type fetcherAdapter struct{ f Fetcher }

// internalFetcher returns the fetcher that the internal packages use for f.
func internalFetcher(f Fetcher) urls.Fetcher {
	if f == nil {
		return nil
	}
	if d, ok := f.(*DefaultFetcher); ok {
		// The internal packages see the policy of a default fetcher, to
		// restrict the documents that may load local files and to share
		// what renderings with the same policy fetched.
		return d.internal()
	}
	if !reflect.TypeOf(f).Comparable() {
		// Adapters are map keys of the caches: a fetcher that cannot be
		// compared is the same only as itself.
		return &fetcherAdapter{f}
	}
	return fetcherAdapter{f}
}

// Fatal returns the error that stops the rendering when the fetcher makes
// its errors fatal (a DefaultFetcher with FailOnErrors), and nil otherwise.
func (a fetcherAdapter) Fatal(url string, err error) error {
	if d, ok := a.f.(*DefaultFetcher); ok && d != nil && d.FailOnErrors {
		return &urls.FatalError{URL: url, Err: &FatalError{URL: url, Err: err}}
	}
	return nil
}

// CacheIdentity tells the caches of the internal packages when the resources
// that a fetcher loaded may be served to a rendering with another (see
// urls.CacheIdentity): a DefaultFetcher by its policy, any other fetcher
// only by itself.
func (a fetcherAdapter) CacheIdentity() any {
	if d, ok := a.f.(*DefaultFetcher); ok {
		return urls.CacheIdentity(d.internal())
	}
	return urls.Hashable(a.f)
}

// fetcherForSource returns the fetcher that the internal packages use for the
// resources of a document whose base URL is base. Only a source with a file:
// base URL may load file: URLs (see urls.ForSource), unless the
// AllowedProtocols of a DefaultFetcher name file explicitly.
func fetcherForSource(f Fetcher, base string) urls.Fetcher {
	inner := internalFetcher(f)
	if d, ok := f.(*DefaultFetcher); ok && d != nil && slices.ContainsFunc(d.AllowedProtocols, func(p string) bool {
		return strings.EqualFold(p, "file")
	}) {
		return inner
	}
	return urls.ForSource(inner, base)
}

func (a fetcherAdapter) Fetch(ctx context.Context, url string, headers http.Header) (*urls.Response, error) {
	resp, err := a.f.Fetch(ctx, url, headers)
	if err != nil {
		var fatal *FatalError
		if errors.As(err, &fatal) {
			// The internal packages stop the rendering on their own fatal
			// error type, which keeps err in its chain for errors.As.
			return nil, &urls.FatalError{URL: fatal.URL, Err: err}
		}
		return nil, err
	}
	if resp == nil {
		return nil, fmt.Errorf("fetch %s: the fetcher returned no response", url)
	}
	out := &urls.Response{
		URL:      resp.URL,
		Status:   resp.Status,
		Header:   resp.Header,
		MIMEType: resp.MIMEType,
		Encoding: resp.Encoding,
		Body:     resp.Body,
	}
	return out, nil
}

// contextFetcher fetches with ctx the resources that are requested with a
// context that cannot be canceled, so that the context of a rendering or a
// writing reaches every fetch made for it.
type contextFetcher struct {
	f   urls.Fetcher
	ctx context.Context
}

// withContext returns f fetching with ctx, or f itself when ctx cannot be
// canceled.
func withContext(f urls.Fetcher, ctx context.Context) urls.Fetcher {
	if f == nil || ctx.Done() == nil {
		return f
	}
	return contextFetcher{f, ctx}
}

// CacheIdentity is that of the fetcher behind c: the context of a rendering
// does not change what is loaded.
func (c contextFetcher) CacheIdentity() any { return urls.CacheIdentity(c.f) }

func (c contextFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*urls.Response, error) {
	if err := c.ctx.Err(); err != nil {
		return nil, err
	}
	if ctx.Done() == nil {
		ctx = c.ctx
	}
	return c.f.Fetch(ctx, url, headers)
}
