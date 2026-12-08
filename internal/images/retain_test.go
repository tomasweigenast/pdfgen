package images

import (
	"bytes"
	"context"
	"strings"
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
