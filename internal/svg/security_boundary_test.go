package svg

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// recordingFetcher fails every fetch and remembers the URLs it was asked
// for.
type recordingFetcher struct {
	mu   sync.Mutex
	urls []string
}

func (f *recordingFetcher) Fetch(_ context.Context, url string, _ http.Header) (*urls.Response, error) {
	f.mu.Lock()
	f.urls = append(f.urls, url)
	f.mu.Unlock()
	return nil, errors.New("not served")
}

// TestDocumentTypeDeclarationsFetchNothing checks that neither an external
// subset, nor external or parameter entities, nor a notation make the
// parser load a resource: only the elements of the document fetch.
func TestDocumentTypeDeclarationsFetchNothing(t *testing.T) {
	for _, doc := range []string{
		`<!DOCTYPE svg SYSTEM "http://example.invalid/svg.dtd"><svg xmlns="http://www.w3.org/2000/svg"/>`,
		`<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://example.invalid/svg11.dtd"><svg xmlns="http://www.w3.org/2000/svg"/>`,
		`<!DOCTYPE svg [<!ENTITY % p SYSTEM "http://example.invalid/p.dtd"> %p;]><svg xmlns="http://www.w3.org/2000/svg"/>`,
		`<!DOCTYPE svg [<!ENTITY x SYSTEM "http://example.invalid/x.txt">]><svg xmlns="http://www.w3.org/2000/svg"><text>&x;</text></svg>`,
		`<!DOCTYPE svg [<!ENTITY x SYSTEM "http://example.invalid/x.txt">]><svg xmlns="http://www.w3.org/2000/svg" id="&x;"/>`,
		`<!DOCTYPE svg [<!ENTITY u SYSTEM "http://example.invalid/u.png" NDATA png><!NOTATION png SYSTEM "http://example.invalid/png">]><svg xmlns="http://www.w3.org/2000/svg"/>`,
		`<!DOCTYPE svg [<!ENTITY a "<image href='http://example.invalid/a.png'/>">]><svg xmlns="http://www.w3.org/2000/svg">&a;</svg>`,
	} {
		f := &recordingFetcher{}
		svg, err := Parse([]byte(doc), "http://example.invalid/doc.svg", Env{Context: context.Background(), Fetcher: f})
		if err == nil {
			// Internal entities are text: markup in their value makes no
			// element, so drawing fetches nothing either.
			svg.tree.el.iter(func(el *element) bool {
				if el.Local == "image" {
					t.Errorf("%s: entity value parsed as an element", doc)
				}
				return true
			})
		}
		if len(f.urls) != 0 {
			t.Errorf("%s: fetched %q", doc, f.urls)
		}
	}
}
