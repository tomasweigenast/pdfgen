package svg

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/images"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// pathFetcher serves the same document for every URL and counts the
// fetches.
type pathFetcher struct {
	body    string
	fetches atomic.Int64
}

func (f *pathFetcher) Fetch(_ context.Context, url string, _ http.Header) (*urls.Response, error) {
	f.fetches.Add(1)
	return &urls.Response{Body: io.NopCloser(strings.NewReader(f.body)), MIMEType: "image/svg+xml", URL: url}, nil
}

// A server answering any path with an SVG image that includes the image one
// directory below makes an endless chain of distinct images: their nesting is
// bounded.
func TestEndlessChainOfNestedImagesStops(t *testing.T) {
	f := &pathFetcher{body: `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">` +
		`<image href="d/i.svg" width="10" height="10"/></svg>`}
	getter := images.NewGetter(context.Background(), f, nil, images.Options{})
	img, err := getter("http://example.test/i.svg", "", images.OrientationFromImage)
	if err != nil || img == nil {
		t.Fatalf("image: %v, %v", img, err)
	}
	s := newTestStream()
	img.Draw(s, 10, 10, "")
	if n := f.fetches.Load(); n > maxDrawDepth/2+1 {
		t.Errorf("fetched %d nested images, want at most %d", n, maxDrawDepth/2+1)
	}
}
