package pdfgen_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// servedFetcher remembers the URLs that its fetcher served.
type servedFetcher struct {
	pdfgen.Fetcher
	mu     sync.Mutex
	served []string
}

func (f *servedFetcher) Fetch(ctx context.Context, url string, h http.Header) (*pdfgen.Response, error) {
	resp, err := f.Fetcher.Fetch(ctx, url, h)
	if err == nil {
		f.mu.Lock()
		f.served = append(f.served, url)
		f.mu.Unlock()
	}
	return resp, err
}

// TestAllowedProtocolsKeepLocalFilesFromRemoteDocuments checks the
// documented way of rendering a remote document without letting it read
// local files: with AllowedProtocols limited to HTTP, no reference to a
// file: URL, whatever its kind, is served, and the file does not reach the
// PDF.
func TestAllowedProtocolsKeepLocalFilesFromRemoteDocuments(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("SECRET-6b1f"), 0o600); err != nil {
		t.Fatal(err)
	}
	u := urls.PathToURL(secret)
	page := `<!DOCTYPE html>
<link rel="attachment" href="` + u + `">
<link rel="stylesheet" href="` + u + `">
<style>@import url("` + u + `"); @font-face { font-family: s; src: url("` + u + `") }</style>
<p style="font-family: s">x<a rel="attachment" href="` + u + `">a</a><img src="` + u + `">
<svg width="10" height="10"><image href="` + u + `" width="10" height="10"/></svg>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, page)
	}))
	defer srv.Close()

	restricted := loopbackFetcher()
	restricted.AllowedProtocols = []string{"http", "https"}
	f := &servedFetcher{Fetcher: restricted}
	h, err := pdfgen.HTMLFromURL(srv.URL, pdfgen.WithFetcher(f))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := doc.WritePDF(&out, pdfgen.Options{UncompressedPDF: true}); err != nil {
		t.Fatal(err)
	}
	for _, s := range f.served {
		if strings.HasPrefix(s, "file:") {
			t.Errorf("served %s", s)
		}
	}
	if strings.Contains(out.String(), "SECRET-6b1f") {
		t.Error("the local file reached the PDF")
	}
}

// The default fetcher does not let a document reach the machine or network
// the renderer runs on: an internal service answering on the loopback
// address is not fetched, and its response does not reach the PDF.
func TestDefaultFetcherKeepsPrivateNetworksFromDocuments(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		io.WriteString(w, "INTERNAL-9c2e")
	}))
	defer srv.Close()
	page := `<link rel="attachment" href="` + srv.URL + `/admin"><img src="` + srv.URL + `/a.png"><p>x`
	for _, h := range []*pdfgen.HTML{
		fromString(t, page),
		fromString(t, page, pdfgen.WithFetcher(pdfgen.NewDefaultFetcher())),
	} {
		var out strings.Builder
		if err := h.WritePDF(&out, pdfgen.Options{UncompressedPDF: true}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "INTERNAL-9c2e") {
			t.Error("the response of a loopback service reached the PDF")
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the loopback service got %d requests", n)
	}
	if _, err := pdfgen.HTMLFromURL(srv.URL); err == nil {
		t.Error("HTMLFromURL fetched a loopback URL with the default fetcher")
	}
}

// exfiltrationPage returns a page that refers to a local secret file in
// every way a document can load one, and the secret.
func exfiltrationPage(t *testing.T) (page, secret string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret.txt")
	secret = "SECRET-4d7a"
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	u := urls.PathToURL(path)
	return `<!DOCTYPE html>
<link rel="attachment" href="` + u + `">
<link rel="stylesheet" href="` + u + `">
<style>@import url("` + u + `"); @font-face { font-family: s; src: url("` + u + `") }</style>
<p style="font-family: s">x<a rel="attachment" href="` + u + `">a</a><img src="` + u + `">
<svg width="10" height="10"><image href="` + u + `" width="10" height="10"/></svg>`, secret
}

// fileReader is a fetcher of the application that serves file: URLs
// itself, without any policy.
type fileReader struct{}

func (fileReader) Fetch(_ context.Context, url string, _ http.Header) (*pdfgen.Response, error) {
	if !strings.HasPrefix(url, "file://") {
		return nil, os.ErrNotExist
	}
	f, err := os.Open(strings.TrimPrefix(url, "file://"))
	if err != nil {
		return nil, err
	}
	return &pdfgen.Response{URL: url, Status: 200, MIMEType: "text/plain", Body: f}, nil
}

// A document that is not a local file, fetched over HTTP or passed as a
// string without a file base URL, cannot load local files, whatever the
// fetcher; a document read from a file can, and so can any document when
// the fetcher's AllowedProtocols name file explicitly.
func TestOnlyLocalDocumentsLoadLocalFiles(t *testing.T) {
	page, secret := exfiltrationPage(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, page)
	}))
	defer srv.Close()
	optIn := loopbackFetcher()
	optIn.AllowedProtocols = []string{"http", "FILE"}

	for _, tt := range []struct {
		name    string
		fetcher pdfgen.Fetcher
		open    func(o ...pdfgen.SourceOption) (*pdfgen.HTML, error)
		loads   bool
	}{
		{"URL", loopbackFetcher(), func(o ...pdfgen.SourceOption) (*pdfgen.HTML, error) { return pdfgen.HTMLFromURL(srv.URL, o...) }, false},
		{"URL with a custom fetcher", fileReader{}, func(o ...pdfgen.SourceOption) (*pdfgen.HTML, error) {
			return pdfgen.HTMLFromString(page, append(o, pdfgen.WithBaseURL(srv.URL))...)
		}, false},
		{"string", loopbackFetcher(), func(o ...pdfgen.SourceOption) (*pdfgen.HTML, error) { return pdfgen.HTMLFromString(page, o...) }, false},
		{"string with the default fetcher", nil, func(o ...pdfgen.SourceOption) (*pdfgen.HTML, error) { return pdfgen.HTMLFromString(page) }, false},
		{"reader", loopbackFetcher(), func(o ...pdfgen.SourceOption) (*pdfgen.HTML, error) {
			return pdfgen.HTMLFromReader(strings.NewReader(page), o...)
		}, false},
		{"string with a file base", loopbackFetcher(), func(o ...pdfgen.SourceOption) (*pdfgen.HTML, error) {
			return pdfgen.HTMLFromString(page, append(o, pdfgen.WithBaseURL(t.TempDir()+"/"))...)
		}, true},
		{"URL with file allowed", optIn, func(o ...pdfgen.SourceOption) (*pdfgen.HTML, error) { return pdfgen.HTMLFromURL(srv.URL, o...) }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var opts []pdfgen.SourceOption
			if tt.fetcher != nil {
				opts = append(opts, pdfgen.WithFetcher(tt.fetcher))
			}
			h, err := tt.open(opts...)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err := h.WritePDF(&out, pdfgen.Options{UncompressedPDF: true}); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out.String(), secret); got != tt.loads {
				t.Errorf("local file in the PDF: %t, want %t", got, tt.loads)
			}
		})
	}
}

// A cache shared by renderings with different fetchers does not serve an
// image that one fetcher loaded to a rendering whose fetcher would not
// have: the fetcher's policy and headers still apply.
func TestSharedCacheKeepsFetcherPoliciesApart(t *testing.T) {
	png := pngBytes(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Tenant") != "a" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}))
	defer srv.Close()
	page := `<img src="` + srv.URL + `/internal.png">`
	hasImage := func(f pdfgen.Fetcher, cache *pdfgen.Cache) bool {
		t.Helper()
		var out strings.Builder
		if err := fromString(t, page, pdfgen.WithFetcher(f)).WritePDF(&out, pdfgen.Options{Cache: cache, UncompressedPDF: true}); err != nil {
			t.Fatal(err)
		}
		return strings.Contains(out.String(), "/Subtype /Image")
	}
	tenantA := loopbackFetcher()
	tenantA.Header = http.Header{"X-Tenant": {"a"}}
	tenantB := loopbackFetcher()
	tenantB.Header = http.Header{"X-Tenant": {"b"}}

	cache := pdfgen.NewCache()
	if !hasImage(tenantA, cache) {
		t.Fatal("tenant A did not get its image")
	}
	if hasImage(tenantB, cache) {
		t.Error("tenant B got the image loaded with the headers of tenant A")
	}
	if hasImage(pdfgen.NewDefaultFetcher(), cache) {
		t.Error("a fetcher blocking private networks got an image from a private address")
	}
	same := loopbackFetcher()
	same.Header = http.Header{"X-Tenant": {"a"}}
	if !hasImage(same, cache) {
		t.Error("an equivalent fetcher did not get the image")
	}
}
