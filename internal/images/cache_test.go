package images

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/pdf/writer"
	"github.com/tomasweigenast/pdfgen/internal/urls"
)

// recordingStore is a memory store that remembers the keys it was given.
type recordingStore struct {
	Store
	mu   sync.Mutex
	puts []string
}

func newRecordingStore() *recordingStore { return &recordingStore{Store: NewMemoryStore()} }

func (s *recordingStore) Put(key string, data []byte) error {
	s.mu.Lock()
	s.puts = append(s.puts, key)
	s.mu.Unlock()
	return s.Store.Put(key, data)
}

func (s *recordingStore) keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := append([]string(nil), s.puts...)
	sort.Strings(k)
	return k
}

func writeEmbedded(t *testing.T, e embedded) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := e.pdf.Write(&buf, writer.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func getRaster(t *testing.T, get Getter, url string) *Raster {
	t.Helper()
	img, err := get(url, "", OrientationFromImage)
	if err != nil || img == nil {
		t.Fatalf("get(%s) = %v, %v", url, img, err)
	}
	return img.(*Raster)
}

func TestGetterMovesImageBytesToTheStore(t *testing.T) {
	for _, tt := range []struct {
		name, resource, mime string
		opts                 Options
		source, stream       bool
	}{
		{"jpeg", "not-optimized.jpg", "image/jpeg", Options{}, true, false},
		{"png", "pattern.png", "image/png", Options{}, true, true},
		{"dpi", "pattern.png", "image/png", Options{DPI: 96}, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := readResource(t, tt.resource)
			f := &fakeFetcher{resources: map[string]fakeResource{"img": {tt.mime, data, nil}}}
			store := newRecordingStore()
			r := getRaster(t, NewGetter(context.Background(), f, NewCacheWithStore(store), tt.opts), "img")
			if r.jpeg != nil || r.samples != nil || r.alpha != nil {
				t.Error("the image keeps its bytes in memory")
			}
			dpi := ""
			if tt.opts.DPI != 0 {
				dpi = "96"
			}
			if keys := store.keys(); len(keys) == 0 || keys[0] != r.ID()+"-source-"+dpi {
				t.Errorf("stored keys %v, want %s-source-%s", keys, r.ID(), dpi)
			}

			got := embed(t, r, true, 1)
			fresh, err := NewRaster(r.ID(), data, OrientationFromImage, tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			want := embed(t, fresh, true, 1)
			if !bytes.Equal(writeEmbedded(t, got), writeEmbedded(t, want)) {
				t.Error("the embedded image differs from one kept in memory")
			}
			hasStream := false
			for _, k := range store.keys() {
				hasStream = hasStream || k == r.ID()+"-stream-"+dpi
			}
			if hasStream != tt.stream {
				t.Errorf("stream stored = %t, want %t (%v)", hasStream, tt.stream, store.keys())
			}
		})
	}
}

func TestLocalImagesAreReadWhenEmbedded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "image.jpg")
	if err := os.WriteFile(path, readResource(t, "not-optimized.jpg"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := newRecordingStore()
	get := NewGetter(context.Background(), urls.NewDefaultFetcher(), NewCacheWithStore(store), Options{})
	r := getRaster(t, get, urls.PathToURL(path))
	if keys := store.keys(); len(keys) != 0 {
		t.Errorf("a local file was copied to the store: %v", keys)
	}

	// The file is read again when the image is written.
	if got := embed(t, r, false, 1); !bytes.Equal(got.obj.Data, readResource(t, "not-optimized.jpg")) {
		t.Error("the embedded data is not the file's content")
	}
	// A file changed since is not embedded under the old image dictionary.
	changed := readResource(t, "blue.jpg")
	if err := os.WriteFile(path, changed, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.load(false); !errors.Is(err, errLocalFileChanged) {
		t.Errorf("reading a changed file: err = %v, want errLocalFileChanged", err)
	}

	// Recompressed files are not read again.
	get = NewGetter(context.Background(), urls.NewDefaultFetcher(), NewCacheWithStore(store), Options{JPEGQuality: 50})
	getRaster(t, get, urls.PathToURL(path))
	if keys := store.keys(); len(keys) != 1 || !strings.HasSuffix(keys[0], "-source-") {
		t.Errorf("stored keys %v, want one source", keys)
	}
}

func TestCacheKeepsImageOptionsApart(t *testing.T) {
	f := &fakeFetcher{resources: map[string]fakeResource{"a.jpg": {"image/jpeg", readResource(t, "not-optimized.jpg"), nil}}}
	cache := NewCache()
	variants := []Options{{}, {OptimizeImages: true}, {JPEGQuality: 10}, {DPI: 1}}
	ids := map[string]bool{}
	for _, opts := range variants {
		r := getRaster(t, NewGetter(context.Background(), f, cache, opts), "a.jpg")
		if r.opts.OptimizeImages != opts.OptimizeImages || r.opts.JPEGQuality != opts.JPEGQuality || r.opts.DPI != opts.DPI {
			t.Errorf("options %+v gave an image with %+v", opts, r.opts)
		}
		ids[r.ID()] = true
	}
	if len(ids) != len(variants) {
		t.Errorf("%d IDs for %d variants", len(ids), len(variants))
	}
	if len(f.fetched) != len(variants) {
		t.Errorf("fetched %d times", len(f.fetched))
	}
	// The same options find the cached image.
	again := getRaster(t, NewGetter(context.Background(), f, cache, Options{JPEGQuality: 10}), "a.jpg")
	if len(f.fetched) != len(variants) || again.opts.JPEGQuality != 10 {
		t.Errorf("same options fetched again")
	}
}

func TestEmbeddingAgainReusesTheStoredStream(t *testing.T) {
	f := &fakeFetcher{resources: map[string]fakeResource{"a.png": {"image/png", readResource(t, "pattern.png"), nil}}}
	store := newRecordingStore()
	r := getRaster(t, NewGetter(context.Background(), f, NewCacheWithStore(store), Options{}), "a.png")
	first := embed(t, r, true, 1)
	second := embed(t, r, false, 1)
	if !bytes.Equal(first.obj.Data, second.obj.Data) {
		t.Error("the second embedding gives other data")
	}
	streams := 0
	for _, k := range store.keys() {
		if strings.Contains(k, "-stream") {
			streams++
		}
	}
	if streams != 1 {
		t.Errorf("the stream was stored %d times, want 1 (%v)", streams, store.keys())
	}
}

// failingStore fails every Put while fail is set.
type failingStore struct {
	Store
	fail bool
}

func (s *failingStore) Put(key string, data []byte) error {
	if s.fail {
		return errors.New("disk full")
	}
	return s.Store.Put(key, data)
}

func TestStoreFailureStopsTheRenderingAndIsNotCached(t *testing.T) {
	f := &fakeFetcher{resources: map[string]fakeResource{"a.png": {"image/png", readResource(t, "pattern.png"), nil}}}
	store := &failingStore{Store: NewMemoryStore(), fail: true}
	get := NewGetter(context.Background(), f, NewCacheWithStore(store), Options{})
	if img, err := get("a.png", "", OrientationFromImage); img != nil || err == nil {
		t.Fatalf("get = %v, %v; want an error", img, err)
	}
	store.fail = false
	if img, err := get("a.png", "", OrientationFromImage); img == nil || err != nil {
		t.Errorf("get after the store recovered = %v, %v", img, err)
	}
}
