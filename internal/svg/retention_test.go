package svg

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"weak"

	"github.com/tomasweigenast/pdfgen/internal/images"
)

// An image kept in a cache shared by renderings does not keep the stream
// it was drawn on, with the page and the resources of that stream, once it
// is drawn.
func TestDrawnImageDoesNotKeepTheStream(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">` +
		`<text x="1" y="5">a</text><g opacity=".5"><rect width="5" height="5"/></g></svg>`
	img, err := NewImage([]byte(svg), "", Env{Logger: quietLogger})
	if err != nil {
		t.Fatal(err)
	}
	s := newTestStream()
	img.Draw(s, 10, 10, "")
	kept := weak.Make(s)
	s = nil
	for range 3 {
		runtime.GC()
	}
	if kept.Value() != nil {
		t.Error("the stream is kept by the image")
	}
	runtime.KeepAlive(img)
}

// A document drawing itself as an image gives the drawing that is going on
// its state back: what follows the image is drawn in the right viewport.
func TestDocumentDrawingItselfKeepsItsViewport(t *testing.T) {
	f := &pathFetcher{body: `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">` +
		`<image href="i.svg" width="10" height="10"/><rect width="50%" height="50%"/></svg>`}
	getter := images.NewGetter(context.Background(), f, nil, images.Options{})
	img, err := getter("http://example.test/i.svg", "", images.OrientationFromImage)
	if err != nil || img == nil {
		t.Fatalf("image: %v, %v", img, err)
	}
	s := newTestStream()
	img.Draw(s, 200, 200, "")
	content := string(s.Bytes())
	if !strings.HasSuffix(strings.TrimRight(content, "Q\n"), "0 0 100 100 re\nf") {
		t.Errorf("the last rectangle is not 100×100:\n%s", content[max(0, len(content)-200):])
	}
}
