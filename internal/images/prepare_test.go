package images

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

func TestPreparedImagesEmbedTheSameData(t *testing.T) {
	resources := map[string]fakeResource{
		"a.png": {"image/png", readResource(t, "pattern.png"), nil},
		"b.png": {"image/png", readResource(t, "pattern.palette.png"), nil},
		"c.png": {"image/png", readResource(t, "logo_small.png"), nil},
	}
	for _, ratio := range []float64{1, 0.5} {
		for url := range resources {
			get := func() *Raster {
				f := &fakeFetcher{resources: resources}
				return getRaster(t, NewGetter(context.Background(), f, nil, Options{}), url)
			}
			want := writeEmbedded(t, embed(t, get(), false, ratio))
			prepared := get()
			if err := prepared.Prepare(nil, ratio); err != nil {
				t.Fatal(err)
			}
			if got := writeEmbedded(t, embed(t, prepared, false, ratio)); string(got) != string(want) {
				t.Errorf("%s at %g: the prepared image embeds other data", url, ratio)
			}
		}
	}
}

func TestPreparedReducedImageReusesBothStreams(t *testing.T) {
	for name, store := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			for _, tc := range []struct {
				file          string
				width, height int
				hasAlpha      bool
			}{
				{file: "pattern.png", width: 2, height: 2},
				{file: "logo_small.png", width: 50, height: 21, hasAlpha: true},
			} {
				t.Run(tc.file, func(t *testing.T) {
					const rounded, tiny = 0.5, 1e-12
					source := loadResource(t, tc.file, Orientation{}, Options{DPI: 144})
					r := *source
					r.id = tc.file
					if err := r.moveTo(store, "", nil); err != nil {
						t.Fatal(err)
					}
					for _, ratio := range []float64{rounded, tiny} {
						if err := r.Prepare(nil, ratio); err != nil {
							t.Fatal(err)
						}
					}
					// A cold lookup would now fail while inflating the source.
					if err := store.Put(storeKey(r.id, "source", r.opts.DPI), compressPlane(nil)); err != nil {
						t.Fatal(err)
					}
					for _, size := range []struct {
						ratio         float64
						width, height int
					}{
						{ratio: rounded, width: tc.width, height: tc.height},
						{ratio: tiny, width: 1, height: 1},
					} {
						if err := r.Prepare(nil, size.ratio); err != nil {
							t.Fatalf("Prepare at %g: %v", size.ratio, err)
						}
						got := embed(t, &r, false, size.ratio)
						dict := got.obj.Dict
						if w, h := dictInt(t, dict, "Width"), dictInt(t, dict, "Height"); w != size.width || h != size.height {
							t.Errorf("ratio %g: got %dx%d, want %dx%d", size.ratio, w, h, size.width, size.height)
						}
						if _, hasMask := dict.Get("SMask"); hasMask != tc.hasAlpha {
							t.Errorf("ratio %g: SMask present = %t, want %t", size.ratio, hasMask, tc.hasAlpha)
						}
						want := embed(t, source, false, size.ratio)
						if !bytes.Equal(writeEmbedded(t, got), writeEmbedded(t, want)) {
							t.Errorf("ratio %g: cache hit changed the embedded image", size.ratio)
						}
					}
					if err := r.Prepare(nil, 0.25); !errors.Is(err, io.EOF) {
						t.Errorf("uncached ratio should read the source, got %v", err)
					}
				})
			}
		})
	}
}

type checkedReadStore struct {
	Store
	beforeRead func(key string)
}

func (s checkedReadStore) Get(key string) ([]byte, error) {
	s.beforeRead(key)
	return s.Store.Get(key)
}

func TestPrepareReadsCachedDiskStreamsWithinBudget(t *testing.T) {
	disk := testStores(t)["disk"]
	r := loadResource(t, "logo_small.png", Orientation{}, Options{DPI: 144})
	if err := r.moveTo(disk, "", nil); err != nil {
		t.Fatal(err)
	}
	saved := preparing
	preparing = newBudget(1)
	t.Cleanup(func() { preparing = saved })

	for _, ratio := range []float64{1, 0.5} {
		r.store = disk
		if err := r.Prepare(nil, ratio); err != nil {
			t.Fatal(err)
		}
		reads := map[string]int{}
		r.store = checkedReadStore{
			Store: disk,
			beforeRead: func(key string) {
				reads[key]++
				if preparing.free != 0 {
					t.Errorf("Get(%q) at %g ran without the preparation budget", key, ratio)
				}
			},
		}
		if err := r.Prepare(nil, ratio); err != nil {
			t.Fatal(err)
		}
		if len(reads) != 2 || reads[r.streamKey("stream", ratio)] != 1 || reads[r.streamKey("streamalpha", ratio)] != 1 {
			t.Errorf("Prepare at %g read %v, want one read per cached stream", ratio, reads)
		}
		if preparing.free != preparing.size {
			t.Errorf("Prepare at %g did not release the budget", ratio)
		}
	}
}

func TestPreparedReducedImageRequiresItsSoftMask(t *testing.T) {
	const ratio = 0.5
	source := loadResource(t, "logo_small.png", Orientation{}, Options{DPI: 144})
	r := *source
	store := NewMemoryStore()
	if err := r.moveTo(store, "", nil); err != nil {
		t.Fatal(err)
	}
	// Simulate a preparation that only wrote the color stream.
	if _, err := r.samplesStream(source.reduced(nil, source.pixmap, ratio), ratio); err != nil {
		t.Fatal(err)
	}
	key := storeKey(r.id, "sourcealpha", r.opts.DPI)
	if err := store.Put(key, compressPlane(source.alpha[:1])); err != nil {
		t.Fatal(err)
	}
	if err := r.Prepare(nil, ratio); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("Prepare with a truncated opacity plane: %v", err)
	}
	if _, data, mask, err := r.encode(nil, ratio); !errors.Is(err, io.ErrUnexpectedEOF) || data != nil || mask != nil {
		t.Errorf("encode with truncated opacity returned %d color bytes, %d mask bytes and %v",
			len(data), len(mask), err)
	}

	if err := store.Put(key, compressPlane(source.alpha)); err != nil {
		t.Fatal(err)
	}
	if err := r.Prepare(nil, ratio); err != nil {
		t.Fatal(err)
	}
	got := writeEmbedded(t, embed(t, &r, false, ratio))
	want := writeEmbedded(t, embed(t, source, false, ratio))
	if !bytes.Equal(got, want) {
		t.Error("retry changed the embedded image")
	}
}

// TestReducedStreamReusedByAnotherRaster checks that the streams prepared for
// one raster at a reduced ratio are reused by another raster of the same
// image that only shares its store, so a later render does not decode the
// source again.
func TestReducedStreamReusedByAnotherRaster(t *testing.T) {
	const ratio = 0.5
	opts := Options{DPI: 144}
	for name, store := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			for _, file := range []string{"pattern.png", "logo_small.png"} {
				t.Run(file, func(t *testing.T) {
					first := loadResource(t, file, Orientation{}, opts)
					first.id = file
					if err := first.moveTo(store, "", nil); err != nil {
						t.Fatal(err)
					}
					if err := first.Prepare(nil, ratio); err != nil {
						t.Fatal(err)
					}

					second := loadResource(t, file, Orientation{}, opts)
					second.id = file
					if err := second.moveTo(store, "", nil); err != nil {
						t.Fatal(err)
					}
					// Only a hit on the reduced streams can prepare the image
					// now that the stored source no longer decodes.
					if err := store.Put(storeKey(second.id, "source", opts.DPI), compressPlane(nil)); err != nil {
						t.Fatal(err)
					}
					if err := second.Prepare(nil, ratio); err != nil {
						t.Fatalf("second raster did not reuse the reduced streams: %v", err)
					}
					got := writeEmbedded(t, embed(t, second, false, ratio))
					want := writeEmbedded(t, embed(t, loadResource(t, file, Orientation{}, opts), false, ratio))
					if !bytes.Equal(got, want) {
						t.Error("reused reduced streams changed the embedded image")
					}
					if err := second.Prepare(nil, 0.25); !errors.Is(err, io.EOF) {
						t.Errorf("an uncached ratio should read the source, got %v", err)
					}
				})
			}
		})
	}
}
