package pdfgen_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// The errors of DefaultFetcher are exported types that callers can test.
func TestDefaultFetcherErrorTypes(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	ctx := context.Background()

	t.Run("zero value refuses private networks", func(t *testing.T) {
		_, err := new(pdfgen.DefaultFetcher).Fetch(ctx, srv.URL, nil)
		var fetchErr *pdfgen.FetchError
		if !errors.As(err, &fetchErr) || fetchErr.URL != srv.URL {
			t.Fatalf("error %v (%T), want a *FetchError for %s", err, err, srv.URL)
		}
	})
	t.Run("constructor refuses private networks", func(t *testing.T) {
		if _, err := pdfgen.NewDefaultFetcher().Fetch(ctx, srv.URL, nil); err == nil {
			t.Fatal("fetched a loopback address")
		}
	})
	t.Run("HTTP status", func(t *testing.T) {
		_, err := localFetcher().Fetch(ctx, srv.URL, nil)
		var fetchErr *pdfgen.FetchError
		var httpErr *pdfgen.HTTPError
		if !errors.As(err, &fetchErr) || !errors.As(err, &httpErr) || httpErr.Status != http.StatusNotFound {
			t.Fatalf("error %v (%T), want a *FetchError wrapping a 404 *HTTPError", err, err)
		}
	})
	t.Run("fail on errors", func(t *testing.T) {
		f := localFetcher()
		f.FailOnErrors = true
		_, err := f.Fetch(ctx, srv.URL, nil)
		var fatal *pdfgen.FatalError
		var httpErr *pdfgen.HTTPError
		if !errors.As(err, &fatal) || !errors.As(err, &httpErr) {
			t.Fatalf("error %v (%T), want a *FatalError wrapping an *HTTPError", err, err)
		}
	})
}

// A *FatalError of a custom fetcher stops the rendering, and the error of
// the rendering wraps it.
func TestCustomFetcherFatalErrorIsWrapped(t *testing.T) {
	cause := errors.New("denied")
	f := fetcherFunc(func(_ context.Context, url string, _ http.Header) (*pdfgen.Response, error) {
		return nil, &pdfgen.FatalError{URL: url, Err: cause}
	})
	h, err := pdfgen.HTMLFromString(`<img src="x.png">`, pdfgen.WithBaseURL("app:dir/"), pdfgen.WithFetcher(f))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.Render(pdfgen.Options{})
	var fatal *pdfgen.FatalError
	if !errors.As(err, &fatal) || !errors.Is(err, cause) {
		t.Fatalf("error %v, want one wrapping the *FatalError of the fetcher", err)
	}
}

// A nil *DefaultFetcher fetches like the zero value instead of panicking.
func TestNilDefaultFetcher(t *testing.T) {
	var f *pdfgen.DefaultFetcher
	resp, err := f.Fetch(context.Background(), "data:text/plain,hi", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	var fetchErr *pdfgen.FetchError
	if _, err := f.Fetch(context.Background(), srv.URL, nil); !errors.As(err, &fetchErr) {
		t.Fatalf("error %v (%T), want a *FetchError", err, err)
	}
}

// The fields of a DefaultFetcher are read at its first fetch; later changes
// are ignored.
func TestDefaultFetcherFieldsReadOnce(t *testing.T) {
	none := &pdfgen.DefaultFetcher{AllowedProtocols: []string{}}
	if _, err := none.Fetch(context.Background(), "data:text/plain,a", nil); err == nil {
		t.Fatal("an empty AllowedProtocols allowed data:")
	}
	f := &pdfgen.DefaultFetcher{}
	resp, err := f.Fetch(context.Background(), "data:text/plain,a", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	f.AllowedProtocols = []string{}
	resp, err = f.Fetch(context.Background(), "data:text/plain,b", nil)
	if err != nil {
		t.Fatalf("change after the first fetch was applied: %v", err)
	}
	resp.Body.Close()
}
