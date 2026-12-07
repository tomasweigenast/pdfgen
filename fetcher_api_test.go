package pdfgen_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// schemeFetcher serves every URL with the same stylesheet, records the URLs
// it is asked for, and fails fatally for the URLs that contain "forbidden".
type schemeFetcher struct{ fetched *[]string }

var errForbidden = errors.New("forbidden resource")

func (f schemeFetcher) Fetch(_ context.Context, url string, _ http.Header) (*pdfgen.Response, error) {
	*f.fetched = append(*f.fetched, url)
	if strings.Contains(url, "forbidden") {
		return nil, &pdfgen.FatalError{URL: url, Err: errForbidden}
	}
	return &pdfgen.Response{
		URL: url, Status: 200, MIMEType: "text/css",
		Body: io.NopCloser(strings.NewReader("p { color: red }")),
	}, nil
}

func TestCustomFetcherFatalErrorStopsTheRender(t *testing.T) {
	var fetched []string
	h, err := pdfgen.HTMLFromString(`<link rel="stylesheet" href="https://example.org/forbidden.css"><p>`,
		pdfgen.WithFetcher(schemeFetcher{&fetched}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.Render(pdfgen.Options{})
	var fatal *pdfgen.FatalError
	if !errors.As(err, &fatal) || !errors.Is(err, errForbidden) {
		t.Fatalf("Render error = %v, want the fatal error of the fetcher", err)
	}
	if fatal.URL != "https://example.org/forbidden.css" {
		t.Errorf("fatal error for %q", fatal.URL)
	}
}

func TestRegisteredSchemeResolvesRelativeReferences(t *testing.T) {
	pdfgen.RegisterHierarchicalScheme("pdfgen-api")
	var fetched []string
	h, err := pdfgen.HTMLFromString(`<link rel="stylesheet" href="../style.css"><p>`,
		pdfgen.WithBaseURL("pdfgen-api:dir/sub/index.html"), pdfgen.WithFetcher(schemeFetcher{&fetched}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Render(pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
	// Without registering its scheme, the reference is kept as written.
	h, err = pdfgen.HTMLFromString(`<link rel="stylesheet" href="../style.css"><p>`,
		pdfgen.WithBaseURL("pdfgen-unregistered:dir/sub/index.html"), pdfgen.WithFetcher(schemeFetcher{&fetched}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Render(pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"pdfgen-api:dir/style.css", "../style.css"}; !slices.Equal(fetched, want) {
		t.Errorf("fetched %q, want %q", fetched, want)
	}
}
