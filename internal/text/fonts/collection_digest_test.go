package fonts

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tomasweigenast/pdfgen/internal/gotext/fontscan"
)

// collectionID returns the identifier of a face of a collection whose bytes
// digest to sum.
func collectionID(sum [32]byte, index int) string {
	return fmt.Sprintf("%x-%d", sum[:8], index)
}

// writeCollectionFile writes a collection of count faces to path and
// returns its bytes.
func writeCollectionFile(t *testing.T, path string, count int) []byte {
	t.Helper()
	data := collection(t, count)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

// faceAt loads a face of the installed font at path.
func faceAt(fc *FontConfiguration, path string, index int) *Face {
	return fc.systemAt(fontscan.Location{File: path, Index: uint16(index)})
}

// A face is identified by the digest of the bytes it was read from and its
// index in the collection: the same bytes at another path, or with another
// modification time, give the same identifier.
func TestCollectionFacesAreIdentifiedByContent(t *testing.T) {
	data := collection(t, 2)
	sum := sha256.Sum256(data)

	dir := t.TempDir()
	a := filepath.Join(dir, "a.ttc")
	b := filepath.Join(dir, "sub", "b.ttc")
	if err := os.MkdirAll(filepath.Dir(b), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	first, second := NewFontConfiguration(WithoutSystemFonts()), NewFontConfiguration(WithoutSystemFonts())
	for i := range 2 {
		fa, fb := faceAt(first, a, i), faceAt(second, b, i)
		if fa == nil || fb == nil {
			t.Fatalf("face %d: %v, %v", i, fa, fb)
		}
		if want := collectionID(sum, i); fa.ID != want || fb.ID != want {
			t.Errorf("face %d ID = %q and %q, want %q", i, fa.ID, fb.ID, want)
		}
		if fa.ID != fb.ID {
			t.Errorf("face %d of the same bytes has IDs %q and %q", i, fa.ID, fb.ID)
		}
		if !bytes.Equal(fa.Raw, data) || !bytes.Equal(fb.Raw, data) {
			t.Errorf("face %d does not hold the file bytes", i)
		}
	}
}

// All faces of a collection are hashed from one snapshot of the file: a
// later face is not read again, so replacing the file between faces leaves
// the identifiers and bytes of the faces asked for next unchanged.
func TestCollectionFileIsReadOncePerConfiguration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fonts.ttc")
	const faces = 3
	data := writeCollectionFile(t, path, faces)
	sum := sha256.Sum256(data)

	fc := NewFontConfiguration(WithoutSystemFonts())
	if face := faceAt(fc, path, 0); face == nil {
		t.Fatal("the first face was not loaded")
	}

	// A different file replaces the font on disk.
	replacement := append(bytes.Clone(data), 0)
	if err := os.WriteFile(path, replacement, 0o600); err != nil {
		t.Fatal(err)
	}

	for i := range faces {
		face := faceAt(fc, path, i)
		if face == nil {
			t.Fatalf("face %d was not loaded", i)
		}
		if !bytes.Equal(face.Raw, data) {
			t.Errorf("face %d was read from the replacement", i)
		}
		if want := collectionID(sum, i); face.ID != want {
			t.Errorf("face %d ID = %q, want %q", i, face.ID, want)
		}
	}
	if got := len(fc.files); got != 1 {
		t.Errorf("the configuration kept %d file snapshots, want 1", got)
	}

	// The snapshot kept is the one of the bytes the faces were made from.
	kept, ok := fc.files[path]
	if !ok {
		t.Fatal("the file snapshot was not kept")
	}
	if !bytes.Equal(kept.raw, data) || kept.digest != [8]byte(sum[:8]) {
		t.Errorf("kept snapshot does not match the original file")
	}
}

// Many goroutines may ask for the faces of one collection at the same time,
// as the renderings sharing a configuration do: all of them see the same
// bytes and identifiers.
func TestCollectionFacesUnderConcurrency(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fonts.ttc")
	const faces = 4
	data := writeCollectionFile(t, path, faces)
	sum := sha256.Sum256(data)

	fc := NewFontConfiguration(WithoutSystemFonts())
	snapshots := []*FontConfiguration{fc, fc.Snapshot(), fc.Snapshot()}
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			config := snapshots[i%len(snapshots)]
			config.Lock()
			defer config.Unlock()
			index := i % faces
			face := faceAt(config, path, index)
			if face == nil {
				t.Errorf("face %d was not loaded", index)
				return
			}
			if !bytes.Equal(face.Raw, data) {
				t.Errorf("face %d does not hold the file bytes", index)
			}
			if want := collectionID(sum, index); face.ID != want {
				t.Errorf("face %d ID = %q, want %q", index, face.ID, want)
			}
		})
	}
	wg.Wait()
}
