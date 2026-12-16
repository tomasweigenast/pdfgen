package pdfgen_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen"
	"github.com/tomasweigenast/pdfgen/internal/testutil"
)

// cacheDisk returns a disk cache in a new folder, closed at the end of the
// test.
func cacheDisk(t *testing.T) (*pdfgen.Cache, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cache")
	c, err := pdfgen.NewDiskCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, dir
}

func cacheFiles(t *testing.T, dir string) int {
	t.Helper()
	// The files are in a folder that the cache makes inside dir.
	n := 0
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// cachePattern opens a page showing pattern.png, a PNG image whose pixels
// are kept in the cache.
func cachePattern(t *testing.T, o ...pdfgen.SourceOption) *pdfgen.HTML {
	t.Helper()
	o = append([]pdfgen.SourceOption{pdfgen.WithBaseURL(testutil.ResourceURL(t, "pattern.png"))}, o...)
	h, err := pdfgen.HTMLFromString(`<img src="pattern.png"><img src="not-optimized.jpg">`, o...)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestDiskCacheGivesTheSamePDF(t *testing.T) {
	for _, page := range []struct {
		name string
		open func(*testing.T, ...pdfgen.SourceOption) *pdfgen.HTML
	}{{"jpeg", cacheNotOptimized}, {"png", cachePattern}} {
		t.Run(page.name, func(t *testing.T) {
			h := page.open(t)
			want := cacheWritePDF(t, h, pdfgen.Options{})
			cache, _ := cacheDisk(t)
			for i := 0; i < 2; i++ {
				if got := cacheWritePDF(t, h, pdfgen.Options{Cache: cache}); !bytes.Equal(got, want) {
					t.Errorf("rendering %d with a disk cache differs from one without", i+1)
				}
			}
			if got := cacheWritePDF(t, h, pdfgen.Options{Cache: pdfgen.NewCache()}); !bytes.Equal(got, want) {
				t.Error("rendering with a memory cache differs from one without")
			}
		})
	}
}

func TestDiskCacheCreatesTheFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b", "cache")
	c, err := pdfgen.NewDiskCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Errorf("folder not created: %v", err)
	}
	if _, err := pdfgen.NewDiskCache(filepath.Join(dir, "x\x00")); err == nil {
		t.Error("an invalid folder gave no error")
	}
}

func TestDiskCacheStoresBytesOnDisk(t *testing.T) {
	cache, dir := cacheDisk(t)
	h := cachePattern(t)
	if _, err := h.Render(pdfgen.Options{Cache: cache}); err != nil {
		t.Fatal(err)
	}
	// The PNG pixels are on disk; the local JPEG file, embedded unchanged,
	// is read again from its own file.
	if n := cacheFiles(t, dir); n != 1 {
		t.Errorf("%d files after rendering, want 1", n)
	}
	cacheWritePDF(t, h, pdfgen.Options{Cache: cache})
	// pattern.png has no transparency: its compressed pixels are added.
	if n := cacheFiles(t, dir); n != 2 {
		t.Errorf("%d files after writing, want 2", n)
	}
}

func TestDiskCacheCloseRemovesItsFiles(t *testing.T) {
	cache, dir := cacheDisk(t)
	cacheWritePDF(t, cachePattern(t), pdfgen.Options{Cache: cache})
	if cacheFiles(t, dir) == 0 {
		t.Fatal("nothing written to the folder")
	}
	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
	if err := cache.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if err := pdfgen.NewCache().Close(); err != nil {
		t.Errorf("Close of a memory cache: %v", err)
	}

	// Files that the cache did not write stay, and so does their folder.
	shared := t.TempDir()
	keep := filepath.Join(shared, "out.pdf")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cache, err := pdfgen.NewDiskCache(shared)
	if err != nil {
		t.Fatal(err)
	}
	cacheWritePDF(t, cachePattern(t), pdfgen.Options{Cache: cache})
	_ = cache.Close()
	if entries, _ := os.ReadDir(shared); len(entries) != 1 || entries[0].Name() != "out.pdf" {
		t.Errorf("the folder holds %v, want only out.pdf", entries)
	}
}

func TestCacheSharedBetweenRendersFetchesOnce(t *testing.T) {
	testutil.AssertNoLogs(t)
	image := testutil.ResourceURL(t, "pattern.png")
	fetcher := &countingFetcher{requests: map[string]int{}}
	h := cachePattern(t, pdfgen.WithFetcher(fetcher))
	cache, _ := cacheDisk(t)
	want := cacheWritePDF(t, h, pdfgen.Options{})
	for i := 0; i < 3; i++ {
		if got := cacheWritePDF(t, h, pdfgen.Options{Cache: cache}); !bytes.Equal(got, want) {
			t.Errorf("rendering %d differs", i+1)
		}
	}
	if got := fetcher.requests[image]; got != 2 {
		t.Errorf("the image was fetched %d times, want 2 (once without the cache, once with it)", got)
	}
}

func TestSharedCacheKeepsImageOptionsApart(t *testing.T) {
	h := cacheNotOptimized(t)
	variants := []pdfgen.Options{
		{},
		{OptimizeImages: true},
		{OptimizeImages: true, JPEGQuality: 10},
		{OptimizeImages: true, JPEGQuality: 10, DPI: 1},
	}
	want := make([][]byte, len(variants))
	for i, opts := range variants {
		want[i] = cacheWritePDF(t, h, opts)
	}
	cache := pdfgen.NewCache()
	// Each rendering, in any order, gets the image its own options ask for.
	for _, i := range []int{3, 0, 2, 1, 0, 3} {
		opts := variants[i]
		opts.Cache = cache
		if got := cacheWritePDF(t, h, opts); !bytes.Equal(got, want[i]) {
			t.Errorf("options %+v with a shared cache give another PDF", variants[i])
		}
	}
}

func cacheAlpha(t *testing.T) *pdfgen.HTML {
	t.Helper()
	h, err := pdfgen.HTMLFromString(
		`<img src="logo_small.png" style="width: 96px">`,
		pdfgen.WithBaseURL(testutil.ResourceURL(t, "logo_small.png")),
	)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestReducedImageAcrossDocumentWrites(t *testing.T) {
	h := cacheAlpha(t)
	cache, _ := cacheDisk(t)
	opts := pdfgen.Options{DPI: 48, Cache: cache}
	write := func(doc *pdfgen.Document, opts pdfgen.Options) []byte {
		t.Helper()
		var out bytes.Buffer
		if err := doc.WritePDF(&out, opts); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	doc := docRender(t, h, opts)
	want := write(doc, opts)
	if got := write(doc.Copy(doc.Pages), opts); !bytes.Equal(got, want) {
		t.Error("copy changed the PDF")
	}

	other := pdfgen.Options{DPI: 24, Cache: cache}
	if got := write(doc, other); !bytes.Equal(got, want) {
		t.Error("writing the same document with a different DPI changed the PDF")
	}
	rerendered := cacheWritePDF(t, h, other)
	if bytes.Equal(rerendered, want) {
		t.Error("rendering again with a different DPI reused the previous resolution")
	}
	if fresh := cacheWritePDF(t, h, pdfgen.Options{DPI: other.DPI}); !bytes.Equal(rerendered, fresh) {
		t.Error("rendering with a different DPI and a shared cache changed the PDF")
	}
}

func TestConcurrentRendersShareACache(t *testing.T) {
	disk, _ := cacheDisk(t)
	for name, cache := range map[string]*pdfgen.Cache{"memory": pdfgen.NewCache(), "disk": disk} {
		t.Run(name, func(t *testing.T) {
			pages := []func() *pdfgen.HTML{
				func() *pdfgen.HTML { return cachePattern(t) },
				func() *pdfgen.HTML { return cacheNotOptimized(t) },
				func() *pdfgen.HTML { return cacheAlpha(t) },
			}
			options := []pdfgen.Options{{}, {OptimizeImages: true, DPI: 1}, {DPI: 48}}
			want := map[[2]int][]byte{}
			for p, open := range pages {
				h := open()
				for o, opts := range options {
					want[[2]int{p, o}] = cacheWritePDF(t, h, opts)
				}
			}
			var wg sync.WaitGroup
			for i := range 2 * len(pages) * len(options) {
				wg.Add(1)
				go func() {
					defer wg.Done()
					p, o := i%len(pages), i/len(pages)%len(options)
					opts := options[o]
					opts.Cache = cache
					h := pages[p]()
					var out bytes.Buffer
					if err := h.WritePDF(&out, opts); err != nil {
						t.Error(err)
						return
					}
					if !bytes.Equal(out.Bytes(), want[[2]int{p, o}]) {
						t.Errorf("page %d with options %d differs", p, o)
					}
				}()
			}
			wg.Wait()
		})
	}
}

// cacheHeapAfterRender renders count noisy size×size PNG images with opts
// and returns how much the heap grew until the document is written.
func cacheHeapAfterRender(t *testing.T, dir string, count, size int, opts pdfgen.Options) uint64 {
	t.Helper()
	var page strings.Builder
	for i := range count {
		path := filepath.Join(dir, fmt.Sprintf("%d.png", i))
		if _, err := os.Stat(path); err != nil {
			// Random pixels, which the image store cannot compress.
			rnd := rand.New(rand.NewPCG(uint64(i), 1))
			img := image.NewRGBA(image.Rect(0, 0, size, size))
			for j := range img.Pix {
				img.Pix[j] = byte(rnd.Uint32())
				if j%4 == 3 {
					img.Pix[j] = 255
				}
			}
			var buf bytes.Buffer
			if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		fmt.Fprintf(&page, `<img src="%d.png" style="width: 2cm">`, i)
	}
	h, err := pdfgen.HTMLFromString(page.String(), pdfgen.WithBaseURL(filepath.Join(dir, "page.html")))
	if err != nil {
		t.Fatal(err)
	}
	// Objects kept in a sync.Pool survive one collection, so each reading
	// is made after two: what earlier tests pooled is not counted.
	var before, after runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&before)
	doc, err := h.Render(opts)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&after)
	if err := doc.WritePDF(io.Discard, opts); err != nil {
		t.Fatal(err)
	}
	if after.HeapInuse < before.HeapInuse {
		return 0
	}
	return after.HeapInuse - before.HeapInuse
}

func TestDiskCacheKeepsImageBytesOffTheHeap(t *testing.T) {
	const count, size = 8, 1000
	const pixels = count * size * size * 3
	dir := t.TempDir()
	memory := cacheHeapAfterRender(t, dir, count, size, pdfgen.Options{Cache: pdfgen.NewCache()})
	cache, _ := cacheDisk(t)
	disk := cacheHeapAfterRender(t, dir, count, size, pdfgen.Options{Cache: cache})
	t.Logf("heap growth for %d MB of pixels: %d MB in memory, %d MB with a disk cache", pixels>>20, memory>>20, disk>>20)
	if memory < pixels {
		t.Fatalf("the memory cache holds %d bytes, less than the %d bytes of pixels", memory, pixels)
	}
	if disk > pixels/4 {
		t.Errorf("the heap grew by %d bytes with a disk cache, want at most %d", disk, pixels/4)
	}
}

// A JPEG that the disk cache reads again from its file when the PDF is
// written is not embedded if the file changed after the rendering: the
// image dictionary describes the bytes that were decoded.
func TestDiskCacheRefusesALocalImageChangedAfterRendering(t *testing.T) {
	src, err := os.ReadFile(testutil.ResourcePath(t, "not-optimized.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct {
		name string
		data []byte
	}{
		{"same size", bytes.Repeat([]byte("M"), len(src))},
		{"larger", bytes.Repeat([]byte("L"), 4*len(src))},
		{"other jpeg bytes", append(slices.Clone(src[:len(src)-2]), 0xff, 0xd8)},
	} {
		t.Run(change.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "photo.jpg")
			if err := os.WriteFile(path, src, 0o600); err != nil {
				t.Fatal(err)
			}
			h, err := pdfgen.HTMLFromString(`<img src="photo.jpg">`, pdfgen.WithBaseURL(path))
			if err != nil {
				t.Fatal(err)
			}
			cache, _ := cacheDisk(t)
			doc, err := h.Render(pdfgen.Options{Cache: cache})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, change.data, 0o600); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err = doc.WritePDF(&out, pdfgen.Options{Cache: cache})
			if err == nil {
				t.Error("WritePDF embedded an image whose file changed")
			}
			if bytes.Contains(out.Bytes(), change.data[len(change.data)-64:]) {
				t.Error("the changed bytes are in the PDF")
			}
		})
	}
}
