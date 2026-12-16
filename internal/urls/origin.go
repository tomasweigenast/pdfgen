package urls

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
)

// errLocalFromRemote is returned for a file: URL referenced by a document
// that is not itself a local file.
var errLocalFromRemote = errors.New("a document that is not a local file cannot load local files")

// ForSource returns the fetcher for the resources of a document or
// stylesheet whose base URL is base. Only a source with a file: base URL
// may load file: URLs, as in browsers: a document fetched over HTTP, or
// passed as a string by a server, could otherwise read any file of the
// machine and embed it in the PDF as an attachment. The rule is enforced
// here, around the fetcher, so that it holds for fetchers of the
// application too. A DefaultFetcher whose AllowedProtocols name file
// explicitly lifts it.
func ForSource(f Fetcher, base string) Fetcher {
	if b, ok := f.(*budgetFetcher); ok {
		return &budgetFetcher{inner: ForSource(b.inner, base), budget: b.budget}
	}
	f = Unwrap(f)
	if f == nil || strings.EqualFold(Scheme(base), "file") || allowsLocalFromAnySource(f) {
		return f
	}
	return &sourceFetcher{inner: f}
}

// Unrestrict returns f without the restriction of ForSource, keeping the
// fetch budget of the rendering, if any.
func Unrestrict(f Fetcher) Fetcher {
	switch f := f.(type) {
	case *budgetFetcher:
		return &budgetFetcher{inner: Unrestrict(f.inner), budget: f.budget}
	case *sourceFetcher:
		return f.inner
	}
	return f
}

// allowsLocalFromAnySource reports whether the caller of f asked for local
// files to be available to every document.
func allowsLocalFromAnySource(f Fetcher) bool {
	d, ok := f.(*DefaultFetcher)
	return ok && d.AllowedProtocols != nil && d.protocolAllowed("file")
}

// Unwrap returns the fetcher that ForSource and WithFetchBudget wrapped, or
// f itself.
func Unwrap(f Fetcher) Fetcher {
	for {
		switch w := f.(type) {
		case *sourceFetcher:
			f = w.inner
		case *budgetFetcher:
			f = w.inner
		default:
			return f
		}
	}
}

// sourceFetcher is the fetcher of a source that may not load local files.
type sourceFetcher struct {
	inner Fetcher
}

func (s *sourceFetcher) Fetch(ctx context.Context, url string, headers http.Header) (*Response, error) {
	if strings.EqualFold(Scheme(url), "file") {
		if fatal := fatalFor(s.inner, url, errLocalFromRemote); fatal != nil {
			return nil, fatal
		}
		return nil, &FetchError{URL: url, Err: errLocalFromRemote}
	}
	return s.inner.Fetch(ctx, url, headers)
}

// fatalFor returns the fatal error that f makes of err, the failure to
// fetch url, or nil when f does not make its errors fatal: a DefaultFetcher
// with FailOnErrors, or a fetcher that does it with a Fatal method.
func fatalFor(f Fetcher, url string, err error) error {
	switch f := f.(type) {
	case *DefaultFetcher:
		if f.FailOnErrors {
			return &FatalError{URL: url, Err: err}
		}
	case interface {
		Fatal(url string, err error) error
	}:
		return f.Fatal(url, err)
	}
	return nil
}

// CacheIdentity returns a comparable value that is the same for two
// fetchers only when a resource that one of them loaded may be served to a
// rendering with the other: same policy, same headers, same restrictions.
// A cache shared by renderings keys what it keeps by it, so that a fetcher
// does not get what another one, more permissive or with other
// credentials, loaded.
func CacheIdentity(f Fetcher) any {
	switch f := f.(type) {
	case nil:
		return nil
	case *sourceFetcher:
		return restricted{CacheIdentity(f.inner)}
	case *budgetFetcher:
		return CacheIdentity(f.inner)
	case *DefaultFetcher:
		if f.TLSConfig != nil || f.proxy != nil {
			// Client certificates and proxies cannot be compared:
			// only the fetcher itself is the same.
			return f
		}
		return defaultPolicy(f)
	}
	if i, ok := f.(interface{ CacheIdentity() any }); ok {
		return i.CacheIdentity()
	}
	return Hashable(f)
}

// Hashable returns v when it can be a map key, which its type being
// comparable does not guarantee: a struct holding an interface may hold a
// value that cannot be hashed. Otherwise it returns a value that is only
// equal to itself, so that what is keyed by it is shared with nothing.
func Hashable(v any) (key any) {
	defer func() {
		if recover() != nil {
			key = new(byte)
		}
	}()
	if !reflect.TypeOf(v).Comparable() {
		return new(byte)
	}
	_ = map[any]struct{}{v: {}}
	return v
}

// restricted is the cache identity of a fetcher that may not load local
// files.
type restricted struct{ inner any }

// defaultPolicy describes what a DefaultFetcher may fetch and how.
func defaultPolicy(f *DefaultFetcher) string {
	var b strings.Builder
	fmt.Fprintf(&b, "default\x00%t\x00%t\x00%q\x00", f.BlockPrivateNetworks, f.AllowRedirects, f.fileRoot)
	if f.AllowedProtocols == nil {
		b.WriteString("*")
	} else {
		protocols := make([]string, len(f.AllowedProtocols))
		for i, p := range f.AllowedProtocols {
			protocols[i] = strings.ToLower(p)
		}
		slices.Sort(protocols)
		fmt.Fprintf(&b, "%q", protocols)
	}
	keys := slices.Sorted(maps.Keys(f.Header))
	for _, k := range keys {
		fmt.Fprintf(&b, "\x00%q=%q", http.CanonicalHeaderKey(k), f.Header[k])
	}
	return b.String()
}
