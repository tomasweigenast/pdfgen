package pdfgen_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/tomasweigenast/pdfgen"
)

func pngFile(t *testing.T, path string, w, h int, c color.Color) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func renderWithCache(t *testing.T, page string, cache *pdfgen.Cache) []byte {
	t.Helper()
	h, err := pdfgen.HTMLFromFile(page)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	opts := pdfgen.Options{Cache: cache, UncompressedPDF: true, PDFIdentifier: []byte("id")}
	if err := h.WritePDF(&out, opts); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// A folder left behind by an earlier cache that was not closed, such as by a
// process that crashed or one running at the same time, must not feed its
// data to a new cache: the images may have changed since.
func TestDiskCacheIgnoresFilesOfOtherCaches(t *testing.T) {
	work := t.TempDir()
	img := filepath.Join(work, "img.png")
	page := filepath.Join(work, "page.html")
	if err := os.WriteFile(page, []byte(`<img src="img.png">`), 0o644); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(work, "cache")

	pngFile(t, img, 20, 20, color.NRGBA{255, 0, 0, 128})
	first, err := pdfgen.NewDiskCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	renderWithCache(t, page, first) // not closed: its files stay behind

	pngFile(t, img, 30, 10, color.NRGBA{0, 0, 255, 128})
	want := renderWithCache(t, page, pdfgen.NewCache())

	second, err := pdfgen.NewDiskCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	got := renderWithCache(t, page, second)
	if !bytes.Equal(got, want) {
		t.Error("a disk cache over a folder with the files of another cache wrote the image of the other cache")
	}
}

// Two caches over the same folder, as in two processes, must not remove each
// other's files.
func TestDiskCacheCloseKeepsFilesOfOtherCaches(t *testing.T) {
	work := t.TempDir()
	cacheDir := filepath.Join(work, "cache")
	page := filepath.Join(work, "page.html")
	pngFile(t, filepath.Join(work, "img.png"), 20, 20, color.NRGBA{255, 0, 0, 128})
	if err := os.WriteFile(page, []byte(`<img src="img.png">`), 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := pdfgen.NewDiskCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := pdfgen.NewDiskCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	hb, err := pdfgen.HTMLFromFile(page)
	if err != nil {
		t.Fatal(err)
	}
	docB, err := hb.Render(pdfgen.Options{Cache: b})
	if err != nil {
		t.Fatal(err)
	}
	ha, err := pdfgen.HTMLFromFile(page)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ha.Render(pdfgen.Options{Cache: a}); err != nil {
		t.Fatal(err)
	}
	// The first write compresses the samples, which the cache keeps.
	if err := docB.WritePDF(io.Discard, pdfgen.Options{}); err != nil {
		t.Fatal(err)
	}
	a.Close()
	if err := docB.WritePDF(io.Discard, pdfgen.Options{}); err != nil {
		t.Errorf("closing another cache removed the files of this one: %v", err)
	}
}
