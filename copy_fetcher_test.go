package pdfgen_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

// recordingFetcher notes the URLs it is asked for and fails them all.
type recordingFetcher struct {
	mu   sync.Mutex
	seen []string
}

func (f *recordingFetcher) Fetch(_ context.Context, url string, _ http.Header) (*pdfgen.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, url)
	return nil, errors.New("refused")
}

func (f *recordingFetcher) saw(sub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.seen {
		if strings.Contains(u, sub) {
			return true
		}
	}
	return false
}

// The files that a page links to as attachments are opened with the fetcher
// of the document that rendered the page: combining it into a document with
// a more permissive fetcher must not widen what the page can reach.
func TestCopyKeepsTheFetcherOfEachPage(t *testing.T) {
	permissive, restricted := &recordingFetcher{}, &recordingFetcher{}
	a, err := pdfgen.HTMLFromString(`<p>a`, pdfgen.WithFetcher(permissive))
	if err != nil {
		t.Fatal(err)
	}
	b, err := pdfgen.HTMLFromString(`<a rel="attachment" href="file:///secret.txt">b</a>`,
		pdfgen.WithBaseURL("file:///"), pdfgen.WithFetcher(restricted))
	if err != nil {
		t.Fatal(err)
	}
	docA, err := a.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	docB, err := b.Render(pdfgen.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := docA.Copy(docB.Pages).WritePDF(io.Discard, pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
	if permissive.saw("secret.txt") {
		t.Error("the attachment of a page was opened with the fetcher of another document")
	}
	if !restricted.saw("secret.txt") {
		t.Error("the attachment of a page was not opened with its own fetcher")
	}
}
