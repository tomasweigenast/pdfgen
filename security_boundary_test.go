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
