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

	restricted := pdfgen.NewDefaultFetcher()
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
