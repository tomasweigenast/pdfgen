package urls

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/logging"
)

// A rendering fetches a bounded number of resources and bytes: a document
// cannot make the renderer send requests without end. data: URLs, which
// fetch nothing, are not counted. One warning reports the limit.
func TestFetchBudget(t *testing.T) {
	defer func(n int, b int64) { maxDocumentFetches, maxDocumentFetchBytes = n, b }(maxDocumentFetches, maxDocumentFetchBytes)
	maxDocumentFetches, maxDocumentFetchBytes = 3, 1000
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte(strings.Repeat("x", 400)))
	}))
	defer srv.Close()
	logs := logging.StartCapture()
	defer logs.Close()

	f := WithFetchBudget(loopbackFetcher(), nil)
	read := func(f Fetcher, url string) error {
		resp, err := f.Fetch(context.Background(), url, nil)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		_, err = io.ReadAll(resp.Body)
		return err
	}
	for i := range 10 {
		if err := read(f, "data:,abc"); err != nil {
			t.Fatalf("data URL %d: %v", i, err)
		}
	}
	if err := read(f, srv.URL+"/1"); err != nil {
		t.Fatal(err)
	}
	// Restricting the source keeps counting in the same budget.
	g := ForSource(f, "http://example.test/")
	if err := read(g, srv.URL+"/2"); err != nil {
		t.Fatal(err)
	}
	if err := read(g, srv.URL+"/3"); !errors.Is(err, errFetchBudget) {
		t.Errorf("bytes past the limit: err = %v", err)
	}
	if err := read(f, srv.URL+"/4"); !errors.Is(err, errFetchBudget) {
		t.Errorf("fetch past the limit: err = %v", err)
	}
	if hits != 3 {
		t.Errorf("the server got %d requests, want 3", hits)
	}
	if w := logs.Warnings(); len(w) != 1 {
		t.Errorf("warnings: %q", w)
	}
	if CacheIdentity(f) != CacheIdentity(Unwrap(f)) || Unwrap(g) != Unwrap(f) {
		t.Error("the budget changes the identity of the fetcher")
	}
}
