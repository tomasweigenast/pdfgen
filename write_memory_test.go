package pdfgen_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tomasweigenast/pdfgen"
)

// heapPeakDuring returns how much the heap objects grew, at most, while f
// ran, sampled every few hundred microseconds.
func heapPeakDuring(f func()) uint64 {
	sample := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	read := func() uint64 {
		metrics.Read(sample)
		return sample[0].Value.Uint64()
	}
	// A low GC target keeps the garbage of finished work from counting
	// toward the peak, which otherwise depends on when collections run.
	defer debug.SetGCPercent(debug.SetGCPercent(20))
	// Pooled objects survive one collection.
	runtime.GC()
	runtime.GC()
	base := read()
	var peak atomic.Uint64
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			if v := read(); v > base && v-base > peak.Load() {
				peak.Store(v - base)
			}
			select {
			case <-done:
				return
			case <-time.After(200 * time.Microsecond):
			}
		}
	}()
	f()
	close(done)
	<-stopped
	return peak.Load()
}

func TestWritingWithADiskCacheHoldsFewImagesAtOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("writes many images")
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(32))
	const count, size = 32, 500
	const pixels = count * size * size * 3
	dir := t.TempDir()
	var page strings.Builder
	for i := range count {
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		for j := range img.Pix {
			img.Pix[j] = byte(j*7 + j/size*13 + i)
			if j%4 == 3 {
				img.Pix[j] = 255
			}
		}
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.png", i)), buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&page, `<img src="%d.png" style="width: 2cm">`, i)
	}
	cache, _ := cacheDisk(t)
	opts := pdfgen.Options{Cache: cache}
	h, err := pdfgen.HTMLFromString(page.String(), pdfgen.WithBaseURL(filepath.Join(dir, "page.html")))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := h.Render(opts)
	if err != nil {
		t.Fatal(err)
	}
	var werr error
	peak := heapPeakDuring(func() { werr = doc.WritePDF(io.Discard, opts) })
	if werr != nil {
		t.Fatal(werr)
	}
	t.Logf("heap peak while writing %d MB of pixels kept on disk: %d MB", pixels>>20, peak>>20)
	// The images prepared at the same time hold their pixels, a filtered
	// copy and compression buffers, and the heap keeps the garbage of the
	// finished ones until a collection: about the pixels of the document
	// with a few images at once, three times as much with all of them.
	if peak > 2*pixels {
		t.Errorf("the heap grew by %d bytes while writing, want at most %d", peak, 2*pixels)
	}
}
