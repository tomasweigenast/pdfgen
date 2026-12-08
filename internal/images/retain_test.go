package images

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// The images of a document are kept until it is written: their decoded
// pixels are not, as a few small files can take gigabytes once decoded.
func TestStoredImagesKeepTheirPixelsCompressed(t *testing.T) {
	store := newRecordingStore()
	data := zeroPNG(t, 2000, 2000, 6, 8) // 16 MB of RGBA once decoded
	getter := NewGetter(context.Background(), &fakeFetcher{resources: map[string]fakeResource{
		"flat.png": {mime: "image/png", body: data},
	}}, NewCacheWithStore(store), Options{})
	img, err := getter("flat.png", "", OrientationFromImage)
	if err != nil || img == nil {
		t.Fatalf("getter: %v, %v", img, err)
	}
	stored := 0
	for _, key := range store.keys() {
		b, _ := store.Get(key)
		stored += len(b)
	}
	if stored > 1<<20 {
		t.Fatalf("the store holds %d bytes for a flat 2000×2000 image", stored)
	}
	// The pixels come back as they were.
	e := embed(t, img.(*Raster), true, 1)
	if got := unpredict(t, e.obj); len(got) != 2000*2000 || bytes.Count(got, []byte{0}) != len(got) {
		t.Fatalf("got %d bytes of samples, want 4000000 zeros (gray)", len(got))
	}
}

// Stored samples that are not those of the image make an error, not a
// wrong image.
func TestStoredSamplesOfTheWrongSizeAreAnError(t *testing.T) {
	for name, data := range map[string][]byte{
		"short":   compressPlane(make([]byte, 99)),
		"long":    compressPlane(make([]byte, 101)),
		"corrupt": []byte("not deflate data"),
	} {
		if _, err := decompressPlane(data, 100); err == nil || !strings.Contains(err.Error(), "stored samples") {
			t.Errorf("%s: error %v, want a stored samples error", name, err)
		}
	}
}

// Images prepared at the same time share one memory budget, which a single
// image larger than the budget takes whole.
func TestPreparedImagesShareABudget(t *testing.T) {
	saved := preparing
	t.Cleanup(func() { preparing = saved })
	resources := map[string]fakeResource{}
	for i := range 8 {
		resources[fmt.Sprint(i)] = fakeResource{mime: "image/png", body: zeroPNG(t, 300+i, 200, 2, 8)}
	}
	getter := NewGetter(context.Background(), &fakeFetcher{resources: resources}, nil, Options{})
	var rasters []*Raster
	for i := range 8 {
		img, err := getter(fmt.Sprint(i), "", OrientationFromImage)
		if err != nil || img == nil {
			t.Fatal(err)
		}
		rasters = append(rasters, img.(*Raster))
	}
	// Room for two of the images at a time, decompressed and filtered.
	one := int64(2 * 307 * 200 * 3)
	preparing = newBudget(2*one + one/2)
	var wg sync.WaitGroup
	for _, r := range rasters {
		wg.Go(func() {
			if err := r.Prepare(nil, 1); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if preparing.peak > preparing.size || preparing.free != preparing.size {
		t.Fatalf("peak %d, free %d of %d", preparing.peak, preparing.free, preparing.size)
	}
	// An image larger than the whole budget is prepared alone.
	preparing = newBudget(10)
	r, _ := getter("0", "", Orientation{Angle: 90})
	if err := r.(*Raster).Prepare(nil, 1); err != nil || preparing.peak != 10 {
		t.Fatalf("Prepare: %v, peak %d", err, preparing.peak)
	}
	// Prepared images are written from what Prepare stored, and the same
	// as when they were not prepared.
	fresh, _ := NewRaster("fresh", resources["3"].body, OrientationFromImage, Options{})
	if got, want := embed(t, rasters[3], true, 1).obj.Data, embed(t, fresh, true, 1).obj.Data; !bytes.Equal(got, want) {
		t.Fatal("prepared image written differently")
	}
}
